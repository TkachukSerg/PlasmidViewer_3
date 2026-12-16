package ui

// Headless coverage of the restriction-enzyme recognition layer (spec §8):
// the catalog-driven controller state (hidden by default, per-enzyme and
// show/hide-all toggles, record-bound occurrences), the «Рестриктазы»
// settings tab (toggles, buttons, localized diagnostic of a missing
// catalog) and the tooltip wording. The layer is display-only: none of
// these tests may observe a change in the record, its features or the
// annotation layers.

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/rencat"
)

// restrictionTestCatalog writes a two-enzyme catalog to a temp file and
// loads it: the layer must work from any catalog content, never from a
// hardcoded enzyme list.
func restrictionTestCatalog(t *testing.T) *rencat.Catalog {
	t.Helper()
	data := []byte(`{"version": 1, "source": "test fixture", "enzymes": [` +
		`{"name": "EcoRI", "motif": "GAATTC"}, ` +
		`{"name": "NotI", "motif": "GCGGCCGC"}]}`)
	path := filepath.Join(t.TempDir(), rencat.FileName)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	cat, err := rencat.Load(path)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return cat
}

// restrictionFixture builds a circular record carrying one EcoRI site and
// one NotI site crossing the origin, plus a CDS feature so the annotation
// layers have something to lose if the layer ever mutated them.
func restrictionFixture() *dnadata.Record {
	seq := []byte(demo.PlaceholderSequence(3000))
	copy(seq[100:], []byte("GAATTC"))
	copy(seq[2996:], []byte("GCGG"))
	copy(seq[:4], []byte("CCGC"))
	return &dnadata.Record{
		Name:     "Рестриктазы-фикстура",
		Sequence: string(seq),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 190, G: 30, B: 30, A: 255}},
		},
	}
}

// TestRestrictionLayerStartsHidden pins the spec §8 initial state: after
// the catalog loads, every enzyme is hidden and the placement input is an
// empty non-nil slice (the layer reserves its track but paints nothing).
func TestRestrictionLayerStartsHidden(t *testing.T) {
	rec := restrictionFixture()
	before := rec.Sequence
	ctrl := NewController(rec)
	cat := restrictionTestCatalog(t)
	ctrl.SetRestrictionCatalog(cat, nil)
	if err := ctrl.RestrictionCatalogError(); err != nil {
		t.Fatalf("load error %v: the fixture catalog must load", err)
	}
	for _, e := range cat.Enzymes {
		if ctrl.RestrictionVisible(e.Name) {
			t.Fatalf("%s visible by default: the layer must start hidden", e.Name)
		}
	}
	sites := ctrl.RestrictionSites(rec)
	if sites == nil {
		t.Fatal("RestrictionSites nil with a loaded catalog: the layer must reserve its track")
	}
	if len(sites) != 0 {
		t.Fatalf("%d occurrences with every enzyme hidden: want none", len(sites))
	}
	if rec.Sequence != before {
		t.Fatal("the layer mutated the record sequence")
	}
}

// TestRestrictionToggles drive the per-enzyme visibility and the show/hide
// all buttons: one set of toggles feeds the placement input of every view.
func TestRestrictionToggles(t *testing.T) {
	rec := restrictionFixture()
	ctrl := NewController(rec)
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	v0 := ctrl.RestrictionVersion()
	ctrl.SetRestrictionVisibleAll(true)
	if ctrl.RestrictionVersion() == v0 {
		t.Fatal("show-all did not bump the restriction version")
	}
	sites := ctrl.RestrictionSites(rec)
	// EcoRI @100 once, NotI wrapping the origin once (two parts).
	if len(sites) != 2 {
		t.Fatalf("%d occurrences with both enzymes shown: want 2 (%v)", len(sites), sites)
	}
	notI := 0
	for _, s := range sites {
		switch s.Enzyme {
		case "EcoRI":
			if !s.Reverse && len(s.Parts) != 1 {
				t.Errorf("EcoRI occurrence %+v: want one forward part", s)
			}
		case "NotI":
			notI++
			if len(s.Parts) != 2 {
				t.Errorf("origin-wrapping NotI occurrence %+v: want two parts", s)
			}
		default:
			t.Errorf("unexpected enzyme %q in the placement input", s.Enzyme)
		}
	}
	if notI != 1 {
		t.Fatalf("%d NotI occurrences: want the wrap deduplicated to one result", notI)
	}
	ctrl.SetRestrictionVisible("EcoRI", false)
	sites = ctrl.RestrictionSites(rec)
	if len(sites) != 1 || sites[0].Enzyme != "NotI" {
		t.Fatalf("hiding EcoRI left %+v: want the NotI occurrence only", sites)
	}
	ctrl.SetRestrictionVisibleAll(false)
	if sites := ctrl.RestrictionSites(rec); len(sites) != 0 {
		t.Fatalf("hide-all left %d occurrences", len(sites))
	}
	if ctrl.RestrictionVisible("EcoRI") || ctrl.RestrictionVisible("NotI") {
		t.Fatal("hide-all left an enzyme visible")
	}
}

// TestRestrictionRecordSwapDropsStaleOccurrences pins the predictable
// update on record switching: the cached placement belongs to the old
// record and is recomputed from the new sequence, while the per-enzyme
// toggles — a user preference — survive the replacement.
func TestRestrictionRecordSwapDropsStaleOccurrences(t *testing.T) {
	recA := restrictionFixture()
	recB := &dnadata.Record{
		Name:     "Без сайтов",
		Sequence: strings.Repeat("ACGT", 100),
		Topology: dnadata.TopologyCircular,
	}
	beforeB := recB.Sequence
	ctrl := NewController(recA)
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctrl.SetRestrictionVisibleAll(true)
	if sites := ctrl.RestrictionSites(recA); len(sites) == 0 {
		t.Fatal("fixture record must carry occurrences")
	}
	ctrl.SetRecordWithInfo(recB, RecordInfo{Format: FormatDemo})
	if sites := ctrl.RestrictionSites(recB); len(sites) != 0 {
		t.Fatalf("%d occurrences on the record without the motifs: want none, got %+v", len(sites), sites)
	}
	if !ctrl.RestrictionVisible("EcoRI") {
		t.Fatal("record replacement must keep the per-enzyme toggles")
	}
	ctrl.SetRecordWithInfo(recA, RecordInfo{Format: FormatDemo})
	if sites := ctrl.RestrictionSites(recA); len(sites) == 0 {
		t.Fatal("switching back to the fixture record lost its occurrences")
	}
	if recB.Sequence != beforeB {
		t.Fatal("record replacement mutated the new record")
	}
}

// TestRestrictionTabToggles drives the «Рестриктазы» pane through the test
// driver: one toggle per catalog enzyme, the show/hide-all buttons and the
// localized button captions.
func TestRestrictionTabToggles(t *testing.T) {
	rec := restrictionFixture()
	w, ctrl, ctl := newTabsWindow(t, rec, fyne.NewSize(800, 600))
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabRestriction)
	w.Canvas().Capture()
	if ctl.RestrictionShowAll == nil || !ctl.RestrictionShowAll.Visible() {
		t.Fatal("the show-all button must be visible with a loaded catalog")
	}
	if got := ctl.RestrictionShowAll.Text; got != "Показать все" {
		t.Fatalf("show-all caption %q in Russian", got)
	}
	check := ctl.Restriction.Check("EcoRI")
	if check == nil {
		t.Fatal("the pane offers no EcoRI toggle")
	}
	if check.Checked {
		t.Fatal("the EcoRI toggle must start unchecked")
	}
	test.Tap(check)
	if !ctrl.RestrictionVisible("EcoRI") {
		t.Fatal("tapping the toggle did not show the enzyme")
	}
	if !check.Checked {
		t.Fatal("the toggle does not reflect the controller state")
	}
	if ctl.Restriction.Check("NotI") == nil {
		t.Fatal("the pane offers no NotI toggle")
	}
	test.Tap(ctl.RestrictionShowAll)
	if !ctrl.RestrictionVisible("EcoRI") || !ctrl.RestrictionVisible("NotI") {
		t.Fatal("show-all did not turn every enzyme on")
	}
	test.Tap(ctl.RestrictionHideAll)
	if ctrl.RestrictionVisible("EcoRI") || ctrl.RestrictionVisible("NotI") {
		t.Fatal("hide-all did not turn every enzyme off")
	}
	// The language switch relabels the buttons in place.
	ctrl.SetLanguage(LanguageEnglish)
	if got := ctl.RestrictionShowAll.Text; got != "Show all" {
		t.Fatalf("show-all caption %q in English", got)
	}
	if got := ctl.RestrictionHideAll.Text; got != "Hide all" {
		t.Fatalf("hide-all caption %q in English", got)
	}
}

// TestRestrictionTabMissingCatalogDiagnostic pins the spec §8 failure
// behaviour in the UI: a missing catalog disables only the layer — the tab
// shows the localized diagnostic, the toggles and buttons disappear and
// the map keeps its usual geometry.
func TestRestrictionTabMissingCatalogDiagnostic(t *testing.T) {
	rec := restrictionFixture()
	w, ctrl, ctl := newTabsWindow(t, rec, fyne.NewSize(800, 600))
	ctrl.SetRestrictionCatalog(nil, &rencat.LoadError{
		Path: "restriction-enzymes.json", Kind: rencat.KindMissing, Reason: "no catalog file found",
	})
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabRestriction)
	w.Canvas().Capture()
	text := ctl.Restriction.errLabel.Text
	if !strings.Contains(text, "Каталог рестриктаз не найден") {
		t.Fatalf("diagnostic %q must name the missing catalog in Russian", text)
	}
	if !strings.Contains(text, "no catalog file found") {
		t.Fatalf("diagnostic %q must carry the loader reason", text)
	}
	if ctl.RestrictionShowAll.Visible() || ctl.RestrictionHideAll.Visible() {
		t.Fatal("the toggle buttons must be hidden without a catalog")
	}
	if ctl.Restriction.Check("EcoRI") != nil {
		t.Fatal("toggles must not be built without a catalog")
	}
	if sites := ctrl.RestrictionSites(rec); sites != nil {
		t.Fatal("an unavailable layer must not reserve the restriction track")
	}
	// An invalid catalog keeps the same shape of diagnostic, in the
	// invalid wording.
	ctrl.SetRestrictionCatalog(nil, &rencat.LoadError{
		Path: "restriction-enzymes.json", Kind: rencat.KindInvalid, Reason: "motif \"GANT\": unsupported byte",
	})
	text = ctl.Restriction.errLabel.Text
	if !strings.Contains(text, "Каталог рестриктаз не удалось разобрать") {
		t.Fatalf("diagnostic %q must name the unparsable catalog in Russian", text)
	}
}

// TestRestrictionTooltipWording checks the hover content: enzyme name,
// one-based inclusive coordinates and the match orientation, in both
// languages (spec §8).
func TestRestrictionTooltipWording(t *testing.T) {
	parts := []dnadata.Interval{{Start: 99, End: 105}, {Start: 0, End: 1}}
	ru := restrictionTooltipLines(LanguageRussian, "NotI", parts, true)
	if len(ru) != 3 || ru[0] != "NotI" || ru[1] != "100–105, 1–1" || ru[2] != "обратная цепь" {
		t.Fatalf("russian tooltip %q", ru)
	}
	en := restrictionTooltipLines(LanguageEnglish, "NotI", parts, false)
	if len(en) != 3 || en[1] != "100–105, 1–1" || en[2] != "forward strand" {
		t.Fatalf("english tooltip %q", en)
	}
}

// restrictionTooltipFixture builds a deterministic 400 bp circular record
// whose detail rows all fit on screen at the default window: two EcoRI
// occurrences at 100 and 250 and one origin-wrapping NotI occurrence
// (GCGGCCGC across 396/0). The ACGT carrier can never spell either motif
// by accident, so the occurrence sets are exactly the placed ones.
func restrictionTooltipFixture() *dnadata.Record {
	seq := []byte(strings.Repeat("ACGT", 100))
	copy(seq[100:], []byte("GAATTC"))
	copy(seq[250:], []byte("GAATTC"))
	copy(seq[396:], []byte("GCGG"))
	copy(seq[:4], []byte("CCGC"))
	return &dnadata.Record{
		Name:     "Подсказка",
		Sequence: string(seq),
		Topology: dnadata.TopologyCircular,
	}
}

// newRestrictionWindow builds the real content over rec in the given
// interface language at the given window size and shows it, the way the
// application does; the returned controller and controls drive the
// assertions.
func newRestrictionWindow(t *testing.T, rec *dnadata.Record, lang Language, size fyne.Size) (*Controller, *Controls) {
	t.Helper()
	ctrl := NewController(rec)
	ctrl.SetLanguage(lang)
	w := test.NewApp().NewWindow("restr-" + rec.Name)
	content, ctl := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(size)
	w.Show()
	w.Canvas().Capture()
	return ctrl, ctl
}

// markByPart returns the restriction mark drawing the record part whose
// interval starts at partStart, failing the test when it is missing.
func markByPart(t *testing.T, marks []mapgeom.RestrictionMark, partStart int) *mapgeom.RestrictionMark {
	t.Helper()
	for i := range marks {
		if marks[i].Part.Start == partStart {
			return &marks[i]
		}
	}
	t.Fatalf("no restriction mark draws the part starting at %d", partStart)
	return nil
}

// TestRestrictionTabSyncedAtConstruction pins the startup order of the
// real application: the catalog is loaded before the window content
// exists (cmd/plasmidviewer, cmd/smokeshot), so the «Рестриктазы» pane
// must already carry the catalog's toggles right after NewContentControls
// — without waiting for an unrelated controller change to notify the
// listeners.
func TestRestrictionTabSyncedAtConstruction(t *testing.T) {
	rec := restrictionFixture()
	cat := restrictionTestCatalog(t)
	for _, lang := range []Language{LanguageEnglish, LanguageRussian} {
		ctrl := NewController(rec)
		ctrl.SetLanguage(lang)
		ctrl.SetRestrictionCatalog(cat, nil) // startup order: catalog before content
		w := test.NewApp().NewWindow("restr-sync")
		content, ctl := NewContentControls(ctrl, testFaces(t))
		w.SetContent(content)
		w.Resize(fyne.NewSize(800, 600))
		w.Show()
		w.Canvas().Capture()
		ctl.Settings.Open(0)
		ctl.SettingsTabs.SelectTab(lang.Text(TextTabRestriction))
		w.Canvas().Capture()
		// No controller change happened after the content was built: the
		// toggles must already exist from the installed catalog.
		for _, e := range cat.Enzymes {
			check := ctl.Restriction.Check(e.Name)
			if check == nil {
				t.Fatalf("%d: pane built without the %s toggle although the catalog was installed before the content", lang, e.Name)
			}
			if check.Checked {
				t.Fatalf("%d: the %s toggle must start unchecked", lang, e.Name)
			}
		}
		if ctl.Restriction.errLabel.Visible() || ctl.Restriction.errLabel.Text != "" {
			t.Fatalf("%d: a loaded catalog must not show a diagnostic (%q)", lang, ctl.Restriction.errLabel.Text)
		}
	}
}

// TestRestrictionTabDiagnosticSyncedAtConstruction pins the same startup
// order for the failure path: a missing or invalid catalog installed
// before the content shows its localized diagnostic immediately, and the
// layer's controls stay out of the pane.
func TestRestrictionTabDiagnosticSyncedAtConstruction(t *testing.T) {
	rec := restrictionFixture()
	for _, lang := range []Language{LanguageEnglish, LanguageRussian} {
		for _, kind := range []rencat.ErrorKind{rencat.KindMissing, rencat.KindInvalid} {
			le := &rencat.LoadError{Path: rencat.FileName, Kind: kind, Reason: "причина-проверки"}
			ctrl := NewController(rec)
			ctrl.SetLanguage(lang)
			ctrl.SetRestrictionCatalog(nil, le) // startup order: failure before content
			w := test.NewApp().NewWindow("restr-diag")
			content, ctl := NewContentControls(ctrl, testFaces(t))
			w.SetContent(content)
			w.Resize(fyne.NewSize(800, 600))
			w.Show()
			w.Canvas().Capture()
			want := lang.Text(TextRestrictionMissing)
			if kind == rencat.KindInvalid {
				want = lang.Text(TextRestrictionInvalid)
			}
			want += ": причина-проверки"
			if ctl.Restriction.errLabel.Text != want {
				t.Fatalf("%d/%d: diagnostic %q, want %q", lang, kind, ctl.Restriction.errLabel.Text, want)
			}
			if !ctl.Restriction.errLabel.Visible() {
				t.Fatalf("%d/%d: the diagnostic must be shown", lang, kind)
			}
			if len(ctl.Restriction.box.Objects) != 0 {
				t.Fatalf("%d/%d: a failed catalog must not build toggles", lang, kind)
			}
			if ctl.Restriction.showAll.Visible() || ctl.Restriction.hideAll.Visible() {
				t.Fatalf("%d/%d: the layer's buttons must stay hidden without a catalog", lang, kind)
			}
		}
	}
}

// TestRestrictionWrapTooltipShowsBothParts hovers both parts of the
// origin-wrapping NotI occurrence through the real hover paths — the two
// ring marks, the two linear marks and the two detail bands — and requires
// the tooltip to show both intervals from either part (spec §8: a match
// wrapping the ring origin is one result with two visible parts; the
// wording is pinned by docs/restriction-catalog.md and the tooltip tests
// above).
func TestRestrictionWrapTooltipShowsBothParts(t *testing.T) {
	ctrl, ctl := newRestrictionWindow(t, restrictionTooltipFixture(), LanguageEnglish, fyne.NewSize(1280, 800))
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctrl.SetRestrictionVisible("NotI", true)

	const wantA, wantB = "397–400", "1–4"
	check := func(where string, text string, partStart int) {
		if !strings.Contains(text, wantA) || !strings.Contains(text, wantB) {
			t.Fatalf("%s tooltip over part %d: %q, want both %q and %q", where, partStart, text, wantA, wantB)
		}
	}

	// Ring: one mark per part; either mark's tooltip carries both parts.
	marks := ctl.Map.circLayout().Restrictions
	if len(marks) != 2 {
		t.Fatalf("%d ring marks: want one per part of the wrap", len(marks))
	}
	for _, partStart := range []int{396, 0} {
		m := markByPart(t, marks, partStart)
		if len(m.Parts) != 2 {
			t.Fatalf("ring mark of part %d carries %d parts: want the whole occurrence", partStart, len(m.Parts))
		}
		ctl.Map.MouseIn(hoverEvent(hoverPoint(mapgeom.Point{X: m.X, Y: m.Y})))
		check("ring", tooltipText(t, ctl.Map), partStart)
	}

	// Linear overview: the same two marks hover to the same both-parts
	// tooltip through the hover path.
	ctrl.SetMode(ModeLine)
	marks = ctl.Map.linLayout().Restrictions
	if len(marks) != 2 {
		t.Fatalf("%d linear marks: want one per part of the wrap", len(marks))
	}
	for _, partStart := range []int{396, 0} {
		m := markByPart(t, marks, partStart)
		if len(m.Parts) != 2 {
			t.Fatalf("linear mark of part %d carries %d parts: want the whole occurrence", partStart, len(m.Parts))
		}
		ctl.Map.MouseIn(hoverEvent(hoverPoint(mapgeom.Point{X: m.X, Y: m.Y})))
		check("linear", tooltipText(t, ctl.Map), partStart)
	}

	// Details panel: a first hover through the real hover path rebuilds
	// the band geometry from the current controller state (the panel's
	// paint does the same before the next frame); then the wrap's two
	// bands (one per part) each hover to the both-parts tooltip.
	ctl.Details.MouseIn(hoverEvent(fyne.NewPos(1, 1)))
	var bands []mapgeom.RestrictionBand
	for i := 0; i < ctl.Details.bandsDrawn; i++ {
		bands = append(bands, ctl.Details.bands[i].Restrictions...)
	}
	if len(bands) != 2 {
		t.Fatalf("%d detail restriction bands: want one per part of the wrap", len(bands))
	}
	for _, b := range bands {
		if len(b.Parts) != 2 {
			t.Fatalf("detail band of part %d carries %d parts: want the whole occurrence", b.Part.Start, len(b.Parts))
		}
		pt := fyne.NewPos(float32((b.X0+b.X1)/2), float32((b.Y0+b.Y1)/2))
		ctl.Details.MouseIn(hoverEvent(pt))
		check("details", strings.Join(ctl.Details.tipLines, " "), b.Part.Start)
	}
}

// TestRestrictionTooltipIdentityPerOccurrence hovers two occurrences of
// one enzyme in sequence: the tooltip must re-compose for the second
// occurrence instead of keeping the first one's coordinates — the tooltip
// identity is the occurrence (enzyme plus its parts), not the enzyme name,
// so two occurrences of one enzyme never share a stale tooltip.
func TestRestrictionTooltipIdentityPerOccurrence(t *testing.T) {
	ctrl, ctl := newRestrictionWindow(t, restrictionTooltipFixture(), LanguageEnglish, fyne.NewSize(1280, 800))
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctrl.SetRestrictionVisible("EcoRI", true)
	marks := ctl.Map.circLayout().Restrictions
	if len(marks) != 2 {
		t.Fatalf("%d ring marks: want the two EcoRI occurrences", len(marks))
	}
	m1 := markByPart(t, marks, 100)
	ctl.Map.MouseIn(hoverEvent(hoverPoint(mapgeom.Point{X: m1.X, Y: m1.Y})))
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "101–106") {
		t.Fatalf("first EcoRI tooltip: %q", text)
	}
	m2 := markByPart(t, marks, 250)
	ctl.Map.MouseMoved(hoverEvent(hoverPoint(mapgeom.Point{X: m2.X, Y: m2.Y})))
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "251–256") || strings.Contains(text, "101–106") {
		t.Fatalf("the second EcoRI occurrence kept the first tooltip: %q", text)
	}
}

// sameHitSlice reports whether a and b are the very same memoised slice —
// a rescan would allocate a new one.
func sameHitSlice(a, b []rencat.Hit) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return &a[0] == &b[0]
}

// TestRestrictionToggleReusesPerEnzymeHits pins the toggle cost the review
// flagged: turning one enzyme on or off re-composes the placement from the
// per-enzyme memo instead of rescanning the sequence for every enzyme — a
// hidden enzyme is never scanned, and the memo is dropped when the record
// or the catalog is replaced.
func TestRestrictionToggleReusesPerEnzymeHits(t *testing.T) {
	rec := restrictionFixture()
	ctrl := NewController(rec)
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctrl.SetRestrictionVisible("EcoRI", true)
	if sites := ctrl.RestrictionSites(rec); len(sites) != 1 || sites[0].Enzyme != "EcoRI" {
		t.Fatalf("placement after showing EcoRI: %+v", sites)
	}
	eco := ctrl.restrHits["EcoRI"]
	if len(eco) != 1 {
		t.Fatalf("memoised EcoRI hits: %+v", eco)
	}
	if _, ok := ctrl.restrHits["NotI"]; ok {
		t.Fatal("a hidden enzyme must never be scanned")
	}
	// Showing the second enzyme re-composes from the memo: the EcoRI hit
	// slice must be the very same one, not a fresh scan.
	ctrl.SetRestrictionVisible("NotI", true)
	if sites := ctrl.RestrictionSites(rec); len(sites) != 2 {
		t.Fatalf("placement after showing both enzymes: %+v", sites)
	}
	if !sameHitSlice(ctrl.restrHits["EcoRI"], eco) {
		t.Fatal("toggling NotI rescanned EcoRI: the memo must be reused")
	}
	notI := ctrl.restrHits["NotI"]
	// Hiding one enzyme leaves the other's memo untouched as well.
	ctrl.SetRestrictionVisible("EcoRI", false)
	if sites := ctrl.RestrictionSites(rec); len(sites) != 1 || sites[0].Enzyme != "NotI" {
		t.Fatalf("placement after hiding EcoRI: %+v", sites)
	}
	if !sameHitSlice(ctrl.restrHits["NotI"], notI) {
		t.Fatal("hiding EcoRI rescanned NotI: the memo must be reused")
	}
	// Record replacement drops the memo lazily: the new record is scanned
	// on its own and the old hits are gone.
	recB := &dnadata.Record{Name: "Без сайтов", Sequence: strings.Repeat("ACGT", 100), Topology: dnadata.TopologyCircular}
	ctrl.SetRecordWithInfo(recB, RecordInfo{Format: FormatDemo})
	ctrl.SetRestrictionVisible("EcoRI", true)
	if sites := ctrl.RestrictionSites(recB); len(sites) != 0 {
		t.Fatalf("placement in the new record: %+v", sites)
	}
	if ctrl.restrHitRec != recB {
		t.Fatal("the hit memo must belong to the new record")
	}
	if hits := ctrl.restrHits["NotI"]; len(hits) != 0 {
		t.Fatalf("record replacement kept the old record's NotI hits: %+v", hits)
	}
	// Catalog replacement drops the memo even for the same record: the
	// same enzyme name may carry a different motif.
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	if ctrl.restrHits != nil || ctrl.restrHitRec != nil {
		t.Fatal("catalog replacement kept the hit memo")
	}
}

// restrictionTenCatalog writes a ten-enzyme catalog (the bundled motif
// set) to a temp file and loads it: the pane must keep working — and the
// flow must keep wrapping — at the full catalog size.
func restrictionTenCatalog(t *testing.T) *rencat.Catalog {
	t.Helper()
	motifs := []string{"GAATTC", "GGATCC", "AAGCTT", "CTGCAG", "TCTAGA",
		"ACTAGT", "GTCGAC", "GGTACC", "CCCGGG", "GCGGCCGC"}
	var b strings.Builder
	b.WriteString(`{"version": 1, "source": "test fixture", "enzymes": [`)
	for i, m := range motifs {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, `{"name": "Enz%02d", "motif": %q}`, i, m)
	}
	b.WriteString("]}")
	path := filepath.Join(t.TempDir(), rencat.FileName)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	cat, err := rencat.Load(path)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return cat
}

// TestRestrictionTabHitCounts pins the occurrence count beneath the
// enzyme toggles (spec §8 refinement): an active enzyme shows the count of
// its logical hits of the displayed record — zero included — directly
// beneath its name, a hidden enzyme shows no count, and the number follows
// toggles, show/hide all, the record and the language without ever
// keeping a stale one.
func TestRestrictionTabHitCounts(t *testing.T) {
	recA := restrictionFixture()
	w, ctrl, ctl := newTabsWindow(t, recA, fyne.NewSize(800, 600))
	ctrl.SetRestrictionCatalog(restrictionTestCatalog(t), nil)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabRestriction)
	w.Canvas().Capture()

	// Hidden enzymes carry no count at all.
	for _, name := range []string{"EcoRI", "NotI"} {
		l := ctl.Restriction.hitLabel(name)
		if l == nil {
			t.Fatalf("the pane offers no count label for %s", name)
		}
		if l.Visible() || l.Text != "" {
			t.Fatalf("%s is hidden but carries the count %q", name, l.Text)
		}
	}

	// Showing one enzyme reveals its count: one EcoRI site in the fixture.
	test.Tap(ctl.Restriction.Check("EcoRI"))
	eco := ctl.Restriction.hitLabel("EcoRI")
	if !eco.Visible() || eco.Text != "Совпадений: 1" {
		t.Fatalf("EcoRI count after showing it: visible=%v %q", eco.Visible(), eco.Text)
	}
	if _, ok := ctrl.restrHits["NotI"]; ok {
		t.Fatal("the count of the hidden NotI must not scan its motif")
	}

	// Show all: the origin-wrapping NotI occurrence counts once, and the
	// EcoRI memo is reused, not rescanned.
	ecoHits := ctrl.restrHits["EcoRI"]
	test.Tap(ctl.RestrictionShowAll)
	if !sameHitSlice(ctrl.restrHits["EcoRI"], ecoHits) {
		t.Fatal("show-all rescanned EcoRI: the count must come from the memo")
	}
	if got := ctl.Restriction.hitLabel("NotI").Text; got != "Совпадений: 1" {
		t.Fatalf("NotI count %q: the origin wrap must count once", got)
	}

	// Hide all removes every count.
	test.Tap(ctl.RestrictionHideAll)
	for _, name := range []string{"EcoRI", "NotI"} {
		if l := ctl.Restriction.hitLabel(name); l.Visible() || l.Text != "" {
			t.Fatalf("%s kept the count %q after hide-all", name, l.Text)
		}
	}

	// The language switch relabels the counts in place and keeps the tab.
	ctrl.SetLanguage(LanguageEnglish)
	w.Canvas().Capture()
	if got := ctl.SettingsTabs.SelectedTab(); got != "Restriction enzymes" {
		t.Fatalf("tab after the language switch: %q", got)
	}
	test.Tap(ctl.Restriction.Check("EcoRI"))
	if got := ctl.Restriction.hitLabel("EcoRI").Text; got != "Matches: 1" {
		t.Fatalf("EcoRI count in English: %q", got)
	}

	// A record replacement recomputes the counts: the toggles survive,
	// the new record has no site, so the visible EcoRI shows zero — and
	// switching back shows the fixture count again.
	recB := &dnadata.Record{Name: "Без сайтов", Sequence: strings.Repeat("ACGT", 100), Topology: dnadata.TopologyCircular}
	ctrl.SetRecordWithInfo(recB, RecordInfo{Format: FormatDemo})
	w.Canvas().Capture()
	eco = ctl.Restriction.hitLabel("EcoRI")
	if !eco.Visible() || eco.Text != "Matches: 0" {
		t.Fatalf("EcoRI count on the record without sites: visible=%v %q", eco.Visible(), eco.Text)
	}
	ctrl.SetRecordWithInfo(recA, RecordInfo{Format: FormatDemo})
	w.Canvas().Capture()
	if got := ctl.Restriction.hitLabel("EcoRI").Text; got != "Matches: 1" {
		t.Fatalf("EcoRI count after switching back: %q", got)
	}
	ctrl.SetLanguage(LanguageRussian)
	w.Canvas().Capture()
	if got := ctl.Restriction.hitLabel("EcoRI").Text; got != "Совпадений: 1" {
		t.Fatalf("EcoRI count back in Russian: %q", got)
	}
}

// TestRestrictionHitCountCellLayout pins the cell geometry: the count sits
// directly beneath the toggle at the cell's left edge, and a hidden count
// leaves the cell exactly the toggle — the flow then wraps the bare
// toggle rows exactly as before the count existed.
func TestRestrictionHitCountCellLayout(t *testing.T) {
	check := widget.NewCheck("EcoRI (GAATTC)", nil)
	hits := widget.NewLabel("Совпадений: 12")
	cell := container.New(restrictionCellLayout{}, check, hits)

	// Hidden count: the cell is exactly the check.
	hits.Hide()
	cs := check.MinSize()
	if got := cell.MinSize(); got != cs {
		t.Fatalf("cell MinSize with a hidden count %v: want the check size %v", got, cs)
	}

	hits.Show()
	hs := hits.MinSize()
	want := fyne.NewSize(max(cs.Width, hs.Width), cs.Height+hs.Height)
	if got := cell.MinSize(); got != want {
		t.Fatalf("cell MinSize %v: want %v", got, want)
	}
	cell.Resize(want)
	restrictionCellLayout{}.Layout(cell.Objects, want)
	if check.Position().Y != 0 || hits.Position().X != 0 || hits.Position().Y != cs.Height {
		t.Fatalf("count at %v under the check at %v: want directly beneath at the left edge",
			hits.Position(), check.Position())
	}
}

// TestRestrictionHitCountsManyEnzymesAt800x600 drives the full bundled
// catalog size in the 800×600 acceptance window: every enzyme's toggle
// carries its count — zero included — the flow wraps the taller cells
// inside the capped pane and no cell escapes the box bounds. The record is
// the deterministic ACGT carrier of the tooltip fixture, so only the
// placed GAATTC (twice) and the wrapping GCGGCCGC occur.
func TestRestrictionHitCountsManyEnzymesAt800x600(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, restrictionTooltipFixture(), fyne.NewSize(800, 600))
	cat := restrictionTenCatalog(t)
	ctrl.SetRestrictionCatalog(cat, nil)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabRestriction)
	test.Tap(ctl.RestrictionShowAll)
	w.Canvas().Capture()

	want := map[string]string{
		"Enz00": "Совпадений: 2", // GAATTC, the two placed occurrences
		"Enz09": "Совпадений: 1", // GCGGCCGC, the origin wrap counts once
	}
	for i := range cat.Enzymes {
		name := cat.Enzymes[i].Name
		l := ctl.Restriction.hitLabel(name)
		if l == nil {
			t.Fatalf("no count label for %s", name)
		}
		if !l.Visible() {
			t.Fatalf("%s is shown but carries no count", name)
		}
		expect, ok := want[name]
		if !ok {
			expect = "Совпадений: 0"
		}
		if l.Text != expect {
			t.Fatalf("%s count %q: want %q", name, l.Text, expect)
		}
	}

	// Every cell stays inside the flow box: the wrapped rows of taller
	// cells reflow within the pane instead of escaping it.
	box := ctl.Restriction.box
	boxSize := box.Size()
	for i, o := range box.Objects {
		p, s := o.Position(), o.Size()
		if p.X < 0 || p.Y < 0 || p.X+s.Width > boxSize.Width+0.5 || p.Y+s.Height > boxSize.Height+0.5 {
			t.Fatalf("cell %d at %v %v escapes the box %v", i, p, s, boxSize)
		}
	}
}
