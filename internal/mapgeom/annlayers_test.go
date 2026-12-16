package mapgeom

import (
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// The annotation-layer tests (spec §6, first slice) verify that Options.Hidden
// filters a group out of every layout artifact at once — arcs, arrows, bands
// and labels disappear together with their hit targets — while the lanes of
// the visible features stay exactly where they were, so toggling a layer
// never shifts the remaining geometry.

// layerRecord is a small typed record: two CDS features (overlapping, to
// exercise lane assignment) and one gene.
func layerRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Слои",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "cds1", Name: "CDS один", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}}},
			{ID: "cds2", Name: "CDS два", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 900, End: 2000}}},
			{ID: "gene1", Name: "Ген", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2500, End: 3500}}},
		},
	}
}

// arrowByID lists the linear arrows of one feature.
func arrowByID(l *LinearLayout, id string) []Arrow {
	var out []Arrow
	for _, a := range l.Arrows {
		if a.FeatureID == id {
			out = append(out, a)
		}
	}
	return out
}

func TestHiddenGroupGoneFromCircularLayoutAndHits(t *testing.T) {
	rec := layerRecord()
	base := LayoutCircular(rec, "", testOptions(800, 600))
	if len(arcByID(base, "cds1")) == 0 || len(arcByID(base, "gene1")) == 0 {
		t.Fatal("baseline ring layout must draw both groups")
	}

	opts := testOptions(800, 600)
	opts.Hidden = map[string]bool{"cds1": true, "cds2": true}
	h := LayoutCircular(rec, "", opts)
	for _, id := range []string{"cds1", "cds2"} {
		if arcs := arcByID(h, id); len(arcs) != 0 {
			t.Fatalf("hidden group %s must have no arcs, got %d", id, len(arcs))
		}
		for _, lb := range h.Labels {
			if lb.FeatureID == id {
				t.Fatalf("hidden group %s must have no labels", id)
			}
		}
	}
	if len(arcByID(h, "gene1")) == 0 {
		t.Fatal("the visible group must keep its arcs")
	}

	// The old cds1 hit target is gone; the visible feature still hits.
	p := pointInArc(base, arcByID(base, "cds1")[0])
	if got, ok := HitCircular(h, p); ok && got == "cds1" {
		t.Fatalf("hidden cds1 must not hit, got %q", got)
	}
	pg := pointInArc(h, arcByID(h, "gene1")[0])
	if got, ok := HitCircular(h, pg); !ok || got != "gene1" {
		t.Fatalf("visible gene1 must still hit, got (%s,%v)", got, ok)
	}
}

func TestHiddenGroupKeepsVisibleLanesStable(t *testing.T) {
	rec := layerRecord()
	base := LayoutCircular(rec, "", testOptions(800, 600))
	opts := testOptions(800, 600)
	opts.Hidden = map[string]bool{"cds2": true}
	h := LayoutCircular(rec, "", opts)
	for _, id := range []string{"cds1", "gene1"} {
		ba, ha := arcByID(base, id)[0], arcByID(h, id)[0]
		if ba.Lane != ha.Lane || ba.R0 != ha.R0 || ba.R1 != ha.R1 {
			t.Fatalf("%s moved when cds2 hidden: lane %d->%d, radii (%v,%v)->(%v,%v)",
				id, ba.Lane, ha.Lane, ba.R0, ba.R1, ha.R0, ha.R1)
		}
	}
}

func TestHiddenGroupGoneFromLinearLayoutAndHits(t *testing.T) {
	rec := layerRecord()
	view := FullView(rec.Length())
	base := LayoutLinear(rec, "", view, testOptions(1000, 400))
	if len(arrowByID(base, "cds1")) == 0 || len(arrowByID(base, "gene1")) == 0 {
		t.Fatal("baseline linear layout must draw both groups")
	}

	opts := testOptions(1000, 400)
	opts.Hidden = map[string]bool{"cds1": true}
	h := LayoutLinear(rec, "", view, opts)
	if arrows := arrowByID(h, "cds1"); len(arrows) != 0 {
		t.Fatalf("hidden cds1 must have no arrows, got %d", len(arrows))
	}
	for _, lb := range h.Labels {
		if lb.FeatureID == "cds1" {
			t.Fatal("hidden cds1 must have no labels")
		}
	}
	if len(arrowByID(h, "gene1")) == 0 {
		t.Fatal("the visible group must keep its arrows")
	}

	arr := arrowByID(base, "cds1")[0]
	mid := Point{X: (arr.X0 + arr.X1) / 2, Y: (arr.Y0 + arr.Y1) / 2}
	if got, ok := HitLinear(h, mid); ok && got == "cds1" {
		t.Fatalf("hidden cds1 must not hit, got %q", got)
	}
	ag := arrowByID(h, "gene1")[0]
	gm := Point{X: (ag.X0 + ag.X1) / 2, Y: (ag.Y0 + ag.Y1) / 2}
	if got, ok := HitLinear(h, gm); !ok || got != "gene1" {
		t.Fatalf("visible gene1 must still hit, got (%s,%v)", got, ok)
	}
}

func TestHiddenGroupGoneFromDetailBandsAndHits(t *testing.T) {
	rec := layerRecord()
	opts := DetailBandsOptions{Gutter: 0, ColW: 0.2, BandLaneH: 10}
	rows := []DetailBandRow{{Start: 0, End: 5000, Y: 0}}
	if n := LayoutDetailBands(rec, rows, opts); n == 0 {
		t.Fatal("baseline band layout must place bands")
	}
	var baseCDS1 *DetailBand
	for bi := range rows[0].Bands {
		if rows[0].Bands[bi].FeatureID == "cds1" {
			baseCDS1 = &rows[0].Bands[bi]
		}
	}
	if baseCDS1 == nil {
		t.Fatal("baseline layout must draw cds1")
	}

	opts.Hidden = map[string]bool{"cds1": true}
	rows2 := []DetailBandRow{{Start: 0, End: 5000, Y: 0}}
	LayoutDetailBands(rec, rows2, opts)
	for _, b := range rows2[0].Bands {
		if b.FeatureID == "cds1" {
			t.Fatal("hidden cds1 must emit no band")
		}
	}
	var geneOK bool
	for _, b := range rows2[0].Bands {
		if b.FeatureID == "gene1" {
			geneOK = true
		}
	}
	if !geneOK {
		t.Fatal("the visible group must keep its bands")
	}

	mid := Point{X: (baseCDS1.X0 + baseCDS1.X1) / 2, Y: (baseCDS1.Y0 + baseCDS1.Y1) / 2}
	if got, ok := HitDetailBands(rows2, mid); ok && got == "cds1" {
		t.Fatalf("hidden cds1 must not hit, got %q", got)
	}
}
