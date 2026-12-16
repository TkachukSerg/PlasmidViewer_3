package maprender

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// Palette for the light map theme. Selection uses a dark outline so it stays
// visible without relying on colour.
var (
	colBackground = color.RGBA{R: 250, G: 250, B: 250, A: 255}
	colAxis       = color.RGBA{R: 165, G: 165, B: 165, A: 255}
	colTickText   = color.RGBA{R: 120, G: 120, B: 120, A: 255}
	colLabel      = color.RGBA{R: 45, G: 45, B: 45, A: 255}
	colLeader     = color.RGBA{R: 130, G: 130, B: 130, A: 255}
	colSelect     = color.RGBA{R: 25, G: 25, B: 25, A: 255}
	colSelectTint = color.RGBA{R: 60, G: 60, B: 60, A: 60}
	// Search-match bands (spec §7): opaque amber for any match and a
	// darker orange for the current one — distinct from the selection's
	// dark outline.
	colSearch        = color.RGBA{R: 255, G: 190, B: 0, A: 255}
	colSearchCurrent = color.RGBA{R: 235, G: 95, B: 20, A: 255}
	// colNav marks the coordinate-jump position (spec §3) with a violet
	// band in both map modes — distinct from the search colours and the
	// selection outline.
	colNav = color.RGBA{R: 140, G: 45, B: 200, A: 255}
	// colDetails marks the details-panel visible range (the overview↔details
	// link, first slice) with a dark teal band above the linear axis — a
	// lane of its own, distinct from the search colours, the violet jump
	// marker, the selection outline and the feature palette. The ring never
	// draws it.
	colDetails = color.RGBA{R: 0, G: 130, B: 150, A: 255}
)

// aaPad pads the rasterized bounds of a polygon. Anti-aliased coverage can
// reach up to one pixel past the geometry and float32 path coordinates can
// shift a fraction of a pixel, so a small margin keeps the sub-rectangle
// mask from ever cutting real coverage.
const aaPad = 2

// surface wraps the destination image and the vector rasterizer.
type surface struct {
	img  *image.RGBA
	rast *vector.Rasterizer
}

func newSurface(w, h int) *surface {
	img := image.NewRGBA(image.Rect(0, 0, max1(w), max1(h)))
	draw.Draw(img, img.Bounds(), image.NewUniform(colBackground), image.Point{}, draw.Src)
	r := vector.NewRasterizer(img.Bounds().Dx(), img.Bounds().Dy())
	r.DrawOp = draw.Over
	return &surface{img: img, rast: r}
}

func max1(v int) int {
	if v < 1 {
		return 1
	}
	return v
}

// fillPolygon fills a closed polygon of logical points scaled by dpr. The
// path is rasterized only over its device bounds: the rasterizer mask is
// indexed from the rasterizer's own origin with stride equal to its width,
// and Draw composites the given rectangle reading the mask from (0, 0), so
// the points are translated by the rectangle minimum and the rasterizer is
// reset to the rectangle size. This keeps the per-fill mask clear and the
// composite proportional to the polygon instead of the whole frame.
func (s *surface) fillPolygon(pts []mapgeom.Point, col color.RGBA, scale float64) {
	if len(pts) < 3 {
		return
	}
	minX, minY := pts[0].X*scale, pts[0].Y*scale
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
		x, y := p.X*scale, p.Y*scale
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	clip := image.Rect(
		int(math.Floor(minX))-aaPad, int(math.Floor(minY))-aaPad,
		int(math.Ceil(maxX))+aaPad, int(math.Ceil(maxY))+aaPad,
	).Intersect(s.img.Bounds())
	if clip.Empty() {
		return
	}
	ox, oy := float32(clip.Min.X), float32(clip.Min.Y)
	s.rast.Reset(clip.Dx(), clip.Dy())
	s.rast.MoveTo(float32(pts[0].X*scale)-ox, float32(pts[0].Y*scale)-oy)
	for _, p := range pts[1:] {
		s.rast.LineTo(float32(p.X*scale)-ox, float32(p.Y*scale)-oy)
	}
	s.rast.ClosePath()
	s.rast.Draw(s.img, clip, image.NewUniform(col), image.Point{})
}

// fillRect fills an axis-aligned rectangle of logical points.
func (s *surface) fillRect(x0, y0, x1, y1 float64, col color.RGBA, scale float64) {
	s.fillPolygon([]mapgeom.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}, col, scale)
}

// strokeSegment draws a thin quad between two logical points.
func (s *surface) strokeSegment(p0, p1 mapgeom.Point, w, scale float64, col color.RGBA) {
	dx, dy := p1.X-p0.X, p1.Y-p0.Y
	n := math.Hypot(dx, dy)
	if n == 0 {
		return
	}
	px, py := -dy/n*w/2, dx/n*w/2
	s.fillPolygon([]mapgeom.Point{
		{X: p0.X + px, Y: p0.Y + py}, {X: p1.X + px, Y: p1.Y + py},
		{X: p1.X - px, Y: p1.Y - py}, {X: p0.X - px, Y: p0.Y - py},
	}, col, scale)
}

// appendArc appends points of a circular arc from a0 to a1 (polygonal
// approximation with at most ~2 degree segments).
func appendArc(pts []mapgeom.Point, cx, cy, rad, a0, a1 float64) []mapgeom.Point {
	n := int(math.Ceil(math.Abs(a1-a0) / 0.035))
	if n < 4 {
		n = 4
	}
	step := (a1 - a0) / float64(n)
	for i := 0; i <= n; i++ {
		a := a0 + step*float64(i)
		pts = append(pts, mapgeom.Point{X: cx + rad*math.Cos(a), Y: cy + rad*math.Sin(a)})
	}
	return pts
}

// fillRingBand fills the annular sector between angles a0 and a1 as one
// closed polygon.
func (s *surface) fillRingBand(cx, cy, r0, r1, a0, a1 float64, col color.RGBA, scale float64) {
	pts := appendArc(nil, cx, cy, r1, a0, a1)
	pts = appendArc(pts, cx, cy, r0, a1, a0)
	s.fillPolygon(pts, col, scale)
}

// fillRing fills a full annulus (the axis circle).
func (s *surface) fillRing(cx, cy, r0, r1 float64, col color.RGBA, scale float64) {
	s.fillRingBand(cx, cy, r0, r1, 0, 2*math.Pi, col, scale)
}

// drawText draws horizontal text with its left edge at (x, y) in logical
// coordinates; y is the text top. The face is created at device size, so its
// ascent is in device pixels and must be added after scaling y: scaling the
// ascent together with y would push the baseline down by a whole ascent at
// every device scale above 1.
func (s *surface) drawText(x, y float64, text string, face *opentype.Face, col color.RGBA, scale float64) {
	if text == "" {
		return
	}
	met := face.Metrics()
	d := font.Drawer{
		Dst:  s.img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * scale * 64), Y: fixed.Int26_6((y*scale + float64(met.Ascent)/64) * 64)},
	}
	d.DrawString(text)
}

// drawTextCentered draws horizontal text centred on (cx, top) in logical
// coordinates. The face measures in device pixels, so the half-width to
// subtract from the logical centre is w/(2*scale); treating it as w*scale/2
// would shift the text by a whole scale factor at every DPR above 1.
func (s *surface) drawTextCentered(cx, top float64, text string, face *opentype.Face, col color.RGBA, scale float64) {
	if text == "" {
		return
	}
	w := float64(font.MeasureString(face, text)) / 64
	s.drawText(cx-w/(2*scale), top, text, face, col, scale)
}

// drawRotatedText draws text rotated around its centre in logical
// coordinates. The glyphs are rendered horizontally into a temporary image
// and blitted back with inverse rotation and bilinear sampling.
func (s *surface) drawRotatedText(center mapgeom.Point, text string, angle float64, face *opentype.Face, col color.RGBA, scale float64) {
	if text == "" {
		return
	}
	met := face.Metrics()
	tw := float64(font.MeasureString(face, text)) / 64
	th := float64(met.Ascent+met.Descent) / 64
	// The face was created at device size (LabelSize()*scale), so tw and th
	// are already device pixels: the temporary image must match them 1:1.
	// Scaling them again would make the image twice the text at DPR 2 and
	// rotate the blit around an off-centre box, shifting the glyphs away
	// from the layout Box at every scale above 1.
	sw, sh := max1(int(math.Ceil(tw))+2), max1(int(math.Ceil(th))+2)
	// Render the glyphs horizontally into a temporary image first.
	src := image.NewRGBA(image.Rect(0, 0, sw, sh))
	tmp := &surface{img: src, rast: vector.NewRasterizer(sw, sh)}
	tmp.rast.DrawOp = draw.Over
	tmp.drawText(1, 1, text, face, col, 1.0)

	cx, cy := center.X*scale, center.Y*scale
	hw, hh := float64(sw)/2, float64(sh)/2
	cos, sin := math.Cos(angle), math.Sin(angle)
	// Bounding box of the rotated source in device space.
	rx, ry := math.Abs(hw*cos)+math.Abs(hh*sin), math.Abs(hw*sin)+math.Abs(hh*cos)
	x0, y0 := int(math.Floor(cx-rx)), int(math.Floor(cy-ry))
	x1, y1 := int(math.Ceil(cx+rx)), int(math.Ceil(cy+ry))
	bounds := s.img.Bounds()
	for y := maxInt(y0, bounds.Min.Y); y < minInt(y1, bounds.Max.Y); y++ {
		for x := maxInt(x0, bounds.Min.X); x < minInt(x1, bounds.Max.X); x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			// Inverse rotate into source space.
			sx := dx*cos + dy*sin + hw
			sy := -dx*sin + dy*cos + hh
			a := sampleAlpha(src, sx, sy)
			if a == 0 {
				continue
			}
			over(s.img, x, y, src, sx, sy, a)
		}
	}
}

// sampleAlpha bilinearly samples the alpha of src at fractional coords.
func sampleAlpha(src *image.RGBA, x, y float64) float64 {
	b := src.Bounds()
	if x < 0 || y < 0 || float64(x) >= float64(b.Dx()) || float64(y) >= float64(b.Dy()) {
		return 0
	}
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	x1, y1 := minInt(x0+1, b.Dx()-1), minInt(y0+1, b.Dy()-1)
	fx, fy := x-float64(x0), y-float64(y0)
	a00 := float64(src.RGBAAt(x0, y0).A) / 255
	a10 := float64(src.RGBAAt(x1, y0).A) / 255
	a01 := float64(src.RGBAAt(x0, y1).A) / 255
	a11 := float64(src.RGBAAt(x1, y1).A) / 255
	top := a00*(1-fx) + a10*fx
	bot := a01*(1-fx) + a11*fx
	return top*(1-fy) + bot*fy
}

// over composites src (at fractional coords, scaled alpha a) onto dst.
func over(dst *image.RGBA, x, y int, src *image.RGBA, sx, sy, a float64) {
	b := src.Bounds()
	x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
	x1, y1 := minInt(x0+1, b.Dx()-1), minInt(y0+1, b.Dy()-1)
	fx, fy := sx-float64(x0), sy-float64(y0)
	w00, w10 := (1-fx)*(1-fy), fx*(1-fy)
	w01, w11 := (1-fx)*fy, fx*fy
	var r, g, bl float64
	for _, c := range [4]struct {
		p image.Point
		w float64
	}{
		{image.Point{x0, y0}, w00}, {image.Point{x1, y0}, w10},
		{image.Point{x0, y1}, w01}, {image.Point{x1, y1}, w11},
	} {
		p := src.RGBAAt(c.p.X, c.p.Y)
		r += float64(p.R) * c.w
		g += float64(p.G) * c.w
		bl += float64(p.B) * c.w
	}
	d := dst.RGBAAt(x, y)
	da := float64(d.A) / 255
	sa := a
	outA := sa + da*(1-sa)
	if outA == 0 {
		return
	}
	d.R = uint8((r*sa + float64(d.R)*da*(1-sa)) / outA)
	d.G = uint8((g*sa + float64(d.G)*da*(1-sa)) / outA)
	d.B = uint8((bl*sa + float64(d.B)*da*(1-sa)) / outA)
	d.A = uint8(outA * 255)
	dst.Set(x, y, d)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TextOnColor picks black or white text for a given background. The
// details panel uses it for the band labels drawn over feature colours.
func TextOnColor(c color.RGBA) color.RGBA {
	lum := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	if lum > 150 {
		return color.RGBA{R: 30, G: 30, B: 30, A: 255}
	}
	return color.RGBA{R: 245, G: 245, B: 245, A: 255}
}
