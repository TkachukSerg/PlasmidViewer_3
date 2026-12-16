package ui

// The site-layer tests (spec §6, sites from the file) drive the
// «Сайты (из файла)» toggle through the controller and the test driver:
// the explicit already-annotated site features form one reserved group with
// the source named in its label, the single toggle hides the diamond marks
// on the ring map, the linear map and the details panel at once, the
// generic groups stay independent, the selection semantics («выбор сохранён,
// но скрыт») are unchanged, the searches and «О записи» still see every
// annotation, and records without explicit site types get no invented site
// layer. The fixtures use neutral fake UI coordinates only.

import (
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// siteUIRecord is the neutral UI fixture of the site layer: three explicit
// site features (including a join across the ring origin and an upper-case
// key) plus one CDS and one regulatory feature that must stay generic.
func siteUIRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Сайты-фикстура",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "site1", Name: "Сайт-фикстура 1", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0x00, G: 0x78, B: 0xC8, A: 255}},
			{ID: "site2", Name: "Сайт-фикстура 2", Type: "protein_bind", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 4700, End: 5000}, {Start: 0, End: 200}},
				Color:     color.RGBA{R: 0x00, G: 0xA0, B: 0x78, A: 255}},
			{ID: "site3", Name: "Сайт-фикстура 3", Type: "MISC_BINDING", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 2200, End: 2500}},
				Color:     color.RGBA{R: 0xC8, G: 0x78, B: 0x00, A: 255}},
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 0x5A, G: 0x5A, B: 0xA0, A: 255}},
			{ID: "reg1", Name: "Регуляторный", Type: "regulatory", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2600, End: 3000}},
				Color:     color.RGBA{R: 0xA0, G: 0x3C, B: 0x3C, A: 255}},
		},
	}
}

func TestAnnGroupsSiteGroupFirstAndExplicitSource(t *testing.T) {
	ctrl := newRussianController(siteUIRecord())
	groups := ctrl.AnnGroups()
	if len(groups) != 3 {
		t.Fatalf("groups %v, want the site group plus CDS and regulatory", groups)
	}
	want := AnnGroup{Key: AnnSiteGroupKey, Label: "Сайты (из файла)", Count: 3}
	if groups[0] != want {
		t.Fatalf("first group %v, want %v", groups[0], want)
	}
	// The site types never form generic per-type groups, and the generic
	// groups keep their own counts.
	for _, g := range groups[1:] {
		switch g.Key {
		case "misc_binding", "protein_bind", "MISC_BINDING":
			t.Fatalf("site type %q must not form a generic group", g.Key)
		}
	}
	if groups[1].Key != "CDS" || groups[1].Count != 1 || groups[2].Key != "regulatory" || groups[2].Count != 1 {
		t.Fatalf("generic groups %v", groups[1:])
	}
	// The site group defaults to visible like every other group.
	if !ctrl.AnnGroupVisible(AnnSiteGroupKey) {
		t.Fatal("the site group must default to visible")
	}
}

func TestSiteGroupToggleHidesSiteFeaturesOnly(t *testing.T) {
	ctrl := newRussianController(siteUIRecord())
	v0 := ctrl.AnnVersion()
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, false)
	if ctrl.AnnGroupVisible(AnnSiteGroupKey) {
		t.Fatal("toggling the site group off must hide it")
	}
	if ctrl.AnnVersion() <= v0 {
		t.Fatal("site-layer change must bump AnnVersion")
	}
	ids := ctrl.HiddenFeatureIDs()
	if len(ids) != 3 || !ids["site1"] || !ids["site2"] || !ids["site3"] {
		t.Fatalf("hidden IDs %v, want exactly the three site features", ids)
	}
	// Generic groups are independent: the CDS group stays visible and its
	// features keep their own key.
	if !ctrl.AnnGroupVisible("CDS") || ids["cds1"] {
		t.Fatal("hiding the site layer must not touch the generic groups")
	}

	// Selection semantics are unchanged: a selected site keeps its ID and
	// reports the hidden note; re-enabling restores it.
	ctrl.Select("site1")
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, true)
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, false)
	if ctrl.Selected() != "site1" || !ctrl.SelectedHidden() {
		t.Fatalf("selection state: %q hidden=%v", ctrl.Selected(), ctrl.SelectedHidden())
	}
	hid := selectionHeaderText(ctrl)
	if !strings.Contains(hid, "Сайт-фикстура 1") || !strings.Contains(hid, "выбор сохранён, но скрыт") {
		t.Fatalf("hidden-selection header %q", hid)
	}
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, true)
	if ctrl.SelectedHidden() {
		t.Fatal("re-enabling the site group must clear SelectedHidden")
	}

	// The searches and «О записи» still see every annotation.
	ctrl.RunAnnotationSearch("Сайт-фикстура")
	if len(ctrl.AnnotationResults()) != 3 {
		t.Fatalf("annotation search with a hidden site layer: %d matches, want 3", len(ctrl.AnnotationResults()))
	}
	if info := recordInfoText(ctrl); !strings.Contains(info, "Аннотаций: 5") {
		t.Fatalf("record info count changed with the hidden site layer:\n%s", info)
	}

	// Record replacement resets the toggle like every other group.
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, false)
	ctrl.SetRecordWithInfo(demo.Record(), RecordInfo{Format: FormatDemo})
	if !ctrl.AnnGroupVisible(AnnSiteGroupKey) {
		t.Fatal("the site toggle must reset to visible on record replacement")
	}
}

func TestSiteGroupToggleOnRecordWithoutSitesIsNoOp(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "fasta-bez-saytov",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyLinear,
	}
	ctrl := NewController(rec)
	v0 := ctrl.AnnVersion()
	ctrl.SetAnnGroupVisible(AnnSiteGroupKey, false)
	if ctrl.AnnVersion() != v0 {
		t.Fatal("toggling the absent site group must be a no-op")
	}
}

func TestSiteLayerToggleFiltersRingLinearAndDetails(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(siteUIRecord())
	ctrl.SetRecordWithInfo(siteUIRecord(), RecordInfo{Format: FormatGenBank})
	w := test.NewApp().NewWindow("sites-map")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// The toggle names the source explicitly and carries the site count.
	check := ctl.AnnLayers.Check(AnnSiteGroupKey)
	if check == nil {
		t.Fatal("the settings area must offer the «Сайты (из файла)» toggle")
	}
	if !strings.Contains(check.Text, "из файла") || !strings.Contains(check.Text, "(3)") {
		t.Fatalf("toggle label %q must name the source and the count", check.Text)
	}

	// Ring: the diamond mark of site1 hits the whole feature.
	siteMid := func(l *mapgeom.CircularLayout) mapgeom.Point {
		for _, m := range l.Sites {
			if m.FeatureID == "site1" {
				return mapgeom.Point{X: m.X, Y: m.Y}
			}
		}
		return mapgeom.Point{}
	}
	p := hoverPoint(siteMid(ctl.Map.circLayout()))
	if id, ok := ctl.Map.hitAt(p); !ok || id != "site1" {
		t.Fatalf("baseline ring hit at the site1 mark: (%s,%v)", id, ok)
	}
	// Tooltips work on the mark like on any feature.
	ctl.Map.MouseIn(hoverEvent(p))
	if ctl.Map.tipID != "site1" {
		t.Fatalf("hovering the site1 mark: tooltip %q", tooltipText(t, ctl.Map))
	}
	ctl.Map.MouseOut()

	test.Tap(check)
	if ctrl.AnnGroupVisible(AnnSiteGroupKey) {
		t.Fatal("tapping the toggle must hide the site layer")
	}
	if id, ok := ctl.Map.hitAt(p); ok && id == "site1" {
		t.Fatalf("hidden site mark must not hit, got %q", id)
	}
	ctl.Map.MouseIn(hoverEvent(p))
	if ctl.Map.tip.Visible() {
		t.Fatalf("hovering a hidden site mark must not show a tooltip, got %q", tooltipText(t, ctl.Map))
	}
	ctl.Map.MouseOut()
	// The generic group keeps its hit target.
	pg := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "cds1")
	if id, ok := ctl.Map.hitAt(hoverPoint(pg)); !ok || id != "cds1" {
		t.Fatalf("cds1 must still hit with the site layer hidden: (%s,%v)", id, ok)
	}

	// Linear: re-enable the layer, the mark hits, then hiding removes it
	// from the site row.
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	test.Tap(check) // back to visible
	w.Canvas().Capture()
	lin := ctl.Map.linLayout()
	var linMid mapgeom.Point
	for _, m := range lin.Sites {
		if m.FeatureID == "site3" {
			linMid = mapgeom.Point{X: m.X, Y: m.Y}
		}
	}
	if linMid == (mapgeom.Point{}) {
		t.Fatal("the linear layout must place the site3 mark while visible")
	}
	if id, ok := ctl.Map.hitAt(hoverPoint(linMid)); !ok || id != "site3" {
		t.Fatalf("visible site3 mark must hit in linear mode: (%s,%v)", id, ok)
	}
	test.Tap(check) // hide
	w.Canvas().Capture()
	if id, ok := ctl.Map.hitAt(hoverPoint(linMid)); ok && id == "site3" {
		t.Fatal("hidden site3 mark must not hit in linear mode")
	}
	for _, m := range ctl.Map.linLayout().Sites {
		t.Fatalf("hidden site layer must emit no linear marks, got %s", m.FeatureID)
	}

	// Details: the mark is on the dedicated lane and follows the toggle.
	test.Tap(check) // back to visible
	w.Canvas().Capture()
	panel := ctl.Details
	var detMid mapgeom.Point
	var detID string
	for _, row := range panel.bands[:panel.bandsDrawn] {
		for _, m := range row.Sites {
			if m.FeatureID == "site1" {
				detMid = mapgeom.Point{X: m.X, Y: m.Y}
				detID = m.FeatureID
			}
		}
	}
	if detID == "" {
		t.Fatal("the details panel must place the site1 mark")
	}
	if id, ok := mapgeom.HitDetailBands(panel.bands[:panel.bandsDrawn], detMid); !ok || id != detID {
		t.Fatalf("visible site1 mark must hit in the details panel: (%s,%v)", id, ok)
	}
	test.Tap(check) // hide
	w.Canvas().Capture()
	for _, row := range panel.bands[:panel.bandsDrawn] {
		if len(row.Sites) != 0 {
			t.Fatal("hidden site layer must emit no detail marks")
		}
	}
	if id, ok := mapgeom.HitDetailBands(panel.bands[:panel.bandsDrawn], detMid); ok && id == detID {
		t.Fatal("hidden site mark must not hit in the details panel")
	}

	// The hidden selection keeps its ID and the explicit note, and nothing
	// of the hidden layer is painted.
	test.Tap(check) // visible again
	w.Canvas().Capture()
	ctrl.Select("site1")
	w.Canvas().Capture()
	if n := countPanelSelect(panel.generate(int(panel.Size().Width), int(panel.Size().Height))); n == 0 {
		t.Fatal("the selected site must draw its selection halo")
	}
	test.Tap(check) // hide
	w.Canvas().Capture()
	if ctrl.Selected() != "site1" || !ctrl.SelectedHidden() {
		t.Fatalf("selection state: %q hidden=%v", ctrl.Selected(), ctrl.SelectedHidden())
	}
	if n := countPanelSelect(panel.generate(int(panel.Size().Width), int(panel.Size().Height))); n != 0 {
		t.Fatalf("a hidden selection must not paint anything, found %d selection pixels", n)
	}
}

func TestSiteLayerZoomAndSmallWindow(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(siteUIRecord())
	w := test.NewApp().NewWindow("sites-small")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	// The toggle exists at the small acceptance size and works there.
	pos, sz := ctl.Settings.Position(), ctl.Settings.Size()
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+sz.Width/2, pos.Y+8))
	if !ctl.SettingsItem.Open {
		t.Fatal("tapping the «Настройки» header did not open the area")
	}
	// The toggles live on the «Слои» tab: select it like a user would.
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	check := ctl.AnnLayers.Check(AnnSiteGroupKey)
	if check == nil {
		t.Fatal("the site toggle must exist at 800×600")
	}
	test.Tap(check)
	if ctrl.AnnGroupVisible(AnnSiteGroupKey) {
		t.Fatal("tapping the toggle at 800×600 must hide the site layer")
	}
	test.Tap(check)

	// Zoomed linear window: only the site inside the window keeps a mark,
	// and it still hits.
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	ctrl.SetView(mapgeom.View{Start: 2100, End: 2600})
	w.Canvas().Capture()
	lin := ctl.Map.linLayout()
	if len(lin.Sites) != 1 || lin.Sites[0].FeatureID != "site3" {
		t.Fatalf("zoomed window must show only site3, got %d marks", len(lin.Sites))
	}
	m := lin.Sites[0]
	if id, ok := ctl.Map.hitAt(hoverPoint(mapgeom.Point{X: m.X, Y: m.Y})); !ok || id != "site3" {
		t.Fatalf("zoomed site3 mark must hit: (%s,%v)", id, ok)
	}
	if h := ctl.Map.Size().Height; h < 150 {
		t.Fatalf("map height %v with the settings open at 800×600 is too small", h)
	}
}

func TestNoSiteLayerInventedWithoutSiteTypes(t *testing.T) {
	faces := testFaces(t)
	// FASTA never carries site features: no toggle, no marks anywhere.
	rec := &dnadata.Record{
		Name:     "fasta-bez-saytov",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyLinear,
	}
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatFASTA})
	w := test.NewApp().NewWindow("sites-fasta")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	if ctl.AnnLayers.Check(AnnSiteGroupKey) != nil {
		t.Fatal("a record without site types must not offer the site toggle")
	}
	if h := ctl.AnnLayers.HeaderText(); !strings.Contains(h, "нет данных") {
		t.Fatalf("header %q must report the absence of data", h)
	}
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	if len(ctl.Map.linLayout().Sites) != 0 {
		t.Fatal("the linear map invented a site layer")
	}
	if len(ctl.Details.bands[:ctl.Details.bandsDrawn]) == 0 {
		t.Fatal("details panel must have band geometry")
	}
	for _, row := range ctl.Details.bands[:ctl.Details.bandsDrawn] {
		if len(row.Sites) != 0 {
			t.Fatal("the details panel invented a site layer")
		}
	}
}
