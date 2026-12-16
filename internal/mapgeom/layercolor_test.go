package mapgeom

// Tests for the display-only colour projection of the annotation layers
// (Settings → «Слои»): Options.LayerColor / DetailBandsOptions.LayerColor
// recolour arcs, arrows, site marks and detail bands without touching the
// record, and a nil projection keeps the record colours.

import (
	"image/color"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// layerColorFixture is a small record with one feature of every painted
// surface: a CDS, a gene and an explicit site.
func layerColorFixture() *dnadata.Record {
	return &dnadata.Record{
		Name:     "цвет-проекция",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 300}},
				Color:     color.RGBA{R: 0xB4, G: 0x3C, B: 0x3C, A: 255}},
			{ID: "gene1", Name: "Ген", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 400, End: 600}},
				Color:     color.RGBA{R: 0x3C, G: 0x78, B: 0xD2, A: 255}},
			{ID: "site1", Name: "Сайт", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 700, End: 800}},
				Color:     color.RGBA{R: 0x00, G: 0x78, B: 0xC8, A: 255}},
		},
	}
}

// projection recolours every feature to the same opaque display colour.
func projection() (func(dnadata.Feature) (color.RGBA, bool), color.RGBA) {
	col := color.RGBA{R: 198, G: 40, B: 40, A: 255}
	return func(dnadata.Feature) (color.RGBA, bool) { return col, true }, col
}

func TestLayerColorProjectionCircular(t *testing.T) {
	rec := layerColorFixture()
	proj, col := projection()

	o := testOptions(600, 600)
	o.LayerColor = proj
	with := LayoutCircular(rec, "", o)
	without := LayoutCircular(rec, "", testOptions(600, 600))

	if len(with.Arcs) != len(without.Arcs) || len(with.Arcs) != 2 {
		t.Fatalf("projection changed the arc count: %d vs %d (the site draws as a diamond, not an arc)", len(with.Arcs), len(without.Arcs))
	}
	for i, a := range with.Arcs {
		if a.Color != col {
			t.Fatalf("arc %d colour %v, want the projected %v", i, a.Color, col)
		}
		if with.Arcs[i].FeatureID != without.Arcs[i].FeatureID {
			t.Fatalf("arc %d hit identity changed by the projection", i)
		}
	}
	if len(with.Sites) != 1 || with.Sites[0].Color != col {
		t.Fatalf("site mark colour %v, want the projected %v", with.Sites[0].Color, col)
	}
	// Without the projection the record colours are kept.
	recColor := map[string]color.RGBA{}
	for _, f := range rec.Features {
		recColor[f.ID] = f.Color
	}
	for _, a := range without.Arcs {
		if a.Color != recColor[a.FeatureID] {
			t.Fatalf("arc %s colour %v, want the record colour %v", a.FeatureID, a.Color, recColor[a.FeatureID])
		}
	}
	// The record is never mutated.
	for _, f := range rec.Features {
		if f.ID == "cds1" && f.Color != (color.RGBA{R: 0xB4, G: 0x3C, B: 0x3C, A: 255}) {
			t.Fatalf("cds1 colour mutated to %v", f.Color)
		}
	}
}

func TestLayerColorProjectionLinear(t *testing.T) {
	rec := layerColorFixture()
	proj, col := projection()

	o := testOptions(600, 400)
	o.LayerColor = proj
	with := LayoutLinear(rec, "", FullView(len(rec.Sequence)), o)

	for i, ar := range with.Arrows {
		if ar.Color != col {
			t.Fatalf("arrow %d colour %v, want the projected %v", i, ar.Color, col)
		}
	}
	if len(with.Sites) != 1 || with.Sites[0].Color != col {
		t.Fatalf("linear site mark colour %v, want the projected %v", with.Sites[0].Color, col)
	}

	// Without the projection the record colours are kept.
	without := LayoutLinear(rec, "", FullView(len(rec.Sequence)), testOptions(600, 400))
	recColor := map[string]color.RGBA{}
	for _, f := range rec.Features {
		recColor[f.ID] = f.Color
	}
	for _, ar := range without.Arrows {
		if ar.Color != recColor[ar.FeatureID] {
			t.Fatalf("arrow %s colour %v, want the record colour %v", ar.FeatureID, ar.Color, recColor[ar.FeatureID])
		}
	}
}

func TestLayerColorProjectionDetailBands(t *testing.T) {
	rec := layerColorFixture()
	proj, col := projection()

	rows := []DetailBandRow{{Start: 0, End: len(rec.Sequence)}}
	o := DetailBandsOptions{Gutter: 8, ColW: 0.5, BandLaneH: 14, LayerColor: proj}
	LayoutDetailBands(rec, rows, o)
	if len(rows[0].Bands) != 2 {
		t.Fatalf("bands %d, want one per non-site feature", len(rows[0].Bands))
	}
	for i, b := range rows[0].Bands {
		if b.Color != col {
			t.Fatalf("band %d colour %v, want the projected %v", i, b.Color, col)
		}
	}
	if len(rows[0].Sites) != 1 || rows[0].Sites[0].Color != col {
		t.Fatalf("detail site mark colour %v, want the projected %v", rows[0].Sites[0].Color, col)
	}

	// Without the projection the record colours are kept.
	o2 := DetailBandsOptions{Gutter: 8, ColW: 0.5, BandLaneH: 14}
	rows2 := []DetailBandRow{{Start: 0, End: len(rec.Sequence)}}
	LayoutDetailBands(rec, rows2, o2)
	recColor := map[string]color.RGBA{}
	for _, f := range rec.Features {
		recColor[f.ID] = f.Color
	}
	for _, b := range rows2[0].Bands {
		if b.Color != recColor[b.FeatureID] {
			t.Fatalf("band %s colour %v, want the record colour %v", b.FeatureID, b.Color, recColor[b.FeatureID])
		}
	}
}

// TestLayerColorProjectionRespectsHidden checks the interaction with the
// layer visibility: a hidden feature stays absent with or without the
// projection — recolouring never resurrects a hidden layer.
func TestLayerColorProjectionRespectsHidden(t *testing.T) {
	rec := layerColorFixture()
	proj, _ := projection()
	o := testOptions(600, 600)
	o.LayerColor = proj
	o.Hidden = map[string]bool{"cds1": true}
	l := LayoutCircular(rec, "", o)
	for _, a := range l.Arcs {
		if a.FeatureID == "cds1" {
			t.Fatal("a hidden feature must not produce an arc, projection or not")
		}
	}
}
