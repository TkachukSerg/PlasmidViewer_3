package maprender

import (
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// TestRenderRotatedLabelMatchesBoxAtAllScales pins the rotated-label paint
// path against the layout contract: the glyphs of an on-arc label must stay
// centred on the label's layout centre at every device scale, and the ink
// must grow linearly with the scale. The font face is created at device size
// (LabelSize()*scale), so the offscreen buffer of the rotated text must be
// sized in device pixels 1:1 — multiplying its dimensions by the scale a
// second time would anchor the blit a whole half-text-width away from the
// glyphs at every scale above 1, painting rotated labels over unrelated
// regions of the map. The tolerance matches the horizontal-label ink test:
// the em box, not the ink, is what the layout centres.
func TestRenderRotatedLabelMatchesBoxAtAllScales(t *testing.T) {
	const cx, cy = 200.0, 150.0
	l := &mapgeom.CircularLayout{
		// A radius beyond the canvas keeps the axis ring out of the image
		// so the label ink is the only thing to scan.
		Width: 400, Height: 300, AxisRadius: 500,
		Center: mapgeom.Point{X: cx, Y: cy},
		Labels: []mapgeom.Label{{
			FeatureID: "lab",
			Text:      "Ag",
			Center:    mapgeom.Point{X: cx, Y: cy},
			Angle:     0.4,
			OnArc:     true,
		}},
	}

	type ink struct{ cx, cy, w, h float64 }
	scan := func(scale float64) ink {
		faces, err := NewFaces(12, 13)
		if err != nil {
			t.Fatal(err)
		}
		img := RenderCircular(l, scale, faces)
		x0, y0, x1, y1 := 1<<30, 1<<30, -1, -1
		for y := 0; y < img.Bounds().Max.Y; y++ {
			for x := 0; x < img.Bounds().Max.X; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				// Count anti-aliased edge pixels too, so the ink extent is
				// comparable across scales.
				if r < 200*257 && g < 200*257 && b < 200*257 {
					if x < x0 {
						x0 = x
					}
					if x > x1 {
						x1 = x
					}
					if y < y0 {
						y0 = y
					}
					if y > y1 {
						y1 = y
					}
				}
			}
		}
		if x1 < 0 {
			t.Fatalf("scale %v: no label ink found", scale)
		}
		return ink{
			cx: (float64(x0) + float64(x1)) / 2,
			cy: (float64(y0) + float64(y1)) / 2,
			w:  float64(x1-x0) + 1,
			h:  float64(y1-y0) + 1,
		}
	}

	s1 := scan(1)
	s2 := scan(2)
	for _, sc := range []struct {
		scale float64
		ink   ink
	}{{1, s1}, {2, s2}} {
		if d := sc.ink.cx - cx*sc.scale; d < -4 || d > 4 {
			t.Errorf("scale %v: ink centre x %v is not the layout centre %v", sc.scale, sc.ink.cx, cx*sc.scale)
		}
		if d := sc.ink.cy - cy*sc.scale; d < -4 || d > 4 {
			t.Errorf("scale %v: ink centre y %v is not the layout centre %v", sc.scale, sc.ink.cy, cy*sc.scale)
		}
	}
	if d := s2.cx - 2*s1.cx; d < -4 || d > 4 {
		t.Errorf("ink centre x did not turn rigidly: %v vs %v", s2.cx, 2*s1.cx)
	}
	if d := s2.cy - 2*s1.cy; d < -4 || d > 4 {
		t.Errorf("ink centre y did not turn rigidly: %v vs %v", s2.cy, 2*s1.cy)
	}
	if d := s2.w - 2*s1.w; d < -4 || d > 4 {
		t.Errorf("ink width did not scale: %v vs %v", s2.w, 2*s1.w)
	}
	if d := s2.h - 2*s1.h; d < -4 || d > 4 {
		t.Errorf("ink height did not scale: %v vs %v", s2.h, 2*s1.h)
	}
}
