// Command smokeshot renders the demo UI headlessly with the Fyne test
// driver and writes PNG captures for both overview modes at 1280x800 and
// 800x600, plus representative «Настройки» captures (compact scale without
// letters and readable scale) at both sizes and both modes. It also
// exercises the tap path: tapping a feature selects it, tapping empty
// space clears the selection, and the settings controls toggle and change
// the details scale without touching the selection or the map window.
// The annotation-search and coordinate-jump controls (spec §3) are driven
// by checkAnnotationJumpPath: result state, jump validation, the violet
// marker band in both map modes and the reset on record replacement.
// The read-only «О записи» card (spec §5) is driven by
// checkRecordInfoDialog: it appears over the window, keeps the record
// state untouched and fits the small 800x600 acceptance window; a neutral
// mock record additionally drives the imported /translation block (its
// sentinel text is not a sequence).
// The «Слои аннотаций» toggles (spec §6, first slice) are driven by
// checkAnnLayersPath: hiding a group removes its colours from the ring,
// the linear and the details captures at once while the selection, the
// searches and the record counts stay about the record.
// The separate display layer of explicitly already-annotated site features
// (spec §6, sites from the file) is driven by checkSiteLayersPath: the
// «Сайты (из файла)» toggle hides the diamond marks in all views at once,
// the generic groups keep their colours, and records without site types
// get no invented site layer.
// The deterministic pick cycling of overlapping site marks (spec §6) is
// driven by checkSiteOverlapPath: when two site features share one pick
// point, repeated taps cycle through them in record order, the selected
// mark repaints in its own colour on top, and single-candidate marks are
// unaffected.
// The keyboard navigation of the linear overview (post-v0.1.0 milestone)
// is driven by checkKeyboardPath through the test driver only — no X11
// global input: a tap focuses the map through the real focus manager and
// paints the focus indication, «←»/«→» pan by a tenth of the window
// clamped to the record, «+»/«−» zoom about the midpoint, Home fits the
// record, the keys are no-ops on the ring, and typing into the search
// entry never touches the map window.
// The overview↔details marker drag (second slice) is driven by
// checkMarkerDragPath through the test driver only — no X11 global input:
// a drag starting on the rendered teal marker scrolls the details panel in
// coordinate space while the map window stays put, a drag starting above
// the marker strip pans the linear window, and the ring reads drags as
// rotation (never scroll or pan); the leftover events of the cancelled
// gesture stay suppressed.
// The display-only ring rotation is driven by checkRotationPath through the
// test driver only — no X11 global input: at the required 800x600 size the
// «Сбросить поворот» button is reachable, a drag gesture turns the whole
// ring (the capture changes and the controller angle follows), the hit
// model follows the turn (a click at the rotated feature position still
// selects it), and the reset tap restores the canonical view pixel for
// pixel.
//
// The captures and the interaction checks run on the Russian interface,
// selected explicitly (newRussianController): the final phase made
// English the startup default, so the Russian wording below is a chosen
// scenario, not the default. checkEnglishPath additionally drives the
// English startup surface at 800×600 — the opening window, the settings
// navigation and the live language switch — and captures it.
//
// Limits: the test driver paints with the software painter, so captures are
// trustworthy for layout, colors, text and selection state, but they do not
// prove anything about GLFW/GPU rendering or real input devices.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/rencat"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/ui"
)

type shot struct {
	name  string
	w, h  float32
	mode  ui.Mode
	sel   string
	scale int // «Масштаб последовательности» percent (100 = default)
	// query runs the sequence search (spec §7) before the capture; the
	// empty string leaves the search untouched.
	query string
	// openSettings renders the «Настройки» area expanded; the default
	// captures keep it collapsed.
	openSettings bool
}

// newRussianController builds a controller with the Russian interface
// selected explicitly. The captures and the interaction checks below are
// the legacy Russian-wording scenarios (Russian tab captions and control
// labels in the captures and assertions): the final phase made English
// the startup default, so this tool selects Russian instead of relying on
// the default. checkEnglishPath drives the English startup surface and
// the live language switch separately.
func newRussianController(rec *dnadata.Record) *ui.Controller {
	ctrl := ui.NewController(rec)
	ctrl.SetLanguage(ui.LanguageRussian)
	return ctrl
}

func main() {
	dir := "smokeshot"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		fmt.Fprintln(os.Stderr, "font error:", err)
		os.Exit(1)
	}
	shots := []shot{
		{"ring-1280x800", 1280, 800, ui.ModeRing, "", 100, "", false},
		{"ring-1280x800-selected-C", 1280, 800, ui.ModeRing, "C", 100, "", false},
		{"line-1280x800-selected-C", 1280, 800, ui.ModeLine, "C", 100, "", false},
		{"ring-800x600", 800, 600, ui.ModeRing, "", 100, "", false},
		{"line-800x600-selected-B", 800, 600, ui.ModeLine, "B", 100, "", false},
		{"settings-compact-ring-1280x800", 1280, 800, ui.ModeRing, "C", 20, "", false},
		{"settings-readable-line-1280x800", 1280, 800, ui.ModeLine, "C", 250, "", false},
		{"settings-compact-line-800x600", 800, 600, ui.ModeLine, "B", 20, "", false},
		{"settings-readable-ring-800x600", 800, 600, ui.ModeRing, "B", 250, "", false},
		{"settings-open-ring-800x600", 800, 600, ui.ModeRing, "B", 100, "", true},
		// Search captures (spec §7): settings open, query submitted, first
		// match current — ring bands and linear bands plus panel outlines.
		{"search-ring-1280x800", 1280, 800, ui.ModeRing, "C", 100, "ACCCG", true},
		{"search-line-1280x800", 1280, 800, ui.ModeLine, "C", 100, "ACCCG", true},
	}
	failed := false
	for _, s := range shots {
		ctrl := newRussianController(demo.Record())
		ctrl.SetMode(s.mode)
		ctrl.Select(s.sel)
		ctrl.SetSeqScalePct(s.scale)
		w := test.NewApp().NewWindow("smoke")
		content, ctl := ui.NewContentControls(ctrl, faces)
		if s.openSettings {
			ctl.Settings.Open(0)
		}
		if s.query != "" {
			// Submit through the real controls: select the tab hosting the
			// search first so the capture shows the search pane, then drive
			// the entry text plus the «Найти» button, exactly like a user.
			ctl.SettingsTabs.SelectTab(ui.SettingsTabSearch)
			ctl.SearchEntry.SetText(s.query)
			test.Tap(ctl.SearchFind)
		}
		w.SetContent(content)
		w.Resize(fyne.NewSize(s.w, s.h))
		w.Show()
		// The first paint lets the details panel publish its visible range;
		// the second shows the steady state, so the linear frames carry the
		// overview↔details marker like the running window does after one
		// frame (the publish refreshes the map, it never paints synchronously).
		w.Canvas().Capture()
		img := w.Canvas().Capture()
		path := dir + "/" + s.name + ".png"
		f, err := os.Create(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := png.Encode(f, img); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		f.Close()
		fmt.Printf("wrote %s %v\n", path, img.Bounds())
	}
	if !checkTapPath(faces) {
		failed = true
	}
	if !checkSettingsPath(faces) {
		failed = true
	}
	if !checkEnglishPath(faces, dir) {
		failed = true
	}
	if !checkSearchPath(faces) {
		failed = true
	}
	if !checkAnnotationJumpPath(faces) {
		failed = true
	}
	if !checkRecordInfoDialog(faces, dir) {
		failed = true
	}
	if !checkAnnLayersPath(faces, dir) {
		failed = true
	}
	if !checkLayerColorsPath(faces, dir) {
		failed = true
	}
	if !checkSiteLayersPath(faces, dir) {
		failed = true
	}
	if !checkRestrictionPath(faces, dir) {
		failed = true
	}
	if !checkSiteOverlapPath(faces, dir) {
		failed = true
	}
	if !checkProteinTrackPath(faces, dir) {
		failed = true
	}
	if !checkKeyboardPath(faces, dir) {
		failed = true
	}
	if !checkMarkerDragPath(faces, dir) {
		failed = true
	}
	if !checkRotationPath(faces, dir) {
		failed = true
	}
	if failed {
		os.Exit(1)
	}
}

// writePNG writes a capture to path; I/O errors exit like the shot loop.
func writePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		f.Close()
		os.Exit(1)
	}
	f.Close()
	fmt.Printf("wrote %s %v\n", path, img.Bounds())
}

// checkAnnLayersPath drives the «Слои аннотаций» toggles (spec §6, first
// slice) through the test driver on a neutral two-group record: hiding a
// group removes its colour from the ring capture, the linear capture and
// the details bands at once, the selection survives as «выбор сохранён,
// но скрыт», the sequence search keeps painting its bands and the record
// counts stay untouched, re-enabling restores everything, record
// replacement resets the toggles and an unannotated record reports the
// absence of data instead of toggles. It writes the layers captures next
// to the other shots.
//
// The pixel proofs count colours over the whole capture: the fixture
// colours {190,30,30} (CDS) and {30,90,190} (gene) belong to no other
// surface, the bands are antialiased by the software painter, hence the
// tolerance.
func checkAnnLayersPath(faces *maprender.Faces, dir string) bool {
	cdsColor := color.RGBA{R: 190, G: 30, B: 30, A: 255}
	geneColor := color.RGBA{R: 30, G: 90, B: 190, A: 255}
	mapCurrent := color.RGBA{R: 235, G: 95, B: 20}
	rec := &dnadata.Record{
		Name:     "Слои-фикстура",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}, Color: cdsColor},
			{ID: "gene1", Name: "Ген один", Type: "gene", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}}, Color: geneColor},
		},
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
	ctrl.SetMode(ui.ModeRing)
	ctrl.Select("cds1")
	w := test.NewApp().NewWindow("layers")
	content, ctl := ui.NewContentControls(ctrl, faces)
	// The area is opened before the first layout, the pattern the settings
	// shots use: opening an accordion after the tree is laid out leaves
	// Fyne's accordion box at its collapsed size in the headless driver
	// (the tab pane then overflows onto the map), so the toggles need
	// a settled layout to be captured honestly.
	ctl.Settings.Open(0)
	// The layer toggles live on the «Слои» tab: select it so the captures
	// show the toggles themselves, not only the default «Вид» pane.
	ctl.SettingsTabs.SelectTab(ui.SettingsTabLayers)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout
	img := w.Canvas().Capture()
	// The colour squares live in the settings pane and keep showing their
	// group colour even while the group is hidden — that is their job: the
	// colour is the group's identity, the toggle its visibility. The map
	// and details evidence therefore counts below the pane.
	minY := paneBottomY(ctl.Settings)

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("ANNLAYERS FAIL: "+format, args...)
		ok = false
	}

	// Groups come from the record's own imported types, sorted and counted.
	groups := ctrl.AnnGroups()
	if len(groups) != 2 || groups[0].Key != "CDS" || groups[0].Count != 1 ||
		groups[1].Key != "gene" || groups[1].Count != 1 {
		fail("groups %v, want CDS(1) and gene(1)", groups)
	}
	if n := countNearBelow(img, cdsColor, 16, minY); n == 0 {
		fail("baseline ring capture shows no CDS band")
	} else if n2 := countNearBelow(img, geneColor, 16, minY); n2 == 0 {
		fail("baseline ring capture shows no gene band")
	} else {
		fmt.Printf("ANNLAYERS OK: ring baseline shows both groups (%d/%d px)\n", n, n2)
	}

	// Hide the CDS group through the settings toggle (the area is already
	// open from the settled first layout above).
	check := ctl.AnnLayers.Check("CDS")
	if check == nil {
		fail("the settings area offers no CDS toggle")
		return ok
	}
	test.Tap(check)
	if ctrl.AnnGroupVisible("CDS") {
		fail("tapping the toggle did not hide the CDS group")
	}
	if ctrl.Selected() != "cds1" {
		fail("hiding the group lost the selection: %q", ctrl.Selected())
	}
	if !ctrl.SelectedHidden() {
		fail("SelectedHidden does not report the hidden selection")
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, cdsColor, 16, minY); n != 0 {
		fail("ring capture kept %d hidden-CDS pixels", n)
	} else if n2 := countNearBelow(img, geneColor, 16, minY); n2 == 0 {
		fail("ring capture lost the visible gene group")
	} else {
		fmt.Printf("ANNLAYERS OK: ring capture hides the CDS group (%d px), gene keeps %d px\n", n, n2)
	}
	writePNG(dir+"/layers-ring-1280x800.png", img)

	// Linear: the same group is gone from the arrows and the panel bands.
	ctrl.SetMode(ui.ModeLine)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, cdsColor, 16, minY); n != 0 {
		fail("linear capture kept %d hidden-CDS pixels", n)
	} else if n2 := countNearBelow(img, geneColor, 16, minY); n2 == 0 {
		fail("linear capture lost the visible gene group")
	} else {
		fmt.Printf("ANNLAYERS OK: linear capture hides the CDS group, gene keeps %d px\n", n2)
	}
	writePNG(dir+"/layers-line-1280x800.png", img)

	// Independence: the sequence search keeps painting its current-match
	// band with a group hidden, the annotation search still matches the
	// hidden feature and the «О записи» count stays about the record.
	if err := ctrl.RunSearch(rec.Sequence[500:505]); err != nil {
		fail("sequence search with a hidden group: %v", err)
	} else if len(ctrl.SearchMatches()) == 0 {
		fail("sequence search found no match with a hidden group")
	} else {
		img = w.Canvas().Capture()
		if n := countNear(img, mapCurrent, 16); n == 0 {
			fail("linear capture shows no search band with a hidden group")
		} else {
			fmt.Printf("ANNLAYERS OK: search band painted with a hidden group (%d px)\n", n)
		}
	}
	ctrl.RunAnnotationSearch("CDS")
	if len(ctrl.AnnotationResults()) != 1 {
		fail("annotation search with a hidden group: %d results, want 1", len(ctrl.AnnotationResults()))
	}

	// Re-enabling restores the hidden group and the selection highlight.
	test.Tap(check)
	if !ctrl.AnnGroupVisible("CDS") {
		fail("tapping the toggle again did not show the CDS group")
	}
	if ctrl.SelectedHidden() {
		fail("SelectedHidden stays true after re-enabling")
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, cdsColor, 16, minY); n == 0 {
		fail("re-enabling did not restore the CDS band")
	} else {
		fmt.Printf("ANNLAYERS OK: re-enabling restores the CDS group (%d px)\n", n)
	}

	// 800×600 with the settings open: the toggles fit the capped viewport
	// and the map keeps a usable height.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	if h := ctl.Map.Size().Height; h < 150 {
		fail("map height %v with the settings open at 800x600 is too small", h)
	}
	writePNG(dir+"/layers-settings-800x600.png", w.Canvas().Capture())

	// Record replacement resets the toggles to all-visible for the new
	// record's groups.
	demoRec := demo.Record()
	ctrl.SetRecordWithInfo(demoRec, ui.RecordInfo{Format: ui.FormatDemo})
	w.Canvas().Capture()
	if ctl.AnnLayers.Check("CDS") != nil {
		fail("the stale CDS toggle survived record replacement")
	}
	if c := ctl.AnnLayers.Check(""); c == nil {
		fail("record replacement offers no «без типа» toggle for the demo record")
	} else if !c.Checked || !ctrl.AnnGroupVisible("") {
		fail("the new record's group does not default to visible")
	} else {
		fmt.Println("ANNLAYERS OK: record replacement resets the toggles")
	}

	// An unannotated record reports the absence of data instead of
	// toggles — never confused with a hidden layer.
	empty := &dnadata.Record{
		Name:     "fasta-bez-annnotaciy",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyLinear,
	}
	ctrl.SetRecordWithInfo(empty, ui.RecordInfo{Format: ui.FormatFASTA})
	w.Canvas().Capture()
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "нет данных") || !strings.Contains(h, "FASTA") {
		fail("unannotated record header %q", h)
	} else if len(ctrl.AnnGroups()) != 0 {
		fail("unannotated record reports groups")
	} else {
		fmt.Printf("ANNLAYERS OK: unannotated record reports: %q\n", h)
	}

	if ok {
		fmt.Println("ANNLAYERS OK: all layer checks passed")
	}
	return ok
}

// checkLayerColorsPath drives the per-layer display colours
// (Settings → «Слои») through the test driver: the colour square under a
// group toggle opens the preset popup, tapping the square never toggles
// the visibility, picking a preset recolours the ring, the linear map and
// the details bands at once (raster and detail-band caches invalidating),
// the site group recolours its diamond marks, the selection and the
// viewport survive the recolor, the popup dismisses predictably, the
// colours persist across visibility and zoom changes, a record
// replacement resets them to the deterministic defaults, and the square
// stays reachable at 800x600. It writes the colour captures next to the
// other shots.
//
// The pixel proofs count colours over the whole capture: the fixture
// colours {190,30,30} (CDS), {30,90,190} (gene) and {20,160,220} (site)
// belong to no other surface, the presets {0,121,107} (teal) and
// {197,71,150} (magenta) are far from all fixture colours, and the bands
// are antialiased by the software painter, hence the tolerance.
func checkLayerColorsPath(faces *maprender.Faces, dir string) bool {
	cdsColor := color.RGBA{R: 190, G: 30, B: 30, A: 255}
	geneColor := color.RGBA{R: 30, G: 90, B: 190, A: 255}
	siteColor := color.RGBA{R: 20, G: 160, B: 220, A: 255}
	// Preset indices 4 (teal) and 9 (magenta) are far from every fixture
	// colour above and from each other, so the pixel proofs stay clean.
	presets := ui.LayerPresetColors()
	teal, magenta := presets[4], presets[9]
	rec := &dnadata.Record{
		Name:     "Слои-цвета-фикстура",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}, Color: cdsColor},
			{ID: "gene1", Name: "Ген один", Type: "gene", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}}, Color: geneColor},
			{ID: "site1", Name: "Сайт один", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 4200, End: 4400}}, Color: siteColor},
		},
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
	ctrl.SetMode(ui.ModeRing)
	ctrl.Select("cds1")
	view := ctrl.View()
	w := test.NewApp().NewWindow("layer-colors")
	content, ctl := ui.NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabLayers)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout
	img := w.Canvas().Capture()

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("LAYERCOLORS FAIL: "+format, args...)
		ok = false
	}

	// The defaults prefer the imported colours: every group paints its own
	// imported colour on the ring, and the square carries that colour.
	if n := countNear(img, cdsColor, 16); n == 0 {
		fail("baseline ring shows no CDS band in the imported colour")
	} else if n2 := countNear(img, geneColor, 16); n2 == 0 {
		fail("baseline ring shows no gene band in the imported colour")
	} else if n3 := countNear(img, siteColor, 16); n3 == 0 {
		fail("baseline ring shows no site mark in the imported colour")
	} else {
		fmt.Printf("LAYERCOLORS OK: defaults keep the imported colours (%d/%d/%d px)\n", n, n2, n3)
	}
	square := ctl.AnnLayers.ColorButton("CDS")
	if square == nil {
		fail("the CDS group has no colour square")
		return ok
	}
	if name := square.AccessibilityLabel(); !strings.Contains(name, "#BE1E1E") {
		fail("square label %q does not carry the CDS default colour", name)
	}

	// Tapping the square opens the popup and never toggles the visibility.
	test.Tap(square)
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != "CDS" {
		fail("tapping the square did not open the CDS popup (visible=%v key=%q)",
			ctl.AnnLayers.PaletteVisible(), ctl.AnnLayers.PaletteKey())
	} else if !ctrl.AnnGroupVisible("CDS") || !ctl.AnnLayers.Check("CDS").Checked {
		fail("tapping the colour square toggled the group visibility")
	} else if txt := ctl.AnnLayers.PaletteNowText(); !strings.Contains(txt, "#BE1E1E") {
		fail("popup current-colour label %q does not show the CDS default", txt)
	} else {
		fmt.Println("LAYERCOLORS OK: the square opens the popup without touching visibility")
	}
	writePNG(dir+"/layers-color-popup-1280x800.png", w.Canvas().Capture())

	// Pick the teal preset: the popup closes, the square updates and every
	// view repaints — ring, linear and details — in the new colour; the
	// gene group keeps its colour (groups are independent).
	v0 := ctrl.AnnColorVersion()
	btn := ctl.AnnLayers.PaletteButtonByColor(teal)
	if btn == nil {
		fail("the popup offers no teal preset swatch")
	} else {
		test.Tap(btn)
		if ctl.AnnLayers.PaletteVisible() {
			fail("picking a colour did not dismiss the popup")
		}
		if got := ctrl.AnnGroupColor("CDS"); got != teal {
			fail("CDS colour %v after picking, want the teal preset", got)
		} else if ctrl.AnnColorVersion() <= v0 {
			fail("recolour did not bump AnnColorVersion")
		} else if name := square.AccessibilityLabel(); !strings.Contains(name, "#00796B") {
			fail("square label %q does not carry the recolour", name)
		} else {
			fmt.Println("LAYERCOLORS OK: picking the teal preset recolours the CDS group")
		}
	}
	img = w.Canvas().Capture()
	if n := countNear(img, teal, 16); n == 0 {
		fail("ring capture shows no recoloured CDS band")
	} else if n2 := countNear(img, cdsColor, 8); n2 != 0 {
		fail("ring capture kept %d px of the old CDS colour: the raster cache did not invalidate", n2)
	} else if n3 := countNear(img, geneColor, 16); n3 == 0 {
		fail("recolouring CDS lost the gene group")
	} else {
		fmt.Printf("LAYERCOLORS OK: ring repaints the CDS group in teal (%d px), gene keeps %d px\n", n, n3)
	}
	writePNG(dir+"/layers-color-ring-1280x800.png", img)

	// Linear mode and the details panel: the same recolour, caches included.
	ctrl.SetMode(ui.ModeLine)
	img = w.Canvas().Capture()
	if n := countNear(img, teal, 16); n == 0 {
		fail("linear capture shows no recoloured CDS band")
	} else if n2 := countNear(img, cdsColor, 8); n2 != 0 {
		fail("linear capture kept %d px of the old CDS colour", n2)
	} else {
		fmt.Printf("LAYERCOLORS OK: linear repaints the CDS group in teal (%d px)\n", n)
	}
	writePNG(dir+"/layers-color-line-1280x800.png", img)

	// Selection, viewport and the record survive the recolor.
	ctrl.SetMode(ui.ModeRing)
	w.Canvas().Capture()
	if ctrl.Selected() != "cds1" {
		fail("recolour changed the selection to %q", ctrl.Selected())
	}
	if ctrl.View() != view {
		fail("recolour changed the map viewport: %v -> %v", view, ctrl.View())
	}
	for _, f := range ctrl.Record().Features {
		if f.ID == "cds1" && f.Color != cdsColor {
			fail("recolour mutated the record: cds1 colour is now %v", f.Color)
		}
	}

	// The site group recolours its diamond marks through its own square.
	siteSquare := ctl.AnnLayers.ColorButton(ui.AnnSiteGroupKey)
	if siteSquare == nil {
		fail("the site group has no colour square")
	} else {
		test.Tap(siteSquare)
		if ctl.AnnLayers.PaletteKey() != ui.AnnSiteGroupKey {
			fail("the site square opened the popup for %q", ctl.AnnLayers.PaletteKey())
		}
		if btn := ctl.AnnLayers.PaletteButtonByColor(magenta); btn == nil {
			fail("the popup offers no magenta preset swatch")
		} else {
			test.Tap(btn)
		}
		img = w.Canvas().Capture()
		if n := countNear(img, magenta, 16); n == 0 {
			fail("ring shows no recoloured site mark")
		} else if n2 := countNear(img, siteColor, 8); n2 != 0 {
			fail("ring kept %d px of the old site colour: the cache did not invalidate", n2)
		} else {
			fmt.Printf("LAYERCOLORS OK: site marks repaint in magenta (%d px)\n", n)
		}
	}

	// Dismissal: tapping the same square again opens and closes the popup
	// without changing any colour.
	test.Tap(square)
	test.Tap(square)
	if ctl.AnnLayers.PaletteVisible() {
		fail("tapping the same square again did not dismiss the popup")
	} else if got := ctrl.AnnGroupColor("CDS"); got != teal {
		fail("open/dismiss without choosing changed the CDS colour to %v", got)
	} else {
		fmt.Println("LAYERCOLORS OK: the popup dismisses on the same square, colour unchanged")
	}

	// Persistence: visibility toggles, tab switches and a zoom change keep
	// the session colours.
	check := ctl.AnnLayers.Check("CDS")
	test.Tap(check)
	test.Tap(check)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabView)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabLayers)
	ctrl.SetSeqScalePct(250)
	w.Canvas().Capture()
	if got := ctrl.AnnGroupColor("CDS"); got != teal {
		fail("visibility/tab/zoom changes altered the CDS colour to %v", got)
	} else {
		fmt.Println("LAYERCOLORS OK: recolour persists across visibility, tabs and zoom")
	}

	// 800x600: the square stays reachable — the popup opens at the small
	// window size too.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	test.Tap(square)
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != "CDS" {
		fail("the colour square is not reachable at 800x600 (visible=%v)", ctl.AnnLayers.PaletteVisible())
	} else {
		fmt.Println("LAYERCOLORS OK: the square opens the popup at 800x600")
	}
	writePNG(dir+"/layers-color-settings-800x600.png", w.Canvas().Capture())
	test.Tap(square) // dismiss

	// Record replacement resets the colours to the new record's defaults,
	// like the visibility does.
	demoRec := demo.Record()
	ctrl.SetRecordWithInfo(demoRec, ui.RecordInfo{Format: ui.FormatDemo})
	w.Canvas().Capture()
	fresh := newRussianController(demoRec)
	if ctl.AnnLayers.PaletteVisible() {
		fail("record replacement left the colour popup open")
	}
	for _, g := range ctrl.AnnGroups() {
		if got, want := ctrl.AnnGroupColor(g.Key), fresh.AnnGroupColor(g.Key); got != want {
			fail("group %q colour after replacement %v, want the fresh default %v", g.Key, got, want)
		}
	}
	if c := ctl.AnnLayers.Check(""); c != nil {
		if square := ctl.AnnLayers.ColorButton(""); square == nil {
			fail("the demo record's «без типа» group has no colour square")
		} else if name := square.AccessibilityLabel(); !strings.Contains(name, fmt.Sprintf("#%02X%02X%02X", fresh.AnnGroupColor("").R, fresh.AnnGroupColor("").G, fresh.AnnGroupColor("").B)) {
			fail("demo square label %q does not carry the fresh default colour", name)
		}
	} else {
		fail("record replacement offers no «без типа» toggle")
	}

	if ok {
		fmt.Println("LAYERCOLORS OK: all layer colour checks passed")
	}
	return ok
}

// checkSiteLayersPath drives the «Сайты (из файла)» toggle (spec §6, sites
// from the file) through the test driver on a neutral fixture of explicit
// GenBank site features: the toggle names the source, hides the diamond
// marks on the ring, the linear map and the details panel at once while the
// generic group keeps its colours, re-enabling restores the marks, the
// small 800x600 window keeps the marks inside the capped settings layout,
// and an unannotated FASTA record gets no invented site layer. It writes
// the site captures next to the other shots.
//
// The pixel proofs count colours over the whole capture: the fixture site
// colour {20,160,220} belongs to no other surface, the marks are
// antialiased by the software painter, hence the tolerance.
func checkSiteLayersPath(faces *maprender.Faces, dir string) bool {
	siteColor := color.RGBA{R: 20, G: 160, B: 220, A: 255}
	cdsColor := color.RGBA{R: 190, G: 30, B: 30, A: 255}
	rec := &dnadata.Record{
		Name:     "Сайты-фикстура",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "site1", Name: "Сайт-фикстура 1", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}}, Color: siteColor},
			{ID: "site2", Name: "Сайт-фикстура 2", Type: "protein_bind", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 4700, End: 5000}, {Start: 0, End: 200}}, Color: siteColor},
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}, Color: cdsColor},
		},
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
	ctrl.SetMode(ui.ModeRing)
	w := test.NewApp().NewWindow("sites")
	content, ctl := ui.NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabLayers)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout
	img := w.Canvas().Capture()
	// Below the settings pane: the site colour square keeps showing the
	// group colour while the layer is hidden, the map evidence must not.
	minY := paneBottomY(ctl.Settings)

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("SITES FAIL: "+format, args...)
		ok = false
	}

	// The site group is the reserved first group and names the source.
	groups := ctrl.AnnGroups()
	if len(groups) == 0 || groups[0].Key != ui.AnnSiteGroupKey ||
		groups[0].Label != "Сайты (из файла)" || groups[0].Count != 2 {
		fail("groups %v, want the site group first with count 2", groups)
	}
	check := ctl.AnnLayers.Check(ui.AnnSiteGroupKey)
	if check == nil {
		fail("the settings area offers no «Сайты (из файла)» toggle")
		return ok
	}
	if !strings.Contains(check.Text, "из файла") {
		fail("toggle label %q must name the source", check.Text)
	}

	// Baseline: the ring capture paints the diamond marks of the site
	// features next to the generic CDS band.
	if n := countNearBelow(img, siteColor, 16, minY); n == 0 {
		fail("baseline ring capture shows no site marks")
	} else if n2 := countNearBelow(img, cdsColor, 16, minY); n2 == 0 {
		fail("baseline ring capture shows no CDS band")
	} else {
		fmt.Printf("SITES OK: ring baseline shows the site marks (%d px) and the CDS band (%d px)\n", n, n2)
	}
	writePNG(dir+"/sites-ring-1280x800.png", img)

	// One switch hides the whole site layer; the generic group keeps its
	// colours (no duplication into generic lanes, no lane shifts).
	test.Tap(check)
	if ctrl.AnnGroupVisible(ui.AnnSiteGroupKey) {
		fail("tapping the toggle did not hide the site layer")
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, siteColor, 16, minY); n != 0 {
		fail("ring capture kept %d hidden site pixels", n)
	} else if n2 := countNearBelow(img, cdsColor, 16, minY); n2 == 0 {
		fail("ring capture lost the visible CDS group with the site layer hidden")
	} else {
		fmt.Printf("SITES OK: ring capture hides the site layer, CDS keeps %d px\n", n2)
	}

	// Linear: the same switch removes the marks from the site row.
	ctrl.SetMode(ui.ModeLine)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, siteColor, 16, minY); n != 0 {
		fail("linear capture kept %d hidden site pixels", n)
	} else if n2 := countNearBelow(img, cdsColor, 16, minY); n2 == 0 {
		fail("linear capture lost the visible CDS group with the site layer hidden")
	} else {
		fmt.Printf("SITES OK: linear capture hides the site layer, CDS keeps %d px\n", n2)
	}
	writePNG(dir+"/sites-line-hidden-1280x800.png", img)

	// Re-enabling restores the marks in both views.
	test.Tap(check)
	if !ctrl.AnnGroupVisible(ui.AnnSiteGroupKey) {
		fail("tapping the toggle again did not show the site layer")
	}
	ctrl.SetMode(ui.ModeRing)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, siteColor, 16, minY); n == 0 {
		fail("re-enabling did not restore the site marks")
	} else {
		fmt.Printf("SITES OK: re-enabling restores the site marks (%d px)\n", n)
	}

	// 800×600 with the settings open: the marks stay inside the capped
	// layout and the map keeps a usable height.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	if h := ctl.Map.Size().Height; h < 150 {
		fail("map height %v with the settings open at 800x600 is too small", h)
	}
	minY = paneBottomY(ctl.Settings)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, siteColor, 16, minY); n == 0 {
		fail("800x600 capture shows no site marks")
	} else {
		fmt.Printf("SITES OK: 800x600 capture shows the site marks (%d px)\n", n)
	}
	writePNG(dir+"/sites-ring-800x600.png", img)

	// An unannotated FASTA record gets no invented site layer: no toggle,
	// explicit «нет данных» header and no site colour anywhere.
	empty := &dnadata.Record{
		Name:     "fasta-bez-saytov",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyLinear,
	}
	ctrl.SetRecordWithInfo(empty, ui.RecordInfo{Format: ui.FormatFASTA})
	ctrl.SetMode(ui.ModeLine)
	w.Canvas().Capture()
	if ctl.AnnLayers.Check(ui.AnnSiteGroupKey) != nil {
		fail("an unannotated record must not offer the site toggle")
	}
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "нет данных") {
		fail("unannotated record header %q must report the absence of data", h)
	}
	img = w.Canvas().Capture()
	if n := countNear(img, siteColor, 16); n != 0 {
		fail("unannotated record invented %d site pixels", n)
	} else {
		fmt.Println("SITES OK: unannotated record shows no site layer")
	}
	writePNG(dir+"/sites-fasta-800x600.png", img)

	if ok {
		fmt.Println("SITES OK: all site-layer checks passed")
	}
	return ok
}

// checkRestrictionPath drives the restriction-enzyme recognition layer
// (spec §8) through the test driver on a fixture carrying one EcoRI site
// and one origin-wrapping NotI site: the bundled catalog loads from the
// repository, the layer starts hidden in every view, «Показать все» paints
// the enzyme marks on the ring, the linear overview and the details bands
// at once, the per-enzyme toggle narrows the set to the remaining enzymes,
// «Скрыть все» clears it again, and replacing the record never leaves stale
// occurrences behind. The generic CDS group keeps its colours throughout,
// proving the dedicated restriction track/row/lane never shifts the
// record-bound geometry. It writes the restriction captures next to the
// other shots.
//
// The pixel proofs count the first palette colour of the catalog order
// (EcoRI's display colour) over the whole capture below the settings pane:
// the colour belongs to no other surface, the marks are antialiased by the
// software painter, hence the tolerance.
func checkRestrictionPath(faces *maprender.Faces, dir string) bool {
	cdsColor := color.RGBA{R: 190, G: 30, B: 30, A: 255}
	ecoColor := ui.RestrictionPaletteColor(0)
	seq := []byte(demo.PlaceholderSequence(3000))
	copy(seq[100:], []byte("GAATTC"))
	copy(seq[2996:], []byte("GCGG"))
	copy(seq[:4], []byte("CCGC"))
	rec := &dnadata.Record{
		Name:     "Рестриктазы-фикстура",
		Sequence: string(seq),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}, Color: cdsColor},
		},
	}
	cat, err := rencat.LoadFrom(rencat.SearchPaths())
	if err != nil {
		fmt.Println("RESTRICTION FAIL: the bundled catalog must load from the repository:", err)
		return false
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
	ctrl.SetMode(ui.ModeRing)
	ctrl.SetRestrictionCatalog(cat, nil)
	w := test.NewApp().NewWindow("restriction")
	content, ctl := ui.NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabRestriction)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout
	img := w.Canvas().Capture()
	minY := paneBottomY(ctl.Settings)

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("RESTRICTION FAIL: "+format, args...)
		ok = false
	}

	// The layer starts hidden (spec §8): the placement input is empty and
	// neither the maps nor the details panel paint an enzyme mark, while
	// the generic CDS band keeps its colour.
	if sites := ctrl.RestrictionSites(rec); len(sites) != 0 {
		fail("%d occurrences with every enzyme hidden: want none", len(sites))
	}
	if n := countNearBelow(img, ecoColor, 16, minY); n != 0 {
		fail("baseline ring capture shows %d hidden enzyme pixels", n)
	} else if n := countNearBelow(img, cdsColor, 16, minY); n == 0 {
		fail("baseline ring capture shows no CDS band")
	} else {
		fmt.Printf("RESTRICTION OK: ring baseline is enzyme-free, CDS keeps %d px\n", n)
	}
	writePNG(dir+"/restriction-ring-hidden-1280x800.png", img)

	// «Показать все» paints one mark per occurrence in all three views at
	// once: ring diamond, linear diamond and details band.
	test.Tap(ctl.RestrictionShowAll)
	if sites := ctrl.RestrictionSites(rec); len(sites) == 0 {
		fail("show-all produced no occurrences")
	} else {
		fmt.Printf("RESTRICTION OK: show-all produced %d occurrences\n", len(sites))
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, ecoColor, 16, minY); n == 0 {
		fail("ring capture shows no EcoRI mark after show-all")
	} else if n2 := countNearBelow(img, cdsColor, 16, minY); n2 == 0 {
		fail("ring capture lost the CDS group with the restriction layer shown")
	} else {
		fmt.Printf("RESTRICTION OK: ring shows the enzyme mark (%d px), CDS keeps %d px\n", n, n2)
	}
	writePNG(dir+"/restriction-ring-shown-1280x800.png", img)

	ctrl.SetMode(ui.ModeLine)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, ecoColor, 16, minY); n == 0 {
		fail("linear capture shows no EcoRI mark after show-all")
	} else {
		fmt.Printf("RESTRICTION OK: linear shows the enzyme mark (%d px)\n", n)
	}
	writePNG(dir+"/restriction-line-shown-1280x800.png", img)

	// The per-enzyme toggle narrows the set: hiding EcoRI removes its
	// marks everywhere while the remaining enzymes keep theirs.
	check := ctl.Restriction.Check("EcoRI")
	if check == nil {
		fail("the settings pane offers no EcoRI toggle")
		return ok
	}
	test.Tap(check)
	if ctrl.RestrictionVisible("EcoRI") {
		fail("tapping the EcoRI toggle did not hide the enzyme")
	}
	for _, s := range ctrl.RestrictionSites(rec) {
		if s.Enzyme == "EcoRI" {
			fail("the placement input kept an EcoRI occurrence after hiding")
		}
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, ecoColor, 16, minY); n != 0 {
		fail("linear capture kept %d hidden EcoRI pixels", n)
	} else {
		fmt.Println("RESTRICTION OK: linear capture hides the EcoRI mark")
	}

	// «Скрыть все» clears the layer in every view; turning NotI back on
	// leaves exactly one enzyme visible for the record-swap proof below.
	test.Tap(ctl.RestrictionHideAll)
	if sites := ctrl.RestrictionSites(rec); len(sites) != 0 {
		fail("hide-all left %d occurrences", len(sites))
	}
	notI := ctl.Restriction.Check("NotI")
	if notI == nil {
		fail("the settings pane offers no NotI toggle")
		return ok
	}
	test.Tap(notI)
	if !ctrl.RestrictionVisible("NotI") {
		fail("tapping the NotI toggle did not show the enzyme")
	}
	img = w.Canvas().Capture()
	if n := countNearBelow(img, ecoColor, 16, minY); n != 0 {
		fail("linear capture kept %d pixels after hide-all", n)
	} else {
		fmt.Println("RESTRICTION OK: hide-all clears the linear capture")
	}

	// A record replacement drops the cached occurrences: the layer never
	// shows stale matches for the new record, and the toggles survive.
	plain := &dnadata.Record{
		Name:     "Без совпадений",
		Sequence: strings.Repeat("ACGT", 800),
		Topology: dnadata.TopologyCircular,
	}
	ctrl.SetRecordWithInfo(plain, ui.RecordInfo{Format: ui.FormatDemo})
	if sites := ctrl.RestrictionSites(plain); len(sites) != 0 {
		fail("%d occurrences on the record without the motifs: want none", len(sites))
	}
	if !ctrl.RestrictionVisible("NotI") || ctrl.RestrictionVisible("EcoRI") {
		fail("record replacement dropped or changed the per-enzyme toggles")
	}
	ctrl.SetMode(ui.ModeRing)
	img = w.Canvas().Capture()
	if n := countNearBelow(img, ecoColor, 16, minY); n != 0 {
		fail("ring capture kept %d stale enzyme pixels after the record change", n)
	} else {
		fmt.Println("RESTRICTION OK: record replacement leaves no stale matches")
	}
	return ok
}

// checkSiteOverlapPath drives the deterministic pick cycling of
// overlapping site marks (spec §6) through the test driver: two site
// features at identical coordinates share one pick point, repeated taps at
// it cycle through them in record order while the selected mark paints
// last with its dark halo on top of the coincident one, and a
// single-candidate mark stays unaffected. Because the site layer is one
// annotation group, every mark paints in the group's display colour (the
// first imported site colour) — the check asserts that uniformity and the
// halo instead of per-feature colours.
// It writes the sites-overlap-1280x800.png capture next to the other
// shots.
func checkSiteOverlapPath(faces *maprender.Faces, dir string) bool {
	// selectDark is maprender's selection halo colour (colSelect).
	selectDark := color.RGBA{R: 25, G: 25, B: 25, A: 255}
	siteAColor := color.RGBA{R: 20, G: 160, B: 220, A: 255}
	siteBColor := color.RGBA{R: 160, G: 20, B: 220, A: 255}
	siteCColor := color.RGBA{R: 20, G: 200, B: 120, A: 255}
	rec := &dnadata.Record{
		Name:     "Сайты-перекрывания",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "siteA", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}}, Color: siteAColor},
			{ID: "siteB", Name: "Сайт Б", Type: "protein_bind", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}}, Color: siteBColor},
			{ID: "siteC", Name: "Сайт В", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 3000, End: 3300}}, Color: siteCColor},
		},
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
	w := test.NewApp().NewWindow("sites-overlap")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout before reading positions

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("SITES-OVERLAP FAIL: "+format, args...)
		ok = false
	}

	size := ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var shared, control mapgeom.Point
	for _, m := range l.Sites {
		switch m.FeatureID {
		case "siteA":
			shared = mapgeom.Point{X: m.X, Y: m.Y}
		case "siteC":
			control = mapgeom.Point{X: m.X, Y: m.Y}
		}
	}
	if shared == (mapgeom.Point{}) || control == (mapgeom.Point{}) {
		fail("the ring layout must place the overlap marks")
		return ok
	}
	tap := func(p mapgeom.Point) {
		test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	}
	// The shared center in window coordinates: the layout works in map
	// widget space, the capture in window space.
	mapAbs := fyne.CurrentApp().Driver().AbsolutePositionForObject(ctl.Map)
	cx := float32(mapAbs.X) + float32(shared.X)
	cy := float32(mapAbs.Y) + float32(shared.Y)

	// Uniform group colour: the site layer is a single group, so every
	// mark paints in the group default — the first imported site colour —
	// and the other fixture site colours must not appear anywhere on the
	// ring.
	img0 := w.Canvas().Capture()
	if n := countNear(img0, siteAColor, 16); n == 0 {
		fail("ring shows no site mark in the group default colour")
	}
	if n := countNear(img0, siteBColor, 16); n != 0 {
		fail("ring kept %d px of siteB's own colour: the group must paint uniformly", n)
	}
	if n := countNear(img0, siteCColor, 16); n != 0 {
		fail("ring kept %d px of siteC's own colour: the group must paint uniformly", n)
	}
	// The dark selection halo belongs to the selected mark only: the
	// unselected coincident marks show none around the shared center. The
	// halo ring is thin (selectHalo) and antialiased, so the selected
	// counts stay small but never zero.
	if n := countNearBox(img0, selectDark, 20, cx, cy, 20); n != 0 {
		fail("unselected shared marks show %d dark halo pixels", n)
	}

	// Repeated taps at the shared center cycle through both features in
	// record order; the selected mark paints last with its dark halo, on
	// top of the coincident one.
	tap(shared)
	if ctrl.Selected() != "siteA" {
		fail("first tap selected %q, want siteA", ctrl.Selected())
	}
	if n := countNearBox(w.Canvas().Capture(), selectDark, 20, cx, cy, 20); n == 0 {
		fail("the selected siteA mark does not paint on top (no halo)")
	}
	tap(shared)
	if ctrl.Selected() != "siteB" {
		fail("second tap selected %q, want siteB", ctrl.Selected())
	}
	if n := countNearBox(w.Canvas().Capture(), selectDark, 20, cx, cy, 20); n == 0 {
		fail("the selected siteB mark does not paint on top (no halo)")
	}
	tap(shared)
	if ctrl.Selected() != "siteA" {
		fail("third tap selected %q, want siteA (wrap-around)", ctrl.Selected())
	}

	// A single-candidate mark is unaffected: repeated taps keep selecting
	// it instead of cycling.
	tap(control)
	if ctrl.Selected() != "siteC" {
		fail("the control tap selected %q, want siteC", ctrl.Selected())
	}
	tap(control)
	if ctrl.Selected() != "siteC" {
		fail("the repeated control tap selected %q, want siteC", ctrl.Selected())
	}
	writePNG(dir+"/sites-overlap-1280x800.png", w.Canvas().Capture())

	if ok {
		fmt.Println("SITES-OVERLAP OK: all overlap pick-cycle checks passed")
	}
	return ok
}

// checkRecordInfoDialog drives the read-only «О записи» card (spec §5)
// through the test driver at the small 800x600 acceptance size: the dialog
// appears over the window, keeps its size cap inside the window, leaves the
// record state untouched and closes again. A neutral mock record then drives
// the imported /translation block: the dialog still fits 800x600 with the
// monospaced block visible (the sentinel text is not a sequence). It writes
// the recinfo-dialog and recinfo-translation PNG captures next to the other
// shots.
func checkRecordInfoDialog(faces *maprender.Faces, dir string) bool {
	ctrl := newRussianController(demo.Record())
	ctrl.SetRecordWithInfo(ctrl.Record(), ui.RecordInfo{Format: ui.FormatDemo})
	ctrl.Select("E") // composite feature crossing the ring origin
	w := test.NewApp().NewWindow("recinfo")
	content, _ := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	rec := ctrl.Record()
	dlg := ui.NewRecordInfoDialog(ctrl, w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		fmt.Printf("RECINFO FAIL: dialog min size %v overflows 800x600\n", size)
		return false
	}
	dlg.Show()
	if w.Canvas().Overlays().Top() == nil {
		fmt.Println("RECINFO FAIL: the dialog is not over the window")
		return false
	}
	if ctrl.Record() != rec || ctrl.Selected() != "E" {
		fmt.Println("RECINFO FAIL: showing the dialog touched the record state")
		return false
	}
	img := w.Canvas().Capture()
	path := dir + "/recinfo-dialog-800x600.png"
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return false
	}
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		f.Close()
		return false
	}
	f.Close()
	fmt.Printf("wrote %s %v\n", path, img.Bounds())

	dlg.Hide()
	if w.Canvas().Overlays().Top() != nil {
		fmt.Println("RECINFO FAIL: the dialog did not close")
		return false
	}

	// The imported-translation block over a neutral mock record: a selected
	// CDS carrying the sentinel qualifier shows the read-only block; the
	// dialog still fits 800x600 and closes again.
	mock := &dnadata.Record{
		Name:     "pv-mok",
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(100),
		Features: []dnadata.Feature{{
			ID:          "1",
			Name:        "Участок мок",
			Type:        "CDS",
			Direction:   dnadata.DirectionForward,
			Intervals:   []dnadata.Interval{{Start: 0, End: 20}},
			Translation: "pv-mock-text " + strings.Repeat("pv-mok ", 6),
		}},
	}
	mctrl := newRussianController(mock)
	mctrl.SetRecordWithInfo(mock, ui.RecordInfo{Format: ui.FormatGenBank})
	mctrl.Select("1")
	mdlg := ui.NewRecordInfoDialog(mctrl, w)
	if size := mdlg.MinSize(); size.Width > 800 || size.Height > 600 {
		fmt.Printf("RECINFO FAIL: translation dialog min size %v overflows 800x600\n", size)
		return false
	}
	mdlg.Show()
	if w.Canvas().Overlays().Top() == nil {
		fmt.Println("RECINFO FAIL: the translation dialog is not over the window")
		return false
	}
	img = w.Canvas().Capture()
	path = dir + "/recinfo-translation-800x600.png"
	f, err = os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return false
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return false
	}
	f.Close()
	fmt.Printf("wrote %s %v\n", path, img.Bounds())
	mdlg.Hide()
	if w.Canvas().Overlays().Top() != nil {
		fmt.Println("RECINFO FAIL: the translation dialog did not close")
		return false
	}

	fmt.Printf("RECINFO OK: dialogs %v and %v fit 800x600, record state untouched\n", dlg.MinSize(), mdlg.MinSize())
	return true
}

// checkAnnotationJumpPath drives the «Поиск по аннотациям» and
// «Переход к координате» controls (spec §3) through the test driver:
// submitting an annotation query fills the results state without touching
// the sequence search, a rejected jump reports the reason and keeps the
// marker, the selection and the search, a valid jump scrolls the details
// panel and paints the violet marker band in both map modes while keeping
// the linear zoom span, and exchanging the record clears the marker.
//
// The pixel proof counts the marker colour over the whole capture (the
// band is antialiased by the software painter, hence the tolerance); the
// marker colour {140,45,200} belongs to no other surface.
func checkAnnotationJumpPath(faces *maprender.Faces) bool {
	rec := demo.Record()
	ctrl := newRussianController(rec)
	w := test.NewApp().NewWindow("annjump")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("ANNJUMP FAIL: "+format, args...)
		ok = false
	}
	navColor := color.RGBA{R: 140, G: 45, B: 200}

	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabAnnotate)
	// Annotation search: «участок» matches every demo feature name,
	// case-insensitively.
	ctl.AnnSearchEntry.SetText("участок")
	test.Tap(ctl.AnnSearchFind)
	if ctrl.AnnotationQuery() != "участок" || len(ctrl.AnnotationResults()) != len(rec.Features) {
		fail("annotation query: %d results, want %d", len(ctrl.AnnotationResults()), len(rec.Features))
	} else {
		fmt.Printf("ANNJUMP OK: query «участок» -> %d results, status %q\n",
			len(ctrl.AnnotationResults()), ctl.AnnSearchStatus.Text)
	}

	// The sequence search and the selection stay independent of it.
	if err := ctrl.RunSearch(rec.Sequence[500:505]); err != nil {
		fail("search setup: %v", err)
	}
	ctrl.Select("C")

	// Invalid jump: the reason is reported and nothing changes.
	ctl.SettingsTabs.SelectTab(ui.SettingsTabJump)
	ctl.JumpEntry.SetText("abc")
	test.Tap(ctl.JumpGo)
	if !strings.Contains(ctl.JumpStatus.Text, "не удалось распознать") {
		fail("invalid jump status %q", ctl.JumpStatus.Text)
	} else {
		fmt.Println("ANNJUMP OK: invalid jump reported:", ctl.JumpStatus.Text)
	}
	if _, marked := ctrl.NavRange(); marked {
		fail("invalid jump set a marker")
	}
	if ctrl.Selected() != "C" || len(ctrl.SearchMatches()) == 0 {
		fail("invalid jump touched the selection or the search")
	}

	// Valid jump on the ring (whitespace around the dash is accepted):
	// the panel scrolls to the range start and the band is painted.
	ctl.JumpEntry.SetText(" 2301 – 2400 ")
	test.Tap(ctl.JumpGo)
	iv, marked := ctrl.NavRange()
	if !marked || iv.Start != 2300 || iv.End != 2400 {
		fail("jump: range %+v marked=%v, want [2300,2400) marked", iv, marked)
	}
	if lo, hi := ctl.Details.VisibleRange(); 2300 < lo || 2300 >= hi {
		fail("jump: start 2300 outside visible [%d,%d)", lo, hi)
	} else {
		fmt.Printf("ANNJUMP OK: details scrolled to the jump start [%d,%d)\n", lo, hi)
	}
	img := w.Canvas().Capture()
	if n := countNear(img, navColor, 16); n == 0 {
		fail("ring capture shows no navigation marker")
	} else {
		fmt.Printf("ANNJUMP OK: ring capture shows the marker (%d px)\n", n)
	}

	// Linear: the jump keeps the window span and paints the clipped strip.
	ctrl.SetMode(ui.ModeLine)
	span := ctrl.View().Span()
	ctl.JumpEntry.SetText("3001–3100")
	test.Tap(ctl.JumpGo)
	if ctrl.View().Span() != span {
		fail("linear jump changed the span %d -> %d", span, ctrl.View().Span())
	}
	if v := ctrl.View(); v.Start > 3000 || v.End <= 3000 {
		fail("linear jump: start 3000 outside window [%d,%d)", v.Start, v.End)
	}
	img = w.Canvas().Capture()
	if n := countNear(img, navColor, 16); n == 0 {
		fail("linear capture shows no navigation marker")
	} else {
		fmt.Printf("ANNJUMP OK: linear capture shows the marker (%d px), span %d kept\n", n, span)
	}

	// Record replacement clears the marker and the stale status.
	ctrl.SetRecord(demo.Record())
	if _, marked := ctrl.NavRange(); marked {
		fail("record replacement kept the marker")
	}
	if ctl.JumpStatus.Text != "" {
		fail("record replacement kept the jump status %q", ctl.JumpStatus.Text)
	}
	img = w.Canvas().Capture()
	if n := countNear(img, navColor, 16); n != 0 {
		fail("record replacement left %d marker pixels", n)
	} else {
		fmt.Println("ANNJUMP OK: record replacement cleared the marker")
	}
	return ok
}

// checkSearchPath drives the «Поиск по последовательности» controls
// through the test driver: submitting a query enables the navigation, the
// ordinal follows «Далее»/«Назад» with wrap-around at both ends, an
// invalid query is reported without losing the previous state, and an
// empty query clears everything. It also verifies that the details panel
// scrolls to the current match and paints the search outlines, that the
// map bands reach the window capture, and that map picking is unaffected
// while the search is active.
//
// The pixel proofs count colours over the whole capture: every search
// colour belongs to exactly one surface (the map bands use
// {255,190,0}/{235,95,20}, the panel outlines {200,140,0}/{190,70,10},
// and the panel tints blend towards the background outside the tolerance),
// so no widget-origin arithmetic is needed. The bands are antialiased by
// the software painter, hence the tolerance. The current ring band on the
// overview is a few-pixel dot; its exact colour is proven by the
// deterministic raster test TestSearchMapHighlightsAndClip, while the
// normal capture proves it in the zoomed linear view, where the current
// match is a wide filled strip.
func checkSearchPath(faces *maprender.Faces) bool {
	rec := demo.Record()
	query := rec.Sequence[500:505]
	ctrl := newRussianController(rec)
	w := test.NewApp().NewWindow("search")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("SEARCH FAIL: "+format, args...)
		ok = false
	}
	mapBand := color.RGBA{R: 255, G: 190, B: 0}
	mapCurrent := color.RGBA{R: 235, G: 95, B: 20}
	panelStroke := color.RGBA{R: 200, G: 140, B: 0}
	panelCurStroke := color.RGBA{R: 190, G: 70, B: 10}

	// Submit the query through the entry and the «Найти» button.
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabSearch)
	ctl.SearchEntry.SetText(" " + query + " ")
	test.Tap(ctl.SearchFind)
	cur, total := ctrl.SearchPosition()
	if cur != 1 || total == 0 {
		fail("after submit: position %d/%d, want 1/≥1", cur, total)
	}
	fmt.Printf("SEARCH OK: query %q -> %d matches, status %q\n", query, total, ctl.SearchStatus.Text)

	// Submitting scrolls the details panel to the current match.
	lo, hi := ctl.Details.VisibleRange()
	first := ctrl.SearchMatches()[0].Parts[0].Start
	if first < lo || first >= hi {
		fail("after submit: match start %d outside visible range [%d,%d)", first, lo, hi)
	} else {
		fmt.Printf("SEARCH OK: details scrolled to the current match on submit (range [%d,%d))\n", lo, hi)
	}

	// Navigation wraps: from the last match «Далее» returns to the first,
	// from the first «Назад» jumps to the last.
	matches := ctrl.SearchMatches()
	for i := 1; i < len(matches); i++ {
		test.Tap(ctl.SearchNext)
	}
	if cur, _ := ctrl.SearchPosition(); cur != total {
		fail("«Далее» through all matches: position %d, want %d", cur, total)
	}
	test.Tap(ctl.SearchNext)
	if cur, _ := ctrl.SearchPosition(); cur != 1 {
		fail("«Далее» from the last match: position %d, want 1", cur)
	}
	test.Tap(ctl.SearchBack)
	if cur, _ := ctrl.SearchPosition(); cur != total {
		fail("«Назад» from the first match: position %d, want %d", cur, total)
	}
	test.Tap(ctl.SearchNext)
	fmt.Println("SEARCH OK: navigation wraps at both ends")

	// Painted pixels: the ring shows the match bands and the panel shows
	// the search outlines of every visible match plus the darker current
	// one (navigation scrolled the panel to it).
	img := w.Canvas().Capture()
	nBand := countNear(img, mapBand, 16)
	nPanel := countNear(img, panelStroke, 16)
	nPanelCur := countNear(img, panelCurStroke, 16)
	if nBand < 3 || nPanel == 0 || nPanelCur == 0 {
		fail("window capture shows %d band / %d panel / %d panel current pixels", nBand, nPanel, nPanelCur)
	} else {
		fmt.Printf("SEARCH OK: ring capture shows the search bands (%d px) and the panel outlines (%d/%d px)\n", nBand, nPanel, nPanelCur)
	}

	// The current match as a wide filled strip: zoom the linear map onto
	// the first match so its band covers many pixels in the capture.
	ctrl.SetMode(ui.ModeLine)
	ctrl.SetView(mapgeom.View{Start: 400, End: 600})
	img = w.Canvas().Capture()
	nCur := countNear(img, mapCurrent, 16)
	if nCur < 20 {
		fail("linear capture shows %d current-band pixels, want ≥20", nCur)
	} else {
		fmt.Printf("SEARCH OK: linear capture shows the current-match strip (%d px)\n", nCur)
	}

	// Map picking stays independent of the search: tapping a feature band
	// still selects it while the highlights are painted.
	ctrl.SetMode(ui.ModeRing)
	w.Canvas().Capture()
	size := ctl.Map.Size()
	lay := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var cp mapgeom.Point
	for _, a := range lay.Arcs {
		if a.FeatureID == "C" {
			cp = mapgeom.PointAt(lay.Center, (a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2)
		}
	}
	test.TapAt(ctl.Map, fyne.NewPos(float32(cp.X), float32(cp.Y)))
	if ctrl.Selected() != "C" {
		fail("map tap during search selected %q, want %q", ctrl.Selected(), "C")
	} else {
		fmt.Println("SEARCH OK: map picking unaffected while the search is active")
	}

	// Invalid input keeps the previous state and reports the problem.
	ctl.SearchEntry.SetText("A1")
	test.Tap(ctl.SearchFind)
	if !strings.Contains(ctl.SearchStatus.Text, "допустимы") {
		fail("invalid query status %q", ctl.SearchStatus.Text)
	}
	if ctrl.SearchQuery() != strings.ToUpper(query) {
		fail("invalid query replaced the search %q", ctrl.SearchQuery())
	}
	fmt.Println("SEARCH OK: invalid query reported, previous search kept")

	// Empty query clears everything.
	ctl.SearchEntry.SetText("   ")
	test.Tap(ctl.SearchFind)
	if ctrl.SearchQuery() != "" || len(ctrl.SearchMatches()) != 0 || ctl.SearchStatus.Text != "" {
		fail("empty query did not clear the search")
	}
	img = w.Canvas().Capture()
	if countNear(img, mapBand, 16) != 0 || countNear(img, mapCurrent, 16) != 0 ||
		countNear(img, panelStroke, 16) != 0 || countNear(img, panelCurStroke, 16) != 0 {
		fail("cleared search left search colours in the capture")
	}
	fmt.Println("SEARCH OK: empty query clears search, bands and status")
	return ok
}

// countNear counts opaque pixels within tol per channel of the target
// colour — the search bands are antialiased, so exact matching is too
// strict for window captures.
func countNear(img image.Image, target color.RGBA, tol uint32) int {
	n := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			r, g, b = r>>8, g>>8, b>>8
			if a == 0xffff &&
				within(r, uint32(target.R), tol) && within(g, uint32(target.G), tol) && within(b, uint32(target.B), tol) {
				n++
			}
		}
	}
	return n
}

// within reports whether v lies within tol of t in both directions.
func within(v, t uint32, tol uint32) bool {
	d := int32(v) - int32(t)
	return d >= -int32(tol) && d <= int32(tol)
}

// paneBottomY returns the bottom edge of an open settings pane in capture
// coordinates. The capture paints at canvas-absolute positions and the
// software canvas behind the test driver insets the whole content by the
// theme padding (the content root sits at (padding, padding), see the
// fyne software driver's doResize), so the pane's Position().Y is above
// where it actually paints: Position().Y + Size().Height cuts into the
// pane and counts the bottom corners of the layer colour squares — which
// legitimately keep showing their group colour while the group is hidden —
// as hidden-layer pixels. AbsolutePositionForObject is the capture-
// coordinate pattern the marker-drag and rotation proofs in this file use.
func paneBottomY(pane fyne.CanvasObject) float32 {
	return fyne.CurrentApp().Driver().AbsolutePositionForObject(pane).Y + pane.Size().Height
}

// countNearBelow counts the colours within tol of target below minY: the
// map and details region under an open settings pane. The layer colour
// squares live inside the pane and legitimately keep showing their group
// colour even while the group is hidden, so the whole-capture counts of
// the layer checks would otherwise see them.
func countNearBelow(img image.Image, target color.RGBA, tol uint32, minY float32) int {
	n := 0
	for y := int(minY); y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			r, g, b = r>>8, g>>8, b>>8
			if a == 0xffff &&
				within(r, uint32(target.R), tol) && within(g, uint32(target.G), tol) && within(b, uint32(target.B), tol) {
				n++
			}
		}
	}
	return n
}

// countNearBox counts the colours within tol of target inside the square
// box of half the given size around the centre point.
func countNearBox(img image.Image, target color.RGBA, tol uint32, cx, cy float32, half int) int {
	n := 0
	for y := int(cy) - half; y <= int(cy)+half; y++ {
		for x := int(cx) - half; x <= int(cx)+half; x++ {
			if x < img.Bounds().Min.X || y < img.Bounds().Min.Y ||
				x >= img.Bounds().Max.X || y >= img.Bounds().Max.Y {
				continue
			}
			r, g, b, a := img.At(x, y).RGBA()
			r, g, b = r>>8, g>>8, b>>8
			if a == 0xffff &&
				within(r, uint32(target.R), tol) && within(g, uint32(target.G), tol) && within(b, uint32(target.B), tol) {
				n++
			}
		}
	}
	return n
}

// checkSettingsPath drives the «Настройки» controls through the test
// driver: the area starts collapsed and the header tap opens it, the two
// checks toggle reversibly, the slider changes the column width and the
// compact flag, and neither touches the selection or the independent
// linear map window.
func checkSettingsPath(faces *maprender.Faces) bool {
	ctrl := newRussianController(demo.Record())
	ctrl.Select("C")
	view := ctrl.View()
	w := test.NewApp().NewWindow("settings")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ok := true
	if ctl.SettingsItem.Open || ctl.SettingsItem.Title != "Настройки" {
		fmt.Printf("SETTINGS FAIL: settings area must start collapsed, title %q\n", ctl.SettingsItem.Title)
		ok = false
	}
	pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if !ctl.SettingsItem.Open {
		fmt.Println("SETTINGS FAIL: tapping the «Настройки» header did not open the area")
		ok = false
	}
	// The area opens on the «Вид» tab, which hosts the view controls below.
	if tab := ctl.SettingsTabs.SelectedTab(); tab != ui.SettingsTabView {
		fmt.Printf("SETTINGS FAIL: opened area shows tab %q, want %q\n", tab, ui.SettingsTabView)
		ok = false
	}
	test.Tap(ctl.Complement)
	if ctrl.ShowComplement() {
		fmt.Println("SETTINGS FAIL: «Комплемент» did not toggle off")
		ok = false
	}
	test.Tap(ctl.Complement)
	if !ctrl.ShowComplement() {
		fmt.Println("SETTINGS FAIL: «Комплемент» did not toggle back")
		ok = false
	}
	test.Tap(ctl.Coords)
	if ctrl.ShowCoords() {
		fmt.Println("SETTINGS FAIL: «Координаты» did not toggle off")
		ok = false
	}
	test.Tap(ctl.Coords)
	if !ctrl.ShowCoords() {
		fmt.Println("SETTINGS FAIL: «Координаты» did not toggle back")
		ok = false
	}

	// Slider tap at the middle of the range: readable, wider columns.
	test.TapAt(ctl.SeqScale, fyne.NewPos(ctl.SeqScale.Size().Width/2, ctl.SeqScale.Size().Height/2))
	if ctrl.SeqScalePct() == ui.SeqScaleDefault {
		fmt.Println("SETTINGS FAIL: slider tap did not change the scale")
		ok = false
	} else if ctl.Details.Compact() {
		fmt.Printf("SETTINGS FAIL: %d%% is compact but should be readable\n", ctrl.SeqScalePct())
		ok = false
	}
	w.Canvas().Capture()

	// Compact level: letters hidden, ruler and selection kept.
	ctl.SeqScale.SetValue(20)
	w.Canvas().Capture()
	if !ctl.Details.Compact() {
		fmt.Println("SETTINGS FAIL: 20% is not compact")
		ok = false
	}
	if ctrl.Selected() != "C" || ctrl.View() != view {
		fmt.Printf("SETTINGS FAIL: scale changed state: sel %q view %+v\n", ctrl.Selected(), ctrl.View())
		ok = false
	}
	if lo, hi := ctl.Details.VisibleRange(); lo >= hi {
		fmt.Printf("SETTINGS FAIL: compact paint has no rows [%d,%d)\n", lo, hi)
		ok = false
	}
	fmt.Printf("SETTINGS OK: scale %d%% compact %v, selection and map window kept\n",
		ctrl.SeqScalePct(), ctl.Details.Compact())
	return ok
}

// checkEnglishPath drives the English startup surface — the final-phase
// default — through the test driver at the 800×600 acceptance window:
// the controller starts in English without any explicit selection, the
// opening window carries the English toolbar and settings captions, the
// tab strip navigates through its English captions, a search and a jump
// run through the English controls, and the «Language» radio switches
// the whole shown wording to Russian and back in place while the record
// state and the shown tab survive. It writes one capture of the English
// settings area.
func checkEnglishPath(faces *maprender.Faces, dir string) bool {
	ctrl := ui.NewController(demo.Record()) // the startup default: English
	ctrl.Select("C")
	view := ctrl.View()
	w := test.NewApp().NewWindow("english")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("ENGLISH FAIL: "+format+"\n", args...)
		ok = false
	}
	if ctrl.Language() != ui.LanguageEnglish {
		fail("the startup language must be English by default")
	}
	if ctl.SettingsItem.Title != "Settings" {
		fail("settings title = %q, want %q", ctl.SettingsItem.Title, "Settings")
	}
	if ctl.FitAll.Text != "Whole record" {
		fail("toolbar fit button = %q, want %q", ctl.FitAll.Text, "Whole record")
	}
	if got := fmt.Sprint(ctl.Mode.Options); got != "[Ring Line]" {
		fail("mode options = %s, want [Ring Line]", got)
	}
	if got := fmt.Sprint(ctl.Language.Options); got != "[English Русский]" {
		fail("language options = %s, want [English Русский]", got)
	}
	if ctl.Language.Selected != "English" {
		fail("language radio selection = %q, want %q", ctl.Language.Selected, "English")
	}
	if ctl.SettingsItem.Open {
		fail("settings area must start collapsed")
	}

	// Open the area: it opens on the «View» tab; navigate every tab
	// through its English caption.
	pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if !ctl.SettingsItem.Open {
		fail("tapping the «Settings» header did not open the area")
	}
	if tab := ctl.SettingsTabs.SelectedTab(); tab != "View" {
		fail("opened area shows tab %q, want %q", tab, "View")
	}
	for _, tab := range []string{"View", "DNA search", "Annotations", "Layers", "Jump", "Language"} {
		ctl.SettingsTabs.SelectTab(tab)
		if got := ctl.SettingsTabs.SelectedTab(); got != tab {
			fail("tab %q did not select (shown: %q)", tab, got)
		}
	}

	// A search and a jump through the English controls: the status lines
	// carry the English wording.
	ctl.SettingsTabs.SelectTab("DNA search")
	ctl.SearchEntry.SetText("ACCCG")
	test.Tap(ctl.SearchFind)
	if status := ctl.SearchStatus.Text; !strings.HasPrefix(status, "Matches:") {
		fail("search status = %q, want the English match count", status)
	}
	ctl.SettingsTabs.SelectTab("Jump")
	ctl.JumpEntry.SetText("100-200")
	test.Tap(ctl.JumpGo)
	if status := ctl.JumpStatus.Text; !strings.HasPrefix(status, "Jumped to:") {
		fail("jump status = %q, want the English confirmation", status)
	}

	// The capture of the English settings area over the 800×600 window.
	writePNG(dir+"/english-settings-open-ring-800x600.png", w.Canvas().Capture())

	// The live switch: the radio relabels everything in place; the shown
	// tab, the selection and the map window survive, and switching back
	// restores the English wording.
	ctl.SettingsTabs.SelectTab("Jump")
	ctl.Language.SetSelected("Русский")
	if ctrl.Language() != ui.LanguageRussian {
		fail("language after the radio switch = %v, want Russian", ctrl.Language())
	}
	if ctl.SettingsItem.Title != "Настройки" {
		fail("settings title after the switch = %q, want %q", ctl.SettingsItem.Title, "Настройки")
	}
	if tab := ctl.SettingsTabs.SelectedTab(); tab != "Переход" {
		fail("shown tab after the switch = %q, want %q (the tab selection survives)", tab, "Переход")
	}
	if ctl.FitAll.Text != "Вся запись" || fmt.Sprint(ctl.Mode.Options) != "[Кольцо Линия]" {
		fail("toolbar after the switch: fit %q, modes %s", ctl.FitAll.Text, fmt.Sprint(ctl.Mode.Options))
	}
	if ctrl.Selected() != "C" || ctrl.View() != view {
		fail("record state changed by the switch: sel %q view %+v", ctrl.Selected(), ctrl.View())
	}
	ctl.Language.SetSelected("English")
	if tab := ctl.SettingsTabs.SelectedTab(); tab != "Jump" {
		fail("shown tab after switching back = %q, want %q", tab, "Jump")
	}
	if ctl.SettingsItem.Title != "Settings" || ctl.FitAll.Text != "Whole record" {
		fail("wording after switching back: title %q, fit %q", ctl.SettingsItem.Title, ctl.FitAll.Text)
	}
	fmt.Printf("ENGLISH OK: English startup default, tab navigation, search/jump and the live switch at 800x600\n")
	return ok
}

// checkTapPath drives the toolbar and the map through the test driver and
// verifies selection, details-panel scroll sync, the arrow silhouette hit
// model and the zoom control directions.
func checkTapPath(faces *maprender.Faces) bool {
	ctrl := newRussianController(demo.Record())
	rec := ctrl.Record()
	w := test.NewApp().NewWindow("tap")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // first paint: panel metrics and layout ready

	size := ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	ok := true
	tap := func(p mapgeom.Point, want string) {
		test.TapAt(ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
		got := ctrl.Selected()
		if got != want {
			fmt.Printf("TAP FAIL at %v: want %q got %q\n", p, want, got)
			ok = false
		} else {
			fmt.Printf("TAP OK at %v: %q\n", p, got)
		}
	}
	panelShows := func(id string, when string) {
		f, _ := rec.FeatureByID(id)
		lo, hi := ctl.Details.VisibleRange()
		start := f.Intervals[0].Start
		if start < lo || start >= hi {
			fmt.Printf("TAP FAIL: %s panel not scrolled to %s: start %d outside [%d,%d)\n", when, id, start, lo, hi)
			ok = false
		} else {
			fmt.Printf("TAP OK: %s panel scrolled to %s [%d,%d)\n", when, id, lo, hi)
		}
	}

	// Select C on its band; the details panel must follow the selection.
	var cp mapgeom.Point
	for _, a := range l.Arcs {
		if a.FeatureID == "C" {
			cp = mapgeom.PointAt(l.Center, (a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2)
		}
	}
	tap(cp, "C")
	panelShows("C", "ring")

	// Beside the tapering head of A the hit model must miss (selection stays
	// on C), while the tip itself hits A.
	for _, a := range l.Arcs {
		if a.FeatureID != "A" || len(a.Head) != 3 {
			continue
		}
		tipAngle, _ := mapgeom.PolarOf(l.Center, a.Head[0])
		baseAngle, _ := mapgeom.PolarOf(l.Center, a.Head[1])
		mid := baseAngle + (tipAngle-baseAngle)/2
		// Beside the tapering head the hit model misses, which clears the
		// selection; the head centerline still selects A.
		tap(mapgeom.PointAt(l.Center, mid, a.R0+0.5), "")
		baseMid := mapgeom.Point{
			X: (a.Head[1].X + a.Head[2].X) / 2,
			Y: (a.Head[1].Y + a.Head[2].Y) / 2,
		}
		tap(mapgeom.Point{
			X: baseMid.X + 0.7*(a.Head[0].X-baseMid.X),
			Y: baseMid.Y + 0.7*(a.Head[0].Y-baseMid.Y),
		}, "A")
	}

	// Selection and panel stay in sync across a mode change.
	ctrl.SetMode(ui.ModeLine)
	panelShows("A", "linear")
	ctrl.SetMode(ui.ModeRing)

	// Click outside clears the selection.
	tap(mapgeom.Point{X: 3, Y: 3}, "")

	// Toolbar zoom directions: «+» shrinks, «−» widens, «Вся запись»
	// restores the full record.
	full := ctrl.View().Span()
	test.Tap(ctl.ZoomIn)
	if ctrl.View().Span() >= full {
		fmt.Println("TAP FAIL: «+» did not shrink the linear window")
		ok = false
	} else {
		spanIn := ctrl.View().Span()
		test.Tap(ctl.ZoomOut)
		if ctrl.View().Span() <= spanIn {
			fmt.Println("TAP FAIL: «−» did not widen the linear window")
			ok = false
		} else {
			test.Tap(ctl.FitAll)
			if ctrl.View().Span() != full {
				fmt.Printf("TAP FAIL: «Вся запись» did not restore %d, got %d\n", full, ctrl.View().Span())
				ok = false
			} else {
				fmt.Printf("TAP OK: zoom buttons %d -> %d -> %d -> fit %d\n", full, spanIn, ctrl.View().Span(), full)
			}
		}
	}

	// Scroll zooms the linear window around the pointer.
	ctrl.SetMode(ui.ModeLine)
	test.Scroll(w.Canvas(), fyne.NewPos(float32(size.Width)/2, float32(size.Height)/2), 0, 1)
	if ctrl.View().Span() >= full {
		fmt.Println("TAP FAIL: scroll did not zoom the linear view")
		ok = false
	} else {
		fmt.Printf("TAP OK: scroll zoom %d -> %d\n", full, ctrl.View().Span())
	}
	return ok
}

// checkProteinTrackPath drives the imported /translation strip of the
// details panel (spec §9) through the test driver on a neutral mock
// record: the selected CDS's imported text paints on the coordinate ruler
// of the row blocks, the identical record without the qualifier paints no
// strip, an inconsistent text keeps the raw text with a short explanation
// and a non-CDS annotation never paints one. The pixel proof compares
// whole captures of states that differ only in the translation metadata:
// the strip must change the frame, the hidden cases must not. Glyph
// placement on the codon columns is proven at unit level
// (internal/ui/proteintrack_test.go); the frame diff here covers the
// strip's presence, its fallback content and the hidden cases.
//
// The mock letters are sentinels, not amino acids, and the placeholder
// sequence is never read: the check exercises the coordinate track only.
func checkProteinTrackPath(faces *maprender.Faces, dir string) bool {
	mock := func(typ, translation string) *dnadata.Record {
		return &dnadata.Record{
			Name:     "pv-prot",
			Topology: dnadata.TopologyLinear,
			Sequence: demo.PlaceholderSequence(100),
			Features: []dnadata.Feature{{
				ID: "1", Name: "Участок мок", Type: typ,
				Direction:   dnadata.DirectionForward,
				Intervals:   []dnadata.Interval{{Start: 0, End: 20}},
				Translation: translation,
			}},
		}
	}
	capture := func(rec *dnadata.Record, w, h float32, openSettings bool) image.Image {
		ctrl := newRussianController(rec)
		ctrl.SetRecordWithInfo(rec, ui.RecordInfo{Format: ui.FormatGenBank})
		ctrl.Select("1")
		win := test.NewApp().NewWindow("protein")
		content, ctl := ui.NewContentControls(ctrl, faces)
		if openSettings {
			ctl.Settings.Open(0)
		}
		win.SetContent(content)
		win.Resize(fyne.NewSize(w, h))
		win.Show()
		return win.Canvas().Capture()
	}

	// Drawable strip: six sentinel letters fill the codon space of the
	// mock CDS exactly; the frame must differ from the same record
	// without the qualifier (the strip reserves its height and paints).
	strip := capture(mock("CDS", "pv-mok"), 1280, 800, false)
	none := capture(mock("CDS", ""), 1280, 800, false)
	if d := countDiff(strip, none); d == 0 {
		fmt.Println("PROTEIN FAIL: the drawable strip did not change the frame")
		return false
	} else {
		fmt.Printf("PROTEIN: drawable strip changes %d pixels\n", d)
	}
	writePNG(dir+"/protein-1280x800.png", strip)

	// Fallback strip: an inconsistent text keeps the raw text with a
	// short explanation — it still paints and must change the frame.
	fallback := capture(mock("CDS", "pv-mok-1"), 1280, 800, false)
	if d := countDiff(fallback, none); d == 0 {
		fmt.Println("PROTEIN FAIL: the fallback strip did not change the frame")
		return false
	} else {
		fmt.Printf("PROTEIN: fallback strip changes %d pixels\n", d)
	}
	writePNG(dir+"/protein-fallback-1280x800.png", fallback)

	// Small window with settings open: the panel keeps the strip usable.
	strip800 := capture(mock("CDS", "pv-mok"), 800, 600, true)
	none800 := capture(mock("CDS", ""), 800, 600, true)
	if d := countDiff(strip800, none800); d == 0 {
		fmt.Println("PROTEIN FAIL: 800x600 with settings open: the strip did not change the frame")
		return false
	} else {
		fmt.Printf("PROTEIN: 800x600 strip changes %d pixels\n", d)
	}
	writePNG(dir+"/protein-800x600-settings.png", strip800)

	// Non-CDS annotation: the strip never paints, with or without the
	// qualifier — the two gene captures must be identical.
	geneStrip := capture(mock("gene", "pv-mok"), 1280, 800, false)
	geneNone := capture(mock("gene", ""), 1280, 800, false)
	if d := countDiff(geneStrip, geneNone); d != 0 {
		fmt.Printf("PROTEIN FAIL: a gene annotation painted the strip (%d pixels differ)\n", d)
		return false
	}

	fmt.Println("PROTEIN OK: strip follows the selection, fallback paints, gene never does")
	return true
}

// countDiff counts the pixels at which two same-sized captures differ; a
// size mismatch reports -1.
func countDiff(a, b image.Image) int {
	ba, bb := a.Bounds(), b.Bounds()
	if ba != bb {
		return -1
	}
	n := 0
	for y := ba.Min.Y; y < ba.Max.Y; y++ {
		for x := ba.Min.X; x < ba.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				n++
			}
		}
	}
	return n
}

// checkKeyboardPath drives the keyboard navigation of the linear overview
// (post-v0.1.0 milestone) through the test driver — no X11 global input:
// tapping the map focuses it through the real focus manager and paints the
// focus indication, «←»/«→» pan by a tenth of the visible span clamped to
// the record, «+»/«−» zoom symmetrically about the midpoint, Home fits the
// whole record, the keys are no-ops on the ring, and typing into the
// search entry never touches the map window. Keys are dispatched to the
// canvas-focused object, the way the glfw driver routes them
// (window.processKeyPressed → Focused().TypedKey). It writes the
// focused-linear capture next to the other shots.
func checkKeyboardPath(faces *maprender.Faces, dir string) bool {
	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("KEYS FAIL "+format+"\n", args...)
		ok = false
	}
	pass := func(format string, args ...any) {
		fmt.Printf("KEYS OK "+format+"\n", args...)
	}
	key := func(name fyne.KeyName) *fyne.KeyEvent { return &fyne.KeyEvent{Name: name} }
	unchanged := func(when string, v mapgeom.View, want mapgeom.View) {
		if v != want {
			fail("%s: window moved to %+v, want %+v", when, v, want)
		} else {
			pass("%s: window stays %+v", when, v)
		}
	}

	ctrl := newRussianController(demo.Record())
	ctrl.SetMode(ui.ModeLine)
	w := test.NewApp().NewWindow("keys")
	// sendKey delivers the key to the canvas-focused object — the glfw
	// dispatch (window.processKeyPressed delivers TypedKey to
	// w.canvas.Focused() alone).
	sendKey := func(name fyne.KeyName) {
		if f := w.Canvas().Focused(); f != nil {
			f.TypedKey(key(name))
		}
	}
	content, ctl := ui.NewContentControls(ctrl, faces)
	// The settings area is opened before the first layout, the pattern the
	// settings captures use: the search entry then exists in a settled
	// tree — on its «Поиск ДНК» tab, which the entry-focus check below
	// needs the entry to be visible on.
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabSearch)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	before := w.Canvas().Capture() // unfocused baseline

	// A tap on empty map space focuses the map through the focus manager.
	test.TapAt(ctl.Map, fyne.NewPos(4, 4))
	if m, isMap := w.Canvas().Focused().(*ui.MapWidget); !isMap || m != ctl.Map {
		fail("tap on the map did not focus it: %v", w.Canvas().Focused())
	} else {
		pass("tap focuses the map")
	}
	focused := w.Canvas().Capture()
	writePNG(dir+"/keys-line-1280x800-focused.png", focused)
	if d := countDiff(before, focused); d < 100 {
		fail("the focus indication did not paint: %d pixels differ", d)
	} else {
		pass("focus indication paints: %d pixels differ", d)
	}

	// Left/Right pan by a tenth of the visible span, clamped to the record.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	sendKey(fyne.KeyRight)
	if v := ctrl.View(); v != (mapgeom.View{Start: 1100, End: 2100}) {
		fail("Right pan: %+v, want [1100,2100)", v)
	} else {
		pass("Right pans by 10%% of the span: %+v", v)
	}
	sendKey(fyne.KeyLeft)
	unchanged("Left pans back", ctrl.View(), mapgeom.View{Start: 1000, End: 2000})
	ctrl.SetView(mapgeom.View{Start: 4500, End: 5000})
	sendKey(fyne.KeyRight)
	unchanged("Right at the record end", ctrl.View(), mapgeom.View{Start: 4500, End: 5000})
	ctrl.SetView(mapgeom.FullView(ctrl.Record().Length()))
	sendKey(fyne.KeyRight)
	unchanged("Right on the full view", ctrl.View(), mapgeom.FullView(ctrl.Record().Length()))

	// «+»/«−» zoom about the midpoint; Home fits the record.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	sendKey(fyne.KeyPlus)
	if v := ctrl.View(); v.Span() >= 1000 || (v.Start+v.End)/2 != 1500 {
		fail("«+» must shrink about the midpoint 1500: %+v", v)
	} else {
		pass("«+» zooms in about the midpoint: %+v", v)
	}
	sendKey(fyne.KeyMinus)
	unchanged("«−» widens back", ctrl.View(), mapgeom.View{Start: 1000, End: 2000})
	sendKey(fyne.KeyHome)
	unchanged("Home fits the record", ctrl.View(), mapgeom.FullView(ctrl.Record().Length()))

	// The keys are no-ops on the ring.
	ctrl.SetMode(ui.ModeRing)
	ctrl.Select("C")
	viewBefore, modeBefore := ctrl.View(), ctrl.Mode()
	for _, k := range []fyne.KeyName{fyne.KeyLeft, fyne.KeyRight, fyne.KeyPlus, fyne.KeyMinus, fyne.KeyHome} {
		sendKey(k)
	}
	if ctrl.View() != viewBefore || ctrl.Mode() != modeBefore || ctrl.Selected() != "C" {
		fail("keys moved something on the ring: view %+v mode %v sel %q", ctrl.View(), ctrl.Mode(), ctrl.Selected())
	} else {
		pass("keys are no-ops on the ring")
	}
	ctrl.SetMode(ui.ModeLine)

	// Typing into the search entry never touches the map window, and while
	// the entry holds the focus the map ignores its keys.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	w.Canvas().Focus(ctl.SearchEntry)
	if e, isEntry := w.Canvas().Focused().(*widget.Entry); !isEntry || e != ctl.SearchEntry {
		fail("focus did not move to the search entry: %v", w.Canvas().Focused())
	} else {
		pass("focus moves to the search entry")
	}
	test.Type(ctl.SearchEntry, "ACGT")
	unchanged("search typing", ctrl.View(), mapgeom.View{Start: 1000, End: 2000})
	// A deliberately misrouted delivery: even a direct call into the map
	// cannot move the window while the entry holds the focus.
	ctl.Map.TypedKey(key(fyne.KeyRight))
	unchanged("map keys while the entry is focused", ctrl.View(), mapgeom.View{Start: 1000, End: 2000})

	return ok
}

// checkMarkerDragPath drives the overview↔details marker drag (second
// slice) through the test driver only — no X11 global input: test.Drag
// delivers the gesture at an absolute canvas point in the GLFW event shape
// (Position the post-move point, Dragged the displacement since the press),
// so a drag starting on the rendered teal marker scrolls the details panel
// in coordinate space while the map window stays put, a drag starting above
// the marker strip pans the linear window instead, and the ring reads
// drags as rotation (maprotate.go), never as scroll or pan. The press
// points come from MapWidget.MarkerRects — the rendered
// grab strip itself — so the gesture is checked against what was actually
// drawn.
func checkMarkerDragPath(faces *maprender.Faces, dir string) bool {
	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("MDRAG FAIL "+format+"\n", args...)
		ok = false
	}
	pass := func(format string, args ...any) {
		fmt.Printf("MDRAG OK "+format+"\n", args...)
	}

	ctrl := newRussianController(demo.Record())
	ctrl.SetMode(ui.ModeLine)
	ctrl.SetSeqScalePct(250) // partial panel range: a wide, grabbable marker
	w := test.NewApp().NewWindow("mdrag")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // first paint: the panel publishes its range
	w.Canvas().Capture() // second paint: the map draws the marker

	mapAbs := fyne.CurrentApp().Driver().AbsolutePositionForObject(ctl.Map)
	rects := ctl.Map.MarkerRects()
	if len(rects) != 1 {
		fail("expected one rendered marker strip, got %d", len(rects))
		return false
	}
	strip := rects[0]
	// The press point is the strip centre in canvas coordinates: the first
	// Dragged event of the gesture then recovers it as Position - Dragged.
	press := fyne.NewPos(mapAbs.X+float32((strip.X0+strip.X1)/2), mapAbs.Y+float32((strip.Y0+strip.Y1)/2))
	pass("marker strip painted: %v, press at %v", strip, press)

	// A drag starting on the marker scrolls the details panel in coordinate
	// space; the map window stays put and the published range follows.
	top0, view0 := ctl.Details.TopBP(), ctrl.View()
	test.Drag(w.Canvas(), fyne.NewPos(press.X+60, press.Y), 60, 0)
	// The scroll publishes on the panel's repaint frame and the map paints
	// the moved marker on the frame after it (the same one-frame follow any
	// scroll cause has), so two frames settle the capture.
	w.Canvas().Capture()
	after := w.Canvas().Capture()
	if got := ctl.Details.TopBP(); got == top0 {
		fail("marker drag did not scroll the panel")
	} else {
		pass("marker drag scrolled the panel: top %d -> %d", top0, got)
	}
	if v := ctrl.View(); v != view0 {
		fail("marker drag moved the map window: %+v, want %+v", v, view0)
	} else {
		pass("marker drag keeps the map window: %+v", v)
	}
	rects2 := ctl.Map.MarkerRects()
	if len(rects2) != 1 || rects2[0].X0 <= strip.X0 {
		fail("the repainted marker did not move with the scroll")
	} else {
		moved := rects2[0]
		// The old band is vacated only where the moved band no longer covers
		// it: check the uncovered leading-edge slice the scroll exposed,
		// not the whole old rect — a scroll shorter than the band would
		// leave its far edge painted by the new position. The slice is the
		// side of the old band the scroll uncovered: left when the marker
		// moves right, right when it moves left, clipped to the old band.
		vx0, vx1, vacatedSlice := strip.X0, strip.X1, false
		switch {
		case moved.X0 > strip.X0:
			vacatedSlice = true
			if moved.X0 < vx1 {
				vx1 = moved.X0
			}
		case moved.X1 < strip.X1:
			vacatedSlice = true
			if moved.X1 > vx0 {
				vx0 = moved.X1
			}
		}
		if vacatedSlice && tealMarkerPixels(after, markerBox(mapAbs, mapgeom.Rect{X0: vx0, Y0: strip.Y0, X1: vx1, Y1: strip.Y1})) != 0 {
			fail("the vacated leading edge of the old marker is still painted")
		} else if n := tealMarkerPixels(after, markerBox(mapAbs, moved)); n == 0 {
			fail("the moved marker is not painted")
		} else {
			pass("the painted marker moved with the scroll: x %.1f -> %.1f (%d px; vacated leading edge %.1f..%.1f empty)", strip.X0, moved.X0, n, vx0, vx1)
		}
	}
	if iv, ok2 := ctrl.DetailsRange(); !ok2 || iv.Start != ctl.Details.TopBP() {
		fail("published range does not follow the scroll: %+v/%v vs top %d", iv, ok2, ctl.Details.TopBP())
	} else {
		pass("published range follows the scroll: %+v", iv)
	}
	writePNG(dir+"/mdrag-line-1280x800.png", after)

	// A drag starting above the marker strip pans the window instead. The
	// window is zoomed first: panning on the full view is a no-op.
	ctrl.SetView(mapgeom.View{Start: 0, End: 2000})
	w.Canvas().Capture()
	zRects := ctl.Map.MarkerRects()
	if len(zRects) != 1 {
		fail("expected one rendered marker strip after the zoom, got %d", len(zRects))
		return false
	}
	zStrip := zRects[0]
	zPress := fyne.NewPos(mapAbs.X+float32((zStrip.X0+zStrip.X1)/2), mapAbs.Y+float32((zStrip.Y0+zStrip.Y1)/2))
	viewPan, topPan := ctrl.View(), ctl.Details.TopBP()
	// 12px above the strip centre: outside the 4px grab strip, on the marker's x.
	test.Drag(w.Canvas(), fyne.NewPos(zPress.X-60, zPress.Y-12), -60, 0)
	if v := ctrl.View(); v == viewPan {
		fail("drag above the marker strip did not pan")
	} else {
		pass("drag above the marker strip pans: %+v -> %+v", viewPan, v)
	}
	if got := ctl.Details.TopBP(); got != topPan {
		fail("pan gesture scrolled the panel: top %d -> %d", topPan, got)
	} else {
		pass("pan gesture leaves the panel top: %d", got)
	}

	// The ring reads drags as rotation (maprotate.go), never as panel
	// scroll or window pan; the leftover event of the cancelled gesture
	// stays suppressed here, so even the rotation does not happen.
	ctrl.SetMode(ui.ModeRing)
	w.Canvas().Capture()
	topRing, viewRing := ctl.Details.TopBP(), ctrl.View()
	test.Drag(w.Canvas(), fyne.NewPos(zPress.X+60, zPress.Y), 60, 0)
	if got := ctl.Details.TopBP(); got != topRing {
		fail("ring drag scrolled the panel: top %d -> %d", topRing, got)
	} else {
		pass("ring drag leaves the panel top: %d", got)
	}
	if v := ctrl.View(); v != viewRing {
		fail("ring drag moved the view: %+v, want %+v", v, viewRing)
	} else {
		pass("ring drag leaves the view: %+v", v)
	}
	return ok
}

// markerBox returns the canvas rectangle covering the given widget-local
// marker strip rectangle, with one pixel of margin for the resampled edges.
func markerBox(mapAbs fyne.Position, r mapgeom.Rect) image.Rectangle {
	return image.Rect(int(mapAbs.X)+int(r.X0)-1, int(mapAbs.Y)+int(r.Y0)-1,
		int(mapAbs.X)+int(r.X1)+2, int(mapAbs.Y)+int(r.Y1)+2)
}

// tealMarkerPixels counts the teal marker pixels of a capture inside the
// given canvas rectangle: the band is the only surface in this window
// painted with that hue (the demo record carries no site layer, and no
// search or jump band is active here).
func tealMarkerPixels(img image.Image, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, ca := img.At(x, y).RGBA()
			cr, cg, cb = cr>>8, cg>>8, cb>>8
			if ca == 0xffff && cg > 100 && cb > 120 && cr < 110 && cg-cr > 80 {
				n++
			}
		}
	}
	return n
}

// checkRotationPath drives the display-only ring rotation (maprotate.go)
// through the test driver at the required small 800x600 size: the
// «Сбросить поворот» button is reachable inside the window and carries the
// Russian caption, a drag gesture on the ring turns the whole ring around
// its displayed centre (the capture changes and the controller angle
// follows the swept angle), the hit model follows the turn (a click at the
// rotated feature position still selects it), and the reset tap restores
// the canonical view pixel for pixel. It writes the rotation captures next
// to the other shots.
//
// The pixel proofs compare whole captures: the software painter is
// deterministic, so the reset capture must equal the pre-rotation capture
// exactly, and the rotated capture must differ from it.
func checkRotationPath(faces *maprender.Faces, dir string) bool {
	ok := true
	fail := func(format string, args ...any) {
		fmt.Printf("ROT FAIL "+format+"\n", args...)
		ok = false
	}
	pass := func(format string, args ...any) {
		fmt.Printf("ROT OK "+format+"\n", args...)
	}

	ctrl := newRussianController(demo.Record())
	ctrl.SetMode(ui.ModeRing)
	w := test.NewApp().NewWindow("rot")
	content, ctl := ui.NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture() // first paint
	cap0 := w.Canvas().Capture()
	writePNG(dir+"/rot-ring-800x600.png", cap0)

	// The reset button is reachable inside the window at 800x600 and
	// carries the Russian caption (the toolbar stays responsive: the tap
	// below still lands).
	btn := ctl.ResetRotation
	if btn.Text != "Сбросить поворот" {
		fail("reset button caption: %q, want «Сбросить поворот»", btn.Text)
	}
	btnAbs := fyne.CurrentApp().Driver().AbsolutePositionForObject(btn)
	btnSz := btn.Size()
	if btnSz.Width <= 0 || btnSz.Height <= 0 ||
		btnAbs.X < 0 || btnAbs.Y < 0 ||
		btnAbs.X+float32(btnSz.Width) > 800 || btnAbs.Y+float32(btnSz.Height) > 600 {
		fail("reset button not reachable at 800x600: pos %v size %v", btnAbs, btnSz)
	} else {
		pass("reset button reachable at 800x600: pos %v size %v", btnAbs, btnSz)
	}

	// A drag gesture turns the ring by the swept angle around the
	// displayed centre: press at angle 0 on a radius inside the widget,
	// end a quarter turn further. The canvas coordinates come from the
	// widget's own centre. test.Drag takes the post-move point and the
	// displacement, so the event Position is the post-move point relative
	// to the map and Position - Dragged recovers the press — the shape the
	// GLFW driver's first event of a gesture has.
	mapAbs := fyne.CurrentApp().Driver().AbsolutePositionForObject(ctl.Map)
	mapSz := ctl.Map.Size()
	cx := float64(mapAbs.X) + float64(mapSz.Width)/2
	cy := float64(mapAbs.Y) + float64(mapSz.Height)/2
	r := math.Min(float64(mapSz.Width), float64(mapSz.Height)) * 0.35
	const sweep = math.Pi / 2
	pt := func(a float64) fyne.Position {
		return fyne.NewPos(float32(cx+r*math.Cos(a)), float32(cy+r*math.Sin(a)))
	}
	press, end := pt(0), pt(sweep)
	test.Drag(w.Canvas(), end, end.X-press.X, end.Y-press.Y)
	if got := ctrl.Rotation(); math.Abs(got-sweep) > 1e-3 {
		fail("rotation after the drag: %.6f, want %.6f", got, sweep)
	} else {
		pass("drag gesture rotated the ring: %.6f rad", got)
	}
	w.Canvas().Capture() // steady state after the drag
	capRot := w.Canvas().Capture()
	if n := diffPixels(cap0, capRot); n == 0 {
		fail("the ring capture did not change after the rotation")
	} else {
		pass("rotation repainted the ring: %d px differ", n)
	}
	writePNG(dir+"/rot-ring-800x600-rotated.png", capRot)

	// The reset tap restores the canonical view pixel for pixel. It runs
	// before the click test below: the click focuses the map (the focus
	// indication is painted), which the canonical capture predates.
	test.Tap(ctl.ResetRotation)
	if got := ctrl.Rotation(); got != 0 {
		fail("rotation after the reset tap: %.6f, want 0", got)
	}
	w.Canvas().Capture() // steady state after the reset
	capReset := w.Canvas().Capture()
	if n := diffPixels(cap0, capReset); n != 0 {
		fail("the reset did not restore the canonical view: %d px differ", n)
	} else {
		pass("reset restored the canonical view pixel for pixel")
	}

	// The hit model follows the turn: rotate again, then the layout built
	// with the current view angle places feature C's body at the rotated
	// angles, and a click there still selects C.
	test.Drag(w.Canvas(), end, end.X-press.X, end.Y-press.Y)
	l := mapgeom.LayoutCircular(demo.Record(), "", mapgeom.Options{
		Width: float64(mapSz.Width), Height: float64(mapSz.Height),
		Measure: faces.Measurer(), Angle: ctrl.Rotation(),
	})
	found := false
	for _, a := range l.Arcs {
		if a.FeatureID != "C" {
			continue
		}
		found = true
		mid := mapgeom.PointAt(l.Center,
			(a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2)
		test.TapAt(ctl.Map, fyne.NewPos(float32(mid.X), float32(mid.Y)))
	}
	if !found {
		fail("no arc drawn for feature C in the rotated layout")
	} else if s := ctrl.Selected(); s != "C" {
		fail("click at the rotated C position selected %q, want C", s)
	} else {
		pass("click at the rotated C position selects C")
	}
	return ok
}

// diffPixels counts the pixels the two captures disagree on (any RGBA
// channel); identical captures of the deterministic painter return 0.
func diffPixels(a, b image.Image) int {
	bounds := a.Bounds()
	n := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				n++
			}
		}
	}
	return n
}
