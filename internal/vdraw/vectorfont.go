package vdraw

// vectorfont.go binds a parsed FontFile to one logical size and converts
// glyph outlines into the canvas coordinate space: x grows right, y grows
// down, the baseline sits at the text top plus Ascent. The canvases emit
// these outlines directly (PDF paths, SVG paths); the metrics match the
// raster renderers, which place text at the same top/baseline offsets.

import (
	"math"
)

// VectorFont is a Font backed by glyph outlines from a FontFile.
type VectorFont struct {
	ff   *FontFile
	size float64 // logical size == em size in output units
	k    float64 // size / unitsPerEm
}

// NewVectorFont returns a font of the packaged face of one kind at the
// given logical size, or nil when the embedded font cannot be parsed.
func NewVectorFont(kind FontKind, size float64) *VectorFont {
	ff, err := FontFileFor(kind)
	if err != nil || size <= 0 {
		return nil
	}
	return &VectorFont{ff: ff, size: size, k: size / ff.unitsPerEm}
}

// Width returns the total advance width of s at this size.
func (f *VectorFont) Width(s string) float64 {
	w := 0.0
	for _, r := range s {
		w += f.ff.Glyph(r).advance * f.k
	}
	return w
}

// Ascent returns the distance from the text top to the baseline.
func (f *VectorFont) Ascent() float64 { return f.ff.ascent * f.k }

// Descent returns the distance from the baseline to the text bottom.
func (f *VectorFont) Descent() float64 { return -f.ff.descent * f.k }

// Advance returns the advance width of one rune at this size.
func (f *VectorFont) Advance(r rune) float64 { return f.ff.Glyph(r).advance * f.k }

// GlyphOutlines returns the contours of r transformed into canvas space
// (y down), with the baseline at y=0 and the pen origin at x=0. The
// returned contours are freshly allocated and safe to cache.
func (f *VectorFont) GlyphOutlines(r rune) []Contour {
	g := f.ff.Glyph(r)
	if len(g.contours) == 0 {
		return nil
	}
	out := make([]Contour, 0, len(g.contours))
	k := f.k
	for _, c := range g.contours {
		nc := Contour{X: c.X * k, Y: -c.Y * k}
		nc.Segs = make([]Seg, len(c.Segs))
		for i, s := range c.Segs {
			nc.Segs[i] = Seg{
				Quad: s.Quad,
				X:    s.X * k,
				Y:    -s.Y * k,
			}
			if s.Quad {
				nc.Segs[i].CX = s.CX * k
				nc.Segs[i].CY = -s.CY * k
			}
		}
		out = append(out, nc)
	}
	return out
}

// GlyphPath builds the SVG/PDF path data of one glyph: the contours of r
// placed with the pen origin at (x, baselineY), rounded to two decimals.
// The canvas applies any rotation transform around it.
func (f *VectorFont) GlyphPath(r rune, x, baselineY float64) string {
	contours := f.GlyphOutlines(r)
	if len(contours) == 0 {
		return ""
	}
	path := make([]byte, 0, 64*len(contours))
	for _, c := range contours {
		if len(c.Segs) == 0 {
			// A single-point contour: nothing to fill, skip it.
			continue
		}
		// Every drawable contour starts its own subpath: glyphs with a
		// hole or disconnected contours ('0', '%', ...) are invalid
		// without an M before each contour's first point.
		path = append(path, 'M')
		path = appendNum(path, x+c.X)
		path = append(path, ' ')
		path = appendNum(path, baselineY+c.Y)
		for _, s := range c.Segs {
			if s.Quad {
				path = append(path, 'Q')
				path = appendNum(path, x+s.CX)
				path = append(path, ' ')
				path = appendNum(path, baselineY+s.CY)
				path = append(path, ' ')
				path = appendNum(path, x+s.X)
				path = append(path, ' ')
				path = appendNum(path, baselineY+s.Y)
			} else {
				path = append(path, 'L')
				path = appendNum(path, x+s.X)
				path = append(path, ' ')
				path = appendNum(path, baselineY+s.Y)
			}
			path = append(path, ' ')
		}
		path = append(path, 'Z', ' ')
	}
	return string(path)
}

// appendNum appends a coordinate with two-decimal precision, trimming
// trailing zeros so the output stays compact.
func appendNum(b []byte, v float64) []byte {
	if v == 0 {
		return append(b, '0')
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return append(b, '0')
	}
	s := formatFloat(v)
	return append(b, s...)
}
