package vdraw

// raster.go implements the details panel's raster canvas: the scanline
// polygon fill, the integer-rectangle fills and the font.Drawer text the
// panel has always drawn with, behind the PanelCanvas interface. The live
// panel and the sequence export draw the very same scene through this
// canvas (export at scale 1) or through the vector canvases, so the
// raster output stays byte-identical to the pre-export renderer: the
// scanline sampling, the rectangle rounding and the text baseline
// convention are ported unchanged, HiDPI quirk included (see Text).

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// RasterFonts is a FontSource over parsed faces at one device scale:
// Font(kind, logicalSize) returns a Font whose metrics are the face's
// device-pixel metrics divided back by the scale, the mapping the panel
// layout has always used (faces are created at device sizes so the drawn
// glyph advance equals the logical column width at any HiDPI ratio).
type RasterFonts struct {
	Label *opentype.Font
	Mono  *opentype.Font
	// Scale is the device pixels per logical pixel.
	Scale float64
}

// Font returns the face of one kind at the given logical size, or nil
// when the font cannot be created at that size.
func (rf RasterFonts) Font(kind FontKind, size float64) Font {
	src := rf.Mono
	if kind == FontLabel {
		src = rf.Label
	}
	if src == nil || size <= 0 || rf.Scale <= 0 {
		return nil
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{Size: size * rf.Scale, DPI: 72})
	if err != nil {
		return nil
	}
	return &rasterFont{face: face.(*opentype.Face), scale: rf.Scale}
}

// rasterFont is a Font over an opentype face created at a device-pixel
// size; its metrics are reported in logical pixels.
type rasterFont struct {
	face  *opentype.Face
	scale float64
}

// RasterFace reports the opentype face behind a raster font, so a raster
// canvas can draw with font.Drawer; ok is false for any other Font.
func RasterFace(f Font) (face *opentype.Face, ok bool) {
	rf, ok := f.(*rasterFont)
	if !ok {
		return nil, false
	}
	return rf.face, true
}

// Width returns the total advance width of s in logical pixels.
func (f *rasterFont) Width(s string) float64 {
	return float64(font.MeasureString(f.face, s)) / 64 / f.scale
}

// Advance returns the advance width of one rune in logical pixels.
func (f *rasterFont) Advance(r rune) float64 {
	if adv, ok := f.face.GlyphAdvance(r); ok {
		return float64(adv) / 64 / f.scale
	}
	return f.Width(string(r))
}

// Ascent returns the distance from the text top to the baseline in
// logical pixels.
func (f *rasterFont) Ascent() float64 {
	return float64(f.face.Metrics().Ascent) / 64 / f.scale
}

// Descent returns the distance from the baseline to the text bottom in
// logical pixels.
func (f *rasterFont) Descent() float64 {
	return -float64(f.face.Metrics().Descent) / 64 / f.scale
}

// Raster is the details panel's raster canvas: logical-pixel drawing into
// an *image.RGBA at a fixed device scale.
type Raster struct {
	img   *image.RGBA
	scale float64
	RasterFonts
}

// NewRaster returns a canvas drawing into img at the given device scale,
// taking its fonts from rf.
func NewRaster(img *image.RGBA, scale float64, rf RasterFonts) *Raster {
	return &Raster{img: img, scale: scale, RasterFonts: rf}
}

// Size returns the logical width and height of the surface.
func (r *Raster) Size() (float64, float64) {
	b := r.img.Bounds()
	return float64(b.Dx()) / r.scale, float64(b.Dy()) / r.scale
}

// FillPolygon fills the closed polygon with an exact span fill: the
// scanline algorithm the panel's arrow heads, notches and site diamonds
// have always used, generalized from triangles to any polygon. Rows are
// sampled at their device centers and spans rounded outward, exactly as
// before, so a convex mark rasterizes to the very same pixels.
func (r *Raster) FillPolygon(pts []mapgeom.Point, col color.RGBA) {
	if len(pts) < 3 {
		return
	}
	scale := r.scale
	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	if minX >= maxX || minY >= maxY {
		return
	}
	bounds := r.img.Bounds()
	y0 := clampI(int(math.Floor(minY*scale)), bounds.Min.Y, bounds.Max.Y)
	y1 := clampI(int(math.Ceil(maxY*scale)), bounds.Min.Y, bounds.Max.Y)
	u := image.NewUniform(col)
	xs := make([]float64, 0, len(pts))
	for py := y0; py < y1; py++ {
		yc := (float64(py) + 0.5) / scale
		xs = xs[:0]
		for e := 0; e < len(pts); e++ {
			a, b := pts[e], pts[(e+1)%len(pts)]
			if (a.Y <= yc && yc < b.Y) || (b.Y <= yc && yc < a.Y) {
				xs = append(xs, a.X+(yc-a.Y)*(b.X-a.X)/(b.Y-a.Y))
			}
		}
		if len(xs) < 2 {
			continue
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			sx0 := clampI(int(math.Floor(xs[i]*scale)), bounds.Min.X, bounds.Max.X)
			sx1 := clampI(int(math.Ceil(xs[i+1]*scale)), bounds.Min.X, bounds.Max.X)
			if sx1 > sx0 {
				draw.Draw(r.img, image.Rect(sx0, py, sx1, py+1), u, image.Point{}, draw.Over)
			}
		}
	}
}

// FillRect fills the axis-aligned rectangle over the current content.
// The device rectangle rounds exactly like the panel's own rect fills:
// the minimums truncate, the maximums round up.
func (r *Raster) FillRect(x0, y0, x1, y1 float64, col color.RGBA) {
	scale := r.scale
	rect := image.Rect(int(x0*scale), int(y0*scale), int(math.Ceil(x1*scale)), int(math.Ceil(y1*scale)))
	draw.Draw(r.img, rect, image.NewUniform(col), image.Point{}, draw.Over)
}

// StrokeRect outlines the rectangle with the panel's one-device-pixel
// line: the four edges drawn as one-pixel rows and columns inside the
// rectangle's device bounds.
func (r *Raster) StrokeRect(x0, y0, x1, y1 float64, col color.RGBA) {
	scale := r.scale
	rMinX := int(x0 * scale)
	rMinY := int(y0 * scale)
	rMaxX := int(math.Ceil(x1 * scale))
	rMaxY := int(math.Ceil(y1 * scale))
	u := image.NewUniform(col)
	draw.Draw(r.img, image.Rect(rMinX, rMinY, rMaxX, rMinY+1), u, image.Point{}, draw.Over)
	draw.Draw(r.img, image.Rect(rMinX, rMaxY-1, rMaxX, rMaxY), u, image.Point{}, draw.Over)
	draw.Draw(r.img, image.Rect(rMinX, rMinY, rMinX+1, rMaxY), u, image.Point{}, draw.Over)
	draw.Draw(r.img, image.Rect(rMaxX-1, rMinY, rMaxX, rMaxY), u, image.Point{}, draw.Over)
}

// Text draws s with its top-left at (x, top), using font.Drawer with the
// face's device metrics — the panel's baseline convention, unchanged:
// the baseline sits at (top + device ascent) × scale, which at HiDPI
// scales lands the glyphs lower than the logical line box (the panel
// reserves for that shift in its row geometry).
func (r *Raster) Text(x, top float64, s string, f Font, col color.RGBA) {
	if s == "" {
		return
	}
	face, ok := RasterFace(f)
	if !ok {
		return
	}
	met := face.Metrics()
	scale := r.scale
	d := font.Drawer{
		Dst:  r.img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * scale * 64), Y: fixed.Int26_6((top + float64(met.Ascent)/64) * scale * 64)},
	}
	d.DrawString(s)
}

// TextRight draws s right-aligned to x. The right-alignment width is a
// logical measurement (device width divided by the scale) so the label
// lands at the same logical column at every HiDPI ratio.
func (r *Raster) TextRight(x, top float64, s string, f Font, col color.RGBA) {
	r.Text(x-f.Width(s), top, s, f, col)
}

// TextCentered draws s horizontally centered on cx. The centering width
// is a logical measurement, so the text centers on cx at every HiDPI
// ratio.
func (r *Raster) TextCentered(cx, top float64, s string, f Font, col color.RGBA) {
	r.Text(cx-f.Width(s)/2, top, s, f, col)
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
