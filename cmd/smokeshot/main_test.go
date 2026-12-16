package main

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/ui"
)

// TestLayerRegionBoundaryExcludesSettingsSwatches pins the region boundary
// the layer pixel proofs count below (paneBottomY): the capture paints at
// canvas-absolute positions and the software canvas insets the window
// content by the theme padding, so the settings pane's Position().Y +
// Size().Height cuts into the pane — the bottom corners of the group
// colour squares, which keep showing their group colour while the group is
// hidden, leaked under that boundary and failed the hidden-layer counts
// (the smokeshot ANNLAYERS/SITES "44 hidden pixels" failure). The test
// hides a group through the real toggle and proves the boundary sits below
// every colour square and above the map and details regions, that the
// hidden group's colour has zero pixels below it while its square still
// paints the colour above it, and that the visible group's band survives
// below it as positive evidence.
func TestLayerRegionBoundaryExcludesSettingsSwatches(t *testing.T) {
	cdsColor := color.RGBA{R: 190, G: 30, B: 30, A: 255}
	geneColor := color.RGBA{R: 30, G: 90, B: 190, A: 255}
	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		t.Fatalf("faces: %v", err)
	}
	rec := &dnadata.Record{
		Name:     "граница-фикстура",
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
	w := test.NewApp().NewWindow("layers-region")
	content, ctl := ui.NewContentControls(ctrl, faces)
	// The area is opened before the first layout, the pattern the layer
	// shots use (see checkAnnLayersPath).
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(ui.SettingsTabLayers)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // settle the first layout

	check := ctl.AnnLayers.Check("CDS")
	if check == nil {
		t.Fatal("the settings area offers no CDS toggle")
	}
	test.Tap(check)
	if ctrl.AnnGroupVisible("CDS") {
		t.Fatal("tapping the toggle did not hide the CDS group")
	}
	img := w.Canvas().Capture()

	minY := paneBottomY(ctl.Settings)
	if abs := fyne.CurrentApp().Driver().AbsolutePositionForObject(ctl.Settings); abs.Y+ctl.Settings.Size().Height != minY {
		t.Errorf("boundary %v is not the pane's painted bottom edge %v", minY, abs.Y+ctl.Settings.Size().Height)
	}
	// The map and details regions — where the hidden-layer evidence must
	// stay zero — start at or below the boundary.
	for _, o := range []fyne.CanvasObject{ctl.Map, ctl.Details} {
		if abs := fyne.CurrentApp().Driver().AbsolutePositionForObject(o); abs.Y < minY {
			t.Errorf("%T starts at %v, above the pane boundary %v", o, abs.Y, minY)
		}
	}
	// Every colour square lies entirely above the boundary...
	for _, g := range ctrl.AnnGroups() {
		sq := ctl.AnnLayers.ColorButton(g.Key)
		if sq == nil {
			t.Fatalf("group %q has no colour square", g.Key)
		}
		abs := fyne.CurrentApp().Driver().AbsolutePositionForObject(sq)
		if abs.Y+sq.Size().Height > minY {
			t.Errorf("colour square %q bottom %v is below the boundary %v", g.Key, abs.Y+sq.Size().Height, minY)
		}
	}
	// ...and the hidden group's colour has zero pixels below the boundary.
	if n := countNearBelow(img, cdsColor, 16, minY); n != 0 {
		t.Errorf("hidden-CDS group kept %d pixels below the pane boundary", n)
	}
	// The square still paints its group colour above the boundary: the
	// region excludes the square, the square does not lose the colour.
	sq := ctl.AnnLayers.ColorButton("CDS")
	abs := fyne.CurrentApp().Driver().AbsolutePositionForObject(sq)
	cx, cy := abs.X+sq.Size().Width/2, abs.Y+sq.Size().Height/2
	if n := countNearBox(img, cdsColor, 16, cx, cy, 24); n == 0 {
		t.Error("the hidden CDS colour square paints no CDS pixels above the boundary")
	}
	// Positive evidence: the visible group's band stays below the boundary.
	if n := countNearBelow(img, geneColor, 16, minY); n == 0 {
		t.Error("the visible gene group lost its band below the pane boundary")
	}
}
