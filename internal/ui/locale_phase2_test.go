package ui

// Headless coverage of the phase-2 dynamic surfaces in English: the
// sequence-search and coordinate-jump validation messages, the
// annotation-layer header, the special group captions, the colour popup
// and the swatch accessibility text, the details-panel header (including
// the hidden-selection note), the protein-display fallback explanations
// and the hover tooltip lines. The Russian default paths stay pinned by
// the per-surface tests; these tests drive the controller's public
// language switch and check the rendered English wording over the same
// record state.

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// TestEnglishValidationMessages drives the two validation surfaces
// through the public submit path in English: a query character outside
// the A/C/G/T alphabet and a reversed jump range both render the locale
// wording over the typed cause, and the rejected input stays in the
// entry.
func TestEnglishValidationMessages(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctrl.SetLanguage(LanguageEnglish)
	w.Canvas().Capture()

	ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	submitSearch(t, ctl, "AC1")
	if got, want := ctl.SearchStatus.Text, "only the letters A, C, G, T are allowed; found the character '1'"; got != want {
		t.Fatalf("search validation %q, want %q", got, want)
	}
	if got := ctl.SearchEntry.Text; got != "AC1" {
		t.Fatalf("search entry %q: the rejected input must stay in the entry", got)
	}

	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "50-10")
	if got, want := ctl.JumpStatus.Text, "the range is reversed: 50 > 10"; got != want {
		t.Fatalf("jump validation %q, want %q", got, want)
	}
	submitJump(t, ctl, "101")
	if got, want := ctl.JumpStatus.Text, "the coordinate 101 is outside the record: valid values are 1–100"; got != want {
		t.Fatalf("jump bounds validation %q, want %q", got, want)
	}
	if got := ctl.JumpEntry.Text; got != "101" {
		t.Fatalf("jump entry %q: the rejected input must stay in the entry", got)
	}
}

// TestEnglishPanelAndTooltipTexts pins the phase-2 wording of the shared
// panel and tooltip helpers in English: the strand labels, the feature
// summary, the details-panel header (including the hidden-selection
// note), the protein-display fallback explanations and the site-overlap
// hint with its count unit. The record data inside the texts (names,
// coordinates) is never translated.
func TestEnglishPanelAndTooltipTexts(t *testing.T) {
	for d, want := range map[dnadata.Direction]string{
		dnadata.DirectionForward: "forward strand",
		dnadata.DirectionReverse: "reverse strand",
		dnadata.DirectionUnknown: "direction not specified",
	} {
		if got := directionName(LanguageEnglish, d); got != want {
			t.Fatalf("direction %v = %q, want %q", d, got, want)
		}
	}

	f := dnadata.Feature{Name: "Участок А", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 9, End: 19}}}
	if got, want := annotationSummary(LanguageEnglish, f), "Участок А · 10–19 · forward strand"; got != want {
		t.Fatalf("summary %q, want %q", got, want)
	}
	lines := featureTooltipLines(LanguageEnglish, f)
	if got, want := strings.Join(lines, "|"), "Участок А|10–19|forward strand"; got != want {
		t.Fatalf("tooltip lines %q, want %q", got, want)
	}

	ctrl := NewController(annFixture())
	ctrl.SetLanguage(LanguageEnglish)
	if got, want := selectionHeaderText(ctrl), "Selection: none — click the map"; got != want {
		t.Fatalf("empty-selection header %q, want %q", got, want)
	}
	ctrl.Select("1")
	ctrl.SetAnnGroupVisible("CDS", false)
	got := selectionHeaderText(ctrl)
	if !strings.Contains(got, "Участок А · 10–19 · forward strand") || !strings.Contains(got, " · selection kept, but hidden") {
		t.Fatalf("hidden-selection header %q: it must keep the summary and carry the English note", got)
	}

	for reason, want := range map[mapgeom.ProteinFallback]string{
		mapgeom.ProteinFallbackNoText:           "no translation",
		mapgeom.ProteinFallbackUnknownDirection: "the feature direction is not specified — the translation reading order is undefined",
		mapgeom.ProteinFallbackMixedStrand:      "compound location with mixed strands — the order of the parts is undefined",
		mapgeom.ProteinFallbackBadCodonStart:    "the /codon_start value is invalid — the reading-frame offset is unknown",
		// The default branch pins the unbound wording for any reason that
		// is neither drawable nor one of the named ones.
		mapgeom.ProteinFallbackNone: "the translation is not tied to coordinates",
	} {
		if got := proteinFallbackText(LanguageEnglish, reason, 0, 0); got != want {
			t.Fatalf("fallback %v = %q, want %q", reason, got, want)
		}
	}
	if got, want := proteinFallbackText(LanguageEnglish, mapgeom.ProteinFallbackTooLong, 24, 6),
		"the translation does not match the feature coordinates: 24 letters versus 6 codons"; got != want {
		t.Fatalf("too-long fallback %q, want %q", got, want)
	}

	for n, want := range map[int]string{
		1:  "At this point: 1 feature — repeated clicks cycle the selection",
		2:  "At this point: 2 features — repeated clicks cycle the selection",
		11: "At this point: 11 features — repeated clicks cycle the selection",
	} {
		if got := siteOverlapHint(LanguageEnglish, n); got != want {
			t.Fatalf("hint(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestLanguageSwitchRefreshesVisibleHoverTooltips drives a visible map
// tooltip and a visible details-band tooltip in Russian, switches the
// language and checks both re-render in place in the new language: the
// pointer has not moved, the hover is not dropped, the record data inside
// the tooltip stays and only the interface wording changes.
func TestLanguageSwitchRefreshesVisibleHoverTooltips(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("hover-lang")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Map hover over feature C (forward strand in the demo record).
	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "C")
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))
	if ctl.Map.tipID != "C" || !ctl.Map.tip.Visible() {
		t.Fatal("the map tooltip must be visible over feature C")
	}
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "прямая цепь") {
		t.Fatalf("map tooltip %q lacks the Russian strand label", text)
	}

	// Details hover over feature A's band (also forward strand).
	a := findDetailBand(t, ctl.Details, "A", -1)
	hoverBand(t, ctl.Details, a)
	if ctl.Details.tipID != "A" || !ctl.Details.tip.Visible() {
		t.Fatal("the details tooltip must be visible over feature A's band")
	}
	if text := strings.Join(ctl.Details.tipLines, " "); !strings.Contains(text, "прямая цепь") {
		t.Fatalf("details tooltip %q lacks the Russian strand label", text)
	}

	ctrl.SetLanguage(LanguageEnglish)
	w.Canvas().Capture()

	if ctl.Map.tipID != "C" || !ctl.Map.tip.Visible() {
		t.Fatal("the language switch must keep the map hover on feature C")
	}
	mapText := tooltipText(t, ctl.Map)
	if !strings.Contains(mapText, "forward strand") || strings.Contains(mapText, "прямая цепь") {
		t.Fatalf("map tooltip %q: it must re-render in the new language", mapText)
	}
	if !strings.Contains(mapText, "Участок C") {
		t.Fatalf("map tooltip %q: the feature name is record data and must stay", mapText)
	}
	if ctl.Details.tipID != "A" || !ctl.Details.tip.Visible() {
		t.Fatal("the language switch must keep the details hover on feature A")
	}
	detText := strings.Join(ctl.Details.tipLines, " ")
	if !strings.Contains(detText, "forward strand") || strings.Contains(detText, "прямая цепь") {
		t.Fatalf("details tooltip %q: it must re-render in the new language", detText)
	}
}

// TestEnglishLayerSurface drives the annotation-layer surface in English
// through the public interaction path: the header, the special group
// captions (the imported types themselves stay as they are), the
// in-place relabelling of the toggles and the colour popup title,
// current-colour label and swatch accessibility text.
func TestEnglishLayerSurface(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, siteUIRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)

	// Russian baseline: the special captions are the legacy Russian ones.
	if got, want := ctl.AnnLayers.Check(AnnSiteGroupKey).Text, "Сайты (из файла) (3)"; got != want {
		t.Fatalf("site caption %q, want %q", got, want)
	}
	siteCheck := ctl.AnnLayers.Check(AnnSiteGroupKey)

	ctrl.SetLanguage(LanguageEnglish)
	w.Canvas().Capture()

	// The group labels come from the locale tables; the keys never do.
	for _, g := range ctrl.AnnGroups() {
		switch g.Key {
		case AnnSiteGroupKey:
			if g.Label != "Sites (from file)" {
				t.Fatalf("site label %q, want «Sites (from file)»", g.Label)
			}
		case "CDS":
			if g.Label != "CDS" {
				t.Fatalf("CDS label %q: an imported type is record data", g.Label)
			}
		}
	}
	if got := ctl.AnnLayers.HeaderText(); !strings.Contains(got, "Annotation layers") {
		t.Fatalf("layers header %q: it must translate", got)
	}
	// The toggle was relabelled in place: the same widget keeps its place.
	if ctl.AnnLayers.Check(AnnSiteGroupKey) != siteCheck {
		t.Fatal("the layer toggles must be relabelled in place, not recreated")
	}
	if got, want := siteCheck.Text, "Sites (from file) (3)"; got != want {
		t.Fatalf("site caption %q, want %q", got, want)
	}

	// The colour popup carries the English title, current-colour label
	// and swatch accessibility text.
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()
	test.Tap(ctl.AnnLayers.ColorButton(AnnSiteGroupKey))
	if !ctl.AnnLayers.PaletteVisible() || ctl.AnnLayers.PaletteKey() != AnnSiteGroupKey {
		t.Fatal("the site group square must open its popup")
	}
	if got, want := ctl.AnnLayers.paletteTitle.Text, "Layer color · Sites (from file)"; got != want {
		t.Fatalf("popup title %q, want %q", got, want)
	}
	siteCol := ctrl.AnnGroupColor(AnnSiteGroupKey)
	if got, want := ctl.AnnLayers.PaletteNowText(), "Current: "+formatLayerColor(siteCol); got != want {
		t.Fatalf("popup current label %q, want %q", got, want)
	}
	if got, want := ctl.AnnLayers.ColorButton(AnnSiteGroupKey).AccessibilityLabel(),
		"Layer color Sites (from file) · "+formatLayerColor(siteCol); got != want {
		t.Fatalf("swatch accessibility %q, want %q", got, want)
	}
}
