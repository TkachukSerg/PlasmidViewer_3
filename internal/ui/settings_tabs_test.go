package ui

// Headless coverage of the «Настройки» tab strip (settings_tabs.go): the
// tabs must really separate the control groups, the area state must
// survive tab switches and collapse/reopen, the strip must keep the same
// bounded height on every tab at the 800×600 acceptance window, and heavy
// content (many annotation results, many layer groups) must scroll inside
// its pane instead of growing the area.

import (
	"fmt"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// newTabsWindow builds the window content at the given size and shows it,
// following the setup pattern of the other settings tests. The interface
// language is pinned to Russian explicitly: the scenarios built on this
// helper are the legacy Russian-wording ones (Russian tab captions and
// assertions), and the final phase made English the startup default, so
// the Russian interface is no longer implicit. Tests that drive the
// English surface switch the language explicitly after building.
func newTabsWindow(t *testing.T, rec *dnadata.Record, size fyne.Size) (fyne.Window, *Controller, *Controls) {
	t.Helper()
	ctrl := NewController(rec)
	ctrl.SetLanguage(LanguageRussian)
	w := test.NewApp().NewWindow("tabs-" + rec.Name)
	content, ctl := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(size)
	w.Show()
	w.Canvas().Capture()
	return w, ctrl, ctl
}

// TestSettingsTabsDefaultCollapsedOnViewTab pins the opening state: the
// «Настройки» area starts collapsed and the tab strip starts on «Вид».
func TestSettingsTabsDefaultCollapsedOnViewTab(t *testing.T) {
	_, _, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	if ctl.SettingsItem.Open {
		t.Fatal("the settings area must start collapsed")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabView {
		t.Fatalf("default tab %q: the area must open on «%s»", got, SettingsTabView)
	}
	ctl.Settings.Open(0)
	if !ctl.SettingsItem.Open {
		t.Fatal("Open(0) did not open the area")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabView {
		t.Fatalf("tab after open %q: opening the area must not change the tab (want «%s»)", got, SettingsTabView)
	}
}

// TestSettingsTabsSeparateGroups drives every tab and asserts through the
// canvas focus that only the shown pane's controls are reachable: a
// control of another tab is not in the widget tree at all while its pane
// is hidden, so Focus must reject it.
func TestSettingsTabsSeparateGroups(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	// The «Рестриктазы» pane builds its toggles from the catalog, so the
	// focus probe of that tab needs one loaded.
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	own := map[string]fyne.Focusable{
		SettingsTabView:        ctl.Complement,
		SettingsTabSearch:      ctl.SearchEntry,
		SettingsTabAnnotate:    ctl.AnnSearchEntry,
		SettingsTabLayers:      ctl.AnnLayers.Check("CDS"),
		SettingsTabRestriction: ctl.RestrictionShowAll,
		SettingsTabJump:        ctl.JumpEntry,
	}
	if ctl.AnnLayers.Check("CDS") == nil {
		t.Fatal("the fixture must carry a CDS group")
	}
	for label, focusable := range own {
		ctl.SettingsTabs.SelectTab(label)
		w.Canvas().Capture()
		w.Canvas().Focus(focusable)
		if w.Canvas().Focused() != focusable {
			t.Fatalf("%s: the pane control must be focusable while its tab is shown", label)
		}
		for otherLabel, other := range own {
			if otherLabel == label {
				continue
			}
			w.Canvas().Focus(other)
			if w.Canvas().Focused() == other {
				t.Fatalf("%s: the control of the %s tab must not be reachable while %s is shown",
					label, otherLabel, label)
			}
		}
	}
}

// TestSettingsTabsKeepStateAcrossSwitchesAndReopen fills every group with
// state, parks on «Слои», collapses and reopens the area and asserts that
// nothing reset: settings, queries and results, selection, map window,
// layer visibility and the shown tab itself.
func TestSettingsTabsKeepStateAcrossSwitchesAndReopen(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	ctrl.Select("2")
	view := ctrl.View()
	ctl.SeqScale.SetValue(150)
	ctl.Complement.SetChecked(false)
	ctl.Coords.SetChecked(true)

	ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	submitSearch(t, ctl, "ACG")
	searchStatus := ctl.SearchStatus.Text

	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	submitAnnSearch(t, ctl, "участок")
	annStatus := ctl.AnnSearchStatus.Text
	annRows := len(ctl.AnnSearchResults.rows())
	if annRows == 0 {
		t.Fatal("the fixture query must match at least one feature")
	}

	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	submitJump(t, ctl, "abc")
	jumpStatus := ctl.JumpStatus.Text
	if jumpStatus == "" {
		t.Fatalf("jump status empty: an invalid query must leave a visible rejection")
	}

	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	ctl.AnnLayers.Check("CDS").SetChecked(false)
	w.Canvas().Capture()

	ctl.Settings.Close(0)
	w.Canvas().Capture()
	if ctl.SettingsItem.Open {
		t.Fatal("Close(0) did not collapse the area")
	}
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabLayers {
		t.Fatalf("tab after reopen %q: the shown tab must survive collapse/reopen (want «%s»)", got, SettingsTabLayers)
	}
	if ctrl.SeqScalePct() != 150 || ctl.SeqScale.Value != 150 {
		t.Fatalf("scale ctrl=%d widget=%v: the sequence scale must survive", ctrl.SeqScalePct(), ctl.SeqScale.Value)
	}
	if ctrl.ShowComplement() || ctl.Complement.Checked {
		t.Fatal("the complement switch must stay off across collapse/reopen")
	}
	if !ctrl.ShowCoords() || !ctl.Coords.Checked {
		t.Fatal("the coordinates switch must stay on across collapse/reopen")
	}
	if ctrl.Selected() != "2" {
		t.Fatalf("selection %q: the selected feature must survive", ctrl.Selected())
	}
	if ctrl.View() != view {
		t.Fatalf("map window %+v: the settings area must not move it (want %+v)", ctrl.View(), view)
	}
	if ctl.SearchStatus.Text != searchStatus {
		t.Fatalf("search status %q: the sequence search state must survive (want %q)", ctl.SearchStatus.Text, searchStatus)
	}
	if ctl.AnnSearchStatus.Text != annStatus {
		t.Fatalf("annotation status %q: the annotation search state must survive (want %q)", ctl.AnnSearchStatus.Text, annStatus)
	}
	if got := len(ctl.AnnSearchResults.rows()); got != annRows {
		t.Fatalf("annotation results %d: the result list must survive (want %d)", got, annRows)
	}
	if ctl.JumpStatus.Text != jumpStatus {
		t.Fatalf("jump status %q: the jump state must survive (want %q)", ctl.JumpStatus.Text, jumpStatus)
	}
	if ctl.AnnLayers.Check("CDS").Checked || ctrl.AnnGroupVisible("CDS") {
		t.Fatal("the hidden CDS group must stay hidden across collapse/reopen")
	}
	w.Canvas().Focus(ctl.AnnLayers.Check("CDS"))
	if w.Canvas().Focused() != fyne.Focusable(ctl.AnnLayers.Check("CDS")) {
		t.Fatal("the «Слои» pane must be the shown one after reopen")
	}
	w.Canvas().Focus(ctl.SearchEntry)
	if w.Canvas().Focused() == fyne.Focusable(ctl.SearchEntry) {
		t.Fatal("the «Поиск ДНК» pane must stay hidden while «Слои» is shown")
	}
}

// TestSettingsTabsFixedHeightAt800x600 asserts the fixed bounded height:
// selecting any of the tabs keeps the settings area MinSize and the
// map/details geometry identical, so the split below never moves on a tab
// switch.
func TestSettingsTabsFixedHeightAt800x600(t *testing.T) {
	w, _, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	tabs := []string{SettingsTabView, SettingsTabSearch, SettingsTabAnnotate, SettingsTabLayers, SettingsTabJump, SettingsTabAbout}
	var (
		refMin      fyne.Size
		refMapPos   = ctl.Map.Position()
		refDetPos   = ctl.Details.Position()
		refMapSize  = ctl.Map.Size()
		refDetSize  = ctl.Details.Size()
		refSettings = true
	)
	for _, label := range tabs {
		ctl.SettingsTabs.SelectTab(label)
		w.Canvas().Capture()
		if refSettings {
			refMin = ctl.Settings.MinSize()
			refSettings = false
			continue
		}
		if got := ctl.Settings.MinSize(); got != refMin {
			t.Fatalf("%s: settings MinSize %v differs from %v on another tab", label, got, refMin)
		}
		if ctl.Map.Position() != refMapPos || ctl.Details.Position() != refDetPos {
			t.Fatalf("%s: map/details moved: map %v details %v", label, ctl.Map.Position(), ctl.Details.Position())
		}
		if ctl.Map.Size() != refMapSize || ctl.Details.Size() != refDetSize {
			t.Fatalf("%s: map/details resized: map %v details %v", label, ctl.Map.Size(), ctl.Details.Size())
		}
		if ctl.Map.Size().Height < 200 {
			t.Fatalf("%s: map height %.1f at 800×600 with the area open is unusable", label, ctl.Map.Size().Height)
		}
	}
}

// manyTypesRecord builds a record with 60 features spread over 25 ordinary
// GenBank types: enough annotation results and layer groups to prove the
// panes stay bounded. None of the types is an explicit site key, so every
// feature lands in its own type group.
func manyTypesRecord() *dnadata.Record {
	types := []string{
		"gene", "CDS", "tRNA", "rRNA", "exon", "intron", "mRNA",
		"ncRNA", "repeat_region", "mobile_element", "stem_loop", "prim_transcript",
		"transcript", "misc_feature", "regulatory", "source", "sig_peptide",
		"mat_peptide", "variation", "est", "mrna", "D-loop", "iDNA",
		"rough_scramble", "rearranged",
	}
	feats := make([]dnadata.Feature, 0, 60)
	for i := 0; i < 60; i++ {
		feats = append(feats, dnadata.Feature{
			ID:   fmt.Sprintf("f%d", i),
			Name: fmt.Sprintf("Участок %d", i),
			Type: types[i%len(types)],
			Intervals: []dnadata.Interval{{
				Start: i * 10, End: i*10 + 5,
			}},
		})
	}
	return &dnadata.Record{
		Name:     "pv-many-types",
		Topology: dnadata.TopologyLinear,
		Sequence: strings.Repeat("ACGT", 250),
		Features: feats,
	}
}

// TestSettingsTabsBoundedWithManyResultsAndLayers fills the «Аннотации»
// results list and the «Слои» check list beyond what fits the panes and
// asserts the strip height and the map/details geometry do not grow: the
// heavy content scrolls inside its own pane.
func TestSettingsTabsBoundedWithManyResultsAndLayers(t *testing.T) {
	w, _, ctl := newTabsWindow(t, manyTypesRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	if got := len(ctl.AnnLayers.checks); got != 25 {
		t.Fatalf("layer groups %d: the fixture must produce 25 type groups", got)
	}
	layersMin := ctl.Settings.MinSize()
	layersScrollH := ctl.AnnLayers.listScroll.Size().Height
	if layersScrollH <= 0 || layersScrollH > settingsPaneHeight {
		t.Fatalf("layer list scroll height %.1f: the check list must stay inside the pane", layersScrollH)
	}
	refMapSize, refDetSize := ctl.Map.Size(), ctl.Details.Size()

	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()
	annScrollH := ctl.AnnSearchResults.scroll.Size().Height
	submitAnnSearch(t, ctl, "Участок")
	w.Canvas().Capture()

	if got := len(ctl.AnnSearchResults.rows()); got != 60 {
		t.Fatalf("annotation results %d: the query must match all 60 features", got)
	}
	if got := ctl.Settings.MinSize(); got != layersMin {
		t.Fatalf("settings MinSize %v grew to %v with 60 results", layersMin, got)
	}
	if got := ctl.AnnSearchResults.scroll.Size().Height; got != annScrollH {
		t.Fatalf("results scroll height %.1f grew to %.1f with 60 rows", annScrollH, got)
	}
	if got := ctl.AnnSearchResults.scroll.Size().Height; got > settingsPaneHeight {
		t.Fatalf("results scroll height %.1f exceeds the pane height %.1f", got, settingsPaneHeight)
	}
	if ctl.Map.Size() != refMapSize || ctl.Details.Size() != refDetSize {
		t.Fatalf("map/details resized with heavy content: map %v details %v", ctl.Map.Size(), ctl.Details.Size())
	}
	if got := ctl.AnnLayers.listScroll.Size().Height; got > settingsPaneHeight {
		t.Fatalf("layer list scroll height %.1f exceeds the pane height %.1f", got, settingsPaneHeight)
	}
}
