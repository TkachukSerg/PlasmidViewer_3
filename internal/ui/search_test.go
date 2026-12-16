package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqsearch"
)

// Search band colours, mirroring the unexported renderer/panel palette:
// the tests assert the exact pixels, so they must not drift from them.
var (
	searchMapColor        = color.RGBA{R: 255, G: 190, B: 0, A: 255}
	searchMapCurrentColor = color.RGBA{R: 235, G: 95, B: 20, A: 255}
	searchPanelStroke     = color.RGBA{R: 200, G: 140, B: 0, A: 255}
	searchPanelCurStroke  = color.RGBA{R: 190, G: 70, B: 10, A: 255}
)

// searchFixture is a neutral circular record for the search UI tests: a
// 20-base sequence in which the query TACG occurs three times inside and
// once across the origin (start 19, wrapping to 0..2), plus one plain
// feature to check that search navigation leaves the annotation selection
// untouched.
func searchFixture() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Тест-запись PQ",
		Topology: dnadata.TopologyCircular,
		Sequence: "ACGTACGTACGTACGTTTTT",
		Features: []dnadata.Feature{
			{ID: "X", Name: "Участок X", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 8, End: 14}},
				Color:     color.RGBA{R: 126, G: 200, B: 169, A: 255}},
		},
	}
}

// submitSearch types text into the search entry and submits it the way the
// «Найти» button does.
func submitSearch(t *testing.T, ctl *Controls, text string) {
	t.Helper()
	ctl.SearchEntry.SetText(text)
	test.Tap(ctl.SearchFind)
}

func countPixels(img image.Image, target color.RGBA) int {
	rgba, ok := img.(*image.RGBA)
	if !ok {
		return -1
	}
	n := 0
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := rgba.RGBAAt(x, y)
			if c.R == target.R && c.G == target.G && c.B == target.B {
				n++
			}
		}
	}
	return n
}

// TestSearchRunCountNavigationAndWrap drives the «Настройки» search row
// through the test driver: submitting a query reports the count and the
// current ordinal, «Далее»/«Назад» step through the matches and the
// navigation wraps around at both ends.
func TestSearchRunCountNavigationAndWrap(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(searchFixture())
	w := test.NewApp().NewWindow("search")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// «Назад»/«Далее» start disabled without a search.
	if !ctl.SearchBack.Disabled() || !ctl.SearchNext.Disabled() {
		t.Fatal("navigation buttons must start disabled")
	}

	// TACG occurs 4 times on the fixture ring (3 inside, 1 across the
	// origin); the query is typed lower-case to check case-insensitivity.
	submitSearch(t, ctl, " tacg ")
	cur, total := ctrl.SearchPosition()
	if cur != 1 || total != 4 {
		t.Fatalf("after search: position %d/%d, want 1/4", cur, total)
	}
	want := "Совпадений: 4 · 1 / 4"
	if ctl.SearchStatus.Text != want {
		t.Fatalf("status %q, want %q", ctl.SearchStatus.Text, want)
	}
	if ctl.SearchBack.Disabled() || ctl.SearchNext.Disabled() {
		t.Fatal("navigation buttons must enable with matches")
	}

	// «Далее» steps forward, «Назад» back.
	test.Tap(ctl.SearchNext)
	if cur, _ := ctrl.SearchPosition(); cur != 2 {
		t.Fatalf("«Далее»: position %d, want 2", cur)
	}
	test.Tap(ctl.SearchBack)
	if cur, _ := ctrl.SearchPosition(); cur != 1 {
		t.Fatalf("«Назад»: position %d, want 1", cur)
	}

	// Wrap: from the first match «Назад» jumps to the last, from the
	// last «Далее» jumps back to the first.
	test.Tap(ctl.SearchBack)
	if cur, _ := ctrl.SearchPosition(); cur != 4 {
		t.Fatalf("«Назад» from the first match: position %d, want 4 (wrap)", cur)
	}
	test.Tap(ctl.SearchNext)
	if cur, _ := ctrl.SearchPosition(); cur != 1 {
		t.Fatalf("«Далее» from the last match: position %d, want 1 (wrap)", cur)
	}
	if !strings.Contains(ctl.SearchStatus.Text, "4 · 1 / 4") {
		t.Fatalf("status after wrap: %q", ctl.SearchStatus.Text)
	}
}

// TestSearchInvalidInputKeepsPreviousState checks that a rejected query
// reports the problem, keeps the previous valid search, selection and view
// untouched, and that a whitespace-only query clears the search.
func TestSearchInvalidInputKeepsPreviousState(t *testing.T) {
	faces := testFaces(t)
	rec := searchFixture()
	ctrl := newRussianController(rec)
	w := test.NewApp().NewWindow("search-invalid")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	ctrl.Select("X")
	submitSearch(t, ctl, "TACG")
	before := ctrl.SearchVersion()
	view := ctrl.View()

	submitSearch(t, ctl, "T1CG")
	if !strings.Contains(ctl.SearchStatus.Text, "допустимы только буквы") {
		t.Fatalf("invalid query status %q", ctl.SearchStatus.Text)
	}
	if ctrl.SearchVersion() != before {
		t.Fatal("invalid query changed the search state")
	}
	if ctrl.SearchQuery() != "TACG" || len(ctrl.SearchMatches()) != 4 {
		t.Fatalf("invalid query replaced the previous search: %q %v",
			ctrl.SearchQuery(), ctrl.SearchMatches())
	}
	if ctrl.Selected() != "X" || ctrl.View() != view {
		t.Fatal("invalid query touched the selection or the view")
	}

	// A whitespace-only query clears the search entirely.
	submitSearch(t, ctl, "   ")
	if ctrl.SearchQuery() != "" || len(ctrl.SearchMatches()) != 0 {
		t.Fatal("empty query did not clear the search")
	}
	if ctl.SearchStatus.Text != "" {
		t.Fatalf("cleared status %q, want empty", ctl.SearchStatus.Text)
	}
	if !ctl.SearchBack.Disabled() || !ctl.SearchNext.Disabled() {
		t.Fatal("navigation buttons must disable after clearing")
	}
	if ctrl.Selected() != "X" {
		t.Fatal("clearing the search must not touch the selection")
	}
}

// TestSearchDetailsFollowMatchIndependentOfSelection checks that search
// navigation scrolls the details panel to each match — including when the
// same annotation feature stays selected — and that the panel shows the
// match in the search style, not the selection style.
func TestSearchDetailsFollowMatchIndependentOfSelection(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	query := rec.Sequence[500:505] // 8 matches, first at 500, last at 3958
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("search-sync")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Select an annotation, then search: navigation must not change it.
	ctrl.Select("A")
	submitSearch(t, ctl, strings.ToLower(query))
	p := ctl.Details
	matches := ctrl.SearchMatches()
	if len(matches) != 8 {
		t.Fatalf("demo query %q: %d matches, want 8", query, len(matches))
	}
	if ctrl.Selected() != "A" {
		t.Fatal("search must not change the selection")
	}

	// Step through every match: the panel scrolls so the match start is
	// visible even though feature A stays selected throughout.
	for i := 0; i < 8; i++ {
		m := matches[i]
		lo, hi := p.VisibleRange()
		if m.Parts[0].Start < lo || m.Parts[0].Start >= hi {
			t.Fatalf("match %d start %d outside visible range [%d,%d)", i, m.Parts[0].Start, lo, hi)
		}
		if ctrl.Selected() != "A" {
			t.Fatalf("navigation step %d changed the selection to %q", i, ctrl.Selected())
		}
		test.Tap(ctl.SearchNext)
	}
	// Wrap from the last match back to the first scrolls back too.
	lo, hi := p.VisibleRange()
	if first := matches[0].Parts[0].Start; first < lo || first >= hi {
		t.Fatalf("first match start %d outside visible range [%d,%d) after wrap", first, lo, hi)
	}

	// The panel paints the search outlines for every match and the current
	// one in the darker colour; clearing removes them.
	// Generate at the panel's logical size: the renderer scales by
	// width, so a smaller device size would clip the rows below.
	img := p.generate(int(p.Size().Width), int(p.Size().Height))
	if n := countPixels(img, searchPanelStroke); n == 0 {
		t.Fatal("details panel shows no search outlines")
	}
	if n := countPixels(img, searchPanelCurStroke); n == 0 {
		t.Fatal("details panel shows no current-match outline")
	}
	submitSearch(t, ctl, "   ")
	img = p.generate(int(p.Size().Width), int(p.Size().Height))
	if n := countPixels(img, searchPanelStroke) + countPixels(img, searchPanelCurStroke); n != 0 {
		t.Fatalf("cleared search left %d search outline pixels", n)
	}

	// The same scroll contract holds at the smaller window size.
	ctrl2 := NewController(rec)
	w2 := test.NewApp().NewWindow("search-sync-small")
	c2, ctl2 := NewContentControls(ctrl2, faces)
	w2.SetContent(c2)
	w2.Resize(fyne.NewSize(800, 600))
	w2.Show()
	w2.Canvas().Capture()
	submitSearch(t, ctl2, query)
	lo2, hi2 := ctl2.Details.VisibleRange()
	if first := ctrl2.SearchMatches()[0].Parts[0].Start; first < lo2 || first >= hi2 {
		t.Fatalf("small window: match start %d outside visible range [%d,%d)", first, lo2, hi2)
	}
	test.Tap(ctl2.SearchNext)
	lo2, hi2 = ctl2.Details.VisibleRange()
	if second := ctrl2.SearchMatches()[1].Parts[0].Start; second < lo2 || second >= hi2 {
		t.Fatalf("small window: second match start %d outside visible range [%d,%d)", second, lo2, hi2)
	}
}

// TestSearchSubmitBeforeFirstPaintFollowsMatch covers the shot scenario:
// a selection is made and the query submitted before the panel has ever
// been laid out. The first paint must end on the current match — the
// selection scroll must not win — because the search was the later
// action.
func TestSearchSubmitBeforeFirstPaintFollowsMatch(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	ctrl := NewController(rec)
	ctrl.SetMode(ModeRing)
	ctrl.Select("C")
	w := test.NewApp().NewWindow("search-first-paint")
	content, ctl := NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	submitSearch(t, ctl, rec.Sequence[500:505])
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	lo, hi := ctl.Details.VisibleRange()
	if start := ctrl.SearchMatches()[0].Parts[0].Start; start < lo || start >= hi {
		t.Fatalf("first paint left the panel on [%d,%d), match start %d not visible", lo, hi, start)
	}
	if ctrl.Selected() != "C" {
		t.Fatalf("selection changed to %q", ctrl.Selected())
	}
}

// TestSearchMapHighlightsAndClip checks the map side: the ring draws the
// match bands in the search colours, the linear map clips them to the
// visible window, and clearing the search removes them.
func TestSearchMapHighlightsAndClip(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	query := rec.Sequence[2000:2006] // a single match at 2000
	matches := seqsearch.Find(rec, query)
	if len(matches) != 1 {
		t.Fatalf("fixture query %q: %d matches, want 1", query, len(matches))
	}

	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("search-map")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Ring: the match draws a band in the current colour.
	submitSearch(t, ctl, " "+strings.ToLower(query)+" ")
	m := ctl.Map
	img := m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, searchMapCurrentColor); n == 0 {
		t.Fatal("ring map shows no current-match band")
	}

	// Linear with a window that excludes the match: nothing is drawn.
	ctrl.SetMode(ModeLine)
	ctrl.SetView(mapgeom.View{Start: 0, End: 50})
	w.Canvas().Capture()
	img = m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, searchMapColor) + countPixels(img, searchMapCurrentColor); n != 0 {
		t.Fatalf("cropped linear view left %d search pixels", n)
	}
	// A window around the match shows its band.
	ctrl.SetView(mapgeom.View{Start: 1800, End: 2300})
	w.Canvas().Capture()
	img = m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, searchMapColor) + countPixels(img, searchMapCurrentColor); n == 0 {
		t.Fatal("linear window around the match shows no search band")
	}

	// Clearing removes the bands in both modes.
	submitSearch(t, ctl, "")
	ctrl.SetMode(ModeRing)
	w.Canvas().Capture()
	img = m.generate(int(m.Size().Width), int(m.Size().Height))
	if n := countPixels(img, searchMapColor) + countPixels(img, searchMapCurrentColor); n != 0 {
		t.Fatalf("cleared search left %d search pixels on the ring", n)
	}
}

// TestSearchTopologyFollowsRecordNotMode checks that a linear record
// never wraps its search at the origin, even when displayed as a ring,
// while the same text on a circular record does.
func TestSearchTopologyFollowsRecordNotMode(t *testing.T) {
	faces := testFaces(t)
	circ := searchFixture()
	lin := searchFixture()
	lin.Topology = dnadata.TopologyLinear

	cCtrl := NewController(circ)
	if err := cCtrl.RunSearch("TACG"); err != nil {
		t.Fatal(err)
	}
	if _, total := cCtrl.SearchPosition(); total != 4 {
		t.Fatalf("circular record: %d matches, want 4 (one across the origin)", total)
	}
	cCtrl.SetMode(ModeLine) // display switch must not change the topology
	cCtrl.SetMode(ModeRing)
	if _, total := cCtrl.SearchPosition(); total != 4 {
		t.Fatalf("circular record after mode switches: %d matches, want 4", total)
	}

	lCtrl := NewController(lin)
	if err := lCtrl.RunSearch("TACG"); err != nil {
		t.Fatal(err)
	}
	if _, total := lCtrl.SearchPosition(); total != 3 {
		t.Fatalf("linear record: %d matches, want 3 (no origin wrap)", total)
	}
	lCtrl.SetMode(ModeRing) // shown as a ring, but still no wrap
	if _, total := lCtrl.SearchPosition(); total != 3 {
		t.Fatalf("linear record shown as ring: %d matches, want 3", total)
	}
	_ = faces
}

// TestSearchRecordReplacementClearsResults checks that exchanging the
// record invalidates the old search results and the status label.
func TestSearchRecordReplacementClearsResults(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(searchFixture())
	w := test.NewApp().NewWindow("search-swap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	submitSearch(t, ctl, "TACG")
	if _, total := ctrl.SearchPosition(); total != 4 {
		t.Fatalf("setup: %d matches", total)
	}
	ctrl.SetRecord(demo.Record())
	if ctrl.SearchQuery() != "" || len(ctrl.SearchMatches()) != 0 {
		t.Fatal("record replacement kept the old search results")
	}
	if ctl.SearchStatus.Text != "" {
		t.Fatalf("status after replacement %q, want empty", ctl.SearchStatus.Text)
	}
	if !ctl.SearchBack.Disabled() || !ctl.SearchNext.Disabled() {
		t.Fatal("navigation buttons must disable after record replacement")
	}
}

// TestSearchLinearAutoPanKeepsSpan checks that navigating to a match
// outside the linear window pans the window onto it without changing the
// zoom span.
func TestSearchLinearAutoPanKeepsSpan(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	query := rec.Sequence[100:106] // matches at 100 and 3483
	ctrl := NewController(rec)
	ctrl.SetMode(ModeLine)
	w := test.NewApp().NewWindow("search-pan")
	content, _ := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	if err := ctrl.RunSearch(query); err != nil {
		t.Fatal(err)
	}
	matches := ctrl.SearchMatches()
	if len(matches) < 2 {
		t.Fatalf("query %q: %d matches, want ≥2", query, len(matches))
	}
	span := 250
	// Park the window at the record start, away from the second match.
	ctrl.SetView(mapgeom.View{Start: 0, End: span})
	s1 := matches[1].Parts[0].Start
	if s1 >= ctrl.View().Start && s1 < ctrl.View().End {
		t.Fatalf("second match start %d already inside the parked window", s1)
	}
	ctrl.NextMatch()
	v := ctrl.View()
	if v.Span() != span {
		t.Fatalf("auto pan changed the span: %d -> %d", span, v.Span())
	}
	if s1 < v.Start || s1 >= v.End {
		t.Fatalf("match start %d outside window [%d,%d) after auto pan", s1, v.Start, v.End)
	}
}
