package ui

import (
	"image"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// scrollPanel drives the panel scroll path: dy negative scrolls down by
// whole row groups, dy positive scrolls up.
func scrollPanel(p *DetailsPanel, dy int) {
	p.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DX: 0, DY: float32(dy)}})
}

// TestSeqScaleControlsDefaultsAndToggle checks the «Настройки» controls:
// defaults match the panel's original appearance, the two checks toggle
// the controller reversibly through the driver and the slider drives it
// with clamping at both ends.
func TestSeqScaleControlsDefaultsAndToggle(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("settings")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	if ctrl.SeqScalePct() != SeqScaleDefault {
		t.Fatalf("default sequence scale: %d, want %d", ctrl.SeqScalePct(), SeqScaleDefault)
	}
	if !ctrl.ShowComplement() || !ctrl.ShowCoords() {
		t.Fatal("«Комплемент» and «Координаты» must default on")
	}
	if ctl.SettingsItem.Title != "Настройки" || ctl.SettingsItem.Open {
		t.Fatalf("settings area: title %q open %v, want collapsed by default", ctl.SettingsItem.Title, ctl.SettingsItem.Open)
	}
	if got := int(ctl.SeqScale.Value); got != SeqScaleDefault {
		t.Fatalf("slider value %d, want %d", got, SeqScaleDefault)
	}
	if ctl.SeqScale.Min != SeqScaleMin || ctl.SeqScale.Max != SeqScaleMax {
		t.Fatalf("slider bounds [%g,%g], want [%d,%d]",
			ctl.SeqScale.Min, ctl.SeqScale.Max, SeqScaleMin, SeqScaleMax)
	}

	test.Tap(ctl.Complement)
	if ctrl.ShowComplement() {
		t.Fatal("tapping «Комплемент» did not turn the complement row off")
	}
	w.Canvas().Capture()
	test.Tap(ctl.Complement)
	if !ctrl.ShowComplement() {
		t.Fatal("tapping «Комплемент» again did not restore the complement row")
	}
	test.Tap(ctl.Coords)
	if ctrl.ShowCoords() {
		t.Fatal("tapping «Координаты» did not turn the coordinates off")
	}
	w.Canvas().Capture()
	test.Tap(ctl.Coords)
	if !ctrl.ShowCoords() {
		t.Fatal("tapping «Координаты» again did not restore the coordinates")
	}

	ctl.SeqScale.SetValue(SeqScaleMin)
	if ctrl.SeqScalePct() != SeqScaleMin {
		t.Fatalf("slider to min: %d, want %d", ctrl.SeqScalePct(), SeqScaleMin)
	}
	ctl.SeqScale.SetValue(SeqScaleMax)
	if ctrl.SeqScalePct() != SeqScaleMax {
		t.Fatalf("slider to max: %d, want %d", ctrl.SeqScalePct(), SeqScaleMax)
	}
	ctrl.SetSeqScalePct(SeqScaleMax + 10)
	if ctrl.SeqScalePct() != SeqScaleMax {
		t.Fatalf("SetSeqScalePct above max: %d, want %d", ctrl.SeqScalePct(), SeqScaleMax)
	}
	ctrl.SetSeqScalePct(SeqScaleMin - 10)
	if ctrl.SeqScalePct() != SeqScaleMin {
		t.Fatalf("SetSeqScalePct below min: %d, want %d", ctrl.SeqScalePct(), SeqScaleMin)
	}
	w.Canvas().Capture()
}

// TestSettingsAreaCollapsesViaHeaderTap drives the collapsible area
// through the driver: it starts collapsed, tapping the «Настройки» header
// opens it and a second tap on the header-only area collapses it again.
func TestSettingsAreaCollapsesViaHeaderTap(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("collapse")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	if ctl.SettingsItem.Open {
		t.Fatal("the «Настройки» area must start collapsed")
	}
	pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if !ctl.SettingsItem.Open {
		t.Fatal("tapping the collapsed «Настройки» header did not open the area")
	}
	w.Canvas().Capture()
	pos, sz = ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if ctl.SettingsItem.Open {
		t.Fatal("tapping the open «Настройки» header did not collapse the area")
	}
	w.Canvas().Capture()
}

// TestPanelHeaderReservesOwnHeightRegardlessOfScale checks that the header
// area reserves the header face metrics plus the gap, independent of the
// detail scale: at the compact scale the glyph line height collapses, but
// the first row block must still start below the full-size header text.
func TestPanelHeaderReservesOwnHeightRegardlessOfScale(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	ctrl.Select("B")
	w := test.NewApp().NewWindow("header")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details

	ctrl.SetSeqScalePct(SeqScaleDefault)
	full, err := p.layoutFor(800, 600, 1)
	if err != nil {
		t.Fatal(err)
	}
	ctrl.SetSeqScalePct(SeqScaleMin)
	compact, err := p.layoutFor(800, 600, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !compact.compact || full.compact {
		t.Fatalf("compact flag: min %v, default %v", compact.compact, full.compact)
	}
	if math.Abs(full.headerH-compact.headerH) > 1e-9 {
		t.Fatalf("header area depends on the detail scale: %v vs %v", full.headerH, compact.headerH)
	}
	met := compact.header.Metrics()
	want := float64(met.Ascent+met.Descent)/64 + panelHeaderGap
	if math.Abs(compact.headerH-want) > 1e-9 {
		t.Fatalf("header area %v, want header metrics+gap %v", compact.headerH, want)
	}
}

// TestCompactHidesStrandMarkers checks the 5′/3′ strand markers: they are
// drawn on the edge rows while the letters show, and hidden in compact
// mode, where hidden letters would leave them floating over the band.
func TestCompactHidesStrandMarkers(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	ctrl.Select("B")
	w := test.NewApp().NewWindow("markers")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	p.Resize(fyne.NewSize(800, 300))

	markerPixels := func(img image.Image) int {
		rgba, ok := img.(*image.RGBA)
		if !ok {
			t.Fatalf("panel generate returned %T, want *image.RGBA", img)
		}
		n := 0
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := rgba.RGBAAt(x, y)
				if c.R == panelMarker.R && c.G == panelMarker.G && c.B == panelMarker.B {
					n++
				}
			}
		}
		return n
	}
	if n := markerPixels(p.generate(800, 300)); n == 0 {
		t.Fatal("readable mode must draw the strand markers")
	}
	ctrl.SetSeqScalePct(SeqScaleMin)
	if n := markerPixels(p.generate(800, 300)); n != 0 {
		t.Fatalf("compact mode must hide the strand markers, found %d marker pixels", n)
	}
}

// TestSeqScaleChangesColumnsAndCompactMode checks the slider's effect on
// the panel: wider columns mean fewer bases per row while letters stay
// readable, narrow columns hide the letters but keep rows, ruler and
// selection (compact mode).
func TestSeqScaleChangesColumnsAndCompactMode(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("scale")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details

	chars100 := p.charsPerLine
	if p.Compact() || chars100 <= 0 {
		t.Fatalf("default paint: compact %v chars %d", p.Compact(), chars100)
	}
	ctrl.SetSeqScalePct(200)
	w.Canvas().Capture()
	if p.charsPerLine >= chars100 {
		t.Fatalf("200%% scale: chars %d, want fewer than %d", p.charsPerLine, chars100)
	}
	if p.Compact() {
		t.Fatal("200% scale must stay readable")
	}
	ctrl.SetSeqScalePct(50)
	w.Canvas().Capture()
	if p.charsPerLine <= chars100 {
		t.Fatalf("50%% scale: chars %d, want more than %d", p.charsPerLine, chars100)
	}
	if !p.Compact() {
		t.Fatal("50% scale must hide the letters (compact mode)")
	}
	lo, hi := p.VisibleRange()
	if lo >= hi {
		t.Fatalf("compact mode paints no rows: [%d,%d)", lo, hi)
	}
}

// TestSeqScaleAnchorsTopAcrossZoomAndResize checks that the first visible
// coordinate survives a sequence-scale change and a window resize: the
// top base is the viewport anchor and is kept exactly across layout-only
// changes (clamped at the end of the record), so repeated changes cannot
// drift the panel away from the visible rows.
func TestSeqScaleAnchorsTopAcrossZoomAndResize(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	L := ctrl.Record().Length()
	w := test.NewApp().NewWindow("anchor")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details

	for i := 0; i < 5; i++ {
		scrollPanel(p, -1)
	}
	w.Canvas().Capture()
	top1, chars1 := p.TopBP(), p.charsPerLine
	if top1 == 0 {
		t.Fatal("scrolling did not move the panel")
	}

	// Zoom in: columns grow, rows get wider, the top base stays put.
	ctrl.SetSeqScalePct(200)
	w.Canvas().Capture()
	top2, chars2 := p.TopBP(), p.charsPerLine
	if chars2 >= chars1 {
		t.Fatalf("200%% scale: chars %d, want fewer than %d", chars2, chars1)
	}
	if top2 != top1 {
		t.Fatalf("anchor after zoom: top %d, want the anchor %d kept exactly", top2, top1)
	}

	// Resize to the narrow acceptance size: the split reflows and the row
	// width changes; the anchor is still kept (clamped near the record end).
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	top3, chars3 := p.TopBP(), p.charsPerLine
	if chars3 == chars2 {
		t.Fatalf("resize changed nothing: chars %d", chars3)
	}
	resizeWant := top2
	if m := L - chars3; m < resizeWant {
		resizeWant = m
	}
	if top3 != resizeWant {
		t.Fatalf("anchor after resize: top %d, want %d", top3, resizeWant)
	}

	// Near the end of the record the anchor clamps at the last row.
	for {
		prev := p.TopBP()
		scrollPanel(p, -1)
		if p.TopBP() == prev {
			break
		}
	}
	w.Canvas().Capture()
	endTop := p.TopBP()
	if endTop <= top3 {
		t.Fatalf("scrolling down did not reach the end: %d", endTop)
	}
	ctrl.SetSeqScalePct(50)
	w.Canvas().Capture()
	top4, chars4 := p.TopBP(), p.charsPerLine
	if chars4 <= chars3 {
		t.Fatalf("50%% scale: chars %d, want more than %d", chars4, chars3)
	}
	// The wider rows pull the record end up: the anchor clamps at the last
	// row instead of keeping a top the grid can no longer hold.
	if want := L - chars4; top4 != want {
		t.Fatalf("anchor near end: top %d, want the clamped %d", top4, want)
	}
}

// TestSeqScaleKeepsSelectionAndMapView checks that sequence-scale changes
// and the settings toggles leave the selection and the independent map
// zoom alone, and that a selected feature stays visible in the panel.
func TestSeqScaleKeepsSelectionAndMapView(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("keep")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	size := ctl.Map.Size()
	p := ringBodyMid(t, ctrl.Record(), faces, size, "C")
	test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	if ctrl.Selected() != "C" {
		t.Fatalf("tap on C: selected %q", ctrl.Selected())
	}
	view := mapgeom.View{Start: 1000, End: 3000}
	ctrl.SetView(view)
	feat, _ := ctrl.FeatureByID("C")
	start := feat.Intervals[0].Start

	for _, pct := range []int{50, 150, SeqScaleDefault} {
		ctrl.SetSeqScalePct(pct)
		w.Canvas().Capture()
		if ctrl.Selected() != "C" {
			t.Fatalf("scale %d: selection lost (%q)", pct, ctrl.Selected())
		}
		if ctrl.View() != view {
			t.Fatalf("scale %d: map window changed to %+v", pct, ctrl.View())
		}
		lo, hi := ctl.Details.VisibleRange()
		if start < lo || start >= hi {
			t.Fatalf("scale %d: C start %d outside visible range [%d,%d)", pct, start, lo, hi)
		}
	}

	// The toggles repaint without touching selection or the map window.
	test.Tap(ctl.Complement)
	test.Tap(ctl.Coords)
	w.Canvas().Capture()
	if ctrl.Selected() != "C" || ctrl.View() != view {
		t.Fatalf("toggles changed state: sel %q view %+v", ctrl.Selected(), ctrl.View())
	}
}

// TestSettingsOpenSmallWindowKeepsPanelUsable is the regression for the
// crushed settings area: at 800×600 with «Настройки» expanded — and with
// the area's heavy content present (annotation results on the «Аннотации»
// tab plus a long validation error on the «Переход» tab) — the height-
// capped tab panes must keep a useful map height and at least one full
// detail row. The reveal must then work for genuinely later-row targets:
// the panel fits only two rows there (one on a very short window), so the
// context rows above the target shrink with the available rows and a jump
// or an annotation selection on a late row still lands inside
// VisibleRange, in both map modes. The wider layout keeps the previous
// two-row context.
func TestSettingsOpenSmallWindowKeepsPanelUsable(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("settings-800x600")
	content, ctl := NewContentControls(ctrl, faces)
	// Open the area before the first layout, like opening it in a real
	// window: the settings MinSize then squeezes everything below it.
	ctl.Settings.Open(0)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	// Fill the area with its heavy content: seven annotation results on the
	// «Аннотации» tab and a long validation error on the «Переход» tab. The
	// height-capped panes must not grow with them.
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	submitAnnSearch(t, ctl, "участок")
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "abc")
	w.Canvas().Capture()

	mapSize, detSize := ctl.Map.Size(), ctl.Details.Size()
	lo, hi := ctl.Details.VisibleRange()
	t.Logf("800×600, settings open, results+error: map=%v details=%v rows=%d range=[%d,%d) jumpStatus=%v",
		mapSize, detSize, ctl.Details.visibleRows, lo, hi, ctl.JumpStatus.Size())
	if mapSize.Height < 200 {
		t.Fatalf("map height %.1f: the open settings area must keep a useful map height", mapSize.Height)
	}
	if ctl.Details.visibleRows < 1 {
		t.Fatalf("details panel shows %d rows at %v: at least one full row must remain",
			ctl.Details.visibleRows, detSize)
	}
	if ctl.JumpStatus.Size().Width < 100 {
		t.Fatalf("jump status width %.1f: the validation message must stay readable",
			ctl.JumpStatus.Size().Width)
	}

	// Genuinely later-row targets: at this width a row holds 87 bases, the
	// jump start 2300 sits on row 26 and feature F starts on row 34 — far
	// beyond the two rows the panel fits with the area open.
	const jumpStart = 2300 // zero-based start of «2301–2400»
	const featStart = 3000 // zero-based start of feature F «Участок F»
	assertVisible := func(target int, when string) {
		t.Helper()
		lo, hi := ctl.Details.VisibleRange()
		if target < lo || target >= hi {
			t.Fatalf("%s: target %d outside visible range [%d,%d)", when, target, lo, hi)
		}
	}

	// Ring mode: the jump scrolls the panel to the range start even after
	// the panel was scrolled away from it.
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "2301–2400")
	assertVisible(jumpStart, "after the jump")

	// Selecting the annotation-search result for feature F scrolls to its
	// start; scrolling away and selecting it again scrolls back, because
	// every tap re-reveals.
	rows := ctl.AnnSearchResults.rows()
	if len(rows) != 7 {
		t.Fatalf("annotation-search result rows: %d, want 7", len(rows))
	}
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	test.Tap(rows[5]) // «Участок F» — results keep record order A..G
	if ctrl.Selected() != "F" {
		t.Fatalf("row tap selected %q, want F", ctrl.Selected())
	}
	assertVisible(featStart, "after selecting feature F")
	scrollPanel(ctl.Details, -4)
	test.Tap(rows[5])
	assertVisible(featStart, "after reselecting feature F")

	// The linear mode keeps the same reveal behaviour.
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "2301–2400")
	assertVisible(jumpStart, "line mode: after the jump")
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	test.Tap(rows[5])
	assertVisible(featStart, "line mode: after selecting feature F")

	// One row only: a very short window leaves the panel with a single row
	// while the area stays open; the context above the target shrinks to
	// zero and the late targets still land inside the visible range.
	w.Resize(fyne.NewSize(800, 450))
	w.Canvas().Capture()
	t.Logf("800×450, settings open: map=%v details=%v rows=%d",
		ctl.Map.Size(), ctl.Details.Size(), ctl.Details.visibleRows)
	if ctl.Details.visibleRows != 1 {
		t.Fatalf("one-row setup: the panel shows %d rows, want 1", ctl.Details.visibleRows)
	}
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "2301–2400")
	assertVisible(jumpStart, "one row: after the jump")
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	test.Tap(rows[5])
	assertVisible(featStart, "one row: after selecting feature F")

	// The wider layout stays usable with the area open and keeps the
	// previous two-row context: the jump start lands two rows below the
	// panel top, exactly as on taller windows.
	w.Resize(fyne.NewSize(1280, 800))
	w.Canvas().Capture()
	mapSize, detSize = ctl.Map.Size(), ctl.Details.Size()
	lo, hi = ctl.Details.VisibleRange()
	t.Logf("1280×800, settings open: map=%v details=%v rows=%d range=[%d,%d)",
		mapSize, detSize, ctl.Details.visibleRows, lo, hi)
	if mapSize.Height < 300 || ctl.Details.visibleRows < 3 {
		t.Fatalf("wide layout with the area open: map=%v details=%v rows=%d",
			mapSize, detSize, ctl.Details.visibleRows)
	}
	scrollPanel(ctl.Details, -4)
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "2301–2400")
	lo, hi = ctl.Details.VisibleRange()
	if jumpStart < lo || jumpStart >= hi {
		t.Fatalf("wide layout: the visible range [%d,%d) does not contain the jump start %d", lo, hi, jumpStart)
	}
	if want := 2205; lo != want { // (2300/45 - 2) rows: the two-row context stays
		t.Fatalf("wide layout: panel top %d, want %d — the previous two-row context must stay", lo, want)
	}
}

// TestProteinSettingsDefaultsAndToggle checks the two protein strip
// presentation settings: the one-letter display and both terminal
// markers default on, the checks toggle the controller reversibly
// through the driver, their labels are the localized Russian strings,
// the labels follow the interface language and both settings survive a
// record replacement like the other view preferences.
func TestProteinSettingsDefaultsAndToggle(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("settings")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	if ctrl.ProtThreeLetter() {
		t.Fatal("protein strip must default to the one-letter display")
	}
	if !ctrl.ProtTerminals() {
		t.Fatal("protein strip must default to showing both terminal markers")
	}
	if ctl.ProtThreeLetter.Checked || !ctl.ProtTerms.Checked {
		t.Fatal("the protein checks must start in the controller's state")
	}
	if got := ctl.ProtThreeLetter.Text; got != "Трёхбуквенные коды аминокислот" {
		t.Errorf("three-letter label = %q, want the Russian text", got)
	}
	if got := ctl.ProtTerms.Text; got != "Концевые метки N/C" {
		t.Errorf("terminal label = %q, want the Russian text", got)
	}

	test.Tap(ctl.ProtThreeLetter)
	if !ctrl.ProtThreeLetter() || !ctl.ProtThreeLetter.Checked {
		t.Fatal("tapping the three-letter check did not switch the display")
	}
	w.Canvas().Capture()
	test.Tap(ctl.ProtThreeLetter)
	if ctrl.ProtThreeLetter() {
		t.Fatal("tapping the three-letter check again did not restore the one-letter display")
	}
	test.Tap(ctl.ProtTerms)
	if ctrl.ProtTerminals() || ctl.ProtTerms.Checked {
		t.Fatal("tapping the terminal check did not hide both markers")
	}
	w.Canvas().Capture()
	test.Tap(ctl.ProtTerms)
	if !ctrl.ProtTerminals() {
		t.Fatal("tapping the terminal check again did not restore both markers")
	}

	// The settings are user preferences: a record replacement keeps them.
	ctrl.SetProtThreeLetter(true)
	ctrl.SetProtTerminals(false)
	ctrl.SetRecord(demo.Record())
	if !ctrl.ProtThreeLetter() || ctrl.ProtTerminals() {
		t.Fatal("protein settings did not survive the record replacement")
	}

	// The labels follow the interface language.
	ctrl.SetLanguage(LanguageEnglish)
	if got := ctl.ProtThreeLetter.Text; got != "Three-letter amino-acid codes" {
		t.Errorf("English three-letter label = %q", got)
	}
	if got := ctl.ProtTerms.Text; got != "Terminal N/C markers" {
		t.Errorf("English terminal label = %q", got)
	}
	w.Canvas().Capture()
}

// TestViewChecksShareOneRowAt800px pins the «Вид» tab layout: the four
// view checks (complement, coordinates, three-letter codes, N/C markers)
// share a single row whose natural width fits the settings pane of the
// 800×600 acceptance window in both interface languages — no wrapping
// onto a second row and no clipping of the last check.
func TestViewChecksShareOneRowAt800px(t *testing.T) {
	for _, lang := range []struct {
		name string
		ctrl *Controller
	}{
		{"RU", newRussianController(demo.Record())},
		{"EN", NewController(demo.Record())},
	} {
		faces := testFaces(t)
		w := test.NewApp().NewWindow("view-row-" + lang.name)
		content, ctl := NewContentControls(lang.ctrl, faces)
		w.SetContent(content)
		w.Resize(fyne.NewSize(800, 600))
		w.Show()
		w.Canvas().Capture()

		// The area opens on the «Вид»/«View» tab, collapsed by default.
		pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
		test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
		if !ctl.SettingsItem.Open {
			t.Fatalf("%s: the «Настройки» area did not open", lang.name)
		}
		w.Canvas().Capture()

		checks := []fyne.CanvasObject{ctl.Complement, ctl.Coords, ctl.ProtThreeLetter, ctl.ProtTerms}
		rowWidth := float32(0)
		for _, c := range checks {
			rowWidth += c.MinSize().Width
		}
		if pane := ctl.Settings.Size().Width; rowWidth > pane {
			t.Errorf("%s: the single view-checks row needs %.1f, pane gives %.1f", lang.name, rowWidth, pane)
		}
		// All four checks share one parent row: same laid-out Y position.
		for _, c := range checks[1:] {
			if c.Position().Y != checks[0].Position().Y {
				t.Fatalf("%s: view checks do not share one row: Y = %v vs %v",
					lang.name, c.Position(), checks[0].Position())
			}
		}
	}
}
