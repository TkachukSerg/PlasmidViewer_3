package ui

// Annotation-search tests (spec §3): name/type matching, the results list
// content, result taps reusing the map's feature selection, and the reset
// on record replacement.

import (
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// annFixture is a neutral circular record for the annotation-search tests:
// 100 bp with typed features in mixed-case Latin and Cyrillic names, one
// compound feature wrapping the origin, one reverse-strand feature and one
// typeless feature, so the tests cover name matching, type matching, case
// insensitivity, multi-part coordinates and the strand label.
func annFixture() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Тест-запись АН",
		Topology: dnadata.TopologyCircular,
		Sequence: strings.Repeat("ACGT", 25),
		Features: []dnadata.Feature{
			{ID: "1", Name: "Участок А", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 9, End: 19}},
				Color:     color.RGBA{R: 126, G: 200, B: 169, A: 255}},
			{ID: "2", Name: "gene-2", Type: "gene", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 29, End: 39}},
				Color:     color.RGBA{R: 168, G: 150, B: 220, A: 255}},
			{ID: "3", Name: "rep_origin", Type: "rep_origin", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 97, End: 100}, {Start: 0, End: 3}},
				Color:     color.RGBA{R: 230, G: 160, B: 120, A: 255}},
			{ID: "4", Name: "misc_element", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 49, End: 59}},
				Color:     color.RGBA{R: 150, G: 170, B: 190, A: 255}},
		},
	}
}

// submitAnnSearch types text into the annotation-search entry and submits
// it the way the «Найти» button does.
func submitAnnSearch(t *testing.T, ctl *Controls, text string) {
	t.Helper()
	ctl.AnnSearchEntry.SetText(text)
	test.Tap(ctl.AnnSearchFind)
}

// TestAnnSearchMatchNameTypeCaseAndEmpty checks the matching rules through
// the controller: a trimmed case-insensitive substring of the name or the
// type matches, results keep record order, and an empty query matches
// nothing.
func TestAnnSearchMatchNameTypeCaseAndEmpty(t *testing.T) {
	ctrl := NewController(annFixture())

	// Empty (or whitespace-only) query: no results at all.
	ctrl.RunAnnotationSearch("")
	if len(ctrl.AnnotationResults()) != 0 || ctrl.AnnotationQuery() != "" {
		t.Fatalf("empty query: %d results, query %q", len(ctrl.AnnotationResults()), ctrl.AnnotationQuery())
	}
	ctrl.RunAnnotationSearch("   ")
	if len(ctrl.AnnotationResults()) != 0 {
		t.Fatalf("whitespace query: %d results, want 0", len(ctrl.AnnotationResults()))
	}

	// Name, case-insensitive substring.
	ctrl.RunAnnotationSearch("участок")
	if ids := featureIDs(ctrl.AnnotationResults()); len(ids) != 1 || ids[0] != "1" {
		t.Fatalf("query «участок»: %v, want [1]", ids)
	}
	// Type, lowercase against an uppercase type.
	ctrl.RunAnnotationSearch("cds")
	if ids := featureIDs(ctrl.AnnotationResults()); len(ids) != 1 || ids[0] != "1" {
		t.Fatalf("query «cds»: %v, want [1] (type match)", ids)
	}
	// The name and the type of one feature both match; the typeless
	// feature matches by name only.
	ctrl.RunAnnotationSearch("gene")
	if ids := featureIDs(ctrl.AnnotationResults()); len(ids) != 1 || ids[0] != "2" {
		t.Fatalf("query «gene»: %v, want [2]", ids)
	}
	// Several matches, in record order: «e» is inside gene-2,
	// rep_origin and misc_element.
	ctrl.RunAnnotationSearch("E")
	if ids := featureIDs(ctrl.AnnotationResults()); len(ids) != 3 || ids[0] != "2" || ids[1] != "3" || ids[2] != "4" {
		t.Fatalf("query «E»: %v, want [2 3 4] in record order", ids)
	}
	// The query is trimmed and reported as trimmed.
	ctrl.RunAnnotationSearch("  elem ")
	if ctrl.AnnotationQuery() != "elem" {
		t.Fatalf("query %q, want trimmed «elem»", ctrl.AnnotationQuery())
	}
	if ids := featureIDs(ctrl.AnnotationResults()); len(ids) != 1 || ids[0] != "4" {
		t.Fatalf("query «elem»: %v, want [4]", ids)
	}
}

// featureIDs extracts the feature IDs in order.
func featureIDs(feats []dnadata.Feature) []string {
	out := make([]string, 0, len(feats))
	for _, f := range feats {
		out = append(out, f.ID)
	}
	return out
}

// TestAnnSearchDoesNotTouchSelectionViewOrSequenceSearch checks that the
// annotation search is fully independent: it leaves the selection, the
// linear window and an active sequence search untouched.
func TestAnnSearchDoesNotTouchSelectionViewOrSequenceSearch(t *testing.T) {
	rec := demo.Record()
	ctrl := NewController(rec)
	ctrl.SetMode(ModeLine)
	ctrl.Select("C")
	view := ctrl.View()
	if err := ctrl.RunSearch(rec.Sequence[500:505]); err != nil {
		t.Fatal(err)
	}
	before := ctrl.SearchVersion()

	ctrl.RunAnnotationSearch("участок")
	if len(ctrl.AnnotationResults()) == 0 {
		t.Fatal("annotation search found nothing on the demo record")
	}
	if ctrl.Selected() != "C" {
		t.Fatalf("selection changed to %q", ctrl.Selected())
	}
	if ctrl.View() != view {
		t.Fatalf("view changed to %+v", ctrl.View())
	}
	if ctrl.SearchVersion() != before || len(ctrl.SearchMatches()) != 8 {
		t.Fatal("annotation search touched the sequence search")
	}
}

// TestAnnSearchResultRowText checks the row content: the same
// «name · one-based inclusive coordinates · strand» summary as the
// details-panel header, with every part of a compound feature.
func TestAnnSearchResultRowText(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(annFixture())
	w := test.NewApp().NewWindow("ann-rows")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()

	submitAnnSearch(t, ctl, "o")
	// «o» matches rep_origin by name and type; the row shows both parts
	// of the origin-wrapping feature and the strand.
	rows := ctl.AnnSearchResults.rows()
	if len(rows) != 1 {
		t.Fatalf("results rows: %d, want 1", len(rows))
	}
	row := rows[0]
	want := annotationSummary(LanguageRussian, ctrl.AnnotationResults()[0])
	if row.label.Text != want {
		t.Fatalf("row text %q, want %q", row.label.Text, want)
	}
	for _, part := range []string{"rep_origin", "98–100", "1–3", "прямая цепь"} {
		if !strings.Contains(row.label.Text, part) {
			t.Fatalf("row text %q lacks %q", row.label.Text, part)
		}
	}
	// The status counts the matches.
	if ctl.AnnSearchStatus.Text != "Аннотаций: 1" {
		t.Fatalf("status %q, want «Аннотаций: 1»", ctl.AnnSearchStatus.Text)
	}
}

// TestAnnSearchResultSelectsAndReveals drives the results list through
// the test driver: tapping a row selects the feature like a map click and
// scrolls the details panel to it; tapping the same row again re-selects
// and re-scrolls even though the feature is already selected.
func TestAnnSearchResultSelectsAndReveals(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annFixture())
	w := test.NewApp().NewWindow("ann-select")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()

	submitAnnSearch(t, ctl, "e")
	rows := ctl.AnnSearchResults.rows()
	if len(rows) != 3 {
		t.Fatalf("results rows: %d, want 3", len(rows))
	}

	// Tap the third row (misc_element, start 49): selection and scroll.
	test.Tap(rows[2])
	if ctrl.Selected() != "4" {
		t.Fatalf("row tap selected %q, want «4»", ctrl.Selected())
	}
	assertStartVisible := func(when string) {
		t.Helper()
		lo, hi := ctl.Details.VisibleRange()
		if 49 < lo || 49 >= hi {
			t.Fatalf("%s: feature start 49 outside visible range [%d,%d)", when, lo, hi)
		}
	}
	assertStartVisible("after first row tap")

	// Scroll the panel away, then tap the same row again: the selection
	// is unchanged, but the panel must scroll back to the feature.
	scrollPanel(ctl.Details, -6)
	lo, hi := ctl.Details.VisibleRange()
	if 49 >= lo && 49 < hi {
		t.Fatal("setup: scrolling away did not move feature start out of view")
	}
	test.Tap(rows[2])
	if ctrl.Selected() != "4" {
		t.Fatalf("re-tap changed the selection to %q", ctrl.Selected())
	}
	assertStartVisible("after re-tap on the selected feature")

	// The first row selects its own feature.
	test.Tap(rows[0])
	if ctrl.Selected() != "2" {
		t.Fatalf("first row tap selected %q, want «2»", ctrl.Selected())
	}
}

// TestAnnSearchRecordReplacementClearsResults checks that exchanging the
// record drops the stale results, the status and the rows; the entry text
// is kept, like the sequence-search entry.
func TestAnnSearchRecordReplacementClearsResults(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annFixture())
	w := test.NewApp().NewWindow("ann-swap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()

	submitAnnSearch(t, ctl, "участок")
	if len(ctl.AnnSearchResults.rows()) != 1 {
		t.Fatalf("setup: %d rows, want 1", len(ctl.AnnSearchResults.rows()))
	}
	// A mode switch keeps the results; only record replacement clears them.
	ctrl.SetMode(ModeLine)
	if len(ctl.AnnSearchResults.rows()) != 1 || ctrl.AnnotationQuery() != "участок" {
		t.Fatal("mode switch cleared the annotation results")
	}
	ctrl.SetRecord(demo.Record())
	if len(ctrl.AnnotationResults()) != 0 || ctrl.AnnotationQuery() != "" {
		t.Fatal("record replacement kept the old annotation results")
	}
	if n := len(ctl.AnnSearchResults.rows()); n != 0 {
		t.Fatalf("record replacement left %d result rows", n)
	}
	if ctl.AnnSearchStatus.Text != "" {
		t.Fatalf("status after replacement %q, want empty", ctl.AnnSearchStatus.Text)
	}
	if ctl.AnnSearchEntry.Text != "участок" {
		t.Fatalf("entry text %q, want it kept", ctl.AnnSearchEntry.Text)
	}
}

// TestAnnSearchNoMatchesEmptyQuery checks the status for a query without
// matches and that an empty query clears both results and status.
func TestAnnSearchNoMatchesEmptyQuery(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(annFixture())
	w := test.NewApp().NewWindow("ann-empty")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()

	submitAnnSearch(t, ctl, "нет-такой-аннотации")
	if n := len(ctl.AnnSearchResults.rows()); n != 0 {
		t.Fatalf("unmatched query: %d rows, want 0", n)
	}
	if ctl.AnnSearchStatus.Text != "Аннотаций: 0" {
		t.Fatalf("status %q, want «Аннотаций: 0»", ctl.AnnSearchStatus.Text)
	}

	submitAnnSearch(t, ctl, "  ")
	if len(ctl.AnnSearchResults.rows()) != 0 || ctl.AnnSearchStatus.Text != "" {
		t.Fatalf("empty query kept results or status: rows %d, status %q",
			len(ctl.AnnSearchResults.rows()), ctl.AnnSearchStatus.Text)
	}
	if ctrl.AnnotationQuery() != "" {
		t.Fatalf("empty query kept %q", ctrl.AnnotationQuery())
	}
}

// TestAnnSearchFindButtonMatchesSequenceSearchRow pins the «Аннотации»
// pane layout: the «Найти» button sits in the row right below the query
// entry — the canvas position the sequence-search tab gives its own
// «Найти» button (see searchBox/annBox in content.go) — instead of at the
// pane bottom below the results list. The button row keeps the query
// entry above and the results list below it.
func TestAnnSearchFindButtonMatchesSequenceSearchRow(t *testing.T) {
	// The tab is selected through the Russian caption constants, so the
	// interface is pinned to Russian explicitly (see settings_tabs.go).
	faces := testFaces(t)
	ctrl := newRussianController(annFixture())
	w := test.NewApp().NewWindow("ann-find-row")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	drv := fyne.CurrentApp().Driver()

	// The sequence-search reference: the «Найти» canvas position while its
	// own tab is shown.
	ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	w.Canvas().Capture()
	seqFind := drv.AbsolutePositionForObject(ctl.SearchFind)

	ctl.SettingsTabs.SelectTab(SettingsTabAnnotate)
	w.Canvas().Capture()
	annFind := drv.AbsolutePositionForObject(ctl.AnnSearchFind)

	if annFind.Y != seqFind.Y {
		t.Fatalf("annotation «Найти» at y %.1f, sequence-search «Найти» at y %.1f: the button must sit on the DNA Search tab row", annFind.Y, seqFind.Y)
	}
	// The button row stays between the query entry and the results list.
	entry := ctl.AnnSearchEntry
	entryBottom := drv.AbsolutePositionForObject(entry).Y + entry.Size().Height
	if annFind.Y < entryBottom {
		t.Fatalf("annotation «Найти» (y %.1f) overlaps the query entry (bottom %.1f)", annFind.Y, entryBottom)
	}
	list := ctl.AnnSearchResults.scroll
	listTop := drv.AbsolutePositionForObject(list).Y
	if annFind.Y+ctl.AnnSearchFind.Size().Height > listTop {
		t.Fatalf("annotation «Найти» (bottom %.1f) overlaps the results list (top %.1f)",
			annFind.Y+ctl.AnnSearchFind.Size().Height, listTop)
	}
}
