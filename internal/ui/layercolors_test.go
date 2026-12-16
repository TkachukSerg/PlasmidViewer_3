package ui

// Tests for the per-layer display colours (Settings → «Слои»): the
// deterministic defaults (unique, opaque, collision-resolved, never
// map-order dependent), the controller state (SetAnnGroupColor, version,
// notify, reset on record replacement, isolation between records), the
// colour square popup (open/dismiss, recolor across all views with cache
// invalidation, selection and viewport preserved) and the persistence of
// the colours across visibility, tab and zoom changes.

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// layerColorRecord is a small record whose groups carry distinct opaque
// imported colours, including the site group: the CDS group has two
// features with different colours, so the default must come from the first
// one in record order and the second feature must repaint with the group
// colour too.
func layerColorRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "слои-цвета",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "site1", Name: "Сайт один", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0x00, G: 0x78, B: 0xC8, A: 255}},
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 600, End: 1600}},
				Color:     color.RGBA{R: 0x5A, G: 0x5A, B: 0xA0, A: 255}},
			{ID: "cds2", Name: "CDS два", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 1500, End: 2600}},
				Color:     color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}},
			{ID: "reg1", Name: "Регуляторный", Type: "regulatory", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 3000, End: 3600}},
				Color:     color.RGBA{R: 0xA0, G: 0x3C, B: 0x3C, A: 255}},
		},
	}
}

// countNearTol counts the pixels within tol per channel of target — the
// software painter antialiases band edges, so exact matches would miss the
// solid interiors only by accident. The driver capture is NRGBA.
func countNearTol(img image.Image, target color.RGBA, tol uint8) int {
	var n int
	switch rgba := img.(type) {
	case *image.RGBA:
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := rgba.RGBAAt(x, y)
				if diff(c.R, target.R) <= tol && diff(c.G, target.G) <= tol && diff(c.B, target.B) <= tol {
					n++
				}
			}
		}
	case *image.NRGBA:
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := rgba.NRGBAAt(x, y)
				if diff(c.R, target.R) <= tol && diff(c.G, target.G) <= tol && diff(c.B, target.B) <= tol {
					n++
				}
			}
		}
	default:
		return -1
	}
	return n
}

func diff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// TestLayerDefaultColorsUniqueDeterministicAndPreferred covers the
// deterministic defaults: opaque, unique by RGB even when there are more
// groups than the base palette, identical across controllers of the same
// record (never map-order dependent), preferring the group's first opaque
// imported colour and resolving a shared preferred colour deterministically.
func TestLayerDefaultColorsUniqueDeterministicAndPreferred(t *testing.T) {
	// 25 uncoloured groups: more than the 12 presets, so the collision
	// fallback must generate distinct colours beyond the palette.
	rec := manyTypesRecord()
	c1, c2 := NewController(rec), NewController(rec)
	groups := c1.AnnGroups()
	if len(groups) != 25 {
		t.Fatalf("fixture must carry 25 groups, got %d", len(groups))
	}
	seen := map[layerColorKey]bool{}
	for _, g := range groups {
		col, ok := opaqueLayerColor(c1.AnnGroupColor(g.Key))
		if !ok {
			t.Fatalf("group %q default %v is not opaque", g.Key, col)
		}
		if seen[layerColorKeyOf(col)] {
			t.Fatalf("groups share the default colour %v: the defaults must be unique by RGB", col)
		}
		seen[layerColorKeyOf(col)] = true
		// Deterministic: a second controller of the same record agrees,
		// and repeated reads are stable — no map iteration order involved.
		if c2.AnnGroupColor(g.Key) != col {
			t.Fatalf("group %q default differs between controllers: %v vs %v", g.Key, col, c2.AnnGroupColor(g.Key))
		}
		if c1.AnnGroupColor(g.Key) != col || c1.AnnGroupColor(g.Key) != col {
			t.Fatalf("group %q default is not stable across reads", g.Key)
		}
	}

	// The group's first opaque imported colour is preferred; a later
	// feature of the same group does not override it.
	cds1 := color.RGBA{R: 0x5A, G: 0x5A, B: 0xA0, A: 255}
	cds2 := color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}
	site := color.RGBA{R: 0x00, G: 0x78, B: 0xC8, A: 255}
	reg := color.RGBA{R: 0xA0, G: 0x3C, B: 0x3C, A: 255}
	ctrl := NewController(layerColorRecord())
	for key, want := range map[string]color.RGBA{
		AnnSiteGroupKey: site,
		"CDS":           cds1,
		"regulatory":    reg,
	} {
		if got := ctrl.AnnGroupColor(key); got != want {
			t.Fatalf("group %q default %v, want the first imported colour %v", key, got, want)
		}
	}
	if got := ctrl.AnnGroupColor("CDS"); got == cds2 {
		t.Fatal("the second feature of a group must not override the group default")
	}
	// The record itself is never mutated by the colour state.
	for _, f := range ctrl.Record().Features {
		if f.ID == "cds1" && f.Color != cds1 {
			t.Fatalf("cds1 colour mutated to %v", f.Color)
		}
	}

	// Two groups sharing one imported colour: the first keeps it, the
	// second gets a distinct generated colour — deterministically.
	shared := color.RGBA{R: 11, G: 22, B: 33, A: 255}
	collide := &dnadata.Record{
		Name:     "слои-коллизия",
		Sequence: demo.PlaceholderSequence(500),
		Topology: dnadata.TopologyLinear,
		Features: []dnadata.Feature{
			{ID: "a", Name: "A", Type: "aaa", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 10, End: 20}}, Color: shared},
			{ID: "b", Name: "B", Type: "bbb", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 30, End: 40}}, Color: shared},
		},
	}
	cc := NewController(collide)
	ca, cb := cc.AnnGroupColor("aaa"), cc.AnnGroupColor("bbb")
	if ca != shared {
		t.Fatalf("first group lost its preferred colour: %v", ca)
	}
	if cb == ca || cb.A != 255 {
		t.Fatalf("colliding group must get a distinct opaque colour, got %v", cb)
	}
}

// TestSetAnnGroupColorStateVersionNotifyAndReset covers the controller
// state: the colour change, the version bump for the layout caches, the
// notification, the no-ops (unknown group, unchanged colour), the opaque
// contract, the reset on record replacement and the isolation between two
// controllers (no package-global mutable state).
func TestSetAnnGroupColorStateVersionNotifyAndReset(t *testing.T) {
	ctrl := NewController(layerColorRecord())
	notified := 0
	ctrl.OnChange(func() { notified++ })
	v0 := ctrl.AnnColorVersion()
	newCol := color.RGBA{R: 198, G: 40, B: 40, A: 255}

	ctrl.SetAnnGroupColor("CDS", newCol)
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("CDS colour %v, want %v", got, newCol)
	}
	if ctrl.AnnColorVersion() <= v0 {
		t.Fatalf("recolour must bump AnnColorVersion: %d -> %d", v0, ctrl.AnnColorVersion())
	}
	if notified != 1 {
		t.Fatalf("recolour must notify once, got %d", notified)
	}
	// Other groups are untouched.
	if got := ctrl.AnnGroupColor("regulatory"); got != (color.RGBA{R: 0xA0, G: 0x3C, B: 0x3C, A: 255}) {
		t.Fatalf("recolouring CDS must not touch other groups, regulatory is %v", got)
	}

	// Unchanged colour and unknown groups: no state change, no notify.
	v1 := ctrl.AnnColorVersion()
	ctrl.SetAnnGroupColor("CDS", newCol)
	ctrl.SetAnnGroupColor("нет-такой-группы", color.RGBA{R: 1, G: 2, B: 3, A: 255})
	if ctrl.AnnColorVersion() != v1 || notified != 1 {
		t.Fatalf("no-op recolour bumped state: ver %d, notified %d", ctrl.AnnColorVersion(), notified)
	}

	// The opaque contract: a partially transparent request lands opaque.
	translucent := color.RGBA{R: 10, G: 20, B: 30, A: 100}
	ctrl.SetAnnGroupColor("CDS", translucent)
	if got := ctrl.AnnGroupColor("CDS"); got.A != 255 || got.R != 10 {
		t.Fatalf("layer colours must be opaque, got %v", got)
	}

	// The projection used by the layouts reports the group colour.
	f := ctrl.Record().Features[1] // cds1
	if col, ok := ctrl.AnnLayerColor(f); !ok || col != ctrl.AnnGroupColor("CDS") {
		t.Fatalf("AnnLayerColor(%s) = %v,%v, want the CDS group colour", f.ID, col, ok)
	}

	// Record replacement resets the colours to the defaults, like the
	// visibility does.
	rec2 := demo.Record()
	ctrl.SetRecordWithInfo(rec2, RecordInfo{Format: FormatDemo})
	if ctrl.AnnColorVersion() <= v1 {
		t.Fatal("record replacement must bump AnnColorVersion")
	}
	fresh := NewController(rec2)
	for _, g := range ctrl.AnnGroups() {
		if got, want := ctrl.AnnGroupColor(g.Key), fresh.AnnGroupColor(g.Key); got != want {
			t.Fatalf("group %q colour after replacement %v, want the fresh default %v", g.Key, got, want)
		}
	}

	// Isolation: recolouring one controller leaves another record's
	// controller untouched — the state lives in the controller, not in
	// package globals.
	iso := NewController(layerColorRecord())
	other := NewController(layerColorRecord())
	iso.SetAnnGroupColor("CDS", newCol)
	if other.AnnGroupColor("CDS") == newCol {
		t.Fatal("layer colours must not leak between controllers")
	}
}

// TestLayerColorSquarePopupAndRecolorAllViews drives the colour square and
// its popup through the test driver at the 800×600 acceptance size: the
// square never toggles the visibility, picking a preset recolours the ring,
// the linear map and the details bands at once (raster and detail-band
// caches invalidating), the selection, the map viewport and the record stay
// untouched, and the dismissal rules behave predictably.
func TestLayerColorSquarePopupAndRecolorAllViews(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, layerColorRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	cdsCol := color.RGBA{R: 0x5A, G: 0x5A, B: 0xA0, A: 255}
	cds2Col := color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}
	newCol := layerPresetColors[0]

	// Baseline: the ring paints the CDS group in its imported colour.
	ring := mapImage(ctl.Map)
	if n := countNearTol(ring, cdsCol, 16); n == 0 {
		t.Fatal("baseline ring shows no CDS band")
	}

	// The selection and the viewport are the state a recolor must keep.
	ctrl.Select("cds1")
	w.Canvas().Capture()
	view := ctrl.View()

	// Tapping the square opens the popup and never toggles the visibility.
	square := ctl.AnnLayers.ColorButton("CDS")
	if square == nil {
		t.Fatal("the CDS group must have a colour square")
	}
	test.Tap(square)
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != "CDS" {
		t.Fatalf("tapping the square must open the CDS popup (visible=%v key=%q)",
			ctl.AnnLayers.PaletteVisible(), ctl.AnnLayers.PaletteKey())
	}
	if !ctrl.AnnGroupVisible("CDS") || !ctl.AnnLayers.Check("CDS").Checked {
		t.Fatal("tapping the colour square must not toggle the group visibility")
	}
	if txt := ctl.AnnLayers.PaletteNowText(); !strings.Contains(txt, formatLayerColor(cdsCol)) {
		t.Fatalf("popup current-colour label %q must show %s", txt, formatLayerColor(cdsCol))
	}

	// Picking a preset recolours the group: the popup closes, the square
	// updates and every view repaints in the new colour.
	v0 := ctrl.AnnColorVersion()
	btn := ctl.AnnLayers.PaletteButtonByColor(newCol)
	if btn == nil {
		t.Fatal("the popup must offer the preset colour")
	}
	test.Tap(btn)
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("picking a colour must dismiss the popup")
	}
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("CDS colour %v, want the picked %v", got, newCol)
	}
	if ctrl.AnnColorVersion() <= v0 {
		t.Fatal("recolour must bump AnnColorVersion")
	}
	if name := square.AccessibilityLabel(); !strings.Contains(name, formatLayerColor(newCol)) {
		t.Fatalf("square label %q must carry the new colour", name)
	}
	if !strings.Contains(ctl.AnnLayers.Check("CDS").Text, "CDS") {
		t.Fatal("the toggle label must be untouched by a recolour")
	}

	// Ring and linear: the new colour paints, both old CDS colours are
	// gone — the cached raster/layout must have invalidated.
	ctrl.SetMode(ModeRing)
	w.Canvas().Capture()
	ring = mapImage(ctl.Map)
	if n := countNearTol(ring, newCol, 16); n == 0 {
		t.Fatal("ring does not repaint the CDS group in the new colour")
	}
	if n := countNearTol(ring, cdsCol, 8); n != 0 {
		t.Fatalf("ring keeps %d px of the old CDS colour: the cache did not invalidate", n)
	}
	if n := countNearTol(ring, cds2Col, 8); n != 0 {
		t.Fatalf("ring keeps %d px of the second CDS feature's old colour", n)
	}
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	lin := mapImage(ctl.Map)
	if n := countNearTol(lin, newCol, 16); n == 0 {
		t.Fatal("linear map does not repaint the CDS group in the new colour")
	}
	if n := countNearTol(lin, cdsCol, 8); n != 0 {
		t.Fatalf("linear map keeps %d px of the old CDS colour", n)
	}

	// Details panel: the bands repaint too (whole-window capture; the
	// ring is gone in line mode and the old colours belong to no surface).
	cap := w.Canvas().Capture()
	if n := countNearTol(cap, newCol, 16); n == 0 {
		t.Fatal("details panel does not repaint the CDS bands in the new colour")
	}
	if n := countNearTol(cap, cdsCol, 8); n != 0 {
		t.Fatalf("details keep %d px of the old CDS colour: the band cache did not invalidate", n)
	}

	// Selection, viewport and record state survive the recolor.
	ctrl.SetMode(ModeRing)
	w.Canvas().Capture()
	if ctrl.Selected() != "cds1" {
		t.Fatalf("selection changed to %q by a recolour", ctrl.Selected())
	}
	if ctrl.View() != view {
		t.Fatalf("map viewport changed by a recolour: %v -> %v", view, ctrl.View())
	}
	if len(ctrl.Record().Features) != 4 || ctrl.Record().Features[1].Color != cds1RecordColor() {
		t.Fatal("the record must stay untouched by a recolour")
	}

	// Dismissal rules: tapping the same square again opens and closes the
	// popup without changing the colour; tapping another square moves the
	// popup to that group.
	test.Tap(square)
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != "CDS" {
		t.Fatal("tapping the square again must reopen the popup for CDS")
	}
	test.Tap(square)
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("tapping the same square again must dismiss the popup")
	}
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("open/dismiss without choosing changed the colour to %v", got)
	}
	geneSquare := ctl.AnnLayers.ColorButton("regulatory")
	test.Tap(geneSquare)
	if ctl.AnnLayers.PaletteKey() != "regulatory" {
		t.Fatalf("tapping another square must move the popup to %q, got %q",
			"regulatory", ctl.AnnLayers.PaletteKey())
	}
	test.Tap(geneSquare) // dismiss
	if got := ctrl.AnnGroupColor("regulatory"); got != (color.RGBA{R: 0xA0, G: 0x3C, B: 0x3C, A: 255}) {
		t.Fatalf("opening and dismissing another group's popup changed its colour to %v", got)
	}
}

func cds1RecordColor() color.RGBA {
	return color.RGBA{R: 0x5A, G: 0x5A, B: 0xA0, A: 255}
}

// TestLayerColorPersistsAcrossVisibilityTabsZoomAndResetsOnRecord covers
// the session/current-record scope: a recolour survives visibility
// toggles, tab switches, sequence zoom and window resizes, and a record
// replacement resets every group to the deterministic defaults like the
// visibility does.
func TestLayerColorPersistsAcrossVisibilityTabsZoomAndResetsOnRecord(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, layerColorRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	newCol := color.RGBA{R: 0, G: 172, B: 193, A: 255} // the cyan preset
	ctrl.SetAnnGroupColor("CDS", newCol)

	// Visibility toggles keep the colour.
	test.Tap(ctl.AnnLayers.Check("CDS"))
	test.Tap(ctl.AnnLayers.Check("CDS"))
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("visibility toggles changed the colour to %v", got)
	}

	// Tab switches keep the colour (the tabs keep their state).
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("tab switches changed the colour to %v", got)
	}

	// Sequence zoom and window resize keep the colour.
	ctrl.SetSeqScalePct(SeqScaleMax)
	w.Resize(fyne.NewSize(1000, 700))
	w.Canvas().Capture()
	if got := ctrl.AnnGroupColor("CDS"); got != newCol {
		t.Fatalf("zoom/resize changed the colour to %v", got)
	}

	// The square still shows the recoloured colour after all that.
	if name := ctl.AnnLayers.ColorButton("CDS").AccessibilityLabel(); !strings.Contains(name, formatLayerColor(newCol)) {
		t.Fatalf("square label %q no longer carries the recolour", name)
	}

	// A record replacement resets the colours to the new record's
	// defaults: the recolour was session state of the old record.
	rec2 := layerColorRecord()
	ctrl.SetRecordWithInfo(rec2, RecordInfo{Format: FormatGenBank})
	fresh := NewController(rec2)
	for _, g := range ctrl.AnnGroups() {
		if got, want := ctrl.AnnGroupColor(g.Key), fresh.AnnGroupColor(g.Key); got != want {
			t.Fatalf("group %q colour after replacement %v, want the fresh default %v", g.Key, got, want)
		}
	}
	if name := ctl.AnnLayers.ColorButton("CDS").AccessibilityLabel(); !strings.Contains(name, formatLayerColor(fresh.AnnGroupColor("CDS"))) {
		t.Fatalf("square label %q not reset to the fresh default", name)
	}
}

// TestLayerColorSiteGroupRecolorsMarks covers the imported site layer: its
// group gets its own default colour, and recolouring the site group
// repaints the diamond marks on the ring — the actual site marks, not only
// the generic bands.
func TestLayerColorSiteGroupRecolorsMarks(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, layerColorRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	siteCol := color.RGBA{R: 0x00, G: 0x78, B: 0xC8, A: 255}
	if n := countNearTol(mapImage(ctl.Map), siteCol, 16); n == 0 {
		t.Fatal("baseline ring shows no site mark in the group colour")
	}

	newCol := layerPresetColors[9] // magenta
	ctrl.SetAnnGroupColor(AnnSiteGroupKey, newCol)
	w.Canvas().Capture()
	ring := mapImage(ctl.Map)
	if n := countNearTol(ring, newCol, 16); n == 0 {
		t.Fatal("site marks do not repaint in the new group colour")
	}
	if n := countNearTol(ring, siteCol, 8); n != 0 {
		t.Fatalf("ring keeps %d px of the old site colour", n)
	}

	// The popup offers the site group under its own label.
	test.Tap(ctl.AnnLayers.ColorButton(AnnSiteGroupKey))
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != AnnSiteGroupKey {
		t.Fatal("the site group must have its own colour square popup")
	}
	title := ctl.AnnLayers.paletteTitle.Text
	if !strings.Contains(title, LanguageRussian.Text(TextAnnSiteGroup)) {
		t.Fatalf("popup title %q must name the site group", title)
	}
}

// TestLayerColorNoGroupsNoSquares checks the empty record: no groups, no
// squares, and a stale popup never outlives the record that carried it.
func TestLayerColorNoGroupsNoSquares(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "слои-пусто",
		Sequence: demo.PlaceholderSequence(100),
		Topology: dnadata.TopologyLinear,
	}
	w, ctrl, ctl := newTabsWindow(t, rec, fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	if ctl.AnnLayers.ColorButton("CDS") != nil {
		t.Fatal("a record without annotations must not offer colour squares")
	}
	if len(ctl.AnnLayers.squares) != 0 || len(ctl.AnnLayers.cells) != 0 {
		t.Fatal("no squares or cells may exist without groups")
	}

	// Open a popup on a record with groups, then replace the record with
	// an empty one: the popup must close, not recolour nothing.
	ctrl.SetRecordWithInfo(layerColorRecord(), RecordInfo{Format: FormatGenBank})
	w.Canvas().Capture()
	test.Tap(ctl.AnnLayers.ColorButton("CDS"))
	if !ctl.AnnLayers.PaletteVisible() {
		t.Fatal("the popup must open for a record with groups")
	}
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatFASTA})
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("record replacement must dismiss the colour popup")
	}
	if fmt.Sprint(ctl.AnnLayers.PaletteKey()) != "" {
		t.Fatalf("popup key must be empty after replacement, got %q", ctl.AnnLayers.PaletteKey())
	}
}

// TestLayerColorSquarePopupByPositionedClicks drives the «Слои» colour
// squares the way a real mouse does: through canvas hit testing at
// absolute positions (test.TapCanvas), because test.Tap calls the widget
// directly and bypasses the object-tree walks the driver hit tests with —
// the walk that once hid the whole popup from the mouse. It pins the
// routing contract: a positioned click on a square opens the popup, the
// same positioned click closes it again, a positioned click on a preset
// swatch recolours and closes, a positioned click on the toggle flips the
// visibility without touching the popup, a click outside the popup
// dismisses it, and at 800×600 the first row of squares and the whole
// popup stay reachable without scrolling.
func TestLayerColorSquarePopupByPositionedClicks(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, layerColorRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	tapAt := func(o fyne.CanvasObject, fx, fy float32) {
		t.Helper()
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
		pos.X += o.Size().Width * fx
		pos.Y += o.Size().Height * fy
		test.TapCanvas(w.Canvas(), pos)
	}
	drv := fyne.CurrentApp().Driver()

	// At 800×600 the first row is reachable without scrolling: the capped
	// list shows the whole cell content and the CDS square sits inside the
	// list viewport.
	if h := ctl.AnnLayers.box.Size().Height; h > ctl.AnnLayers.listScroll.Size().Height {
		t.Fatalf("list content %v is taller than the viewport %v: the first row would need scrolling", h, ctl.AnnLayers.listScroll.Size().Height)
	}
	square := ctl.AnnLayers.ColorButton("CDS")
	if square == nil {
		t.Fatal("the CDS group must have a colour square")
	}
	sqAbs := drv.AbsolutePositionForObject(square)
	scrollAbs := drv.AbsolutePositionForObject(ctl.AnnLayers.listScroll)
	if sqAbs.Y < scrollAbs.Y || sqAbs.Y+square.Size().Height > scrollAbs.Y+ctl.AnnLayers.listScroll.Size().Height {
		t.Fatalf("the CDS square at %v is outside the list viewport at %v", sqAbs, scrollAbs)
	}

	// The square renders a rounded filled surface, not a tiny icon: the
	// renderer's first object is the coloured rectangle, its fill covers
	// the whole hit target — the same bounds as the adjacent «Элементы»
	// frame (pinned by TestLayerColorSwatchFillMatchesEntriesFrame) —
	// and its corners are rounded.
	objs := test.WidgetRenderer(square).Objects()
	if len(objs) == 0 {
		t.Fatal("the square renders no objects")
	}
	fill, ok := objs[0].(*canvas.Rectangle)
	if !ok {
		t.Fatalf("the square renderer's first object is %T, want the filled rectangle", objs[0])
	}
	if fill.CornerRadius <= 0 {
		t.Fatalf("the square fill is not rounded (radius %v)", fill.CornerRadius)
	}
	if fill.Position() != (fyne.Position{}) || fill.Size() != square.Size() {
		t.Fatalf("square fill %v at %v, want it to cover the whole %v hit target", fill.Size(), fill.Position(), square.Size())
	}

	// A positioned click on the square opens the popup without touching
	// the visibility; the same positioned click closes it again.
	tapAt(square, 0.5, 0.5)
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != "CDS" {
		t.Fatalf("positioned click on the square must open the CDS popup (visible=%v key=%q)",
			ctl.AnnLayers.PaletteVisible(), ctl.AnnLayers.PaletteKey())
	}
	if !ctrl.AnnGroupVisible("CDS") || !ctl.AnnLayers.Check("CDS").Checked {
		t.Fatal("a positioned click on the square must not toggle the group visibility")
	}
	tapAt(square, 0.5, 0.5)
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("the same positioned click on the square must close the popup")
	}

	// The popup fits the 800×600 canvas entirely, and a positioned click
	// on a preset swatch recolours and closes it.
	tapAt(square, 0.5, 0.5)
	if !ctl.AnnLayers.PaletteVisible() {
		t.Fatal("the square must reopen the popup")
	}
	pick := layerPresetColors[0]
	if pick == ctrl.AnnGroupColor("CDS") {
		pick = layerPresetColors[1]
	}
	swatch := ctl.AnnLayers.PaletteButtonByColor(pick)
	if swatch == nil {
		t.Fatal("the open popup offers no preset swatch")
	}
	surfSize := ctl.AnnLayers.paletteSurface.Size()
	surfAbs := drv.AbsolutePositionForObject(ctl.AnnLayers.paletteSurface)
	_, canvasSize := w.Canvas().InteractiveArea()
	if surfAbs.X < 0 || surfAbs.Y < 0 || surfAbs.X+surfSize.Width > canvasSize.Width || surfAbs.Y+surfSize.Height > canvasSize.Height {
		t.Fatalf("the popup at %v size %v does not fit the %v canvas", surfAbs, surfSize, canvasSize)
	}
	tapAt(swatch, 0.5, 0.5)
	if got := ctrl.AnnGroupColor("CDS"); got != pick {
		t.Fatalf("positioned click on the swatch recolours CDS to %v, want the picked %v", got, pick)
	}
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("picking a colour by position must dismiss the popup")
	}

	// A positioned click on the toggle flips the visibility and never
	// opens the popup.
	checked := ctl.AnnLayers.Check("CDS").Checked
	tapAt(ctl.AnnLayers.Check("CDS"), 0.2, 0.5)
	if ctl.AnnLayers.Check("CDS").Checked == checked {
		t.Fatal("a positioned click on the toggle must flip the group visibility")
	}
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("a positioned click on the toggle must not open the popup")
	}

	// A click on the overlay background outside the popup dismisses it.
	tapAt(square, 0.5, 0.5)
	if !ctl.AnnLayers.PaletteVisible() {
		t.Fatal("the square must reopen the popup before the outside click")
	}
	outside := fyne.NewPos(surfAbs.X+surfSize.Width/2, surfAbs.Y+surfSize.Height+8)
	if outside.Y+8 > canvasSize.Height {
		outside = fyne.NewPos(surfAbs.X+surfSize.Width+8, surfAbs.Y+surfSize.Height/2)
	}
	test.TapCanvas(w.Canvas(), outside)
	if ctl.AnnLayers.PaletteVisible() {
		t.Fatal("a click outside the popup must dismiss it")
	}
}

// TestLayerColorSwatchFillMatchesEntriesFrame pins the visible geometry of
// the group's colour square next to its «Элементы» button: the square's
// rounded fill covers the whole hit target with the shared corner radius —
// the same bounds as the entries chip's frame — while the popup palette
// swatches keep their fill inset by layerSwatchInset inside their cell, and
// the square's hit target stays layerSquareSide either way.
func TestLayerColorSwatchFillMatchesEntriesFrame(t *testing.T) {
	w, _, ctl := newTabsWindow(t, layerColorRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	firstRect := func(o fyne.CanvasObject) *canvas.Rectangle {
		t.Helper()
		rect, ok := test.WidgetRenderer(o.(fyne.Widget)).Objects()[0].(*canvas.Rectangle)
		if !ok {
			t.Fatalf("%T renders %v as its first object, want a rectangle", o, test.WidgetRenderer(o.(fyne.Widget)).Objects()[0])
		}
		return rect
	}

	square := ctl.AnnLayers.ColorButton("CDS")
	chip := ctl.AnnLayers.EntryButton("CDS")
	if square == nil || chip == nil {
		t.Fatal("the CDS group must have a colour square and an «Элементы» button")
	}
	if square.Size() != (fyne.Size{Width: layerSquareSide, Height: layerSquareSide}) || chip.Size() != square.Size() {
		t.Fatalf("square %v and entries button %v must both be laid out at %v×%v",
			square.Size(), chip.Size(), layerSquareSide, layerSquareSide)
	}

	// The square's fill covers the whole widget exactly like the entries
	// chip's frame: same bounds, same shared corner radius.
	sqFill := firstRect(square)
	chipFrame := firstRect(chip)
	if sqFill.Position() != (fyne.Position{}) || sqFill.Size() != square.Size() {
		t.Fatalf("square fill %v at %v, want it to cover the whole %v widget", sqFill.Size(), sqFill.Position(), square.Size())
	}
	if chipFrame.Position() != (fyne.Position{}) || chipFrame.Size() != chip.Size() {
		t.Fatalf("entries frame %v at %v, want it to cover the whole %v widget", chipFrame.Size(), chipFrame.Position(), chip.Size())
	}
	if sqFill.CornerRadius != layerSwatchRadius || chipFrame.CornerRadius != layerSwatchRadius {
		t.Fatalf("square radius %v and entries frame radius %v, want the shared %v",
			sqFill.CornerRadius, chipFrame.CornerRadius, layerSwatchRadius)
	}

	// The popup swatches keep the inset: their fill stays inside the cell
	// on every side (the renderer is laid out at the fixed grid cell).
	test.Tap(square)
	if !ctl.AnnLayers.PaletteVisible() {
		t.Fatal("tapping the square must open the popup")
	}
	swatch := ctl.AnnLayers.palette[0].btn
	r := test.WidgetRenderer(swatch)
	r.Layout(fyne.NewSize(annPaletteGridCell, annPaletteGridCell))
	palFill := firstRect(swatch)
	wantPos := fyne.Position{X: layerSwatchInset, Y: layerSwatchInset}
	wantSize := fyne.NewSize(annPaletteGridCell-2*layerSwatchInset, annPaletteGridCell-2*layerSwatchInset)
	if palFill.Position() != wantPos || palFill.Size() != wantSize {
		t.Fatalf("palette swatch fill %v at %v, want %v at %v inside the %v cell",
			palFill.Size(), palFill.Position(), wantSize, wantPos, annPaletteGridCell)
	}
	test.Tap(square) // dismiss again, leaving the pane in its closed state
}
