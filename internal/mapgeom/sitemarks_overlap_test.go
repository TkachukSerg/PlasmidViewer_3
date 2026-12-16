package mapgeom

// The overlapping site-mark tests (spec §6) verify the candidate sets
// behind the deterministic pick cycling (ui.siteCycle): coincident marks of
// distinct IDs stay discoverable and every one of them pickable, a
// composite feature counts once per overlap target, hit priority stays
// natural for distinct centers, the selection halo stays decorative, and
// ordinary callout labels never duplicate site IDs. The fixtures use
// neutral fake UI coordinates only.

import (
	"image/color"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// overlapRecord carries two site features at identical coordinates
// (siteA, siteB — one shared pick point), one far-away control (siteC) and
// one generic CDS that must not participate in the overlap.
func overlapRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Сайты-перекрывания",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "siteA", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0x14, G: 0xA0, B: 0xDC, A: 255}},
			{ID: "siteB", Name: "Сайт Б", Type: "protein_bind", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0xA0, G: 0x14, B: 0xDC, A: 255}},
			{ID: "siteC", Name: "Сайт В", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 3000, End: 3300}},
				Color:     color.RGBA{R: 0x14, G: 0xC8, B: 0x78, A: 255}},
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 0xBE, G: 0x1E, B: 0x1E, A: 255}},
		},
	}
}

// markOf returns the first mark of the given feature, or the zero mark.
func markOf(marks []SiteMark, id string) SiteMark {
	for _, m := range marks {
		if m.FeatureID == id {
			return m
		}
	}
	return SiteMark{}
}

func TestSiteMarkCandidatesDedupAndOrder(t *testing.T) {
	p := Point{X: 100, Y: 100}
	marks := []SiteMark{
		{FeatureID: "a", X: 100, Y: 100, R: SiteMarkR},
		{FeatureID: "b", X: 100, Y: 100, R: SiteMarkR},
		{FeatureID: "a", X: 102, Y: 100, R: SiteMarkR}, // second visible part of "a"
		{FeatureID: "c", X: 400, Y: 100, R: SiteMarkR}, // outside the pick point
	}
	got := SiteMarkCandidates(marks, p)
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("candidates = %v, want [a b] in mark order, deduplicated by feature", got)
	}
	if got := SiteMarkCandidates(marks, Point{X: 10, Y: 10}); got != nil {
		t.Fatalf("a point inside no mark must give nil candidates, got %v", got)
	}
}

func TestCoincidentSiteMarksAllViews(t *testing.T) {
	rec := overlapRecord()

	// Ring: siteA and siteB share one mark center; both stay pickable as a
	// deterministic candidate set in record order, and the first hit is
	// that same order.
	rl := LayoutCircular(rec, "", testOptions(800, 600))
	if len(rl.Sites) != 3 {
		t.Fatalf("ring site marks: %d, want 3", len(rl.Sites))
	}
	a, b := markOf(rl.Sites, "siteA"), markOf(rl.Sites, "siteB")
	if a.X != b.X || a.Y != b.Y {
		t.Fatalf("coincident site marks must share the mark center: %v vs %v", a, b)
	}
	cands := SiteMarkCandidates(rl.Sites, Point{X: a.X, Y: a.Y})
	if len(cands) != 2 || cands[0] != "siteA" || cands[1] != "siteB" {
		t.Fatalf("ring candidates at the shared center = %v, want [siteA siteB]", cands)
	}
	if id, ok := HitCircular(rl, Point{X: a.X, Y: a.Y}); !ok || id != "siteA" {
		t.Fatalf("ring first hit at the shared center: (%s,%v), want siteA", id, ok)
	}
	// Distinct centers keep natural priority: siteC's own center carries
	// only siteC.
	sc := markOf(rl.Sites, "siteC")
	if c := SiteMarkCandidates(rl.Sites, Point{X: sc.X, Y: sc.Y}); len(c) != 1 || c[0] != "siteC" {
		t.Fatalf("distinct-center candidates = %v, want [siteC]", c)
	}
	// The selection halo is decorative: a point inside the halo diamond but
	// outside the shared hit diamond must not hit a site mark.
	halo := Point{X: a.X + a.R + 1.3, Y: a.Y}
	if id, ok := HitCircular(rl, halo); ok && (id == "siteA" || id == "siteB") {
		t.Fatalf("the decorative halo must stay non-interactive, hit %q", id)
	}

	// Linear: the same contract in the site row.
	ll := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	la, lb := markOf(ll.Sites, "siteA"), markOf(ll.Sites, "siteB")
	if la.X != lb.X || la.Y != lb.Y {
		t.Fatalf("linear coincident marks must share the mark center: %v vs %v", la, lb)
	}
	if c := SiteMarkCandidates(ll.Sites, Point{X: la.X, Y: la.Y}); len(c) != 2 || c[0] != "siteA" || c[1] != "siteB" {
		t.Fatalf("linear candidates at the shared center = %v, want [siteA siteB]", c)
	}
	if id, ok := HitLinear(ll, Point{X: la.X, Y: la.Y}); !ok || id != "siteA" {
		t.Fatalf("linear first hit at the shared center: (%s,%v), want siteA", id, ok)
	}

	// Details: the same contract in the dedicated site lane.
	rows := []DetailBandRow{{Start: 0, End: 5000, Y: 0}}
	LayoutDetailBands(rec, rows, DetailBandsOptions{Gutter: 0, ColW: 0.2, BandLaneH: 10})
	da := markOf(rows[0].Sites, "siteA")
	db := markOf(rows[0].Sites, "siteB")
	if da.X != db.X || da.Y != db.Y {
		t.Fatalf("detail coincident marks must share the mark center: %v vs %v", da, db)
	}
	if c := DetailSiteCandidates(rows, Point{X: da.X, Y: da.Y}); len(c) != 2 || c[0] != "siteA" || c[1] != "siteB" {
		t.Fatalf("detail candidates at the shared center = %v, want [siteA siteB]", c)
	}
	if id, ok := HitDetailBands(rows, Point{X: da.X, Y: da.Y}); !ok || id != "siteA" {
		t.Fatalf("detail first hit at the shared center: (%s,%v), want siteA", id, ok)
	}
}

func TestDetailSiteCandidatesBandPriority(t *testing.T) {
	// A point over a generic band keeps the band as the pick target even
	// when a site mark also contains it: no cycling between a band and a
	// mark, exactly like HitDetailBands.
	rows := []DetailBandRow{{
		Bands: []DetailBand{{FeatureID: "cds1", X0: 0, X1: 200, Y0: 0, Y1: 9}},
		Sites: []SiteMark{{FeatureID: "siteA", X: 100, Y: 5, R: SiteMarkR}},
	}}
	if got := DetailSiteCandidates(rows, Point{X: 100, Y: 5}); got != nil {
		t.Fatalf("band-priority candidates = %v, want nil", got)
	}
	// Without a band the marks deduplicate by feature, in row order.
	rows2 := []DetailBandRow{{
		Sites: []SiteMark{
			{FeatureID: "siteA", X: 100, Y: 5, R: SiteMarkR},
			{FeatureID: "siteA", X: 102, Y: 5, R: SiteMarkR},
			{FeatureID: "siteB", X: 100, Y: 5, R: SiteMarkR},
		},
	}}
	got := DetailSiteCandidates(rows2, Point{X: 100, Y: 5})
	if len(got) != 2 || got[0] != "siteA" || got[1] != "siteB" {
		t.Fatalf("detail candidates = %v, want [siteA siteB] deduplicated in row order", got)
	}
}

func TestSiteFeaturesGetNoCalloutLabels(t *testing.T) {
	// buildLabels derives its candidates from the generic geometry only —
	// the arcs on the ring and the arrows on the line — and site features
	// have neither, so ordinary callout labels never name a site ID: the
	// site layer is discovered through the marks and the tooltip, not
	// duplicated into generic labels.
	rec := siteRecord()
	rl := LayoutCircular(rec, "", testOptions(800, 600))
	if len(rl.Labels) == 0 {
		t.Fatal("the ring must still label generic features")
	}
	for _, lab := range rl.Labels {
		switch lab.FeatureID {
		case "site1", "site2", "site3":
			t.Fatalf("ring callout labels must not duplicate site ID %q", lab.FeatureID)
		}
	}
	ll := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	if len(ll.Labels) == 0 {
		t.Fatal("the linear map must still label generic features")
	}
	for _, lab := range ll.Labels {
		switch lab.FeatureID {
		case "site1", "site2", "site3":
			t.Fatalf("linear labels must not duplicate site ID %q", lab.FeatureID)
		}
	}
}
