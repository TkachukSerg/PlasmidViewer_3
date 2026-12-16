package mapgeom

// The site-layer tests (spec §6, sites from the file) verify the separate
// display layer of explicitly already-annotated GenBank site features: the
// marks live on a dedicated track/row/lane shared by paint and hit testing,
// they never enter the generic lanes, the generic geometry stays stable when
// the layer is hidden, a join across the ring origin yields one mark per
// part, the linear marks clip to the visible window, and records without
// explicit site types carry no site layer at all. The fixtures use neutral
// fake UI coordinates only — no sequence scanning or biological inference.

import (
	"image/color"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// siteRecord is a small record with explicit site features and generic
// features: three site features (misc_binding, protein_bind with a join
// across the ring origin, and an upper-case key to pin the
// case-insensitive match) plus one CDS and one regulatory feature that must
// stay generic annotations.
func siteRecord() *dnadata.Record {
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

// siteMarksOf lists the site marks of one feature.
func siteMarksOf(l *CircularLayout, id string) []SiteMark {
	var out []SiteMark
	for _, m := range l.Sites {
		if m.FeatureID == id {
			out = append(out, m)
		}
	}
	return out
}

func TestSiteMarksRingDedicatedTrackAndHits(t *testing.T) {
	rec := siteRecord()
	l := LayoutCircular(rec, "", testOptions(800, 600))

	// One mark per visible interval part: site2 crosses the origin, so a
	// join yields two marks — both parts stay hit targets of the whole
	// feature.
	if got := len(siteMarksOf(l, "site1")); got != 1 {
		t.Fatalf("site1 marks: %d, want 1", got)
	}
	if got := len(siteMarksOf(l, "site2")); got != 2 {
		t.Fatalf("site2 (join across the origin) marks: %d, want 2", got)
	}
	if got := len(siteMarksOf(l, "site3")); got != 1 {
		t.Fatalf("site3 (upper-case key) marks: %d, want 1", got)
	}
	// Site features never enter the generic lanes.
	for _, id := range []string{"site1", "site2", "site3"} {
		if arcs := arcByID(l, id); len(arcs) != 0 {
			t.Fatalf("site feature %s must have no generic arcs, got %d", id, len(arcs))
		}
	}
	if len(arcByID(l, "cds1")) == 0 || len(arcByID(l, "reg1")) == 0 {
		t.Fatal("generic features must keep their arcs")
	}

	// The site track sits outside every generic track: every mark radius is
	// beyond the outermost arc radius.
	maxArcR1 := 0.0
	for _, a := range l.Arcs {
		if a.R1 > maxArcR1 {
			maxArcR1 = a.R1
		}
	}
	for _, m := range l.Sites {
		_, r := PolarOf(l.Center, Point{X: m.X, Y: m.Y})
		if r <= maxArcR1 {
			t.Fatalf("site mark of %s at radius %v is inside the generic tracks (max %v)",
				m.FeatureID, r, maxArcR1)
		}
	}

	// Paint and hit share the diamond: the mark centre hits the whole
	// feature, a point just outside the diamond misses it.
	m := siteMarksOf(l, "site1")[0]
	if id, ok := HitCircular(l, Point{X: m.X, Y: m.Y}); !ok || id != "site1" {
		t.Fatalf("site mark centre hit: (%s,%v)", id, ok)
	}
	// Every part of the join selects the whole feature.
	for _, jm := range siteMarksOf(l, "site2") {
		if id, ok := HitCircular(l, Point{X: jm.X, Y: jm.Y}); !ok || id != "site2" {
			t.Fatalf("site2 join part hit: (%s,%v)", id, ok)
		}
	}
	out := Point{X: m.X + m.R + 3, Y: m.Y}
	if id, ok := HitCircular(l, out); ok && id == "site1" {
		t.Fatal("a point outside the diamond must not hit the site mark")
	}

	// Hiding the site layer removes every mark; the generic geometry stays
	// exactly where it was (the track is reserved for the record, not for
	// the visibility state).
	opts := testOptions(800, 600)
	opts.Hidden = map[string]bool{"site1": true, "site2": true, "site3": true}
	h := LayoutCircular(rec, "", opts)
	if len(h.Sites) != 0 {
		t.Fatalf("hidden site layer must emit no marks, got %d", len(h.Sites))
	}
	if h.AxisRadius != l.AxisRadius {
		t.Fatalf("hiding the site layer moved the ring: axis radius %v -> %v", l.AxisRadius, h.AxisRadius)
	}
	for _, id := range []string{"cds1", "reg1"} {
		ba, ha := arcByID(l, id)[0], arcByID(h, id)[0]
		if ba.Lane != ha.Lane || ba.R0 != ha.R0 || ba.R1 != ha.R1 {
			t.Fatalf("%s moved when the site layer was hidden: lane %d->%d, radii (%v,%v)->(%v,%v)",
				id, ba.Lane, ha.Lane, ba.R0, ba.R1, ha.R0, ha.R1)
		}
	}
	if id, ok := HitCircular(h, Point{X: m.X, Y: m.Y}); ok && id == "site1" {
		t.Fatal("a hidden site mark must not hit")
	}
}

func TestSiteMarksLinearClippedToView(t *testing.T) {
	rec := siteRecord()
	full := FullView(rec.Length())
	base := LayoutLinear(rec, "", full, testOptions(1000, 400))
	if len(base.Sites) != 4 {
		t.Fatalf("full-view site marks: %d, want 4", len(base.Sites))
	}
	// The site row sits below the generic tracks and above the axis.
	var maxArrowY1 float64
	for _, a := range base.Arrows {
		if a.Y1 > maxArrowY1 {
			maxArrowY1 = a.Y1
		}
	}
	for _, m := range base.Sites {
		if m.Y <= maxArrowY1 {
			t.Fatalf("site mark at y %v is inside the generic tracks (max %v)", m.Y, maxArrowY1)
		}
		if m.Y >= base.AxisY {
			t.Fatalf("site mark at y %v is below the axis %v", m.Y, base.AxisY)
		}
	}

	// A zoomed window clips the marks: only the part inside the window is
	// drawn, at its clipped centre.
	view := View{Start: 2100, End: 2600}
	z := LayoutLinear(rec, "", view, testOptions(1000, 400))
	if len(z.Sites) != 1 || z.Sites[0].FeatureID != "site3" {
		t.Fatalf("zoomed window must show only site3, got %d marks", len(z.Sites))
	}
	if got, want := z.Sites[0].Part, (dnadata.Interval{Start: 2200, End: 2500}); got != want {
		t.Fatalf("zoomed mark part %v, want %v", got, want)
	}
	// A part crossing the window edge is clipped, never dropped.
	edge := LayoutLinear(rec, "", View{Start: 4900, End: 5000}, testOptions(1000, 400))
	if len(edge.Sites) != 1 {
		t.Fatalf("edge window must show the clipped site2 part, got %d marks", len(edge.Sites))
	}
	if got, want := edge.Sites[0].Part, (dnadata.Interval{Start: 4900, End: 5000}); got != want {
		t.Fatalf("edge mark part %v, want %v", got, want)
	}
	// Paint and hit share the diamond.
	m := z.Sites[0]
	if id, ok := HitLinear(z, Point{X: m.X, Y: m.Y}); !ok || id != "site3" {
		t.Fatalf("site mark centre hit: (%s,%v)", id, ok)
	}

	// Hiding the site layer removes the marks without moving the tracks or
	// the axis.
	opts := testOptions(1000, 400)
	opts.Hidden = map[string]bool{"site1": true, "site2": true, "site3": true}
	h := LayoutLinear(rec, "", full, opts)
	if len(h.Sites) != 0 {
		t.Fatalf("hidden site layer must emit no marks, got %d", len(h.Sites))
	}
	if h.AxisY != base.AxisY {
		t.Fatalf("hiding the site layer moved the axis: %v -> %v", base.AxisY, h.AxisY)
	}
	if id, ok := HitLinear(h, Point{X: m.X, Y: m.Y}); ok && id == "site3" {
		t.Fatal("a hidden site mark must not hit")
	}
}

func TestSiteMarksDetailDedicatedLane(t *testing.T) {
	rec := siteRecord()
	opts := DetailBandsOptions{Gutter: 0, ColW: 0.2, BandLaneH: 10}
	rows := []DetailBandRow{{Start: 0, End: 5000, Y: 0}}
	used := LayoutDetailBands(rec, rows, opts)

	// The generic features occupy one lane; the site lane sits below it, so
	// the returned count includes the site lane.
	if used != 2 {
		t.Fatalf("detail lanes used: %d, want 2 (generic + site)", used)
	}
	if len(rows[0].Sites) != 4 {
		t.Fatalf("detail site marks: %d, want 4", len(rows[0].Sites))
	}
	drawnH := opts.BandLaneH - 1
	wantY := 1*opts.BandLaneH + float64(drawnH)/2
	for _, m := range rows[0].Sites {
		if m.Y != wantY {
			t.Fatalf("site mark of %s at y %v, want the site lane %v", m.FeatureID, m.Y, wantY)
		}
	}
	// Site features emit no generic bands.
	for _, b := range rows[0].Bands {
		switch b.FeatureID {
		case "site1", "site2", "site3":
			t.Fatalf("site feature %s must emit no generic band", b.FeatureID)
		}
	}
	// Paint and hit share the diamond; the mark centre selects the whole
	// feature.
	m := rows[0].Sites[0]
	if id, ok := HitDetailBands(rows, Point{X: m.X, Y: m.Y}); !ok || id != m.FeatureID {
		t.Fatalf("site mark centre hit: (%s,%v)", id, ok)
	}

	// Hiding the site layer removes the marks; the site lane stays reserved
	// for the record, exactly like the ring track and the linear row, so
	// the generic bands never move (hidden ≠ absent).
	opts.Hidden = map[string]bool{"site1": true, "site2": true, "site3": true}
	rows2 := []DetailBandRow{{Start: 0, End: 5000, Y: 0}}
	used2 := LayoutDetailBands(rec, rows2, opts)
	if used2 != used {
		t.Fatalf("hidden site layer must keep the reserved lane count %d, got %d", used, used2)
	}
	if len(rows2[0].Sites) != 0 {
		t.Fatalf("hidden site layer must emit no marks, got %d", len(rows2[0].Sites))
	}
	var cdsOK bool
	for _, b := range rows2[0].Bands {
		if b.FeatureID == "cds1" {
			cdsOK = true
		}
	}
	if !cdsOK {
		t.Fatal("the generic bands must survive the hidden site layer")
	}
}

func TestNoSiteFeaturesNoSiteLayer(t *testing.T) {
	// The demo record and the layer fixture carry no explicit site types:
	// no view may invent a site layer for them.
	for _, rec := range []*dnadata.Record{demo.Record(), layerRecord()} {
		l := LayoutCircular(rec, "", testOptions(800, 600))
		if len(l.Sites) != 0 {
			t.Fatalf("%s: ring invented %d site marks", rec.Name, len(l.Sites))
		}
		lin := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
		if len(lin.Sites) != 0 {
			t.Fatalf("%s: linear invented %d site marks", rec.Name, len(lin.Sites))
		}
		rows := []DetailBandRow{{Start: 0, End: rec.Length(), Y: 0}}
		LayoutDetailBands(rec, rows, DetailBandsOptions{Gutter: 0, ColW: 0.2, BandLaneH: 10})
		for ri := range rows {
			if len(rows[ri].Sites) != 0 {
				t.Fatalf("%s: details invented %d site marks", rec.Name, len(rows[ri].Sites))
			}
		}
	}
}
