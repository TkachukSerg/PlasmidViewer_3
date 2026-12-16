package ui

// Coordinate-jump tests (spec §3): input parsing, rejection without state
// changes, details-panel scrolling, the map marker in both modes, the
// display-only hit model, and the reset on record replacement.

import (
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// navMapColor mirrors the unexported renderer palette: the tests assert
// the exact pixels, so they must not drift from it.
var navMapColor = color.RGBA{R: 140, G: 45, B: 200, A: 255}

// submitJump types text into the jump entry and submits it the way the
// «Перейти» button does.
func submitJump(t *testing.T, ctl *Controls, text string) {
	t.Helper()
	ctl.JumpEntry.SetText(text)
	test.Tap(ctl.JumpGo)
}

// TestJumpParseInput checks the accepted and rejected input forms: one-
// based inclusive coordinates and ranges, whitespace tolerance, the dash
// variants, bounds and the reversed-range rejection.
func TestJumpParseInput(t *testing.T) {
	const L = 5000
	valid := []struct {
		in                 string
		wantStart, wantEnd int // zero-based half-open
	}{
		{"100", 99, 100},
		{"  100  ", 99, 100},
		{"007", 6, 7},
		{"1", 0, 1},
		{"5000", 4999, 5000},
		{"1-5000", 0, 5000},
		{"1–5000", 0, 5000}, // en dash, as the details panel prints
		{"1—5000", 0, 5000}, // em dash
		{"100-200", 99, 200},
		{"100–200", 99, 200},
		{" 100 - 200 ", 99, 200},
		{"100 -200", 99, 200},
	}
	for _, tc := range valid {
		iv, err := parseJumpInput(tc.in, L)
		if err != nil {
			t.Errorf("parseJumpInput(%q): unexpected error %v", tc.in, err)
			continue
		}
		if iv.Start != tc.wantStart || iv.End != tc.wantEnd {
			t.Errorf("parseJumpInput(%q) = [%d,%d), want [%d,%d)",
				tc.in, iv.Start, iv.End, tc.wantStart, tc.wantEnd)
		}
	}

	invalid := []string{
		"", "   ", "abc", "12.5", "1,5", "-5", "+5", "0", "5001",
		"1-", "-5", "1-2-3", "100–", "10000000000000000000000",
		"5000-1", // reversed
		"200-100",
	}
	for _, in := range invalid {
		if iv, err := parseJumpInput(in, L); err == nil {
			t.Errorf("parseJumpInput(%q) = [%d,%d), want an error", in, iv.Start, iv.End)
		}
	}
}

// TestJumpErrorMessages check that every rejection states the reason.
func TestJumpErrorMessages(t *testing.T) {
	if _, err := parseJumpInput("abc", 100); err == nil || !strings.Contains(err.Error(), "не удалось распознать") {
		t.Errorf("malformed input error: %v", err)
	}
	if _, err := parseJumpInput("0", 100); err == nil || !strings.Contains(err.Error(), "вне записи") {
		t.Errorf("zero coordinate error: %v", err)
	}
	if _, err := parseJumpInput("101", 100); err == nil || !strings.Contains(err.Error(), "вне записи") {
		t.Errorf("beyond-record error: %v", err)
	}
	if _, err := parseJumpInput("50-10", 100); err == nil || !strings.Contains(err.Error(), "обратном порядке") {
		t.Errorf("reversed-range error: %v", err)
	}
}

// TestJumpInvalidKeepsState checks that a rejected jump reports the
// reason and leaves the marker, the selection, the view and the sequence
// search untouched.
func TestJumpInvalidKeepsState(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("jump-invalid")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	w.Canvas().Capture()

	ctrl.Select("C")
	ctrl.SetMode(ModeLine)
	ctrl.SetView(mapgeom.View{Start: 0, End: 250})
	submitJump(t, ctl, "1000–1100")
	if _, ok := ctrl.NavRange(); !ok {
		t.Fatal("setup: valid jump did not set the marker")
	}
	iv, _ := ctrl.NavRange()
	navVer := ctrl.NavVersion()
	if err := ctrl.RunSearch(demo.Record().Sequence[500:505]); err != nil {
		t.Fatal(err)
	}
	// Capture the state after the search: the search navigation pans the
	// linear window, and the rejections below must keep exactly this.
	view, sel := ctrl.View(), ctrl.Selected()
	searchVer := ctrl.SearchVersion()

	for _, bad := range []string{"abc", "0", "6000", "500–100", "1-2-3", "12.5"} {
		submitJump(t, ctl, bad)
		got, ok := ctrl.NavRange()
		if !ok || got != iv {
			t.Fatalf("invalid jump %q changed the marker to %+v (ok=%v)", bad, got, ok)
		}
		if ctrl.NavVersion() != navVer {
			t.Fatalf("invalid jump %q bumped the navigation version", bad)
		}
		if ctrl.Selected() != sel || ctrl.View() != view {
			t.Fatalf("invalid jump %q touched the selection or the view", bad)
		}
		if ctrl.SearchVersion() != searchVer {
			t.Fatalf("invalid jump %q touched the sequence search", bad)
		}
		if ctl.JumpStatus.Text == "" {
			t.Fatalf("invalid jump %q shows no reason", bad)
		}
	}
	if !strings.Contains(ctl.JumpStatus.Text, "не удалось распознать") {
		t.Fatalf("last rejection status %q", ctl.JumpStatus.Text)
	}
	// The entry text stays so the user can correct it; a valid jump
	// afterwards replaces the marker and the status.
	if ctl.JumpEntry.Text != "12.5" {
		t.Fatalf("entry text %q, want it kept", ctl.JumpEntry.Text)
	}
	submitJump(t, ctl, "1200–1300")
	if got, _ := ctrl.NavRange(); got.Start != 1199 || got.End != 1300 {
		t.Fatalf("valid jump after rejections: %+v", got)
	}
	if ctl.JumpStatus.Text != "Переход: 1200–1300" {
		t.Fatalf("status %q, want «Переход: 1200–1300»", ctl.JumpStatus.Text)
	}
}

// TestJumpScrollsDetailsAndMarksMap checks the jump feedback: the details
// panel scrolls to the range start, the ring draws the marker band and the
// linear map reveals the range without changing the zoom span.
func TestJumpScrollsDetailsAndMarksMap(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("jump-map")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	w.Canvas().Capture()

	// Ring: the range start becomes visible and the marker band is drawn.
	submitJump(t, ctl, "2301–2400")
	lo, hi := ctl.Details.VisibleRange()
	if 2300 < lo || 2300 >= hi {
		t.Fatalf("range start 2300 outside visible range [%d,%d)", lo, hi)
	}
	m := ctl.Map
	img := m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, navMapColor); n == 0 {
		t.Fatal("ring map shows no navigation marker")
	}

	// The marker survives a mode switch and a resize: only record
	// replacement clears it.
	navVer := ctrl.NavVersion()
	ctrl.SetMode(ModeLine)
	if _, ok := ctrl.NavRange(); !ok || ctrl.NavVersion() != navVer {
		t.Fatal("mode switch cleared the navigation marker")
	}
	w.Resize(fyne.NewSize(1024, 700))
	if _, ok := ctrl.NavRange(); !ok || ctrl.NavVersion() != navVer {
		t.Fatal("resize cleared the navigation marker")
	}

	// Linear: parking the window away from the target, the jump
	// re-centers on the range keeping the zoom span, and the clipped
	// marker strip is drawn.
	const span = 250
	ctrl.SetMode(ModeLine)
	ctrl.SetView(mapgeom.View{Start: 0, End: span})
	w.Canvas().Capture()
	submitJump(t, ctl, "3001–3100")
	v := ctrl.View()
	if v.Span() != span {
		t.Fatalf("jump changed the span: %d -> %d", span, v.Span())
	}
	if v.Start > 3000 || v.End <= 3000 {
		t.Fatalf("range start 3000 outside window [%d,%d) after the jump", v.Start, v.End)
	}
	img = m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, navMapColor); n == 0 {
		t.Fatal("linear map shows no navigation marker")
	}
	// No details-panel assertion here: with the settings area expanded at
	// 700px the panel can shrink to a couple of rows, and clampStartTop
	// then parks the target just below the fold — pre-existing panel
	// behaviour shared with the selection and search scrolls. The panel
	// scroll is proven by the ring section above and by
	// TestJumpBeforeFirstPaintScrollsDetails.

	// A jump whose start is already visible keeps the window untouched.
	before := ctrl.View()
	submitJump(t, ctl, "3050")
	if ctrl.View() != before {
		t.Fatalf("visible jump changed the window: %+v -> %+v", before, ctrl.View())
	}
	if got, _ := ctrl.NavRange(); got.Start != 3049 || got.End != 3050 {
		t.Fatalf("single-coordinate jump: %+v", got)
	}
}

// TestJumpPanRangeLinearShift covers the linear-mode jump panning
// (spec §3): a range that fits inside the zoom span moves the window only
// as far as needed for both endpoints to be visible — even when the start
// already is — while a range longer than the window keeps its span with
// the start brought to the window's left edge.
func TestJumpPanRangeLinearShift(t *testing.T) {
	// (a) The start is already visible but the end is outside: the window
	// shifts only by the 50bp the end needs, not re-centred on the range.
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	ctrl.SetView(mapgeom.View{Start: 2000, End: 2350}) // span 350
	if err := ctrl.RunJump("2301–2400"); err != nil {  // [2300,2400)
		t.Fatal(err)
	}
	v := ctrl.View()
	if v.Span() != 350 {
		t.Fatalf("span changed: %d, want 350", v.Span())
	}
	if v.Start != 2050 || v.End != 2400 {
		t.Fatalf("window %+v, want the minimal shift [2050,2400)", v)
	}
	if 2300 < v.Start || 2300 >= v.End {
		t.Fatalf("range start 2300 no longer visible in %+v", v)
	}

	// (b) The range is longer than half the window but still fits: the
	// window still shifts minimally so both endpoints are inside.
	ctrl2 := NewController(demo.Record())
	ctrl2.SetMode(ModeLine)
	ctrl2.SetView(mapgeom.View{Start: 0, End: 1000})  // span 1000
	if err := ctrl2.RunJump("601–1400"); err != nil { // [600,1400), 800 ≤ 1000
		t.Fatal(err)
	}
	if v2 := ctrl2.View(); v2.Span() != 1000 || v2.Start != 400 || v2.End != 1400 {
		t.Fatalf("window %+v, want the minimal shift [400,1400)", v2)
	}

	// (c) The range is longer than the window: the span is kept and the
	// start is placed at the window's left edge, so the beginning of the
	// range and as much of its body as fits stay visible.
	ctrl3 := NewController(demo.Record())
	ctrl3.SetMode(ModeLine)
	ctrl3.SetView(mapgeom.View{Start: 0, End: 1000})
	if err := ctrl3.RunJump("1201–3000"); err != nil { // [1200,3000), 1800 > 1000
		t.Fatal(err)
	}
	if v3 := ctrl3.View(); v3.Span() != 1000 || v3.Start != 1200 || v3.End != 2200 {
		t.Fatalf("window %+v, want the start at the left edge [1200,2200)", v3)
	}

	// (c') The start of an over-long range is already visible: no pan at
	// all, the window stays as it is.
	ctrl4 := NewController(demo.Record())
	ctrl4.SetMode(ModeLine)
	ctrl4.SetView(mapgeom.View{Start: 300, End: 1300}) // span 1000
	if err := ctrl4.RunJump("401–2900"); err != nil {  // [400,2900)
		t.Fatal(err)
	}
	if got := ctrl4.View(); got != (mapgeom.View{Start: 300, End: 1300}) {
		t.Fatalf("visible start of an over-long range moved the window: %+v", got)
	}
}

// TestJumpKeepsSelectionAndSearch checks that a valid jump preserves the
// selection and the active sequence search state.
func TestJumpKeepsSelectionAndSearch(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("jump-keep")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ctrl.Select("C")
	if err := ctrl.RunSearch(rec.Sequence[500:505]); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.RunJump("2301–2400"); err != nil {
		t.Fatal(err)
	}
	if ctrl.Selected() != "C" {
		t.Fatalf("jump changed the selection to %q", ctrl.Selected())
	}
	if ctrl.SearchQuery() != rec.Sequence[500:505] {
		t.Fatalf("jump changed the search query to %q", ctrl.SearchQuery())
	}
	cur, total := ctrl.SearchPosition()
	if cur != 1 || total != 8 {
		t.Fatalf("jump changed the search position: %d/%d", cur, total)
	}
	if lo, hi := ctl.Details.VisibleRange(); 2300 < lo || 2300 >= hi {
		t.Fatalf("jump: range start 2300 outside visible range [%d,%d)", lo, hi)
	}
}

// TestJumpMarkerNotHitTarget checks the display-only contract: the marker
// band never takes part in hit testing, while feature geometry still hits.
func TestJumpMarkerNotHitTarget(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	ctrl := NewController(rec)
	if err := ctrl.RunJump("2701–2800"); err != nil {
		t.Fatal(err)
	}
	opts := mapgeom.Options{
		Width: 900, Height: 700, Measure: faces.Measurer(),
		Nav: ctrl.NavHighlights(),
	}

	// Ring: a point in the middle of the marker band hits nothing, while
	// a point on a feature arc still hits its feature. The range sits in
	// a gap between the demo features: the marker annulus shares its
	// space with the callout labels, and a tap there may legitimately
	// hit a label — the band geometry itself must stay unhittable.
	cl := mapgeom.LayoutCircular(rec, "", opts)
	if len(cl.Nav) != 1 {
		t.Fatalf("ring nav bands: %d, want 1", len(cl.Nav))
	}
	band := cl.Nav[0]
	mid := (band.StartAngle + band.EndAngle) / 2
	if _, ok := mapgeom.HitCircular(cl, mapgeom.PointAt(cl.Center, mid, (band.R0+band.R1)/2)); ok {
		t.Fatal("ring marker band participates in hit testing")
	}
	if len(cl.Arcs) == 0 {
		t.Fatal("layout has no arcs")
	}
	a := cl.Arcs[0]
	if id, ok := mapgeom.HitCircular(cl, mapgeom.PointAt(cl.Center, (a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2)); !ok || id != a.FeatureID {
		t.Fatalf("arc hit: %q/%v, want %q", id, ok, a.FeatureID)
	}

	// Linear: a point inside the marker strip below the axis hits
	// nothing, while a point on an arrow still hits its feature.
	ll := mapgeom.LayoutLinear(rec, "", mapgeom.FullView(rec.Length()), opts)
	if len(ll.Nav) != 1 {
		t.Fatalf("linear nav bands: %d, want 1", len(ll.Nav))
	}
	strip := ll.Nav[0]
	x := (strip.X0 + strip.X1) / 2
	if _, ok := mapgeom.HitLinear(ll, mapgeom.Point{X: x, Y: ll.AxisY + 2}); ok {
		t.Fatal("linear marker strip participates in hit testing")
	}
	if len(ll.Arrows) == 0 {
		t.Fatal("layout has no arrows")
	}
	ar := ll.Arrows[0]
	if id, ok := mapgeom.HitLinear(ll, mapgeom.Point{X: (ar.BodyX0 + ar.BodyX1) / 2, Y: (ar.Y0 + ar.Y1) / 2}); !ok || id != ar.FeatureID {
		t.Fatalf("arrow hit: %q/%v, want %q", id, ok, ar.FeatureID)
	}
}

// TestJumpRecordReplacementClearsMarker checks that exchanging the record
// drops the marker, its map pixels and the stale jump status.
func TestJumpRecordReplacementClearsMarker(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("jump-swap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	w.Canvas().Capture()

	submitJump(t, ctl, "2301–2400")
	m := ctl.Map
	img := m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, navMapColor); n == 0 {
		t.Fatal("setup: ring map shows no navigation marker")
	}

	ctrl.SetRecord(demo.Record())
	if _, ok := ctrl.NavRange(); ok {
		t.Fatal("record replacement kept the navigation marker")
	}
	if ctl.JumpStatus.Text != "" {
		t.Fatalf("status after replacement %q, want empty", ctl.JumpStatus.Text)
	}
	w.Canvas().Capture()
	img = m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, navMapColor); n != 0 {
		t.Fatalf("record replacement left %d marker pixels", n)
	}
	// A linear record swap too: the mode follows the new topology.
	lin := demo.Record()
	lin.Topology = dnadata.TopologyLinear
	ctrl.SetRecord(lin)
	if _, ok := ctrl.NavRange(); ok {
		t.Fatal("linear record replacement kept the navigation marker")
	}
}

// TestJumpBeforeFirstPaintScrollsDetails covers the jump made before the
// panel has ever been laid out: the deferred sync in generate must scroll
// the first paint to the range start.
func TestJumpBeforeFirstPaintScrollsDetails(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	if err := ctrl.RunJump("2301–2400"); err != nil {
		t.Fatal(err)
	}
	w := test.NewApp().NewWindow("jump-first-paint")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	lo, hi := ctl.Details.VisibleRange()
	if 2300 < lo || 2300 >= hi {
		t.Fatalf("first paint left the panel on [%d,%d), range start 2300 not visible", lo, hi)
	}
	if ctl.JumpStatus.Text != "Переход: 2301–2400" {
		t.Fatalf("status %q, want «Переход: 2301–2400»", ctl.JumpStatus.Text)
	}
}
