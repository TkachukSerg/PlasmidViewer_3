package ui

// Overview↔details link tests (marker slice): the linear map marks the
// half-open range of bases the details panel actually paints. The marker
// tracks every scroll and layout cause through the rendered row bounds, is
// clipped to the map window, never appears on the ring, and changes no
// interaction surface on its own: view, selection, zoom and the hit model
// stay untouched. The drag interaction built on the marker is covered by
// detailslink_drag_test.go.

import (
	"image"
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// detailsMapColor mirrors the unexported renderer palette: the tests assert
// the exact pixels, so they must not drift from it.
var detailsMapColor = color.RGBA{R: 0, G: 130, B: 150, A: 255}

// newDetailsLinkWindow builds the standard test window at size and returns
// the controller, the controls and the window. The sequence scale is raised
// so the panel shows only a fraction of the demo record and every scroll
// moves the published range; the first capture paints the panel, which
// publishes its visible range to the controller.
func newDetailsLinkWindow(t *testing.T, name string, size fyne.Size) (*Controller, *Controls, fyne.Window) {
	t.Helper()
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	ctrl.SetSeqScalePct(250)
	w := test.NewApp().NewWindow(name)
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(size)
	w.Show()
	w.Canvas().Capture() // first paint: the panel publishes its range
	return ctrl, ctl, w
}

// mapImage renders the map widget at its current size, the way the jump and
// search tests inspect the overview pixels.
func mapImage(m *MapWidget) image.Image {
	return m.generate(int(m.Size().Width), int(m.Size().Height))
}

// assertPublishedRange checks the core contract: the controller holds
// exactly the half-open range the panel rendered, and nothing else moved.
func assertPublishedRange(t *testing.T, ctrl *Controller, ctl *Controls, when string) dnadata.Interval {
	t.Helper()
	iv, ok := ctrl.DetailsRange()
	if !ok {
		t.Fatalf("%s: the details range is not published", when)
	}
	lo, hi := ctl.Details.VisibleRange()
	if iv.Start != lo || iv.End != hi {
		t.Fatalf("%s: published %+v, panel rendered [%d,%d)", when, iv, lo, hi)
	}
	return iv
}

// TestDetailsLinkMarkerTracksScroll checks the scroll tracking at both
// required window sizes: the first paint publishes the rendered range, a
// panel scroll moves both the published range and the marker band on the
// map, and the marker stays visible — while the map view and the selection
// stay untouched by the passive marker.
func TestDetailsLinkMarkerTracksScroll(t *testing.T) {
	for _, size := range []fyne.Size{fyne.NewSize(1280, 800), fyne.NewSize(800, 600)} {
		name := "details-scroll-1280x800"
		if size.Width < 900 {
			name = "details-scroll-800x600"
		}
		ctrl, ctl, w := newDetailsLinkWindow(t, name, size)
		ctrl.SetMode(ModeLine)
		w.Canvas().Capture()

		iv := assertPublishedRange(t, ctrl, ctl, "after the first paint")
		if iv.End-iv.Start >= demo.DemoLength {
			t.Fatalf("%v: the panel shows the whole record, the scroll test needs a partial window", size)
		}
		if n := countPixels(mapImage(ctl.Map), detailsMapColor); n == 0 {
			t.Fatalf("%v: the linear map shows no details marker after the first paint", size)
		}
		lin := ctl.Map.linLayout()
		if len(lin.Details) != 1 {
			t.Fatalf("%v: marker bands %d, want 1", size, len(lin.Details))
		}
		xBefore := lin.Details[0].X0

		// Scroll the panel down: the published range follows the rendered
		// rows and the marker band moves with it on the map.
		view, sel := ctrl.View(), ctrl.Selected()
		scrollPanel(ctl.Details, -60)
		w.Canvas().Capture()

		after := assertPublishedRange(t, ctrl, ctl, "after the scroll")
		if after == iv {
			t.Fatalf("%v: the published range did not change after the scroll: %+v", size, after)
		}
		if ctrl.View() != view || ctrl.Selected() != sel {
			t.Fatalf("%v: the panel scroll touched the map view or the selection", size)
		}
		lin = ctl.Map.linLayout()
		if len(lin.Details) != 1 {
			t.Fatalf("%v: marker bands %d after the scroll, want 1", size, len(lin.Details))
		}
		if lin.Details[0].X0 == xBefore {
			t.Fatalf("%v: the marker band did not move after the scroll", size)
		}
		if n := countPixels(mapImage(ctl.Map), detailsMapColor); n == 0 {
			t.Fatalf("%v: the linear map shows no details marker after the scroll", size)
		}
	}
}

// TestDetailsLinkMarkerTracksCauses checks the remaining layout causes —
// selection sync, search sync, coordinate jump, window resize and the
// sequence-scale setting — all route through the panel's rendered rows:
// every one of them republishes exactly the rendered range.
func TestDetailsLinkMarkerTracksCauses(t *testing.T) {
	ctrl, ctl, w := newDetailsLinkWindow(t, "details-causes", fyne.NewSize(1280, 800))
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()

	check := func(when string) {
		t.Helper()
		assertPublishedRange(t, ctrl, ctl, when)
		if n := countPixels(mapImage(ctl.Map), detailsMapColor); n == 0 {
			t.Fatalf("%s: the linear map shows no details marker", when)
		}
	}

	// Selection sync: the panel scrolls to the selected feature.
	ctrl.Select("C")
	w.Canvas().Capture()
	check("after the selection")

	// Search sync: the panel scrolls to the current match.
	if err := ctrl.RunSearch(demo.Record().Sequence[500:505]); err != nil {
		t.Fatal(err)
	}
	w.Canvas().Capture()
	check("after the sequence search")

	// Coordinate jump: the panel scrolls to the jumped range.
	if err := ctrl.RunJump("3001–3100"); err != nil {
		t.Fatal(err)
	}
	w.Canvas().Capture()
	check("after the coordinate jump")

	// Resize: the rows re-wrap and the range follows the new metrics.
	w.Resize(fyne.NewSize(1024, 700))
	w.Canvas().Capture()
	check("after the resize")

	// Sequence scale: the column width changes the characters per row.
	ctrl.SetSeqScalePct(100)
	w.Canvas().Capture()
	check("after the sequence scale change")
}

// TestDetailsLinkMarkerNonInteractive checks that the marker changes no
// interaction surface: the hit model is identical with and without the
// marker range (it is never hit-tested), and tapping the marker lane itself
// selects nothing.
func TestDetailsLinkMarkerNonInteractive(t *testing.T) {
	ctrl, ctl, _ := newDetailsLinkWindow(t, "details-hit", fyne.NewSize(1280, 800))
	ctrl.SetMode(ModeLine)

	rec := ctrl.Record()
	o := ctl.Map.options() // carries the published details range
	if o.Details == nil {
		t.Fatal("setup: no details range published")
	}
	with := mapgeom.LayoutLinear(rec, "", ctrl.View(), o)
	if len(with.Details) != 1 {
		t.Fatalf("marker bands %d, want 1", len(with.Details))
	}
	o.Details = nil
	without := mapgeom.LayoutLinear(rec, "", ctrl.View(), o)

	// The hit model is identical everywhere: the marker never takes part
	// in hit testing.
	sz := ctl.Map.Size()
	for y := 0; y < int(sz.Height); y += 5 {
		for x := 0; x < int(sz.Width); x += 5 {
			p := mapgeom.Point{X: float64(x), Y: float64(y)}
			idA, okA := mapgeom.HitLinear(with, p)
			idB, okB := mapgeom.HitLinear(without, p)
			if okA != okB || idA != idB {
				t.Fatalf("hit at (%d,%d): marker layout %q/%v, plain layout %q/%v", x, y, idA, okA, idB, okB)
			}
		}
	}

	// Tapping the marker lane itself selects nothing.
	lin := ctl.Map.linLayout()
	d := lin.Details[0]
	if id, ok := ctl.Map.hitAt(fyne.NewPos(float32((d.X0+d.X1)/2), float32(lin.AxisY-2))); ok {
		t.Fatalf("tap on the marker lane hit %q", id)
	}
}

// TestDetailsLinkRingFreeAndNoStorm checks the safety properties of the
// publish: the ring never draws the marker even while the panel publishes a
// range; a range change heard in ring mode is recorded without notifying
// anybody, so a paint pass never re-rasters the ring for no visual change;
// the first linear frame after a mode switch is already current from the
// range published while in ring; and in linear mode the publish cannot storm
// the listeners — a repaint with an unchanged range notifies nobody, one
// scroll notifies exactly once.
func TestDetailsLinkRingFreeAndNoStorm(t *testing.T) {
	ctrl, ctl, w := newDetailsLinkWindow(t, "details-ring", fyne.NewSize(1280, 800))
	m := ctl.Map

	// Ring (the demo record's default mode): the panel still publishes its
	// range, but the map shows no marker. The marker is a linear-only
	// surface: it appears with the mode and disappears with it, and the
	// range itself survives both switches.
	iv := assertPublishedRange(t, ctrl, ctl, "in ring mode")
	if n := countPixels(mapImage(m), detailsMapColor); n != 0 {
		t.Fatalf("the ring map draws the details marker: %d pixels", n)
	}

	// A range change heard in ring mode must not re-raster the ring: the
	// publish records the range and bumps its version, but notifies nobody.
	notes := 0
	ctrl.OnChange(func() { notes++ })
	scrollPanel(ctl.Details, -60)
	w.Canvas().Capture()
	rolled := assertPublishedRange(t, ctrl, ctl, "after the ring scroll")
	if rolled == iv {
		t.Fatal("the ring scroll did not change the published range")
	}
	if notes != 0 {
		t.Fatalf("a ring-mode range change notified %d listeners, want 0 (no ring re-raster)", notes)
	}

	// The first linear frame after the switch is already current: the marker
	// is drawn from the range published while in ring, with exact clipped
	// edges and no extra publish.
	ctrl.SetMode(ModeLine)
	if n := countPixels(mapImage(m), detailsMapColor); n == 0 {
		t.Fatal("the linear map shows no details marker after the mode switch")
	}
	lin := m.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("marker bands %d, want 1", len(lin.Details))
	}
	if d := lin.Details[0]; math.Abs(d.X0-lin.BPToX(float64(rolled.Start))) > 1e-9 ||
		math.Abs(d.X1-lin.BPToX(float64(rolled.End))) > 1e-9 {
		t.Fatalf("the first linear marker %v..%v is stale, want %v..%v",
			d.X0, d.X1, lin.BPToX(float64(rolled.Start)), lin.BPToX(float64(rolled.End)))
	}

	ctrl.SetMode(ModeRing)
	if n := countPixels(mapImage(m), detailsMapColor); n != 0 {
		t.Fatal("the ring map draws the details marker after the mode switch")
	}
	if again := assertPublishedRange(t, ctrl, ctl, "after the mode switches"); again != rolled {
		t.Fatalf("the mode switches changed the range: %+v -> %+v", rolled, again)
	}

	// No notify storm in linear mode: a repaint with an unchanged range
	// notifies nobody, one scroll notifies exactly once.
	ctrl.SetMode(ModeLine)
	notes = 0
	w.Canvas().Capture()
	if notes != 0 {
		t.Fatalf("a repaint without a range change notified %d listeners", notes)
	}
	scrollPanel(ctl.Details, -60)
	w.Canvas().Capture()
	if notes != 1 {
		t.Fatalf("one scroll notified %d listeners, want exactly 1", notes)
	}
}

// TestDetailsLinkMarkerRecordReplacement checks the stale-range guard: the
// marker is dropped at the commit point of a new record — never a range of
// the old record — and republished by the panel's next generate pass.
func TestDetailsLinkMarkerRecordReplacement(t *testing.T) {
	ctrl, ctl, w := newDetailsLinkWindow(t, "details-record", fyne.NewSize(1280, 800))
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	assertPublishedRange(t, ctrl, ctl, "before the replacement")
	ver := ctrl.DetailsVersion()

	// A different, shorter record: the old range must not survive the
	// commit point.
	other := &dnadata.Record{
		Name:     "Короткая запись",
		Sequence: demo.PlaceholderSequence(1200),
		Topology: dnadata.TopologyLinear,
	}
	ctrl.SetRecord(other)
	if _, ok := ctrl.DetailsRange(); ok {
		t.Fatal("a stale details range survived the record replacement")
	}
	if ctrl.DetailsVersion() == ver {
		t.Fatal("the record replacement did not bump the details version")
	}

	// The panel republishes for the new record on its next paint.
	w.Canvas().Capture()
	iv := assertPublishedRange(t, ctrl, ctl, "after the replacement")
	if iv.End > other.Length() {
		t.Fatalf("the republished range %+v exceeds the new record", iv)
	}
}
