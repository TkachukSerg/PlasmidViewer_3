package vdraw

// pdf.go implements the PDF vector canvas: a minimal PDF 1.4 writer that
// turns every drawing call into vector path operators (re, m/l/c, f) and
// every glyph into cubic-outline paths from the parsed TrueType glyphs.
// There are no fonts, no images and no external resources in the output —
// the document is self-contained vector data, and text keeps its exact
// shape (including Cyrillic) in every PDF reader.

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// PDF is a vector canvas that serializes to a PDF document. The page
// size in points equals the logical size of the scene.
type PDF struct {
	w, h  float64
	pages []*bytes.Buffer
	// alphaList collects the distinct fill alphas used, in first-use
	// order; each becomes one /ExtGState resource (GS0, GS1, ...) shared
	// by every page.
	alphaList []string
	alphaIdx  map[string]int
}

// NewPDF returns a canvas with one page of the given logical size. GS0
// is the opaque fill state, seeded so every opaque fill can reset the
// graphics state regardless of what was drawn before it.
func NewPDF(w, h float64) *PDF {
	p := &PDF{w: w, h: h,
		alphaList: []string{"1"},
		alphaIdx:  map[string]int{"1": 0}}
	p.AddPage()
	return p
}

// AddPage starts a new page; subsequent drawing lands on it.
func (p *PDF) AddPage() {
	p.pages = append(p.pages, &bytes.Buffer{})
}

// Font returns a vector font of the packaged face of one kind at the
// given logical size, or nil when the font cannot be created.
func (p *PDF) Font(kind FontKind, size float64) Font {
	return NewVectorFont(kind, size)
}

// Size returns the logical width and height of a page.
func (p *PDF) Size() (float64, float64) { return p.w, p.h }

// FlowLimit implements vdraw.PageFlow: content below the page height
// must break to a new page.
func (p *PDF) FlowLimit() float64 { return p.h }

// FlowBreak implements vdraw.PageFlow: start the next page.
func (p *PDF) FlowBreak() { p.AddPage() }

// cur returns the current page's content stream.
func (p *PDF) cur() *bytes.Buffer {
	if len(p.pages) == 0 {
		p.AddPage()
	}
	return p.pages[len(p.pages)-1]
}

// op writes one operator line to the current page.
func (p *PDF) op(format string, args ...any) {
	fmt.Fprintf(p.cur(), format, args...)
	p.cur().WriteByte('\n')
}

// setFill emits the fill-colour operator for col.
func (p *PDF) setFill(col color.RGBA) {
	p.op("%s %s %s rg",
		formatColor(float64(col.R)/255), formatColor(float64(col.G)/255), formatColor(float64(col.B)/255))
}

// setFillAlpha emits the fill alpha graphics state for col: translucent
// colours register their alpha as a shared resource, opaque colours emit
// the opaque state (GS0) so a translucent fill earlier on the page cannot
// leak its alpha onto later opaque drawing. The resource dictionary is
// shared by every page, so the reset also works across pages and after
// the q/Q pairs of RotatedText.
func (p *PDF) setFillAlpha(col color.RGBA) {
	alpha := "1"
	if col.A != 255 {
		alpha = formatColor(float64(col.A) / 255)
	}
	idx, ok := p.alphaIdx[alpha]
	if !ok {
		idx = len(p.alphaList)
		p.alphaIdx[alpha] = idx
		p.alphaList = append(p.alphaList, alpha)
	}
	p.op("/GS%d gs", idx)
}

// FillPolygon emits one filled path per polygon.
func (p *PDF) FillPolygon(pts []mapgeom.Point, col color.RGBA) {
	if len(pts) < 3 {
		return
	}
	p.setFill(col)
	p.setFillAlpha(col)
	p.op("%s %s m", formatFloat(pts[0].X), formatFloat(p.h-pts[0].Y))
	for _, pt := range pts[1:] {
		p.op("%s %s l", formatFloat(pt.X), formatFloat(p.h-pt.Y))
	}
	p.op("h f")
}

// FillRect emits one rectangle fill.
func (p *PDF) FillRect(x0, y0, x1, y1 float64, col color.RGBA) {
	p.setFill(col)
	p.setFillAlpha(col)
	p.op("%s %s %s %s re f",
		formatFloat(x0), formatFloat(p.h-y1), formatFloat(x1-x0), formatFloat(y1-y0))
}

// FillRingBand emits the annular sector as one closed path, the outer
// arc out and the inner arc back.
func (p *PDF) FillRingBand(cx, cy, r0, r1, a0, a1 float64, col color.RGBA) {
	if r1 < r0 {
		r0, r1 = r1, r0
	}
	pts := AppendArc(nil, cx, cy, r1, a0, a1)
	pts = AppendArc(pts, cx, cy, r0, a1, a0)
	p.FillPolygon(pts, col)
}

// StrokeRect emits the one-unit outline as four filled rectangles, the
// same shape the raster canvas paints.
func (p *PDF) StrokeRect(x0, y0, x1, y1 float64, col color.RGBA) {
	const t = 1.0
	p.FillRect(x0, y0, x1, y0+t, col)
	p.FillRect(x0, y1-t, x1, y1, col)
	p.FillRect(x0, y0, x0+t, y1, col)
	p.FillRect(x1-t, y0, x1, y1, col)
}

// StrokeSegment emits the segment as a thin quadrilateral, matching the
// map renderer's raster segment.
func (p *PDF) StrokeSegment(p0, p1 mapgeom.Point, w float64, col color.RGBA) {
	dx, dy := p1.X-p0.X, p1.Y-p0.Y
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	hw := w / 2
	px, py := -dy/l*hw, dx/l*hw
	p.FillPolygon([]mapgeom.Point{
		{X: p0.X + px, Y: p0.Y + py},
		{X: p1.X + px, Y: p1.Y + py},
		{X: p1.X - px, Y: p1.Y - py},
		{X: p0.X - px, Y: p0.Y - py},
	}, col)
}

// Text emits one cubic-outline path per glyph, positioned by the logical
// text metrics: the baseline at top+Ascent, each glyph advanced by its
// own width. Translucent text sets an alpha state resource; see Bytes.
func (p *PDF) Text(x, top float64, s string, f Font, col color.RGBA) {
	vf, ok := f.(*VectorFont)
	if !ok || s == "" {
		return
	}
	p.setFill(col)
	p.setFillAlpha(col)
	baseline := top + f.Ascent()
	baseY := p.h - baseline
	pen := x
	for _, r := range s {
		for _, c := range vf.GlyphOutlines(r) {
			if len(c.Segs) == 0 {
				continue
			}
			startX, startY := pen+c.X, baseY-c.Y
			p.op("%s %s m", formatFloat(startX), formatFloat(startY))
			for _, seg := range c.Segs {
				ex, ey := pen+seg.X, baseY-seg.Y
				if seg.Quad {
					cx, cy := pen+seg.CX, baseY-seg.CY
					// Quadratic to cubic lift: control points at
					// 2/3 of the way from the anchors to the control.
					c1x := startX + 2.0/3.0*(cx-startX)
					c1y := startY + 2.0/3.0*(cy-startY)
					c2x := ex + 2.0/3.0*(cx-ex)
					c2y := ey + 2.0/3.0*(cy-ey)
					p.op("%s %s %s %s %s %s c",
						formatFloat(c1x), formatFloat(c1y),
						formatFloat(c2x), formatFloat(c2y),
						formatFloat(ex), formatFloat(ey))
				} else {
					p.op("%s %s l", formatFloat(ex), formatFloat(ey))
				}
				startX, startY = ex, ey
			}
			p.op("h")
		}
		pen += f.Advance(r)
	}
	p.op("f")
}

// TextRight draws s right-aligned to x.
func (p *PDF) TextRight(x, top float64, s string, f Font, col color.RGBA) {
	p.Text(x-f.Width(s), top, s, f, col)
}

// TextCentered draws s horizontally centered on cx.
func (p *PDF) TextCentered(cx, top float64, s string, f Font, col color.RGBA) {
	p.Text(cx-f.Width(s)/2, top, s, f, col)
}

// RotatedText wraps the text in a rotation transform around center, the
// unrotated text box centered on center.
func (p *PDF) RotatedText(center mapgeom.Point, s string, angle float64, f Font, col color.RGBA) {
	if s == "" {
		return
	}
	tw := f.Width(s)
	th := f.Ascent() + f.Descent()
	x := center.X - tw/2
	top := center.Y - th/2
	// Screen rotation is clockwise in y-down coordinates; in the
	// PDF's y-up space the same visual rotation is the matrix
	// [cos -sin; sin cos] with the pivot fixed (see the derivation in
	// the package comment of svg.go's RotatedText).
	co, si := math.Cos(angle), math.Sin(angle)
	eu := (1-co)*center.X + si*center.Y - si*p.h
	ev := (1-co)*(p.h-center.Y) + si*center.X
	p.op("q")
	p.op("%s %s %s %s %s %s cm",
		formatFloat(co), formatFloat(-si), formatFloat(si), formatFloat(co),
		formatFloat(eu), formatFloat(ev))
	p.Text(x, top, s, f, col)
	p.op("Q")
}

// Bytes serializes the document: catalog, page tree, one page object and
// one content stream per page, xref table and trailer.
func (p *PDF) Bytes() []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	var offsets []int
	writeObj := func(obj int, body []byte) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n", obj)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	kids := make([]string, len(p.pages))
	for i := range p.pages {
		kids[i] = fmt.Sprintf("%d 0 R", 3+2*i)
	}
	writeObj(1, []byte("<< /Type /Catalog /Pages 2 0 R >>"))
	writeObj(2, []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(p.pages))))
	// One shared resource dictionary: the alpha graphics states used by
	// any page. No fonts and no XObjects are ever referenced — every
	// glyph is path data.
	res := ""
	if len(p.alphaList) > 0 {
		var b strings.Builder
		b.WriteString("<< /ExtGState << ")
		for i, alpha := range p.alphaList {
			fmt.Fprintf(&b, "/GS%d << /Type /ExtGState /ca %s /CA %s >> ", i, alpha, alpha)
		}
		b.WriteString(" >> >>")
		res = b.String()
	}
	for i, content := range p.pages {
		writeObj(3+2*i, []byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Contents %d 0 R %s >>",
			formatFloat(p.w), formatFloat(p.h), 4+2*i, resField(res))))
		stream := content.Bytes()
		offsets = append(offsets, out.Len())
		out.WriteString(fmt.Sprintf("%d 0 obj\n<< /Length %d >>\nstream\n", 4+2*i, len(stream)))
		out.Write(stream)
		out.WriteString("\nendstream\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(offsets)+1, xref)
	return out.Bytes()
}

// formatColor formats a channel value (0..1) with four decimals,
// trimming trailing zeros.
func formatColor(v float64) string {
	s := strconv.FormatFloat(v, 'f', 4, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" || s == "" {
		s = "0"
	}
	return s
}

// resField formats the page-object resource entry: empty when there are
// no resources, otherwise " /Resources <dict>".
func resField(res string) string {
	if res == "" {
		return ""
	}
	return "/Resources " + res
}
