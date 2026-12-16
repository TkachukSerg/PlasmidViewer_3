package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// The annotation-layer tests (spec §6, first slice) drive the
// «Слои аннотаций» toggles through the controller and the test driver:
// groups come from the imported feature types, one toggle hides its group
// on the ring map, the linear map and the details panel at once, hit
// targets and tooltips filter in lockstep, the selection is never lost
// (it is reported as «выбор сохранён, но скрыт»), the record counts and
// the searches stay about the underlying record, and replacing the record
// resets the toggles to all-visible.

// annLayersRecord is a small typed record with one untyped feature: two CDS
// features (overlapping), one gene and one untyped fragment.
func annLayersRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Слои-фикстура",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 0xB4, G: 0x3C, B: 0x3C, A: 255}},
			{ID: "cds2", Name: "CDS два", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 900, End: 2000}},
				Color:     color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}},
			{ID: "gene1", Name: "Ген один", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}},
				Color:     color.RGBA{R: 0x3C, G: 0x78, B: 0xD2, A: 255}},
			{ID: "frag1", Name: "Фрагмент", Type: "", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 4000, End: 4500}},
				Color:     color.RGBA{R: 0x80, G: 0x80, B: 0x80, A: 255}},
		},
	}
}

func TestAnnGroupsDeterministicFromRecordTypes(t *testing.T) {
	ctrl := newRussianController(annLayersRecord())
	groups := ctrl.AnnGroups()
	// Sorted by group key, the untyped group first; counts mirror the
	// record exactly — grouping is display-only.
	want := []AnnGroup{
		{Key: "", Label: LanguageRussian.Text(TextAnnGroupNoType), Count: 1},
		{Key: "CDS", Label: "CDS", Count: 2},
		{Key: "gene", Label: "gene", Count: 1},
	}
	if len(groups) != len(want) {
		t.Fatalf("groups %v, want %v", groups, want)
	}
	for i, g := range want {
		if groups[i] != g {
			t.Fatalf("group %d: %v, want %v", i, groups[i], g)
		}
	}
	// Deterministic: the same record yields the same order.
	again := ctrl.AnnGroups()
	for i := range groups {
		if groups[i] != again[i] {
			t.Fatalf("AnnGroups not deterministic at %d: %v vs %v", i, groups[i], again[i])
		}
	}
	// Defaults: every group visible; unknown keys count as visible too.
	for _, g := range groups {
		if !ctrl.AnnGroupVisible(g.Key) {
			t.Fatalf("group %q must default to visible", g.Key)
		}
	}
	if !ctrl.AnnGroupVisible("нет-такой-группы") {
		t.Fatal("unknown group keys must count as visible")
	}
}

func TestSetAnnGroupVisibleStateVersionAndNotify(t *testing.T) {
	ctrl := NewController(annLayersRecord())
	notified := 0
	ctrl.OnChange(func() { notified++ })
	v0 := ctrl.AnnVersion()

	ctrl.SetAnnGroupVisible("CDS", false)
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("toggling the CDS group off must hide it")
	}
	if ctrl.AnnVersion() <= v0 {
		t.Fatalf("layer change must bump AnnVersion: %d -> %d", v0, ctrl.AnnVersion())
	}
	if notified != 1 {
		t.Fatalf("layer change must notify once, got %d", notified)
	}
	ids := ctrl.HiddenFeatureIDs()
	if !ids["cds1"] || !ids["cds2"] || ids["gene1"] || ids["frag1"] {
		t.Fatalf("hidden IDs %v, want exactly cds1 and cds2", ids)
	}

	// Same value again: no state change, no version bump, no notify.
	v1 := ctrl.AnnVersion()
	ctrl.SetAnnGroupVisible("CDS", false)
	if ctrl.AnnVersion() != v1 || notified != 1 {
		t.Fatalf("idempotent toggle bumped state: ver %d, notified %d", ctrl.AnnVersion(), notified)
	}

	// Unknown keys are a no-op: the toggles only exist for real groups.
	ctrl.SetAnnGroupVisible("нет-такой-группы", false)
	if ctrl.AnnVersion() != v1 || notified != 1 {
		t.Fatal("toggling an unknown group must be a no-op")
	}

	ctrl.SetAnnGroupVisible("CDS", true)
	if !ctrl.AnnGroupVisible("CDS") {
		t.Fatal("toggling the CDS group on must show it")
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("nothing hidden must yield no IDs, got %v", ids)
	}
}

func TestSelectedHiddenKeepsSelectionAndReportsNote(t *testing.T) {
	ctrl := newRussianController(annLayersRecord())
	if got := selectionHeaderText(ctrl); got != "Выделение: нет — кликните по карте" {
		t.Fatalf("empty header %q", got)
	}
	ctrl.Select("cds1")
	plain := selectionHeaderText(ctrl)
	if !strings.Contains(plain, "CDS один") || strings.Contains(plain, "скрыт") {
		t.Fatalf("selected header %q", plain)
	}

	ctrl.SetAnnGroupVisible("CDS", false)
	if ctrl.Selected() != "cds1" {
		t.Fatalf("hiding the group lost the selection: %q", ctrl.Selected())
	}
	if !ctrl.SelectedHidden() {
		t.Fatal("a selection in a hidden group must report SelectedHidden")
	}
	hid := selectionHeaderText(ctrl)
	if !strings.Contains(hid, "CDS один") || !strings.Contains(hid, "выбор сохранён, но скрыт") {
		t.Fatalf("hidden-selection header %q", hid)
	}
	// The record info stays about the underlying record: the selected
	// feature is still described in full.
	if info := recordInfoText(ctrl); !strings.Contains(info, "Выбранный участок: CDS один") {
		t.Fatalf("record info lost the hidden selection:\n%s", info)
	}

	ctrl.SetAnnGroupVisible("CDS", true)
	if ctrl.SelectedHidden() {
		t.Fatal("re-enabling the group must clear SelectedHidden")
	}
	if got := selectionHeaderText(ctrl); got != plain {
		t.Fatalf("header after re-enable %q, want %q", got, plain)
	}
}

func TestSetRecordResetsAnnotationLayers(t *testing.T) {
	ctrl := NewController(annLayersRecord())
	ctrl.SetAnnGroupVisible("CDS", false)
	v0 := ctrl.AnnVersion()

	// Replacing the record drops the per-type visibility: carrying it
	// over would silently hide data in the new record.
	rec := demo.Record()
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatDemo})
	if ctrl.AnnVersion() <= v0 {
		t.Fatal("record replacement must bump AnnVersion")
	}
	for _, g := range ctrl.AnnGroups() {
		if !ctrl.AnnGroupVisible(g.Key) {
			t.Fatalf("group %q must be visible after record replacement", g.Key)
		}
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("nothing may stay hidden after replacement, got %v", ids)
	}
}

func TestAnnLayersChecksFilterMapHitsAndTooltips(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annLayersRecord())
	ctrl.SetRecordWithInfo(annLayersRecord(), RecordInfo{Format: FormatGenBank})
	w := test.NewApp().NewWindow("layers-map")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Header names the source; the CDS group has a toggle.
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "GenBank") {
		t.Fatalf("header %q must name the source", h)
	}
	check := ctl.AnnLayers.Check("CDS")
	if check == nil {
		t.Fatal("the settings area must offer a CDS group toggle")
	}
	if !strings.Contains(check.Text, "CDS") || !strings.Contains(check.Text, "(2)") {
		t.Fatalf("toggle label %q must name the group and its count", check.Text)
	}

	// Ring: the baseline hit target of cds1 hits while visible.
	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "cds1")
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); !ok || id != "cds1" {
		t.Fatalf("baseline ring hit at cds1: (%s,%v)", id, ok)
	}

	test.Tap(check)
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the toggle must hide the CDS group")
	}
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); ok && id == "cds1" {
		t.Fatalf("hidden cds1 must not hit, got %q", id)
	}
	pg := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "gene1")
	if id, ok := ctl.Map.hitAt(hoverPoint(pg)); !ok || id != "gene1" {
		t.Fatalf("visible gene1 must still hit after hiding CDS: (%s,%v)", id, ok)
	}
	// Tooltips filter in lockstep: hovering where cds1 used to be shows
	// nothing, and the tooltip of a still-visible feature works.
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))
	if ctl.Map.tip.Visible() {
		t.Fatalf("hovering a hidden feature must not show a tooltip, got %q", tooltipText(t, ctl.Map))
	}
	ctl.Map.MouseIn(hoverEvent(hoverPoint(pg)))
	if ctl.Map.tipID != "gene1" {
		t.Fatalf("hovering gene1 after hiding CDS: tooltip %q", tooltipText(t, ctl.Map))
	}
	ctl.Map.MouseOut()

	// Linear mode: same filtering through the widget's own layout.
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	lin := ctl.Map.linLayout()
	var geneMid, hiddenMid mapgeom.Point
	for _, ar := range lin.Arrows {
		switch ar.FeatureID {
		case "gene1":
			geneMid = mapgeom.Point{X: (ar.X0 + ar.X1) / 2, Y: (ar.Y0 + ar.Y1) / 2}
		}
	}
	baseLin := mapgeom.LayoutLinear(ctrl.Record(), "", ctrl.View(), mapgeom.Options{
		Width:   float64(ctl.Map.Size().Width),
		Height:  float64(ctl.Map.Size().Height),
		Measure: faces.Measurer(),
	})
	for _, ar := range baseLin.Arrows {
		if ar.FeatureID == "cds1" {
			hiddenMid = mapgeom.Point{X: (ar.X0 + ar.X1) / 2, Y: (ar.Y0 + ar.Y1) / 2}
		}
	}
	if id, ok := ctl.Map.hitAt(hoverPoint(hiddenMid)); ok && id == "cds1" {
		t.Fatalf("hidden cds1 must not hit in linear mode, got %q", id)
	}
	if id, ok := ctl.Map.hitAt(hoverPoint(geneMid)); !ok || id != "gene1" {
		t.Fatalf("visible gene1 must hit in linear mode: (%s,%v)", id, ok)
	}

	// Re-enabling restores the ring hit target.
	test.Tap(check)
	if !ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the toggle again must show the CDS group")
	}
	ctrl.SetMode(ModeRing)
	w.Canvas().Capture()
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); !ok || id != "cds1" {
		t.Fatalf("cds1 must hit again after re-enabling: (%s,%v)", id, ok)
	}
}

func TestAnnLayersHiddenSelectionKeptAndShownAgain(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-sel")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	p.Resize(fyne.NewSize(800, 300))

	// Select cds1: the panel draws its outline and tint.
	ctrl.Select("cds1")
	w.Canvas().Capture()
	if n := countPanelSelect(p.generate(800, 300)); n == 0 {
		t.Fatal("the selected feature must draw its selection outline")
	}
	// Remember where the cds1 band was painted, to check the hit filter.
	var cds1Mid mapgeom.Point
	for _, row := range p.bands[:p.bandsDrawn] {
		for _, b := range row.Bands {
			if b.FeatureID == "cds1" {
				cds1Mid = mapgeom.Point{X: (b.X0 + b.X1) / 2, Y: (b.Y0 + b.Y1) / 2}
			}
		}
	}
	if cds1Mid == (mapgeom.Point{}) {
		t.Fatal("baseline: the details panel must draw the cds1 band")
	}

	// Hide the CDS group through the settings toggle: the selection ID
	// survives, nothing of the hidden layer is painted, and the header
	// carries the explicit note.
	test.Tap(ctl.AnnLayers.Check("CDS"))
	if ctrl.Selected() != "cds1" {
		t.Fatalf("hiding the group lost the selection: %q", ctrl.Selected())
	}
	if !ctrl.SelectedHidden() {
		t.Fatal("SelectedHidden must report the hidden selection")
	}
	w.Canvas().Capture()
	img := p.generate(800, 300)
	if n := countPanelSelect(img); n != 0 {
		t.Fatalf("a hidden selection must not paint anything, found %d selection pixels", n)
	}
	for _, row := range p.bands[:p.bandsDrawn] {
		for _, b := range row.Bands {
			if b.FeatureID == "cds1" || b.FeatureID == "cds2" {
				t.Fatal("a hidden group must emit no detail bands")
			}
		}
	}
	// Tapping where the hidden feature used to be must not reselect it;
	// the details panel hit test follows the same filter.
	if id, ok := mapgeom.HitDetailBands(p.bands[:p.bandsDrawn], cds1Mid); ok && (id == "cds1" || id == "cds2") {
		t.Fatalf("hidden bands must not hit, got %q", id)
	}

	// Re-enabling restores the highlight without touching the selection.
	test.Tap(ctl.AnnLayers.Check("CDS"))
	w.Canvas().Capture()
	if ctrl.Selected() != "cds1" || ctrl.SelectedHidden() {
		t.Fatalf("selection state after re-enable: %q hidden=%v", ctrl.Selected(), ctrl.SelectedHidden())
	}
	if n := countPanelSelect(p.generate(800, 300)); n == 0 {
		t.Fatal("re-enabling the group must restore the selection outline")
	}
}

func TestAnnLayersAbsentForUnannotatedRecord(t *testing.T) {
	faces := testFaces(t)
	rec := &dnadata.Record{
		Name:     "fasta-bez-annnotaciy",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyLinear,
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatFASTA})
	w := test.NewApp().NewWindow("layers-fasta")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Absence of imported annotations must be reported as such, never
	// confused with a hidden layer: no toggles, explicit header.
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "нет данных") || !strings.Contains(h, "FASTA") {
		t.Fatalf("header %q must report the absence of data and the source", h)
	}
	if len(ctl.AnnLayers.checks) != 0 || ctl.AnnLayers.Check("") != nil {
		t.Fatal("a record without annotations must not offer toggles")
	}
	if len(ctrl.AnnGroups()) != 0 {
		t.Fatal("a record without features has no groups")
	}
	// The rest of the view keeps working.
	if info := recordInfoText(ctrl); !strings.Contains(info, "Аннотаций: 0") {
		t.Fatalf("record info:\n%s", info)
	}
	w.Canvas().Capture()
}

func TestAnnLayersRecordReplacementResetsToggles(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-swap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	test.Tap(ctl.AnnLayers.Check("CDS"))
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the toggle must hide the CDS group")
	}

	// Replace with the demo record: its features carry no type, so the
	// toggles rebuild around the «без типа» group, all visible.
	rec := demo.Record()
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatDemo})
	w.Canvas().Capture()
	if ctl.AnnLayers.Check("CDS") != nil {
		t.Fatal("the stale CDS toggle must be gone after record replacement")
	}
	c := ctl.AnnLayers.Check("")
	if c == nil {
		t.Fatal("the demo record must offer the «без типа» toggle")
	}
	if !c.Checked || !ctrl.AnnGroupVisible("") {
		t.Fatal("the new record's group must default to visible")
	}
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "встроенная демо-запись") {
		t.Fatalf("header %q must name the demo source", h)
	}
}

// TestAnnLayersRecordReplacementRefreshesGroupCounts covers the row
// rebuild of the «Слои аннотаций» block: the row labels carry the group
// counts, so a replacement that keeps the type keys but changes the
// counts must refresh the labels instead of reusing the stale rows, while
// an unrelated notification must keep the same toggle widgets.
func TestAnnLayersRecordReplacementRefreshesGroupCounts(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-counts")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	wantLabels := func(want map[string]string) {
		for key, want := range want {
			c := ctl.AnnLayers.Check(key)
			if c == nil {
				t.Fatalf("no toggle for group %q (want %q)", key, want)
			}
			if c.Text != want {
				t.Fatalf("label for group %q is %q, want %q", key, c.Text, want)
			}
			if !c.Checked {
				t.Fatalf("group %q must be visible, its toggle is unchecked", key)
			}
		}
	}
	wantLabels(map[string]string{"": "без типа (1)", "CDS": "CDS (2)", "gene": "gene (1)"})

	// Same type keys, different counts: the record replacement must
	// refresh the labels, not reuse the rows built for the old counts.
	rec := &dnadata.Record{
		Name:     "Слои-фикстура-2",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 0xB4, G: 0x3C, B: 0x3C, A: 255}},
			{ID: "cds2", Name: "CDS два", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 900, End: 2000}},
				Color:     color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}},
			{ID: "cds3", Name: "CDS три", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 1500, End: 2600}},
				Color:     color.RGBA{R: 0xB4, G: 0x3C, B: 0x3C, A: 255}},
			{ID: "gene1", Name: "Ген один", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}},
				Color:     color.RGBA{R: 0x3C, G: 0x78, B: 0xD2, A: 255}},
			{ID: "gene2", Name: "Ген два", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 3000, End: 4000}},
				Color:     color.RGBA{R: 0x3C, G: 0x78, B: 0xD2, A: 255}},
			{ID: "frag1", Name: "Фрагмент", Type: "", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 4000, End: 4500}},
				Color:     color.RGBA{R: 0x80, G: 0x80, B: 0x80, A: 255}},
			{ID: "frag2", Name: "Фрагмент два", Type: "", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 4200, End: 4800}},
				Color:     color.RGBA{R: 0x80, G: 0x80, B: 0x80, A: 255}},
		},
	}
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	w.Canvas().Capture()
	wantLabels(map[string]string{"": "без типа (2)", "CDS": "CDS (3)", "gene": "gene (2)"})

	// The rebuilt toggles drive the new record: hiding CDS hides all
	// three of its features.
	test.Tap(ctl.AnnLayers.Check("CDS"))
	if ids := ctrl.HiddenFeatureIDs(); !ids["cds1"] || !ids["cds2"] || !ids["cds3"] || len(ids) != 3 {
		t.Fatalf("hidden IDs %v, want exactly cds1, cds2 and cds3", ids)
	}

	// An unrelated notification must not rebuild the rows: the toggle
	// widgets stay the same objects.
	check := ctl.AnnLayers.Check("CDS")
	ctrl.Select("gene1")
	if ctl.AnnLayers.Check("CDS") != check {
		t.Fatal("an unrelated notification rebuilt the toggle rows")
	}
}

func TestHiddenLayersLeaveSearchJumpAndCountsIndependent(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-indep")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	seq := ctrl.Record().Sequence
	q := seq[:8]
	if err := ctrl.RunSearch(q); err != nil {
		t.Fatalf("sequence search: %v", err)
	}
	baseMatches := len(ctrl.SearchMatches())
	if baseMatches == 0 {
		t.Fatal("fixture sequence must contain the query")
	}

	test.Tap(ctl.AnnLayers.Check("CDS"))

	// The sequence search stays about the record, not the visible layers.
	if err := ctrl.RunSearch(q); err != nil {
		t.Fatalf("sequence search with a hidden group: %v", err)
	}
	if len(ctrl.SearchMatches()) != baseMatches {
		t.Fatalf("hidden layers changed the match count: %d vs %d", len(ctrl.SearchMatches()), baseMatches)
	}
	// The coordinate jump stays independent as well.
	if err := ctrl.RunJump("2500"); err != nil {
		t.Fatalf("coordinate jump: %v", err)
	}
	if iv, ok := ctrl.NavRange(); !ok || iv.Start != 2499 || iv.End != 2500 {
		t.Fatalf("nav range %v ok=%v", iv, ok)
	}
	// The annotation search still matches hidden features, and the «О
	// записи» counts stay about the underlying record.
	ctrl.RunAnnotationSearch("CDS")
	if len(ctrl.AnnotationResults()) != 2 {
		t.Fatalf("annotation search with a hidden group: %d matches, want 2", len(ctrl.AnnotationResults()))
	}
	if info := recordInfoText(ctrl); !strings.Contains(info, "Аннотаций: 4") {
		t.Fatalf("record info count changed with hidden layers:\n%s", info)
	}
}

func TestAnnLayersSmallWindowSettingsOpen(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-small")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	// Open the settings area through its header, like the acceptance
	// check does: the layer toggles must fit inside the capped viewport
	// and the map and the panel must keep a usable height.
	pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if !ctl.SettingsItem.Open {
		t.Fatal("tapping the «Настройки» header did not open the area")
	}
	// The toggles live on the «Слои» tab: select it like a user would.
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	check := ctl.AnnLayers.Check("CDS")
	if check == nil {
		t.Fatal("the toggles must exist at 800×600")
	}
	test.Tap(check)
	w.Canvas().Capture()
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the toggle at 800×600 must hide the group")
	}
	if h := ctl.Map.Size().Height; h < 150 {
		t.Fatalf("map height %v with the settings open at 800×600 is too small", h)
	}
	if h := ctl.Details.Size().Height; h <= 0 {
		t.Fatalf("details panel height %v with the settings open at 800×600", h)
	}
}

// countPanelSelect counts the pixels painted in the selection colour —
// the outline and the tint of the selected feature in the details panel.
func countPanelSelect(img image.Image) int {
	rgba, ok := img.(*image.RGBA)
	if !ok {
		return -1
	}
	n := 0
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := rgba.RGBAAt(x, y)
			if c.R == panelSelect.R && c.G == panelSelect.G && c.B == panelSelect.B {
				n++
			}
		}
	}
	return n
}

// flowGeom is the laid-out geometry of one group cell (the check with its
// colour square and its «Элементы» button underneath), for the flow
// assertions below.
type flowGeom struct {
	key   string
	check *widget.Check
	pos   fyne.Position
	size  fyne.Size
	// natW is the natural width of the cell: the wider of the check and
	// the square-plus-«Элементы»-button row MinSize widths.
	natW float32
}

// flowGeoms returns the laid-out geometry of every group cell in
// controller order. The cells — not the bare checks — are the flow units:
// each carries its toggle, its colour square and its «Элементы» button, and
// the check alone sits at the top-left of its cell.
func flowGeoms(t *testing.T, ctrl *Controller, ctl *Controls) []flowGeom {
	t.Helper()
	groups := ctrl.AnnGroups()
	out := make([]flowGeom, 0, len(groups))
	for _, g := range groups {
		c := ctl.AnnLayers.Check(g.Key)
		if c == nil {
			t.Fatalf("no check laid out for group %q", g.Key)
		}
		cell := ctl.AnnLayers.Cell(g.Key).(*fyne.Container)
		square := ctl.AnnLayers.ColorButton(g.Key)
		if square == nil {
			t.Fatalf("no colour square laid out for group %q", g.Key)
		}
		btn := ctl.AnnLayers.EntryButton(g.Key)
		if btn == nil {
			t.Fatalf("no «Элементы» button laid out for group %q", g.Key)
		}
		natW := c.MinSize().Width
		if layerSquareSide > natW {
			natW = layerSquareSide
		}
		if rowW := layerSquareSide + layerEntryButtonGap + btn.MinSize().Width; rowW > natW {
			natW = rowW
		}
		out = append(out, flowGeom{key: g.Key, check: c, pos: cell.Position(), size: cell.Size(), natW: natW})
	}
	return out
}

// assertFlowOrderNoCollision checks the two geometric invariants of the
// «Слои» flow: the checks follow the controller order left to right and
// top to bottom, and no two check rectangles overlap.
func assertFlowOrderNoCollision(t *testing.T, rows []flowGeom) {
	t.Helper()
	for i := 1; i < len(rows); i++ {
		prev, cur := rows[i-1], rows[i]
		if cur.pos.Y < prev.pos.Y {
			t.Fatalf("order broken: %q at y=%.1f follows %q at y=%.1f", cur.key, cur.pos.Y, prev.key, prev.pos.Y)
		}
		if cur.pos.Y == prev.pos.Y && cur.pos.X <= prev.pos.X {
			t.Fatalf("order broken on one row: %q at x=%.1f follows %q at x=%.1f", cur.key, cur.pos.X, prev.key, prev.pos.X)
		}
	}
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			a, b := rows[i], rows[j]
			overlapX := a.pos.X < b.pos.X+b.size.Width && b.pos.X < a.pos.X+a.size.Width
			overlapY := a.pos.Y < b.pos.Y+b.size.Height && b.pos.Y < a.pos.Y+a.size.Height
			if overlapX && overlapY {
				t.Fatalf("checks %q (%v %v) and %q (%v %v) overlap", a.key, a.pos, a.size, b.key, b.pos, b.size)
			}
		}
	}
}

// assertFlowHeightMeasured checks that the box height equals the bottom of
// the last laid-out row: the scroll measures its range from the box size,
// so only then are the bottom rows reachable at the current width.
func assertFlowHeightMeasured(t *testing.T, ctl *Controls, rows []flowGeom) {
	t.Helper()
	if len(rows) == 0 {
		return
	}
	last := rows[len(rows)-1]
	bottom := last.pos.Y + last.size.Height
	if got := ctl.AnnLayers.box.Size().Height; got != bottom {
		t.Fatalf("box height %.1f, want the last row bottom %.1f: the wrap height is not measured for the live width", got, bottom)
	}
}

// TestAnnLayersChecksFlowRowsNoCollisionAndOrder covers the requested wrap
// of the «Слои» checks: they fill each row left to right at their natural
// widths (not equal-width columns), keep the controller group order, wrap
// the tail to the next line and never collide — with enough groups to
// prove several per row at the 800×600 acceptance width.
func TestAnnLayersChecksFlowRowsNoCollisionAndOrder(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, manyTypesRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	rows := flowGeoms(t, ctrl, ctl)
	if len(rows) != 25 {
		t.Fatalf("laid-out checks %d, want 25", len(rows))
	}
	assertFlowOrderNoCollision(t, rows)
	assertFlowHeightMeasured(t, ctl, rows)

	// Natural widths, not equal columns: the labels differ, so the laid-out
	// widths must differ too, and every cell keeps its own natural width —
	// the wider of the check and the square-plus-«Элементы»-button row
	// beneath it.
	widths := map[float32]bool{}
	for _, r := range rows {
		if r.size.Width != r.natW {
			t.Fatalf("cell %q laid out at width %.1f, want its natural width %.1f", r.key, r.size.Width, r.natW)
		}
		widths[r.size.Width] = true
	}
	if len(widths) < 2 {
		t.Fatal("all checks share one width: the flow must use natural widths, not equal columns")
	}

	// Several checks share rows, and the list wraps to more than one line.
	maxPerRow := 1
	perRow := map[float32]int{}
	for _, r := range rows {
		perRow[r.pos.Y]++
	}
	for _, n := range perRow {
		if n > maxPerRow {
			maxPerRow = n
		}
	}
	if maxPerRow < 2 {
		t.Fatalf("at most %d check per row: the width %.1f must fit several natural-width checks", maxPerRow, ctl.AnnLayers.box.Size().Width)
	}
	if got := rowCountOf(rows); got < 2 {
		t.Fatal("all checks fit one row: 25 groups must wrap the tail to the next line")
	}
}

// TestAnnLayersFlowReflowOnResizeNarrowerWider covers reflow on window
// resize in both directions: the same check widgets stay in place (no
// rebuild, no lost checked state), the rows re-wrap narrower and wider,
// and the wrap height follows the live width so the bottom rows stay
// reachable at every size.
func TestAnnLayersFlowReflowOnResizeNarrowerWider(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, manyTypesRecord(), fyne.NewSize(1280, 800))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	// Hide one group so the reflow assertions can prove the checked state
	// survives the resize.
	test.Tap(ctl.AnnLayers.Check("CDS"))
	wide := flowGeoms(t, ctrl, ctl)
	assertFlowOrderNoCollision(t, wide)
	assertFlowHeightMeasured(t, ctl, wide)
	wideRows := rowCountOf(wide)
	if wideRows < 2 {
		t.Fatalf("fixture too small: %d rows at 1280 width", wideRows)
	}

	// Narrower: more rows, the same widgets, the state kept.
	w.Resize(fyne.NewSize(700, 600))
	w.Canvas().Capture()
	narrow := flowGeoms(t, ctrl, ctl)
	assertFlowOrderNoCollision(t, narrow)
	assertFlowHeightMeasured(t, ctl, narrow)
	if got := rowCountOf(narrow); got <= wideRows {
		t.Fatalf("rows at 700 width %d, want more than the %d rows at 1280 width", got, wideRows)
	}
	assertSameChecks(t, wide, narrow)
	if ctl.AnnLayers.Check("CDS").Checked || ctrl.AnnGroupVisible("CDS") {
		t.Fatal("the hidden CDS group must survive the resize")
	}

	// Wider again: the wrap returns to the wide layout, state kept.
	w.Resize(fyne.NewSize(1280, 800))
	w.Canvas().Capture()
	wider := flowGeoms(t, ctrl, ctl)
	assertFlowOrderNoCollision(t, wider)
	assertFlowHeightMeasured(t, ctl, wider)
	if got := rowCountOf(wider); got != wideRows {
		t.Fatalf("rows after widening %d, want the %d rows of the wide layout", got, wideRows)
	}
	assertSameChecks(t, wide, wider)
	if ctl.AnnLayers.Check("CDS").Checked || ctrl.AnnGroupVisible("CDS") {
		t.Fatal("the hidden CDS group must survive the resize back")
	}
}

// rowCountOf returns the number of distinct rows of a laid-out flow.
func rowCountOf(rows []flowGeom) int {
	n := 1
	for i := 1; i < len(rows); i++ {
		if rows[i].pos.Y != rows[i-1].pos.Y {
			n++
		}
	}
	return n
}

// assertSameChecks checks that the rows are still the very same check
// widgets in the same controller order: a reflow must not rebuild them or
// lose their checked state.
func assertSameChecks(t *testing.T, before, after []flowGeom) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("check count changed across the resize: %d -> %d", len(before), len(after))
	}
	for i := range before {
		if before[i].key != after[i].key {
			t.Fatalf("order changed across the resize at %d: %q -> %q", i, before[i].key, after[i].key)
		}
		if before[i].check != after[i].check {
			t.Fatalf("check %q was rebuilt across the resize", after[i].key)
		}
		if before[i].check.Checked != after[i].check.Checked {
			t.Fatalf("check %q lost its checked state across the resize", after[i].key)
		}
	}
}

// TestAnnLayersFlowManyGroupsBoundedViewportAndReachable covers the
// bounded pane with many groups: the list scrolls inside the capped pane
// height, the settings strip does not grow, and the final row is reachable
// by scrolling to the bottom of the measured wrap height.
func TestAnnLayersFlowManyGroupsBoundedViewportAndReachable(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, manyTypesRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	rows := flowGeoms(t, ctrl, ctl)
	assertFlowOrderNoCollision(t, rows)
	assertFlowHeightMeasured(t, ctl, rows)

	// The viewport stays capped and the content genuinely overflows it, so
	// the list scrolls instead of growing the pane.
	viewport := ctl.AnnLayers.listScroll.Size()
	if viewport.Height <= 0 || viewport.Height > settingsPaneHeight {
		t.Fatalf("layer list viewport height %.1f: the pane must stay inside %.1f", viewport.Height, settingsPaneHeight)
	}
	contentH := ctl.AnnLayers.box.MinSize().Height
	if contentH <= viewport.Height {
		t.Fatalf("wrap height %.1f does not exceed the viewport %.1f: 25 groups must overflow and scroll", contentH, viewport.Height)
	}

	// The final row is reachable: scrolling to the bottom of the measured
	// wrap height brings it into the viewport.
	ctl.AnnLayers.listScroll.ScrollToOffset(fyne.NewPos(0, contentH-viewport.Height))
	w.Canvas().Capture()
	last := rows[len(rows)-1]
	relY := last.pos.Y - ctl.AnnLayers.listScroll.Offset.Y
	if relY < 0 || relY+last.size.Height > viewport.Height {
		t.Fatalf("final row %q at relative y=%.1f height %.1f outside the viewport %.1f (offset %.1f)",
			last.key, relY, last.size.Height, viewport.Height, ctl.AnnLayers.listScroll.Offset.Y)
	}
}

// TestAnnLayersFlowWideLabelClippedNotOverflowing covers the pathological
// single wide label: a check wider than the whole pane must not stretch
// the settings area sideways — it is clipped at the pane edge on its own
// row, the box never grows past the viewport width, and the normal checks
// keep flowing at their natural widths.
func TestAnnLayersFlowWideLabelClippedNotOverflowing(t *testing.T) {
	longType := "z-zz-" + strings.Repeat("длинный-тип-", 12)
	rec := &dnadata.Record{
		Name:     "слои-широкая-подпись",
		Sequence: demo.PlaceholderSequence(500),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "n1", Name: "Обычный", Type: "aaa-normal", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 10, End: 50}},
				Color:     color.RGBA{R: 0x3C, G: 0x78, B: 0xD2, A: 255}},
			{ID: "w1", Name: "Широкий", Type: longType, Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 100, End: 150}},
				Color:     color.RGBA{R: 0xD2, G: 0x69, B: 0x1E, A: 255}},
		},
	}
	w, ctrl, ctl := newTabsWindow(t, rec, fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	rows := flowGeoms(t, ctrl, ctl)
	if len(rows) != 2 {
		t.Fatalf("laid-out checks %d, want 2", len(rows))
	}
	assertFlowOrderNoCollision(t, rows)
	assertFlowHeightMeasured(t, ctl, rows)

	normal, wide := rows[0], rows[1] // keys sort: "aaa-normal" before "z-zz-…"
	if normal.size.Width != normal.natW {
		t.Fatalf("normal cell laid out at %.1f, want its natural width %.1f", normal.size.Width, normal.natW)
	}
	if wide.pos.Y <= normal.pos.Y {
		t.Fatalf("wide check shares a row with the normal check: y=%.1f after y=%.1f", wide.pos.Y, normal.pos.Y)
	}
	// No horizontal overflow: the box stays exactly as wide as the pane and
	// the wide check is clipped to it, and the settings strip never demands
	// a wider window.
	boxW, paneW := ctl.AnnLayers.box.Size().Width, ctl.AnnLayers.listScroll.Size().Width
	if boxW != paneW {
		t.Fatalf("check list width %.1f differs from the pane width %.1f", boxW, paneW)
	}
	if wide.size.Width != boxW {
		t.Fatalf("wide check width %.1f, want the pane width %.1f (clipped, not overflowing)", wide.size.Width, boxW)
	}
	if got := ctl.Settings.MinSize().Width; got > 800 {
		t.Fatalf("settings MinSize width %.1f demands a window wider than 800", got)
	}
	w.Canvas().Capture()
}

// The per-item visibility tests (the «Элементы» list): the hidden IDs are
// the single source of truth keyed by the stable feature ID, the group
// checkbox is derived from them (checked iff at least one item visible),
// the bulk group toggles stay the whole-group actions, and the per-item
// state drives the same views, hit targets and hidden-selection policy as
// the bulk toggles.

func TestSetAnnFeatureVisibleMixedGroupStateAndBulkRestore(t *testing.T) {
	ctrl := NewController(annLayersRecord())
	notified := 0
	ctrl.OnChange(func() { notified++ })
	v0 := ctrl.AnnVersion()

	// Hide one item of the CDS group individually: the group keeps at
	// least one visible item, so it stays checked, and only that item is
	// hidden. Every other group is untouched.
	ctrl.SetAnnFeatureVisible("cds1", false)
	if !ctrl.AnnGroupVisible("CDS") {
		t.Fatal("a mixed group with one visible item must stay visible")
	}
	if ctrl.AnnFeatureVisible("cds1") || !ctrl.AnnFeatureVisible("cds2") {
		t.Fatalf("per-item state wrong: cds1 visible %v, cds2 visible %v",
			ctrl.AnnFeatureVisible("cds1"), ctrl.AnnFeatureVisible("cds2"))
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 1 || !ids["cds1"] {
		t.Fatalf("hidden IDs %v, want exactly cds1", ids)
	}
	if !ctrl.AnnGroupVisible("gene") || !ctrl.AnnGroupVisible("") {
		t.Fatal("hiding one item must not touch the other groups")
	}
	// The snapshot a consumer keeps stays the state it was built from.
	snap := ctrl.HiddenFeatureIDs()
	v1 := ctrl.AnnVersion()

	// No-ops: the item is already hidden, and the ID is not the record's.
	ctrl.SetAnnFeatureVisible("cds1", false)
	ctrl.SetAnnFeatureVisible("нет-такого", false)
	if ctrl.AnnVersion() != v1 || notified != 1 {
		t.Fatalf("no-op item toggles bumped state: ver %d (want %d), notified %d",
			ctrl.AnnVersion(), v1, notified)
	}

	// Hide the last visible item: the group becomes unchecked, with one
	// version bump and one notify for the effective change.
	ctrl.SetAnnFeatureVisible("cds2", false)
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("a fully hidden group must report unchecked")
	}
	if ctrl.AnnVersion() != v1+1 || notified != 2 {
		t.Fatalf("effective item change must bump version and notify once: ver %d, notified %d",
			ctrl.AnnVersion(), notified)
	}
	if len(snap) != 1 || !snap["cds1"] {
		t.Fatalf("the kept snapshot changed underneath its holder: %v", snap)
	}

	// Show one item of the fully hidden group: the group becomes checked
	// again without resurrecting the other item.
	ctrl.SetAnnFeatureVisible("cds1", true)
	if !ctrl.AnnGroupVisible("CDS") {
		t.Fatal("showing one item of a hidden group must check the group again")
	}
	if ctrl.AnnFeatureVisible("cds2") {
		t.Fatal("showing one item must not resurrect the other")
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 1 || !ids["cds2"] {
		t.Fatalf("hidden IDs %v, want exactly cds2", ids)
	}

	// Bulk restore over a mixed group: the group already reports visible,
	// but bulk on must still show every item.
	v2 := ctrl.AnnVersion()
	ctrl.SetAnnGroupVisible("CDS", true)
	if ctrl.AnnVersion() != v2+1 || notified != 4 {
		t.Fatalf("bulk on over a mixed group must bump once and notify: ver %d, notified %d",
			ctrl.AnnVersion(), notified)
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("bulk on must show the whole mixed group, hidden %v", ids)
	}

	// Bulk off from a mixed group hides every item of the group only.
	ctrl.SetAnnFeatureVisible("cds2", false)
	ctrl.SetAnnGroupVisible("CDS", false)
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("bulk off must hide every item of the group")
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 2 || !ids["cds1"] || !ids["cds2"] {
		t.Fatalf("hidden IDs %v, want exactly cds1 and cds2", ids)
	}
	if !ctrl.AnnGroupVisible("gene") || !ctrl.AnnGroupVisible("") {
		t.Fatal("bulk off must not touch the other groups")
	}
	// Bulk on again restores the whole group.
	ctrl.SetAnnGroupVisible("CDS", true)
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("bulk on must restore the group, hidden %v", ids)
	}
	if v0 >= ctrl.AnnVersion() {
		t.Fatalf("AnnVersion must grow across the session: %d", ctrl.AnnVersion())
	}
}

func TestSetAnnFeatureVisibleKeepsSelectionPolicy(t *testing.T) {
	ctrl := newRussianController(annLayersRecord())
	ctrl.Select("cds1")
	if got := selectionHeaderText(ctrl); !strings.Contains(got, "CDS один") {
		t.Fatalf("baseline header %q", got)
	}
	// Hiding the selected item keeps the selection and reports it hidden,
	// exactly like the bulk group toggle does.
	ctrl.SetAnnFeatureVisible("cds1", false)
	if ctrl.Selected() != "cds1" {
		t.Fatalf("hiding the selected item lost the selection: %q", ctrl.Selected())
	}
	if !ctrl.SelectedHidden() {
		t.Fatal("a hidden selection must report SelectedHidden")
	}
	if got := selectionHeaderText(ctrl); !strings.Contains(got, "выбор сохранён, но скрыт") {
		t.Fatalf("hidden-selection header %q", got)
	}
	// Showing the item again restores the plain header.
	ctrl.SetAnnFeatureVisible("cds1", true)
	if ctrl.SelectedHidden() {
		t.Fatal("showing the selected item again must clear SelectedHidden")
	}
	if got := selectionHeaderText(ctrl); !strings.Contains(got, "CDS один") || strings.Contains(got, "скрыт") {
		t.Fatalf("header after restore %q", got)
	}
}

func TestSetRecordResetsItemVisibilitySameGroupShape(t *testing.T) {
	ctrl := NewController(annLayersRecord())
	ctrl.SetAnnFeatureVisible("cds1", false)
	ctrl.SetAnnFeatureVisible("gene1", false)
	v0 := ctrl.AnnVersion()

	// Replacing the record with one of the very same group shape (same
	// types, same IDs) must still reset the per-item state: carrying the
	// hidden IDs over would silently hide the new record's features.
	ctrl.SetRecordWithInfo(annLayersRecord(), RecordInfo{Format: FormatGenBank})
	if ctrl.AnnVersion() <= v0 {
		t.Fatal("record replacement must bump AnnVersion")
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("nothing may stay hidden after replacement, got %v", ids)
	}
	for _, id := range []string{"cds1", "cds2", "gene1", "frag1"} {
		if !ctrl.AnnFeatureVisible(id) {
			t.Fatalf("feature %q must be visible after replacement", id)
		}
	}
	for _, g := range ctrl.AnnGroups() {
		if !ctrl.AnnGroupVisible(g.Key) {
			t.Fatalf("group %q must be visible after replacement", g.Key)
		}
	}
}

func TestAnnGroupEntriesOrderLabelsAndDuplicates(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Элементы-фикстура",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "b", Name: "Дубль", Type: "X", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 10, End: 50}}},
			{ID: "a", Name: "   ", Type: "X", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 60, End: 100}}},
			{ID: "c", Name: "Дубль", Type: "X", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 110, End: 150}}},
			{ID: "s1", Name: "Сайт", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 160, End: 170}}},
		},
	}
	ctrl := NewController(rec)
	// Record order, the empty name falls back to the stable ID and the
	// repeated name inside the group gets a one-based occurrence index.
	want := []AnnEntry{
		{ID: "b", Label: "Дубль (1)"},
		{ID: "a", Label: "a"},
		{ID: "c", Label: "Дубль (2)"},
	}
	entries := ctrl.AnnGroupEntries("X")
	if len(entries) != len(want) {
		t.Fatalf("entries %v, want %v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Fatalf("entry %d: %v, want %v", i, entries[i], want[i])
		}
	}
	// The site rule is shared with the bulk grouping: the site feature is
	// not an entry of its type group, and an unknown group has none.
	if ctrl.AnnGroupEntries("misc_binding") != nil {
		t.Fatal("a site-type feature must not appear under its type group")
	}
	if got := ctrl.AnnGroupEntries(AnnSiteGroupKey); len(got) != 1 || got[0].ID != "s1" {
		t.Fatalf("site group entries %v, want exactly s1", got)
	}
	if ctrl.AnnGroupEntries("нет-такой") != nil {
		t.Fatal("an unknown group must yield no entries")
	}
}

func TestAnnLayersItemHiddenFilteredFromMapHits(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(annLayersRecord())
	w := test.NewApp().NewWindow("layers-item-map")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Baseline: the ring hit target of cds1 hits while visible.
	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "cds1")
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); !ok || id != "cds1" {
		t.Fatalf("baseline ring hit at cds1: (%s,%v)", id, ok)
	}
	// Hiding one item individually removes exactly its hit target; the
	// rest of the group keeps hitting.
	ctrl.SetAnnFeatureVisible("cds1", false)
	w.Canvas().Capture()
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); ok && id == "cds1" {
		t.Fatalf("individually hidden cds1 must not hit, got %q", id)
	}
	p2 := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "cds2")
	if id, ok := ctl.Map.hitAt(hoverPoint(p2)); !ok || id != "cds2" {
		t.Fatalf("cds2 must still hit while cds1 is hidden: (%s,%v)", id, ok)
	}
	// Showing the item again restores its hit target.
	ctrl.SetAnnFeatureVisible("cds1", true)
	w.Canvas().Capture()
	if id, ok := ctl.Map.hitAt(hoverPoint(p)); !ok || id != "cds1" {
		t.Fatalf("cds1 must hit again after showing it: (%s,%v)", id, ok)
	}
}

func TestAnnLayersEntryPopupPerItemToggleAndGroupSync(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annLayersRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	l := ctl.AnnLayers
	if l.EntriesVisible() || l.EntriesKey() != "" {
		t.Fatal("the entries list must start closed")
	}
	// The per-group chip opens the list for its group, separate from the
	// bulk checkbox and the colour square.
	chip := l.EntryButton("CDS")
	if chip == nil {
		t.Fatal("the CDS cell must carry an «Элементы» control")
	}
	test.Tap(chip)
	if !l.EntriesVisible() || l.EntriesKey() != "CDS" {
		t.Fatalf("tapping the chip must open the CDS list: visible %v, key %q",
			l.EntriesVisible(), l.EntriesKey())
	}
	// One toggle per entry of the group, mirroring the visibility state;
	// other groups' items are not listed.
	c1, c2 := l.EntryCheck("cds1"), l.EntryCheck("cds2")
	if c1 == nil || c2 == nil || !c1.Checked || !c2.Checked {
		t.Fatal("the CDS entries must be listed checked while visible")
	}
	if l.EntryCheck("gene1") != nil || l.EntryCheck("frag1") != nil {
		t.Fatal("the CDS list must not carry other groups' items")
	}

	// Hiding one item keeps the group checked; hiding the last one unchecks
	// it — the checkbox follows the derived group state while the list is
	// open.
	test.Tap(c1)
	if ctrl.AnnFeatureVisible("cds1") {
		t.Fatal("toggling the entry must hide the item")
	}
	if !ctrl.AnnGroupVisible("CDS") || !l.Check("CDS").Checked {
		t.Fatal("a mixed group must keep the group checkbox checked")
	}
	test.Tap(c2)
	if ctrl.AnnGroupVisible("CDS") || l.Check("CDS").Checked {
		t.Fatal("hiding the last item must uncheck the group")
	}

	// The list works while the layer is off: showing one item checks the
	// group again without resurrecting the other item.
	test.Tap(c1)
	if !ctrl.AnnGroupVisible("CDS") || !l.Check("CDS").Checked {
		t.Fatal("showing one item of the hidden group must check the group again")
	}
	if ctrl.AnnFeatureVisible("cds2") {
		t.Fatal("showing one item must not resurrect the other")
	}

	// The bulk checkbox over a mixed group: off hides everything and the
	// open list mirrors it; on shows everything again.
	test.Tap(l.Check("CDS"))
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the checked group checkbox must hide the whole group")
	}
	if l.EntryCheck("cds1") == nil || l.EntryCheck("cds1").Checked || l.EntryCheck("cds2").Checked {
		t.Fatal("the open list must mirror a bulk hide")
	}
	test.Tap(l.Check("CDS"))
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("bulk on must show the whole group, hidden %v", ids)
	}
	if !l.EntryCheck("cds1").Checked || !l.EntryCheck("cds2").Checked {
		t.Fatal("the open list must mirror a bulk restore")
	}

	// Independent layers: another group's chip switches the list to its own
	// items and leaves the CDS state alone.
	test.Tap(l.EntryButton("gene"))
	if !l.EntriesVisible() || l.EntriesKey() != "gene" {
		t.Fatalf("the gene chip must open the gene list: visible %v, key %q",
			l.EntriesVisible(), l.EntriesKey())
	}
	if l.EntryCheck("cds1") != nil || l.EntryCheck("gene1") == nil {
		t.Fatal("the gene list must carry only the gene group's items")
	}
	if ids := ctrl.HiddenFeatureIDs(); len(ids) != 0 {
		t.Fatalf("switching the list must not change visibility, hidden %v", ids)
	}

	// Tapping the same chip again closes the list.
	test.Tap(l.EntryButton("gene"))
	if l.EntriesVisible() || l.EntriesKey() != "" {
		t.Fatal("tapping the open group's chip again must close the list")
	}
	if l.EntryCheck("gene1") != nil {
		t.Fatal("a closed list must expose no entry toggles")
	}
}

// TestAnnLayersEntryPopupClosedOnRecordReplacementSameShape pins the
// lifecycle defect fix: replacing the record with one of the very same
// group shape (and therefore the very same rows and chips) must not leave
// the open «Элементы» popup alive — its rows hold the old record's feature
// IDs, and keeping it open would toggle those stale IDs against the new
// record (a reused ID would hide the wrong feature). An ordinary
// visibility change must not close the list, and a same-pointer reset keeps
// it, mirroring the reset visibility.
func TestAnnLayersEntryPopupClosedOnRecordReplacementSameShape(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annLayersRecord(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	w.Canvas().Capture()

	l := ctl.AnnLayers
	test.Tap(l.EntryButton("CDS"))
	if !l.EntriesVisible() || l.EntriesKey() != "CDS" {
		t.Fatal("baseline: the CDS list must be open")
	}

	// An ordinary visibility change keeps the open list open.
	test.Tap(l.EntryCheck("cds1"))
	if !l.EntriesVisible() {
		t.Fatal("an ordinary visibility change must not close the open list")
	}

	// Replace the record with the very same group shape (same types and
	// counts, so the rows and chips survive) but different IDs and names:
	// the open popup must close instead of keeping the old record's rows.
	rec := &dnadata.Record{
		Name:     "Слои-фикстура-2",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "z1", Name: "CDS новый один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}},
			{ID: "z2", Name: "CDS новый два", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 900, End: 2000}}},
			{ID: "z3", Name: "Ген новый", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}}},
			{ID: "z4", Name: "Фрагмент новый", Type: "", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 4000, End: 4500}}},
		},
	}
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	w.Canvas().Capture()
	if l.EntriesVisible() || l.EntriesKey() != "" {
		t.Fatal("record replacement must close the stale list even with an identical group shape")
	}
	if l.EntryCheck("cds1") != nil || l.EntryCheck("z1") != nil {
		t.Fatal("a closed list must expose no entry toggles at all")
	}
	// The bulk controls survive the replacement (same group shape) and the
	// per-item state is reset.
	if !ctrl.AnnGroupVisible("CDS") || !l.Check("CDS").Checked {
		t.Fatal("the same-shape replacement must reset visibility on the surviving rows")
	}

	// Reopening lists the new record's entries under the new IDs.
	test.Tap(l.EntryButton("CDS"))
	if !l.EntriesVisible() || l.EntriesKey() != "CDS" {
		t.Fatal("reopen must open the list again")
	}
	if l.EntryCheck("cds1") != nil {
		t.Fatal("the reopened list must not carry the old record's IDs")
	}
	c1, c2 := l.EntryCheck("z1"), l.EntryCheck("z2")
	if c1 == nil || c2 == nil || !c1.Checked || !c2.Checked {
		t.Fatal("the reopened list must carry the new record's entries, checked")
	}

	// A same-pointer reset keeps the open list: its IDs are the record's
	// own, and the reset visibility is mirrored on the checks.
	test.Tap(c1)
	if ctrl.AnnFeatureVisible("z1") {
		t.Fatal("toggling the new row must hide the new record's feature")
	}
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	w.Canvas().Capture()
	if !l.EntriesVisible() || l.EntryCheck("z1") == nil {
		t.Fatal("a same-pointer reset must keep the open list")
	}
	if !ctrl.AnnFeatureVisible("z1") || !l.EntryCheck("z1").Checked {
		t.Fatal("a same-pointer reset must unhide the item and mirror it on the open check")
	}
}
