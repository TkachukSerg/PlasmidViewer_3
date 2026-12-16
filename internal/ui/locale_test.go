package ui

// Headless coverage of the locale foundation (locale.go) and the «Язык»
// settings tab: both language tables cover every key, the startup default
// is English (the final phase), and switching the language relabels the
// main window controls, the settings labels, the tab captions and the
// dynamic viewer surfaces — the search/jump statuses and validation
// messages, the result rows, the layer captions and the header — in place,
// while the active tab, the accordion state, the scale, the selection, the
// map window, the search inputs and results, the layer visibility and the
// pane scrolls all survive the switch.

import (
	"fmt"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// newRussianController builds a controller with the Russian interface
// selected explicitly. Only the legacy Russian-wording scenarios use it
// — the Russian error/status wording, hover, layer and menu label
// assertions: the final phase made English the startup default, so those
// scenarios select their language instead of relying on the default.
// New scenarios assert the English default or switch explicitly.
func newRussianController(rec *dnadata.Record) *Controller {
	ctrl := NewController(rec)
	ctrl.SetLanguage(LanguageRussian)
	return ctrl
}

// TestLocaleTextTablesCoverEveryKey pins the completeness of the
// translation tables: every declared TextKey — the phase-1–4a surfaces
// and the stock file dialog's app-owned labels — resolves to a non-empty
// string in both languages, the Russian tab captions stay the legacy
// constants the Russian-scenario tests and the smoke check select tabs
// through, and an unknown language falls back to Russian like the zero
// value.
func TestLocaleTextTablesCoverEveryKey(t *testing.T) {
	for k := TextKey(0); k < textKeyEnd; k++ {
		if got := LanguageRussian.Text(k); got == "" {
			t.Fatalf("key %d: the Russian table must cover every key", k)
		}
		if got := LanguageEnglish.Text(k); got == "" {
			t.Fatalf("key %d: the English table must cover every key", k)
		}
	}
	legacy := map[TextKey]string{
		TextTabView:     SettingsTabView,
		TextTabSearch:   SettingsTabSearch,
		TextTabAnnotate: SettingsTabAnnotate,
		TextTabLayers:   SettingsTabLayers,
		TextTabJump:     SettingsTabJump,
		TextTabLanguage: SettingsTabLanguage,
		TextTabAbout:    SettingsTabAbout,
	}
	for k, want := range legacy {
		if got := LanguageRussian.Text(k); got != want {
			t.Fatalf("key %d: the Russian caption %q drifted from the legacy constant %q", k, got, want)
		}
	}
	if got := Language(9).Text(TextSettingsTitle); got != "Настройки" {
		t.Fatalf("unknown language %q: it must fall back to the Russian default", got)
	}
}

// TestLanguageModeAndOptionLabels pins the language-neutral helpers: the
// mode labels come from the locale tables, and the language radio options
// are each language's own name, identical in both languages.
func TestLanguageModeAndOptionLabels(t *testing.T) {
	if got := modeLabel(LanguageRussian, ModeRing); got != "Кольцо" {
		t.Fatalf("ring label %q, want «Кольцо»", got)
	}
	if got := modeLabel(LanguageRussian, ModeLine); got != "Линия" {
		t.Fatalf("line label %q, want «Линия»", got)
	}
	if got := modeLabel(LanguageEnglish, ModeRing); got != "Ring" {
		t.Fatalf("ring label %q, want «Ring»", got)
	}
	if got := modeLabel(LanguageEnglish, ModeLine); got != "Line" {
		t.Fatalf("line label %q, want «Line»", got)
	}
	if got := languageOption(LanguageEnglish); got != "English" {
		t.Fatalf("English option %q, want «English»", got)
	}
	if got := languageOption(LanguageRussian); got != "Русский" {
		t.Fatalf("Russian option %q, want «Русский»", got)
	}
}

// TestLanguageDefaultsToEnglishAndSurvivesRecord pins the final-phase
// startup default and the preference semantics: a controller starts in
// English, SetLanguage switches it in both directions, and record
// replacement keeps the language like the other user preferences.
func TestLanguageDefaultsToEnglishAndSurvivesRecord(t *testing.T) {
	ctrl := NewController(annFixture())
	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("startup language %v: the final phase must default to English", got)
	}
	ctrl.SetLanguage(LanguageRussian)
	if got := ctrl.Language(); got != LanguageRussian {
		t.Fatalf("language %v after SetLanguage: want Russian", got)
	}
	ctrl.SetLanguage(LanguageEnglish)
	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("language %v after switching back: want English", got)
	}
	ctrl.SetRecord(&dnadata.Record{
		Name:     "locale-probe",
		Topology: dnadata.TopologyLinear,
		Sequence: "ACGT",
	})
	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("language %v after record replacement: the locale is a user preference and must survive", got)
	}
}

// TestLanguageSwitchTranslatesInPlaceAndKeepsState drives the whole
// phase-1–2 surface: fill the settings area with state in Russian, switch to
// English through the «Язык» radio's public interaction path (SetSelected
// fires the same OnChanged wiring a tap does) and assert that every
// covered control relabels in place — including the dynamic status lines,
// the result row labels and the layer captions — while the state, and the
// very same pane widgets, survive; then switch back to Russian.
func TestLanguageSwitchTranslatesInPlaceAndKeepsState(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))

	// Russian starting state (the test helper pins Russian explicitly —
	// the final phase made English the startup default).
	if got := ctl.SettingsItem.Title; got != "Настройки" {
		t.Fatalf("settings title %q: the helper's Russian baseline must be Russian", got)
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabView {
		t.Fatalf("default tab %q, want «%s»", got, SettingsTabView)
	}
	if got := ctl.FitAll.Text; got != "Вся запись" {
		t.Fatalf("fit-all label %q, want «Вся запись»", got)
	}
	if got := ctl.Language.Selected; got != "Русский" {
		t.Fatalf("language radio %q: Russian must be the selected option", got)
	}
	if got := ctl.Mode.Selected; got != "Кольцо" {
		t.Fatalf("mode radio %q, want «Кольцо» (the fixture is circular)", got)
	}

	ctl.Settings.Open(0)
	w.Canvas().Capture()

	// Fill state across the panes.
	ctrl.Select("2")
	view := ctrl.View()
	ctl.SeqScale.SetValue(150)
	ctl.Complement.SetChecked(false)

	ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	submitSearch(t, ctl, "ACG")
	searchStatus := ctl.SearchStatus.Text
	searchCount := len(ctrl.SearchMatches())
	if searchStatus == "" || searchCount == 0 {
		t.Fatal("the fixture query must match: the search status must be visible")
	}

	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	submitAnnSearch(t, ctl, "участок")
	annStatus := ctl.AnnSearchStatus.Text
	annRows := ctl.AnnSearchResults.rows()
	if len(annRows) == 0 {
		t.Fatal("the fixture query must match at least one feature")
	}
	annCount := len(ctrl.AnnotationResults())

	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "10–20")
	jumpStatus := ctl.JumpStatus.Text
	if jumpStatus == "" {
		t.Fatal("the jump confirmation must be visible")
	}

	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	ctl.AnnLayers.Check("CDS").SetChecked(false)
	cdsCheck := ctl.AnnLayers.Check("CDS")
	noTypeCheck := ctl.AnnLayers.Check("")
	layersScroll := ctl.AnnLayers.listScroll
	annScroll := ctl.AnnSearchResults.scroll
	layersHeader := ctl.AnnLayers.HeaderText()
	w.Canvas().Capture()

	// Switch to English through the language radio.
	ctl.Language.SetSelected("English")
	w.Canvas().Capture()

	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("language %v after the radio: the English option must switch the locale", got)
	}
	// The shown tab survived the switch and is captioned in English.
	if got := ctl.SettingsTabs.SelectedTab(); got != "Layers" {
		t.Fatalf("shown tab %q: the active tab must survive with the caption «Layers»", got)
	}
	if !ctl.SettingsItem.Open {
		t.Fatal("the accordion state must survive the language switch")
	}
	if got := ctl.SettingsItem.Title; got != "Settings" {
		t.Fatalf("settings title %q, want «Settings»", got)
	}
	if got := ctl.FitAll.Text; got != "Whole record" {
		t.Fatalf("fit-all label %q, want «Whole record»", got)
	}
	if got := ctl.Mode.Selected; got != "Ring" {
		t.Fatalf("mode radio %q, want «Ring»", got)
	}
	if got := ctl.Mode.Options; len(got) != 2 || got[0] != "Ring" || got[1] != "Line" {
		t.Fatalf("mode options %v, want [Ring Line]", got)
	}
	// The «Вид» pane relabels in place and keeps its switches.
	if got := ctl.Complement.Text; got != "Complement" {
		t.Fatalf("complement label %q, want «Complement»", got)
	}
	if ctl.Complement.Checked || ctrl.ShowComplement() {
		t.Fatal("the complement switch must stay off across the language switch")
	}
	if got := ctl.Coords.Text; got != "Coordinates" {
		t.Fatalf("coordinates label %q, want «Coordinates»", got)
	}
	if !ctl.Coords.Checked || !ctrl.ShowCoords() {
		t.Fatal("the coordinates switch must stay on across the language switch")
	}
	if ctrl.SeqScalePct() != 150 || ctl.SeqScale.Value != 150 {
		t.Fatalf("scale ctrl=%d widget=%v: the sequence scale must survive", ctrl.SeqScalePct(), ctl.SeqScale.Value)
	}
	// Record state survives.
	if ctrl.Selected() != "2" {
		t.Fatalf("selection %q: the selected feature must survive", ctrl.Selected())
	}
	if ctrl.View() != view {
		t.Fatalf("map window %+v: the language switch must not move it (want %+v)", ctrl.View(), view)
	}
	// The search inputs, the results and the selection survive; the dynamic
	// status lines are composed in the new language over the same state
	// (phase 2).
	if got := ctl.SearchEntry.Text; got != "ACG" {
		t.Fatalf("search entry %q: the query input must survive", got)
	}
	if got, want := ctl.SearchStatus.Text, fmt.Sprintf("Matches: %d · 1 / %d", searchCount, searchCount); got != want {
		t.Fatalf("search status %q: the status must translate while the search state survives (want %q)", got, want)
	}
	if got := ctl.AnnSearchEntry.Text; got != "участок" {
		t.Fatalf("annotation entry %q: the query input must survive", got)
	}
	if got, want := ctl.AnnSearchStatus.Text, fmt.Sprintf("Annotations: %d", annCount); got != want {
		t.Fatalf("annotation status %q: the status must translate while the annotation state survives (want %q)", got, want)
	}
	// The result rows are relabelled in place: the same row widgets keep
	// their place, the feature name and coordinates stay record data and
	// only the strand label changes language.
	rowsAfter := ctl.AnnSearchResults.rows()
	if len(rowsAfter) != len(annRows) || rowsAfter[0] != annRows[0] {
		t.Fatal("the annotation result rows must be relabelled in place, not recreated")
	}
	if got := rowsAfter[0].label.Text; !strings.Contains(got, "forward strand") || !strings.Contains(got, "Участок А") {
		t.Fatalf("result row %q: it must keep the feature name and coordinates and show the English strand label", got)
	}
	if got := ctl.JumpEntry.Text; got != "10–20" {
		t.Fatalf("jump entry %q: the input must survive", got)
	}
	if got, want := ctl.JumpStatus.Text, "Jumped to: 10–20"; got != want {
		t.Fatalf("jump status %q: the confirmation must translate while the jump state survives (want %q)", got, want)
	}
	// The layer toggles are relabelled in place: the same check widgets
	// keep their place and checked state, the special captions change
	// language and the imported types themselves stay as they are.
	if ctl.AnnLayers.Check("CDS") != cdsCheck || ctl.AnnLayers.Check("") != noTypeCheck {
		t.Fatal("the layer toggles must be relabelled in place, not recreated")
	}
	if got, want := cdsCheck.Text, "CDS (1)"; got != want {
		t.Fatalf("layer caption %q: an imported type is record data and the count must survive (want %q)", got, want)
	}
	if got, want := noTypeCheck.Text, "no type (1)"; got != want {
		t.Fatalf("untyped caption %q, want %q", got, want)
	}
	if got := ctl.AnnLayers.HeaderText(); !strings.Contains(got, "Annotation layers") || got == layersHeader {
		t.Fatalf("layers header %q: it must translate (was %q)", got, layersHeader)
	}
	// Layer visibility survives.
	if ctl.AnnLayers.Check("CDS").Checked || ctrl.AnnGroupVisible("CDS") {
		t.Fatal("the hidden CDS group must stay hidden across the language switch")
	}
	// The panes were relabelled in place, not recreated: the very same
	// scroll objects stay in place with their scroll state.
	if ctl.AnnLayers.listScroll != layersScroll {
		t.Fatal("the layers pane must not be recreated by a language switch")
	}
	if ctl.AnnSearchResults.scroll != annScroll {
		t.Fatal("the annotation results pane must not be recreated by a language switch")
	}
	if got := ctl.Language.Selected; got != "English" {
		t.Fatalf("language radio %q: the English option must be selected", got)
	}

	// The translated captions really select the panes: the «View» tab hosts
	// the complement control.
	ctl.SettingsTabs.SelectTab("View")
	w.Canvas().Capture()
	w.Canvas().Focus(ctl.Complement)
	if w.Canvas().Focused() != fyne.Focusable(ctl.Complement) {
		t.Fatal("the translated «View» tab must show the pane hosting its control")
	}
	ctl.SettingsTabs.SelectTab("Layers")
	w.Canvas().Capture()

	// Switch back to Russian: everything relabels back, state survives.
	ctl.Language.SetSelected("Русский")
	w.Canvas().Capture()
	if got := ctrl.Language(); got != LanguageRussian {
		t.Fatalf("language %v after switching back: want Russian", got)
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != "Слои" {
		t.Fatalf("shown tab %q, want «Слои»", got)
	}
	if got := ctl.SettingsItem.Title; got != "Настройки" {
		t.Fatalf("settings title %q, want «Настройки»", got)
	}
	if got := ctl.FitAll.Text; got != "Вся запись" {
		t.Fatalf("fit-all label %q, want «Вся запись»", got)
	}
	if got := ctl.Complement.Text; got != "Комплемент" {
		t.Fatalf("complement label %q, want «Комплемент»", got)
	}
	if got := ctl.Mode.Selected; got != "Кольцо" {
		t.Fatalf("mode radio %q, want «Кольцо»", got)
	}
	if ctrl.Selected() != "2" || ctrl.View() != view {
		t.Fatal("the record state must survive the switch back")
	}
	if ctl.SearchStatus.Text != searchStatus || ctl.AnnSearchStatus.Text != annStatus || ctl.JumpStatus.Text != jumpStatus {
		t.Fatal("the search states must survive the switch back")
	}
	if got, want := noTypeCheck.Text, "без типа (1)"; got != want {
		t.Fatalf("untyped caption %q after switching back, want %q", got, want)
	}
	if ctl.AnnLayers.Check("CDS").Checked || ctrl.AnnGroupVisible("CDS") {
		t.Fatal("the hidden CDS group must stay hidden after the switch back")
	}
}

// TestEnglishOpeningWindowSettingsNavigationAndLiveSwitch pins the
// final-phase startup default at the 800×600 acceptance window: a window
// built over a fresh controller — no explicit language selection — opens
// in English (settings title, toolbar, mode options, language radio), the
// settings area starts collapsed, every pane navigates through its
// English caption at the fixed bounded height, and the language radio
// switches the shown wording live in both directions while the record
// state and the shown tab survive. Unlike the other window tests this one
// does not use the Russian-pinned helper: the startup default itself is
// what it pins.
func TestEnglishOpeningWindowSettingsNavigationAndLiveSwitch(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annFixture())
	w := test.NewApp().NewWindow("english-default")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("startup language %v: the final phase must default to English", got)
	}
	if got := ctl.SettingsItem.Title; got != "Settings" {
		t.Fatalf("settings title %q: want the English opening window", got)
	}
	if got := ctl.FitAll.Text; got != "Whole record" {
		t.Fatalf("fit-all label %q, want %q", got, "Whole record")
	}
	if got := fmt.Sprint(ctl.Mode.Options); got != "[Ring Line]" {
		t.Fatalf("mode options %s, want the English toolbar switch", got)
	}
	if ctl.Language.Selected != "English" {
		t.Fatalf("language radio %q, want %q", ctl.Language.Selected, "English")
	}
	if ctl.SettingsItem.Open {
		t.Fatal("the settings area must start collapsed")
	}

	// Open the area and navigate every tab through its English caption:
	// the shown tab follows the selection and the fixed bounded height
	// keeps the map and the details panel from moving on the switch.
	ctl.Settings.Open(0)
	w.Canvas().Capture()
	if tab := ctl.SettingsTabs.SelectedTab(); tab != "View" {
		t.Fatalf("opened area shows tab %q, want %q", tab, "View")
	}
	var refMin fyne.Size
	for i, tab := range []string{"View", "DNA search", "Annotations", "Layers", "Jump", "Language"} {
		ctl.SettingsTabs.SelectTab(tab)
		w.Canvas().Capture()
		if got := ctl.SettingsTabs.SelectedTab(); got != tab {
			t.Fatalf("tab %q did not select (shown: %q)", tab, got)
		}
		if i == 0 {
			refMin = ctl.Settings.MinSize()
			continue
		}
		if got := ctl.Settings.MinSize(); got != refMin {
			t.Fatalf("%s: settings MinSize %v differs from %v on another tab", tab, got, refMin)
		}
	}

	// A little record state, then the live switch: everything relabels in
	// place while the selection and the shown tab survive — in both
	// directions.
	ctrl.Select("1")
	ctl.SettingsTabs.SelectTab("Jump")
	ctl.Language.SetSelected("Русский")
	if got := ctrl.Language(); got != LanguageRussian {
		t.Fatalf("language after the radio switch %v: want Russian", got)
	}
	if got := ctl.SettingsItem.Title; got != "Настройки" {
		t.Fatalf("settings title after the switch %q, want «Настройки»", got)
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabJump {
		t.Fatalf("shown tab after the switch %q: the tab selection must survive the relabel", got)
	}
	if got := ctl.FitAll.Text; got != "Вся запись" {
		t.Fatalf("fit-all label after the switch %q, want «Вся запись»", got)
	}
	if got := fmt.Sprint(ctl.Mode.Options); got != "[Кольцо Линия]" {
		t.Fatalf("mode options after the switch %s, want the Russian toolbar switch", got)
	}
	if ctrl.Selected() != "1" {
		t.Fatal("the selection must survive the switch to Russian")
	}
	ctl.Language.SetSelected("English")
	if got := ctrl.Language(); got != LanguageEnglish {
		t.Fatalf("language after switching back %v: want English", got)
	}
	if got := ctl.SettingsItem.Title; got != "Settings" {
		t.Fatalf("settings title after switching back %q, want %q", got, "Settings")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != "Jump" {
		t.Fatalf("shown tab after switching back %q, want %q", got, "Jump")
	}
	if got := ctl.FitAll.Text; got != "Whole record" {
		t.Fatalf("fit-all label after switching back %q, want %q", got, "Whole record")
	}
	if ctrl.Selected() != "1" {
		t.Fatal("the selection must survive the switch back")
	}
}
