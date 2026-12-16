package maprender

import (
	"image/color"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// fixedMeasurer reports a constant extent so the layout of the fixtures
// below is deterministic regardless of the embedded font metrics.
type fixedMeasurer struct{}

func (fixedMeasurer) Measure(string) (float64, float64) { return 120, 12 }

// TestRenderLinearLabelInkCentredAtHiDPI pins that the painted text of a
// linear label is horizontally centred on its layout box at device scales
// above 1. The draw path measures in device pixels; a scale factor leaking
// into the centre offset shifted the glyphs left by half a text width per
// scale unit, painting labels over unrelated regions of the map.
func TestRenderLinearLabelInkCentredAtHiDPI(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Край",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "narrow", Name: "Участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 400, End: 500}},
				Color:     color.RGBA{R: 126, G: 200, B: 169, A: 255}},
		},
	}
	const w, h = 1000.0, 400.0
	l := mapgeom.LayoutLinear(rec, "", mapgeom.FullView(rec.Length()), mapgeom.Options{
		Width: w, Height: h, Measure: fixedMeasurer{},
	})
	lab, ok := func() (mapgeom.Label, bool) {
		for _, x := range l.Labels {
			return x, true
		}
		return mapgeom.Label{}, false
	}()
	if !ok {
		t.Fatal("fixture: the narrow feature must carry a label")
	}
	if lab.Inside {
		t.Fatal("fixture: the label must be placed above the arrow")
	}
	for _, scale := range []float64{1, 2, 3} {
		faces, err := NewFaces(11, 10)
		if err != nil {
			t.Fatal(err)
		}
		img := RenderLinear(l, scale, faces)
		// Scan the label row for ink and compare its horizontal centre
		// with the layout centre in device pixels.
		y0 := int(lab.Box.Y0*scale) - 4
		y1 := int(lab.Box.Y1*scale) + 4
		x0s, x1s := -1, -1
		for y := y0; y <= y1 && y < img.Bounds().Max.Y; y++ {
			for x := 0; x < img.Bounds().Max.X; x++ {
				c := img.At(x, y)
				r, g, b, _ := c.RGBA()
				if r < 100*257 && g < 100*257 && b < 100*257 {
					if x0s < 0 || x < x0s {
						x0s = x
					}
					if x > x1s {
						x1s = x
					}
				}
			}
		}
		if x0s < 0 {
			t.Fatalf("scale %v: no label ink found near %+v", scale, lab.Box)
		}
		inkCx := float64(x0s+x1s) / 2
		wantCx := lab.Center.X * scale
		if diff := inkCx - wantCx; diff < -4 || diff > 4 {
			t.Fatalf("scale %v: ink centre %v is not the layout centre %v (ink span %d..%d)",
				scale, inkCx, wantCx, x0s, x1s)
		}
		// The ink must also stay inside the label's layout box.
		if float64(x0s) < lab.Box.X0*scale-2 || float64(x1s) > lab.Box.X1*scale+2 {
			t.Fatalf("scale %v: ink span %d..%d leaves the label box %+v",
				scale, x0s, x1s, lab.Box)
		}
	}
}
