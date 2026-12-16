package vdraw

// svg.go implements the SVG vector canvas: every drawing call becomes a
// vector element (paths, glyph outlines), never an image. The canvas
// writes one standalone SVG document with a fixed user-unit viewBox —
// logical pixels — so it opens in any SVG viewer or editor at the same
// geometry the screen shows.

import (
	"bytes"
	"fmt"
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// SVG is a vector canvas that serializes to an SVG document.
type SVG struct {
	w, h float64
	b    bytes.Buffer
}

// NewSVG returns a canvas for a document of the given logical size. The
// caller sizes it from the scene (layout width/height, report total
// height) before drawing.
func NewSVG(w, h float64) *SVG {
	s := &SVG{w: w, h: h}
	fmt.Fprintf(&s.b, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	fmt.Fprintf(&s.b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%s\" height=\"%s\" viewBox=\"0 0 %s %s\">\n",
		formatFloat(w), formatFloat(h), formatFloat(w), formatFloat(h))
	return s
}

// Font returns a vector font of the packaged face of one kind at the
// given logical size, or nil when the font cannot be created.
func (s *SVG) Font(kind FontKind, size float64) Font {
	return NewVectorFont(kind, size)
}

// Size returns the logical width and height of the document.
func (s *SVG) Size() (float64, float64) { return s.w, s.h }

// Bytes returns the finished SVG document; the canvas must not be drawn
// on afterwards.
func (s *SVG) Bytes() []byte {
	b := s.b
	b.WriteString("</svg>\n")
	return b.Bytes()
}

// FillPolygon emits one filled path per polygon.
func (s *SVG) FillPolygon(pts []mapgeom.Point, col color.RGBA) {
	if len(pts) < 3 {
		return
	}
	var p bytes.Buffer
	fmt.Fprintf(&p, "M%s %s", formatFloat(pts[0].X), formatFloat(pts[0].Y))
	for _, pt := range pts[1:] {
		fmt.Fprintf(&p, "L%s %s", formatFloat(pt.X), formatFloat(pt.Y))
	}
	p.WriteString("Z")
	s.writeShape(&p, col)
}

// FillRect emits one filled path per rectangle.
func (s *SVG) FillRect(x0, y0, x1, y1 float64, col color.RGBA) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	var p bytes.Buffer
	fmt.Fprintf(&p, "M%s %sL%s %sL%s %sL%s %sZ",
		formatFloat(x0), formatFloat(y0), formatFloat(x1), formatFloat(y0),
		formatFloat(x1), formatFloat(y1), formatFloat(x0), formatFloat(y1))
	s.writeShape(&p, col)
}

// FillRingBand emits the annular sector as one closed path: the outer arc
// out, the inner arc back.
func (s *SVG) FillRingBand(cx, cy, r0, r1, a0, a1 float64, col color.RGBA) {
	if r1 < r0 {
		r0, r1 = r1, r0
	}
	pts := AppendArc(nil, cx, cy, r1, a0, a1)
	pts = AppendArc(pts, cx, cy, r0, a1, a0)
	s.FillPolygon(pts, col)
}

// StrokeRect emits the one-unit outline as four filled rectangles, the
// same shape the raster canvas paints, so exports and screen agree on
// where the outline sits.
func (s *SVG) StrokeRect(x0, y0, x1, y1 float64, col color.RGBA) {
	const t = 1.0
	s.FillRect(x0, y0, x1, y0+t, col)
	s.FillRect(x0, y1-t, x1, y1, col)
	s.FillRect(x0, y0, x0+t, y1, col)
	s.FillRect(x1-t, y0, x1, y1, col)
}

// StrokeSegment emits the segment as a thin quadrilateral, matching the
// map renderer's raster segment.
func (s *SVG) StrokeSegment(p0, p1 mapgeom.Point, w float64, col color.RGBA) {
	dx, dy := p1.X-p0.X, p1.Y-p0.Y
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	hw := w / 2
	px, py := -dy/l*hw, dx/l*hw
	s.FillPolygon([]mapgeom.Point{
		{X: p0.X + px, Y: p0.Y + py},
		{X: p1.X + px, Y: p1.Y + py},
		{X: p1.X - px, Y: p1.Y - py},
		{X: p0.X - px, Y: p0.Y - py},
	}, col)
}

// Text emits one path per glyph outline, positioned by the logical text
// metrics. The result is real vector text: no font dependency, no
// embedded raster, and Cyrillic or any other glyph of the packaged faces
// renders identically everywhere.
func (s *SVG) Text(x, top float64, str string, f Font, col color.RGBA) {
	vf, ok := f.(*VectorFont)
	if !ok || str == "" {
		return
	}
	baseline := top + f.Ascent()
	var p bytes.Buffer
	pen := x
	for _, r := range str {
		p.WriteString(vf.GlyphPath(r, pen, baseline))
		pen += f.Advance(r)
	}
	if p.Len() == 0 {
		return
	}
	s.writeShape(&p, col)
}

// TextRight draws s right-aligned to x.
func (s *SVG) TextRight(x, top float64, str string, f Font, col color.RGBA) {
	s.Text(x-f.Width(str), top, str, f, col)
}

// TextCentered draws s horizontally centered on cx.
func (s *SVG) TextCentered(cx, top float64, str string, f Font, col color.RGBA) {
	s.Text(cx-f.Width(str)/2, top, str, f, col)
}

// RotatedText wraps the text in a rotation transform around center, the
// unrotated text box centered on center — the on-screen ring labels'
// convention.
func (s *SVG) RotatedText(center mapgeom.Point, str string, angle float64, f Font, col color.RGBA) {
	if str == "" {
		return
	}
	tw := f.Width(str)
	th := f.Ascent() + f.Descent()
	x := center.X - tw/2
	top := center.Y - th/2
	fmt.Fprintf(&s.b, "<g transform=\"rotate(%s %s %s)\">\n",
		formatFloat(angle*180/math.Pi), formatFloat(center.X), formatFloat(center.Y))
	s.Text(x, top, str, f, col)
	s.b.WriteString("</g>\n")
}

// writeShape writes one filled path element for the path data p.
func (s *SVG) writeShape(p *bytes.Buffer, col color.RGBA) {
	if p.Len() == 0 {
		return
	}
	if col.A == 255 {
		fmt.Fprintf(&s.b, "<path d=\"%s\" fill=\"%s\"/>\n", p.String(), rgbHex(col))
	} else {
		fmt.Fprintf(&s.b, "<path d=\"%s\" fill=\"%s\" fill-opacity=\"%s\"/>\n",
			p.String(), rgbHex(col), formatFloat(float64(col.A)/255))
	}
}

// rgbHex formats a colour as #rrggbb.
func rgbHex(c color.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
