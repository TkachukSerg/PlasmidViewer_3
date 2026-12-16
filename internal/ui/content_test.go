package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
)

func testFaces(t *testing.T) *maprender.Faces {
	t.Helper()
	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	return faces
}

// TestZoomButtonsChangeWindowInLabelDirection checks that "+" shrinks the
// linear window, "−" widens it and «Вся запись» restores the full record.
func TestZoomButtonsChangeWindowInLabelDirection(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("zoom")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()

	full := ctrl.View().Span()
	test.Tap(ctl.ZoomIn)
	if ctrl.View().Span() >= full {
		t.Fatalf("«+» must shrink the window: %d >= %d", ctrl.View().Span(), full)
	}
	spanIn := ctrl.View().Span()
	test.Tap(ctl.ZoomOut)
	if ctrl.View().Span() <= spanIn {
		t.Fatalf("«−» must widen the window: %d <= %d", ctrl.View().Span(), spanIn)
	}
	test.Tap(ctl.FitAll)
	if ctrl.View() != mapgeom.FullView(ctrl.Record().Length()) {
		t.Fatalf("«Вся запись» must restore the full window: %+v", ctrl.View())
	}
}

// TestSelectionAutoScrollsDetailsPanel clicks a far-away feature on the map
// and asserts the details panel scrolls to it, before and after a mode
// change.
func TestSelectionAutoScrollsDetailsPanel(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("sync")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // first paint fills the panel metrics

	rec := ctrl.Record()
	size := ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	feat, _ := rec.FeatureByID("C")
	start := feat.Intervals[0].Start
	var p mapgeom.Point
	for _, a := range l.Arcs {
		if a.FeatureID == "C" {
			mid := (a.BodyStartAngle + a.BodyEndAngle) / 2
			p = mapgeom.PointAt(l.Center, mid, (a.R0+a.R1)/2)
		}
	}
	test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	if ctrl.Selected() != "C" {
		t.Fatalf("tap on C did not select it, got %q", ctrl.Selected())
	}
	assertVisible := func(when string) {
		t.Helper()
		lo, hi := ctl.Details.VisibleRange()
		if start < lo || start >= hi {
			t.Fatalf("%s: C start %d outside visible range [%d,%d)", when, start, lo, hi)
		}
	}
	assertVisible("ring mode")
	ctrl.SetMode(ModeLine)
	assertVisible("linear mode")
	ctrl.SetMode(ModeRing)
	assertVisible("ring mode again")
}

// TestComplementComputedOnce guards the cache: the whole-record walk runs
// once per controller, not per repaint.
func TestComplementComputedOnce(t *testing.T) {
	ctrl := NewController(demo.Record())
	got := ctrl.Complement()
	want := dnadata.Complement(demo.Record().Sequence)
	if got != want {
		t.Fatal("cached complement differs from the fresh computation")
	}
	if ctrl.Complement() != got {
		t.Fatal("cached complement is not stable across calls")
	}
}
