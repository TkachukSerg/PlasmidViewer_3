package ui

import (
	"fmt"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// TestWheelZoomLinearWithHoverActiveToDeepestZoom reproduces the crash
// stack on the linear axis: the pointer hovers the map while the wheel
// zoom keeps running, so every SetView notifies the widget and the hover
// re-resolves the hit target, rebuilding the linear layout on each step.
// Repeated zoom-in drives the window to MinViewSpan, where a wide plot
// selects major steps 2 or 1 of the 1-2-5 series — the axis used to stride
// by their zero minor step (integer divide by zero in buildTicks).
func TestWheelZoomLinearWithHoverActiveToDeepestZoom(t *testing.T) {
	// Window widths whose map plot is wide enough that the deepest window
	// (MinViewSpan bases) selects major step 2 and major step 1.
	for _, winW := range []float32{2200, 3800} {
		t.Run(fmt.Sprintf("window-%d", int(winW)), func(t *testing.T) {
			faces := testFaces(t)
			ctrl := NewController(demo.Record())
			ctrl.SetMode(ModeLine)
			w := test.NewApp().NewWindow("wheel-zoom")
			content, ctl := NewContentControls(ctrl, faces)
			w.SetContent(content)
			w.Resize(fyne.NewSize(winW, 800))
			w.Show()
			w.Canvas().Capture()

			sz := ctl.Map.Size()
			pos := fyne.NewPos(float32(sz.Width)/2, float32(sz.Height)/2)
			ctl.Map.MouseIn(hoverEvent(pos))
			if !ctl.Map.hoverIn {
				t.Fatal("the pointer must hover the map for the zoom chain")
			}

			ev := &fyne.ScrollEvent{
				PointEvent: fyne.PointEvent{Position: pos},
				// DY positive zooms in (Scrolled maps it to the 0.8 factor),
				// the direction of the reported crash stack.
				Scrolled: fyne.Delta{DY: 1},
			}
			for i := 0; i < 30; i++ {
				ctl.Map.Scrolled(ev)
			}
			if got := ctrl.View().Span(); got != mapgeom.MinViewSpan {
				t.Fatalf("repeated zoom-in must reach the deepest limit %d, got span %d", mapgeom.MinViewSpan, got)
			}
			// The hit-test layout rebuilt cleanly at the limit and keeps
			// graduations of the narrow-window regime: one major tick per
			// 1 or 2 bases, no minor ticks.
			lin := ctl.Map.linLayout()
			if len(lin.Ticks) == 0 {
				t.Fatal("deepest zoom must keep the axis ticks")
			}
			for i, tk := range lin.Ticks {
				if !tk.Major {
					t.Fatalf("deepest zoom must not emit minor ticks, got minor at bp %d", tk.BP)
				}
				if i > 0 {
					if d := tk.BP - lin.Ticks[i-1].BP; d != 1 && d != 2 {
						t.Fatalf("deepest zoom must tick at major step 1 or 2, got spacing %d at bp %d", d, tk.BP)
					}
				}
			}
		})
	}
}
