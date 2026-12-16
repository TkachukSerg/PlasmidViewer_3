package mapgeom

// The restriction-layer geometry tests (spec §8) pin the two contracts of
// the dedicated track/row/lane: it is reserved by the layer availability
// (Options.Restriction non-nil), never by the visibility state, so
// toggling enzymes moves nothing else; and it is hover-only — the marks
// and bands paint on their own surface while the feature hit tests keep
// selecting features exactly as before.

import (
	"image/color"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// restrictionColorOf is the deterministic display colour of the test
// occurrences; it belongs to no record surface.
var restrictionColorOf = color.RGBA{R: 229, G: 57, B: 53, A: 255}

// restrictionSites returns the placement input of one EcoRI-shaped site.
func restrictionSites() []RestrictionSite {
	return []RestrictionSite{{
		Enzyme:  "EcoRI",
		Color:   restrictionColorOf,
		Parts:   []dnadata.Interval{{Start: 100, End: 106}},
		Reverse: false,
	}}
}

// arcSig is the comparable geometry signature of one ring arc: the fields
// that define where it paints, without the arrow-head polygon (a slice,
// therefore not comparable and identical for the same arc anyway).
type arcSig struct {
	featureID                    string
	lane                         int
	part                         dnadata.Interval
	startAngle, endAngle         float64
	bodyStartAngle, bodyEndAngle float64
	r0, r1                       float64
	color                        color.RGBA
	dir                          dnadata.Direction
	selected                     bool
}

// arcSignature lists the signatures of the ring arcs in layout order, for
// comparing two layouts feature by feature.
func arcSignature(l *CircularLayout) []arcSig {
	out := make([]arcSig, 0, len(l.Arcs))
	for _, a := range l.Arcs {
		out = append(out, arcSig{
			featureID: a.FeatureID, lane: a.Lane, part: a.Part,
			startAngle: a.StartAngle, endAngle: a.EndAngle,
			bodyStartAngle: a.BodyStartAngle, bodyEndAngle: a.BodyEndAngle,
			r0: a.R0, r1: a.R1, color: a.Color, dir: a.Direction, selected: a.Selected,
		})
	}
	return out
}

// TestRestrictionRingTrackReservedByAvailability pins the ring contract:
// with a nil Restriction the ring keeps its usual geometry; a non-nil slice
// — even an empty one — reserves the dedicated track without moving the
// generic lanes; placed occurrences paint diamonds on that track and the
// feature hit tests never select them.
func TestRestrictionRingTrackReservedByAvailability(t *testing.T) {
	rec := layerRecord()
	base := LayoutCircular(rec, "", testOptions(800, 600))
	empty := testOptions(800, 600)
	empty.Restriction = []RestrictionSite{}
	res := LayoutCircular(rec, "", empty)
	// Reserving the track shrinks the ring exactly like the site track
	// does for a record with site features: the lane structure and the
	// angles stay, only the radii make room for the reserved track.
	if len(base.Arcs) != len(res.Arcs) {
		t.Fatal("reserving the restriction track changed the arc count")
	}
	for i := range base.Arcs {
		if base.Arcs[i].Lane != res.Arcs[i].Lane ||
			base.Arcs[i].StartAngle != res.Arcs[i].StartAngle ||
			base.Arcs[i].EndAngle != res.Arcs[i].EndAngle {
			t.Fatalf("arc %d lane or angles moved after reserving the restriction track", i)
		}
	}
	if len(res.Restrictions) != 0 || len(res.RestrictionLabels) != 0 {
		t.Fatalf("empty restriction slice placed %d marks", len(res.Restrictions))
	}

	opts := testOptions(800, 600)
	opts.Restriction = restrictionSites()
	lay := LayoutCircular(rec, "", opts)
	if len(lay.Restrictions) != 1 {
		t.Fatalf("%d restriction marks: want 1", len(lay.Restrictions))
	}
	// The invariance that matters for the toggles: placing occurrences on
	// the reserved track moves nothing else at all.
	if !sameArcs(arcSignature(res), arcSignature(lay)) {
		t.Fatal("placing restriction marks moved the generic arcs")
	}
	m := lay.Restrictions[0]
	if m.R != SiteMarkR {
		t.Fatalf("mark radius %v: the layer shares the fixed site-mark size", m.R)
	}
	if got := RestrictionMarkAt(lay.Restrictions, Point{X: m.X, Y: m.Y}); got == nil {
		t.Fatal("the mark must hit at its centre")
	}
	if got := RestrictionMarkAt(lay.Restrictions, Point{X: m.X + 50, Y: m.Y + 50}); got != nil {
		t.Fatal("the mark must not hit far away")
	}
	// Hover-only: the feature hit test ignores the restriction track.
	if id, ok := HitCircular(lay, Point{X: m.X, Y: m.Y}); ok {
		t.Fatalf("restriction mark selected feature %q: the layer must stay hover-only", id)
	}
}

// TestRestrictionLinearRowReservedByAvailability pins the linear contract:
// the row between the site row and the axis is reserved by the layer
// availability, the arrows keep their lanes, and placed marks hit through
// RestrictionMarkAt only.
func TestRestrictionLinearRowReservedByAvailability(t *testing.T) {
	rec := layerRecord()
	view := FullView(rec.Length())
	base := LayoutLinear(rec, "", view, testOptions(800, 600))
	empty := testOptions(800, 600)
	empty.Restriction = []RestrictionSite{}
	res := LayoutLinear(rec, "", view, empty)
	// Reserving the row makes the whole block taller (the axis sits below
	// it), but the generic tracks keep their lanes: only the block placement
	// moves, never the annotation geometry inside it.
	if len(res.Arrows) != len(base.Arrows) {
		t.Fatal("reserving the restriction row moved the generic arrows")
	}
	for i := range base.Arrows {
		if base.Arrows[i].Y0-base.Plot.Y0 != res.Arrows[i].Y0-res.Plot.Y0 ||
			base.Arrows[i].X0 != res.Arrows[i].X0 || base.Arrows[i].X1 != res.Arrows[i].X1 {
			t.Fatalf("arrow %d moved inside the plot after reserving the restriction row", i)
		}
	}
	if len(res.Restrictions) != 0 {
		t.Fatalf("empty restriction slice placed %d marks", len(res.Restrictions))
	}

	opts := testOptions(800, 600)
	opts.Restriction = restrictionSites()
	lay := LayoutLinear(rec, "", view, opts)
	if len(lay.Arrows) != len(res.Arrows) || lay.AxisY != res.AxisY {
		t.Fatal("placing restriction marks moved the generic tracks or the axis")
	}
	if len(lay.Restrictions) != 1 {
		t.Fatalf("%d restriction marks: want 1", len(lay.Restrictions))
	}
	m := lay.Restrictions[0]
	if got := RestrictionMarkAt(lay.Restrictions, Point{X: m.X, Y: m.Y}); got == nil {
		t.Fatal("the mark must hit at its centre")
	}
	if id, ok := HitLinear(lay, Point{X: m.X, Y: m.Y}); ok {
		t.Fatalf("restriction mark selected feature %q: the layer must stay hover-only", id)
	}
}

// TestRestrictionDetailBandsLane pins the details contract: the band lane
// below the site lane is reserved by the layer availability, the occurrence
// band covers the matched span inside its row and hits through
// DetailRestrictionAt, while HitDetailBands keeps selecting features only.
func TestRestrictionDetailBandsLane(t *testing.T) {
	rec := layerRecord()
	rows := []DetailBandRow{{Start: 0, End: 2000, Y: 0}, {Start: 2000, End: 4000, Y: 100}}
	base := LayoutDetailBands(rec, rows, detailBandsOptions())
	if base < 2 {
		t.Fatalf("%d lanes for the fixture: want the overlapping generic lanes", base)
	}

	opts := detailBandsOptions()
	opts.Restriction = restrictionSites()
	lay := LayoutDetailBands(rec, rows, opts)
	if lay != base+1 {
		t.Fatalf("%d lanes with the restriction layer: want the %d generic lanes plus one", lay, base)
	}
	var found *RestrictionBand
	for ri := range rows {
		for bi := range rows[ri].Restrictions {
			b := &rows[ri].Restrictions[bi]
			if b.Enzyme != "EcoRI" {
				t.Fatalf("band enzyme %q", b.Enzyme)
			}
			if b.X0 < 0 || b.X1 > 2*1e6 {
				t.Fatalf("band bounds out of the panel: %+v", b)
			}
			if got := DetailRestrictionAt(rows, Point{X: (b.X0 + b.X1) / 2, Y: (b.Y0 + b.Y1) / 2}); got == nil {
				t.Fatal("the band must hit at its centre")
			}
			found = b
		}
	}
	if found == nil {
		t.Fatal("the occurrence band is missing")
	}
	if id, ok := HitDetailBands(rows, Point{X: (found.X0 + found.X1) / 2, Y: (found.Y0 + found.Y1) / 2}); ok {
		t.Fatalf("restriction band selected feature %q: the layer must stay hover-only", id)
	}
	// A nil Restriction reserves no lane and places no bands.
	nilOpts := detailBandsOptions()
	nilRows := []DetailBandRow{{Start: 0, End: 2000, Y: 0}}
	if n := LayoutDetailBands(rec, nilRows, nilOpts); n > 2 {
		t.Fatalf("nil restriction changed the lane count to %d", n)
	}
	for ri := range nilRows {
		if len(nilRows[ri].Restrictions) != 0 {
			t.Fatal("nil restriction placed bands")
		}
	}
}

// TestRestrictionMarksCarryEveryPart pins the tooltip contract of the
// placement geometry: every mark and band placed from one site carries the
// whole occurrence's parts, unclipped, so a match wrapping the origin reads
// both intervals from either of its marks, and two occurrences of one
// enzyme each keep their own parts apart.
func TestRestrictionMarksCarryEveryPart(t *testing.T) {
	rec := layerRecord() // 5000 bp circular
	wrap := RestrictionSite{
		Enzyme: "NotI", Color: restrictionColorOf, Reverse: true,
		Parts: []dnadata.Interval{{Start: 4996, End: 5000}, {Start: 0, End: 2}},
	}
	plain := RestrictionSite{
		Enzyme: "NotI", Color: restrictionColorOf,
		Parts: []dnadata.Interval{{Start: 1000, End: 1008}},
	}
	sameParts := func(got, want []dnadata.Interval) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	checkMark := func(where string, m RestrictionMark) {
		switch m.Part.Start {
		case 4996, 0:
			if !sameParts(m.Parts, wrap.Parts) {
				t.Errorf("%s mark of part %d carries %+v, want the wrap's parts %+v",
					where, m.Part.Start, m.Parts, wrap.Parts)
			}
		case 1000:
			if !sameParts(m.Parts, plain.Parts) {
				t.Errorf("%s mark of the plain site carries %+v, want %+v",
					where, m.Parts, plain.Parts)
			}
		default:
			t.Errorf("%s: unexpected mark part %+v", where, m.Part)
		}
	}

	// Ring: one mark per part, every mark carrying the whole occurrence.
	ringOpts := testOptions(800, 600)
	ringOpts.Restriction = []RestrictionSite{wrap, plain}
	ring := LayoutCircular(rec, "", ringOpts)
	if len(ring.Restrictions) != 3 {
		t.Fatalf("%d ring marks: want 3 (two parts of the wrap plus the plain site)", len(ring.Restrictions))
	}
	for _, m := range ring.Restrictions {
		checkMark("ring", m)
	}

	// Linear overview at the full window: the same propagation, with the
	// mark's drawn Part unclipped as well.
	linOpts := testOptions(800, 600)
	linOpts.Restriction = []RestrictionSite{wrap, plain}
	lin := LayoutLinear(rec, "", FullView(rec.Length()), linOpts)
	if len(lin.Restrictions) != 3 {
		t.Fatalf("%d linear marks: want 3", len(lin.Restrictions))
	}
	for _, m := range lin.Restrictions {
		checkMark("linear", m)
	}

	// Details: the wrap's two parts land in different rows, and each band
	// carries the whole occurrence for the tooltip.
	rows := []DetailBandRow{{Start: 0, End: 2000, Y: 0}, {Start: 2000, End: 4000, Y: 100}, {Start: 4000, End: 5000, Y: 200}}
	opts := detailBandsOptions()
	opts.Restriction = []RestrictionSite{wrap, plain}
	LayoutDetailBands(rec, rows, opts)
	var count int
	for ri := range rows {
		for _, b := range rows[ri].Restrictions {
			count++
			if b.Part.Start == 1000 {
				if !sameParts(b.Parts, plain.Parts) {
					t.Errorf("detail band of the plain site carries %+v, want %+v", b.Parts, plain.Parts)
				}
				continue
			}
			if !sameParts(b.Parts, wrap.Parts) {
				t.Errorf("detail band of part %d carries %+v, want the wrap's parts %+v", b.Part.Start, b.Parts, wrap.Parts)
			}
		}
	}
	if count != 3 {
		t.Fatalf("%d detail bands: want 3 (two parts of the wrap plus the plain site)", count)
	}
}

// sameArcs compares two arc signatures element by element.
func sameArcs(a, b []arcSig) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
