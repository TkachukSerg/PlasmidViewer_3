package maprender

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"golang.org/x/image/vector"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// referenceFill rasterizes a closed polygon the old way — absolute device
// coordinates over a full-frame mask — so the sub-rectangle fill can be
// compared against it pixel by pixel.
func referenceFill(t *testing.T, w, h int, pts [][2]float64, col color.RGBA) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(colBackground), image.Point{}, draw.Src)
	r := vector.NewRasterizer(w, h)
	r.DrawOp = draw.Over
	r.MoveTo(float32(pts[0][0]), float32(pts[0][1]))
	for _, p := range pts[1:] {
		r.LineTo(float32(p[0]), float32(p[1]))
	}
	r.ClosePath()
	r.Draw(img, img.Bounds(), image.NewUniform(col), image.Point{})
	return img
}

func logical(pts [][2]float64) []mapgeom.Point {
	out := make([]mapgeom.Point, len(pts))
	for i, p := range pts {
		out[i] = mapgeom.Point{X: p[0], Y: p[1]}
	}
	return out
}

// assertSameImage fails with the number of differing pixels and the worst
// channel delta when two images are not identical.
func assertSameImage(t *testing.T, got, want *image.RGBA) {
	t.Helper()
	diff, worst := 0, 0
	b := want.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g, w := got.RGBAAt(x, y), want.RGBAAt(x, y)
			if g == w {
				continue
			}
			diff++
			for _, d := range [3]int{
				int(g.R) - int(w.R), int(g.G) - int(w.G), int(g.B) - int(w.B),
			} {
				if d < 0 {
					d = -d
				}
				if d > worst {
					worst = d
				}
			}
		}
	}
	if diff != 0 {
		t.Fatalf("%d pixels differ from the full-frame reference (worst channel delta %d)", diff, worst)
	}
}

// TestFillPolygonNonzeroOriginMatchesFullFrame checks the sub-rectangle fill
// at a nonzero path origin: the translated mask must land on the same pixels
// as the full-frame rasterization.
func TestFillPolygonNonzeroOriginMatchesFullFrame(t *testing.T) {
	const w, h = 128, 96
	pts := [][2]float64{{30, 20}, {90, 20}, {90, 80}, {30, 80}}
	s := newSurface(w, h)
	s.fillPolygon(logical(pts), colSelect, 1.0)
	assertSameImage(t, s.img, referenceFill(t, w, h, pts, colSelect))
}

// TestFillPolygonClippedMatchesFullFrame checks a polygon running off the top
// and left edges: the clipped mask must keep exactly the visible coverage.
func TestFillPolygonClippedMatchesFullFrame(t *testing.T) {
	const w, h = 64, 64
	pts := [][2]float64{{-20, -10}, {40, -10}, {40, 30}, {-20, 30}}
	s := newSurface(w, h)
	s.fillPolygon(logical(pts), colSelect, 1.0)
	assertSameImage(t, s.img, referenceFill(t, w, h, pts, colSelect))
}

// TestFillPolygonFullyOffscreenLeavesBackground checks that a polygon outside
// the destination paints nothing at all.
func TestFillPolygonFullyOffscreenLeavesBackground(t *testing.T) {
	const w, h = 64, 64
	s := newSurface(w, h)
	s.fillPolygon(logical([][2]float64{{100, 100}, {140, 100}, {140, 140}, {100, 140}}), colSelect, 1.0)
	blank := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(blank, blank.Bounds(), image.NewUniform(colBackground), image.Point{}, draw.Src)
	assertSameImage(t, s.img, blank)
}

// TestFillPolygonDeviceScaleMatchesFullFrame checks the dpr path: logical
// points scaled by 2 must equal the same geometry rasterized at device
// coordinates.
func TestFillPolygonDeviceScaleMatchesFullFrame(t *testing.T) {
	const w, h = 128, 96
	const scale = 2.0
	pts := [][2]float64{{15, 10}, {45, 10}, {45, 40}, {15, 40}}
	s := newSurface(w, h)
	s.fillPolygon(logical(pts), colSelect, scale)
	dev := make([][2]float64, len(pts))
	for i, p := range pts {
		dev[i] = [2]float64{p[0] * scale, p[1] * scale}
	}
	assertSameImage(t, s.img, referenceFill(t, w, h, dev, colSelect))
}
