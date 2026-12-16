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

// ringBodyMid returns the mid-body point of the arc of the given feature in
// the ring layout computed at size — the same point the hit model uses, so
// a tap there must select the feature.
func ringBodyMid(t *testing.T, rec *dnadata.Record, faces *maprender.Faces, size fyne.Size, id string) mapgeom.Point {
	t.Helper()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	for _, a := range l.Arcs {
		if a.FeatureID == id {
			return mapgeom.PointAt(l.Center, (a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2)
		}
	}
	t.Fatalf("no arc drawn for feature %q", id)
	return mapgeom.Point{}
}

// TestTapAfterResizeSelectsFeature checks the acceptance requirement that a
// click on a visible arrow still selects the right feature after the window
// was resized: the hit model follows the relaid-out widget size, and a click
// outside still clears the selection.
func TestTapAfterResizeSelectsFeature(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("resize")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	size := ctl.Map.Size()
	p := ringBodyMid(t, ctrl.Record(), faces, size, "C")
	test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	if ctrl.Selected() != "C" {
		t.Fatalf("tap at 1280x800: selected %q, want C", ctrl.Selected())
	}

	// Resize to the narrow acceptance size: the split reflows and the map
	// widget gets a new size; the hit model must follow it.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	size2 := ctl.Map.Size()
	if size2.Width == size.Width && size2.Height == size.Height {
		t.Fatalf("map size unchanged after resize: %v", size2)
	}
	ctrl.Select("") // clear through the controller, then re-select by tap
	p2 := ringBodyMid(t, ctrl.Record(), faces, size2, "D")
	test.TapAt(ctl.Map, fyne.NewPos(float32(p2.X), float32(p2.Y)))
	if ctrl.Selected() != "D" {
		t.Fatalf("tap at 800x600: selected %q, want D", ctrl.Selected())
	}
	test.TapAt(ctl.Map, fyne.NewPos(3, 3))
	if ctrl.Selected() != "" {
		t.Fatalf("tap outside after resize: selected %q, want empty", ctrl.Selected())
	}
}

// TestTapAfterModeToggleSelectsFeature checks hit selection across mode
// toggles: a ring tap, a linear tap after switching modes, and another ring
// tap after switching back, each selecting the feature under the pointer.
func TestTapAfterModeToggleSelectsFeature(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("toggle")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Ring mode: tap C.
	size := ctl.Map.Size()
	p := ringBodyMid(t, ctrl.Record(), faces, size, "C")
	test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	if ctrl.Selected() != "C" {
		t.Fatalf("ring tap: selected %q, want C", ctrl.Selected())
	}

	// Switch to line mode: the selection survives; tap A's arrow.
	ctrl.SetMode(ModeLine)
	l := mapgeom.LayoutLinear(ctrl.Record(), ctrl.Selected(), ctrl.View(), mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var tap mapgeom.Point
	found := false
	for _, a := range l.Arrows {
		if a.FeatureID == "A" {
			tap = mapgeom.Point{X: (a.BodyX0 + a.BodyX1) / 2, Y: (a.Y0 + a.Y1) / 2}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no arrow for feature A")
	}
	test.TapAt(ctl.Map, fyne.NewPos(float32(tap.X), float32(tap.Y)))
	if ctrl.Selected() != "A" {
		t.Fatalf("line tap after toggle: selected %q, want A", ctrl.Selected())
	}

	// Back to ring: tap D.
	ctrl.SetMode(ModeRing)
	p2 := ringBodyMid(t, ctrl.Record(), faces, size, "D")
	test.TapAt(ctl.Map, fyne.NewPos(float32(p2.X), float32(p2.Y)))
	if ctrl.Selected() != "D" {
		t.Fatalf("ring tap after toggle back: selected %q, want D", ctrl.Selected())
	}
}

// TestTapAfterZoomSelectsFeature checks that after zooming the linear window
// a tap on a visible arrow selects the feature under the new layout, and a
// tap outside clears the selection.
func TestTapAfterZoomSelectsFeature(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	w := test.NewApp().NewWindow("zoomtap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	size := ctl.Map.Size()
	// Zoom into the first 2000 bases: feature A stays visible, the rest
	// leaves the window.
	ctrl.SetView(mapgeom.View{Start: 0, End: 2000})
	l := mapgeom.LayoutLinear(ctrl.Record(), ctrl.Selected(), ctrl.View(), mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var tap mapgeom.Point
	found := false
	for _, a := range l.Arrows {
		if a.FeatureID == "A" {
			tap = mapgeom.Point{X: (a.BodyX0 + a.BodyX1) / 2, Y: (a.Y0 + a.Y1) / 2}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no arrow for feature A in the zoomed layout")
	}
	test.TapAt(ctl.Map, fyne.NewPos(float32(tap.X), float32(tap.Y)))
	if ctrl.Selected() != "A" {
		t.Fatalf("tap after zoom: selected %q, want A", ctrl.Selected())
	}
	test.TapAt(ctl.Map, fyne.NewPos(3, 3))
	if ctrl.Selected() != "" {
		t.Fatalf("tap outside after zoom: selected %q, want empty", ctrl.Selected())
	}
}

// TestDragPansLineView drives a synthetic drag over the line map: the
// view must shift by the dragged distance in bp and come back when
// dragged the same way the other side.
func TestDragPansLineView(t *testing.T) {
	w := test.NewApp().NewWindow("pan")
	ctrl := NewController(demo.Record())
	content, _ := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ctrl.SetMode(ModeLine)
	view := mapgeom.View{Start: 1000, End: 2000}
	ctrl.SetView(view)

	test.Drag(w.Canvas(), fyne.NewPos(200, 200), -100, 0)
	if v := ctrl.View(); v.Start <= view.Start {
		t.Fatalf("drag left did not pan right: %v", v)
	}

	test.Drag(w.Canvas(), fyne.NewPos(200, 200), 100, 0)
	if v := ctrl.View(); v.Start < view.Start-50 || v.Start > view.Start+50 {
		t.Fatalf("pan did not come back: %v vs %v", v, view)
	}
}
