package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// The details-panel band tests (spec §3/§4): overlapping annotations stack
// on non-overlapping lanes, a tap on any visible band — including any part
// of a composite feature — selects the whole feature, a tap elsewhere keeps
// the selection, and hovering a band shows the tooltip without selecting or
// scrolling. Paint and hit share the same band geometry, so these tests tap
// and hover the very rectangles the renderer painted.

// findDetailBand returns a drawn band of the feature, optionally restricted
// to one part of a composite feature (partStart < 0: any part).
func findDetailBand(t *testing.T, p *DetailsPanel, id string, partStart int) mapgeom.DetailBand {
	t.Helper()
	for i := 0; i < p.bandsDrawn; i++ {
		for _, b := range p.bands[i].Bands {
			if b.FeatureID == id && (partStart < 0 || b.Part.Start == partStart) {
				return b
			}
		}
	}
	t.Fatalf("no drawn band for feature %s (part %d)", id, partStart)
	return mapgeom.DetailBand{}
}

// tapBand taps the middle of a drawn band.
func tapBand(t *testing.T, p *DetailsPanel, b mapgeom.DetailBand) {
	t.Helper()
	test.TapAt(p, fyne.NewPos(float32((b.X0+b.X1)/2), float32((b.Y0+b.Y1)/2)))
}

// hoverBand hovers the middle of a drawn band.
func hoverBand(t *testing.T, p *DetailsPanel, b mapgeom.DetailBand) {
	t.Helper()
	p.MouseIn(hoverEvent(fyne.NewPos(float32((b.X0+b.X1)/2), float32((b.Y0+b.Y1)/2))))
}

// scrollBandIntoView scrolls the panel until the base is inside the painted
// visible range, repainting between steps.
func scrollBandIntoView(t *testing.T, p *DetailsPanel, capture func(), bp int) {
	t.Helper()
	for i := 0; i < 500; i++ {
		lo, hi := p.VisibleRange()
		if bp >= lo && bp < hi {
			return
		}
		// DY positive scrolls up (towards the record start), negative
		// scrolls down: match the sign that moves the target into view.
		if bp < lo {
			p.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DX: 0, DY: 1}})
		} else {
			p.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DX: 0, DY: -1}})
		}
		capture()
	}
	t.Fatalf("base %d never became visible", bp)
}

// assertHoverConsistent checks the tooltip never goes stale: when visible,
// its feature must be exactly the band under the resting pointer.
func assertHoverConsistent(t *testing.T, p *DetailsPanel) {
	t.Helper()
	if !p.tip.Visible() {
		if p.tipID != "" {
			t.Fatalf("hidden tooltip still carries feature %q", p.tipID)
		}
		return
	}
	sz := p.Size()
	pos, size := p.tip.Position(), p.tip.Size()
	if pos.X < 0 || pos.Y < 0 ||
		float64(pos.X)+float64(size.Width) > float64(sz.Width) ||
		float64(pos.Y)+float64(size.Height) > float64(sz.Height) {
		t.Fatalf("tooltip at %v size %v leaves the panel %v", pos, size, sz)
	}
	id, ok := mapgeom.HitDetailBands(p.bands[:p.bandsDrawn],
		mapgeom.Point{X: float64(p.hoverPos.X), Y: float64(p.hoverPos.Y)})
	if !ok || id != p.tipID {
		t.Fatalf("stale tooltip %q: band under pointer is (%s,%v)", p.tipID, id, ok)
	}
}

// TestTapBandSelectsFeature checks the core selection path: a tap on a band
// selects that feature, a second tap switches the selection.
func TestTapBandSelectsFeature(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-tap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("tapping A's band selected %q", got)
	}
	// A second tap on another band switches the selection.
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "E", 0))
	if got := ctrl.Selected(); got != "E" {
		t.Fatalf("tapping E's band selected %q", got)
	}
}

// TestTapCompositePartSelectsWholeFeature checks that either visible part of
// a composite feature selects the whole feature.
func TestTapCompositePartSelectsWholeFeature(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-composite")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	capture := func() { w.Canvas().Capture() }
	capture()

	// Part 1 {0,300} of the origin join is visible from the top.
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "E", 0))
	if got := ctrl.Selected(); got != "E" {
		t.Fatalf("tapping E's first part selected %q", got)
	}

	// Selecting another feature scrolls the panel to it (existing
	// behaviour); scroll to E's other part and tap it too.
	ctrl.Select("B")
	scrollBandIntoView(t, ctl.Details, capture, 4600)
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "E", 4600))
	if got := ctrl.Selected(); got != "E" {
		t.Fatalf("tapping E's second part selected %q", got)
	}
}

// TestTapBackgroundKeepsSelection checks that a tap outside the bands — on
// the sequence rows, the ruler or the gap between rows — leaves the
// selection unchanged: the panel never clears what was not pointed at.
func TestTapBackgroundKeepsSelection(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-background")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("setup: tapping A's band selected %q", got)
	}

	// The sequence/ruler area of the first row, below the band area.
	row := ctl.Details.bands[0]
	pairH := ctl.Details.bands[1].Y - row.Y
	test.TapAt(ctl.Details, fyne.NewPos(float32(row.Bands[0].X0+2), float32(row.Y+ctl.Details.bandsH+4)))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("tapping the sequence rows changed the selection to %q", got)
	}
	// The gap between two row blocks.
	test.TapAt(ctl.Details, fyne.NewPos(float32(row.Bands[0].X0+2), float32(row.Y+pairH-1)))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("tapping the row gap changed the selection to %q", got)
	}
}

// TestHoverBandTooltipWithoutSelectingOrScrolling checks the hover contract:
// the tooltip shows the feature name, one-based coordinates and strand —
// also for a band whose label does not fit — without changing the selection
// or scrolling the panel.
func TestHoverBandTooltipWithoutSelectingOrScrolling(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("bands-hover")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	topBefore := ctl.Details.TopBP()
	a := findDetailBand(t, ctl.Details, "A", -1)
	hoverBand(t, ctl.Details, a)
	if ctl.Details.tipID != "A" {
		t.Fatalf("hovering A's band: tooltip feature = %q, want A", ctl.Details.tipID)
	}
	if !ctl.Details.tip.Visible() {
		t.Fatal("tooltip must be visible while hovering a band")
	}
	text := strings.Join(ctl.Details.tipLines, " ")
	for _, want := range []string{"Участок A", "101–900", "прямая"} {
		if !strings.Contains(text, want) {
			t.Fatalf("tooltip %q must contain %q", text, want)
		}
	}
	assertHoverConsistent(t, ctl.Details)
	if got := ctrl.Selected(); got != "" {
		t.Fatalf("hovering must not select, got %q", got)
	}
	if ctl.Details.TopBP() != topBefore {
		t.Fatalf("hovering scrolled the panel: %d → %d", topBefore, ctl.Details.TopBP())
	}

	// A composite part shows the whole feature in the tooltip.
	e := findDetailBand(t, ctl.Details, "E", 0)
	hoverBand(t, ctl.Details, e)
	if ctl.Details.tipID != "E" {
		t.Fatalf("hovering E's part: tooltip feature = %q, want E", ctl.Details.tipID)
	}

	// Leaving the panel clears the tooltip.
	ctl.Details.MouseOut()
	if ctl.Details.tip.Visible() || ctl.Details.tipID != "" {
		t.Fatal("MouseOut must clear the tooltip")
	}
}

// TestHoverFollowsScrollAndResize checks that a resting pointer re-resolves
// the band under it after a scroll or a resize: the tooltip never goes
// stale, it follows the band or clears.
func TestHoverFollowsScrollAndResize(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-hover-stale")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	hoverBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if ctl.Details.tipID != "A" {
		t.Fatalf("setup hover: got %q", ctl.Details.tipID)
	}
	// Scroll: the panel repaints and the hover re-resolves synchronously.
	scrollPanel(ctl.Details, -1)
	assertHoverConsistent(t, ctl.Details)
	// Resize: the renderer's Layout re-resolves the hover too.
	w.Resize(fyne.NewSize(1100, 700))
	w.Canvas().Capture()
	assertHoverConsistent(t, ctl.Details)
	ctl.Details.MouseOut()
}

// TestHoverClearedOnRecordSwap checks that swapping the record under a
// resting pointer clears the stale tooltip instead of keeping the old
// feature's box.
func TestHoverClearedOnRecordSwap(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-swap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	hoverBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if ctl.Details.tipID != "A" {
		t.Fatalf("setup hover: got %q", ctl.Details.tipID)
	}
	empty := &dnadata.Record{
		Name:     "empty",
		Topology: dnadata.TopologyLinear,
		Sequence: strings.Repeat("A", 1000),
	}
	ctrl.SetRecord(empty)
	w.Canvas().Capture()
	if ctl.Details.tipID != "" || ctl.Details.tip.Visible() {
		t.Fatalf("record swap left a stale tooltip: id=%q visible=%v",
			ctl.Details.tipID, ctl.Details.tip.Visible())
	}
}

// TestCompactModeBandsStillHittable checks compact mode (sequence scale at
// the minimum): the letters hide, but the bands stay drawn and tappable.
func TestCompactModeBandsStillHittable(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-compact")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctrl.SetSeqScalePct(20)
	w.Canvas().Capture()

	if !ctl.Details.Compact() {
		t.Fatal("20% sequence scale must hide the letters")
	}
	if ctl.Details.bandsDrawn < 1 {
		t.Fatal("compact mode must still draw bands")
	}
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "B", -1))
	if got := ctrl.Selected(); got != "B" {
		t.Fatalf("compact mode: tapping B's band selected %q", got)
	}
}

// TestSelectionSurvivesZoom checks that zooming keeps the selection and the
// band layout consistent: the cached geometry is rebuilt for the new column
// width and a tap still selects.
func TestSelectionSurvivesZoom(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-zoom")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	ctrl.SetSeqScalePct(300)
	w.Canvas().Capture()
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("zoom lost the selection: %q", got)
	}
	// At 300% a row holds only a few bases: scroll A back into view and
	// tap it again to prove the rebuilt geometry is consistent.
	scrollBandIntoView(t, ctl.Details, func() { w.Canvas().Capture() }, 100)
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("tapping A's band after zoom selected %q", got)
	}
}

// TestPanelUsableAt800x600WithSettingsOpen checks the small-window layout:
// with the settings area open the panel keeps at least one full row, and
// the bands of that row stay tappable.
func TestPanelUsableAt800x600WithSettingsOpen(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("bands-800x600")
	content, ctl := NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	if ctl.Details.visibleRows < 1 {
		t.Fatalf("panel shows %d rows at 800×600 with settings open", ctl.Details.visibleRows)
	}
	// Feature A (100–900) starts on the first visible row.
	tapBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if got := ctrl.Selected(); got != "A" {
		t.Fatalf("800×600: tapping A's band selected %q", got)
	}
	// Hover works at this size too.
	hoverBand(t, ctl.Details, findDetailBand(t, ctl.Details, "A", -1))
	if ctl.Details.tipID != "A" {
		t.Fatalf("800×600: hovering A's band gave tooltip %q", ctl.Details.tipID)
	}
	assertHoverConsistent(t, ctl.Details)
	ctl.Details.MouseOut()
}
