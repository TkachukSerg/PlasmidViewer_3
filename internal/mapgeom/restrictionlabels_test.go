package mapgeom

// The restriction-label placement tests (spec §8) pin the presentation-only
// contract of the enzyme-name labels on the ring: a label is the lowest
// priority layer around the final feature label layout — it is placed only
// at a nearby spot that stays clear of everything drawn around it, and it
// is omitted when no spot fits, while its mark and hover tooltip remain.
// The fixtures fabricate screen/interval inputs only — no sequence content,
// no motif scan, no catalog.

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// rectsOverlap reports whether two boxes overlap — the same strict test the
// placement uses: boxes that only touch do not overlap.
func rectsOverlap(a, b Rect) bool {
	return a.X0 < b.X1 && b.X0 < a.X1 && a.Y0 < b.Y1 && b.Y0 < a.Y1
}

// labelDisplacementBound is the largest distance a placed label centre may
// sit from its own mark: the stand-off of the default spot plus the
// outermost radial and tangential steps of the candidate list — no
// candidate of restrictionLabelOffsets travels farther, so an accepted
// label always stays nearby its mark.
func labelDisplacementBound(tw, th float64) float64 {
	standOff := SiteMarkR + circLabelPad + th/2
	radial := 2 * (th + circLabelPad)
	tangential := 2 * (tw/2 + SiteMarkR + circLabelPad)
	return standOff + radial + tangential
}

// assertRestrictionLabelsClear sweeps the presentation contract of every
// accepted restriction label of l: horizontal text whose box is the
// measured text box, inside the widget, and clear of everything drawn
// around it — every restriction and site diamond (conservative boxes),
// every feature label box and callout leader, and every other accepted
// restriction label.
func assertRestrictionLabelsClear(t *testing.T, l *CircularLayout) {
	t.Helper()
	for i, lab := range l.RestrictionLabels {
		tw, th := runeMeasurer{}.Measure(lab.Text)
		if lab.Angle != 0 {
			t.Fatalf("label %d (%q): restriction labels must stay horizontal, got angle %v", i, lab.Text, lab.Angle)
		}
		if want := textBox(lab.Center, tw, th, 0); lab.Box != want {
			t.Fatalf("label %d (%q): box %+v is not the text box %+v", i, lab.Text, lab.Box, want)
		}
		if lab.Box.X0 < circPad || lab.Box.X1 > l.Width-circPad ||
			lab.Box.Y0 < circPad || lab.Box.Y1 > l.Height-circPad {
			t.Fatalf("label %d (%q): box %+v leaves the widget", i, lab.Text, lab.Box)
		}
		// Diamonds of both families sharing the space: the restriction
		// marks themselves and the record's site marks.
		for _, m := range l.Restrictions {
			if rectsOverlap(lab.Box, markRect(m.X, m.Y, m.R)) {
				t.Fatalf("label %d (%q) overlaps the restriction mark at (%v,%v)", i, lab.Text, m.X, m.Y)
			}
		}
		for _, m := range l.Sites {
			if rectsOverlap(lab.Box, markRect(m.X, m.Y, m.R)) {
				t.Fatalf("label %d (%q) overlaps the site mark at (%v,%v)", i, lab.Text, m.X, m.Y)
			}
		}
		// Feature labels: rotated arc text, callouts and their leaders.
		for _, fl := range l.Labels {
			if rectsOverlap(lab.Box, fl.Box) {
				t.Fatalf("label %d (%q) overlaps feature label %q", i, lab.Text, fl.FeatureID)
			}
			if len(fl.Leader) == 2 && rectsOverlap(lab.Box, segmentBounds(fl.Leader[0], fl.Leader[1])) {
				t.Fatalf("label %d (%q) overlaps the leader of feature label %q", i, lab.Text, fl.FeatureID)
			}
		}
		// Other accepted restriction labels.
		for j := i + 1; j < len(l.RestrictionLabels); j++ {
			if rectsOverlap(lab.Box, l.RestrictionLabels[j].Box) {
				t.Fatalf("label %d (%q) overlaps label %d (%q)", i, lab.Text, j, l.RestrictionLabels[j].Text)
			}
		}
	}
}

// labelAngleRecord fabricates the ring for the angle cases: one short
// feature the ring labels with a callout at the three-o'clock position,
// one site feature for the site-track diamonds, nothing else.
func labelAngleRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Метки-углы",
		Sequence: demo.PlaceholderSequence(4000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "gene1", Name: "Фикстура", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 950, End: 1050}}},
			{ID: "site1", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2450, End: 2550}}},
		},
	}
}

// restrictionLabelSites fabricates three occurrences with wide short names
// — the measured text is far wider than the ring spacing around them.
func restrictionLabelSites() []RestrictionSite {
	return []RestrictionSite{
		{Enzyme: "EcoRI", Parts: []dnadata.Interval{{Start: 0, End: 1}}},          // top of the ring
		{Enzyme: "SbfISbfI", Parts: []dnadata.Interval{{Start: 1000, End: 1001}}}, // three o'clock
		{Enzyme: "NotINotI", Parts: []dnadata.Interval{{Start: 500, End: 501}}},   // intermediate angle
	}
}

// TestRestrictionLabelsStayNearbyAndClearAtRingAngles covers marks at the
// top, at the side and at an intermediate angle carrying wide short text:
// every mark keeps a nearby label, the label stays clear of the marks, the
// feature labels and the other labels, and the layout is deterministic.
// The same contract must hold in a turned view, where the ring and the
// callout rotate rigidly together.
func TestRestrictionLabelsStayNearbyAndClearAtRingAngles(t *testing.T) {
	rec := labelAngleRecord()
	sites := restrictionLabelSites()
	for _, viewAngle := range []float64{0, 1.1} {
		opts := testOptions(800, 600)
		opts.Restriction = sites
		opts.Angle = viewAngle
		l := LayoutCircular(rec, "", opts)
		if len(l.Restrictions) != len(sites) {
			t.Fatalf("angle %v: %d restriction marks: want %d", viewAngle, len(l.Restrictions), len(sites))
		}
		assertRestrictionLabelsClear(t, l)
		if len(l.RestrictionLabels) != len(sites) {
			t.Fatalf("angle %v: %d labels: every mark of this sparse ring keeps a nearby label, want %d",
				viewAngle, len(l.RestrictionLabels), len(sites))
		}
		for _, lab := range l.RestrictionLabels {
			tw, th := runeMeasurer{}.Measure(lab.Text)
			bound := labelDisplacementBound(tw, th)
			var near bool
			for _, m := range l.Restrictions {
				if m.Enzyme == lab.Text &&
					math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y) <= bound {
					near = true
					break
				}
			}
			if !near {
				t.Fatalf("angle %v: label %q sits farther than %v from any mark carrying its enzyme", viewAngle, lab.Text, bound)
			}
		}
		// Deterministic output: the same input lays out identically.
		again := testOptions(800, 600)
		again.Restriction = sites
		again.Angle = viewAngle
		l2 := LayoutCircular(rec, "", again)
		if !reflect.DeepEqual(l.Restrictions, l2.Restrictions) ||
			!reflect.DeepEqual(l.RestrictionLabels, l2.RestrictionLabels) {
			t.Fatalf("angle %v: the layout is not deterministic", viewAngle)
		}
	}
}

// TestRestrictionLabelsDenseRingKeepsClearAndMarksHover is the 800×600
// dense collision case: 32 occurrences 12 bases apart — far tighter than
// any label — with one cluster straddling a callout label at three
// o'clock and one quiet cluster at the far side of the ring. The dense
// cluster must drop labels rather than overlap; the quiet cluster must
// keep at least one; every mark stays hoverable whether labelled or
// dropped; the feature label layout is untouched by the pass.
func TestRestrictionLabelsDenseRingKeepsClearAndMarksHover(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Плотное кольцо",
		Sequence: demo.PlaceholderSequence(4000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			// A long feature: the ring labels it along the arc.
			{ID: "cds1", Name: "CDS длинный", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 900}}},
			// A short feature: the ring labels it with a callout at the
			// three-o'clock position, right into the dense cluster below.
			{ID: "gene1", Name: "Фикстура", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 950, End: 1050}}},
			// One site feature: the site-track diamond joins the obstacle
			// set at seven o'clock, away from both clusters.
			{ID: "site1", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 2450, End: 2550}}},
		},
	}
	// Unique enzyme names make every placed label attributable to exactly
	// one mark, so the drop behaviour can be counted per mark.
	var sites []RestrictionSite
	names := make(map[string]bool, 32)
	for i := 0; i < 16; i++ {
		name := fmt.Sprintf("Enz%02d", i)
		names[name] = true
		sites = append(sites, RestrictionSite{Enzyme: name,
			Parts: []dnadata.Interval{{Start: 940 + 12*i, End: 946 + 12*i}}})
	}
	for i := 16; i < 32; i++ {
		name := fmt.Sprintf("Enz%02d", i)
		names[name] = true
		sites = append(sites, RestrictionSite{Enzyme: name,
			Parts: []dnadata.Interval{{Start: 3000 + 12*(i-16), End: 3006 + 12*(i-16)}}})
	}
	opts := testOptions(800, 600)
	opts.Restriction = sites
	l := LayoutCircular(rec, "", opts)
	if len(l.Restrictions) != 32 {
		t.Fatalf("%d restriction marks: want 32", len(l.Restrictions))
	}
	assertRestrictionLabelsClear(t, l)

	// The feature label layout stays authoritative: the restriction label
	// pass never writes into it — with an empty layer the very same
	// feature labels come out.
	emptyOpts := testOptions(800, 600)
	emptyOpts.Restriction = []RestrictionSite{}
	empty := LayoutCircular(rec, "", emptyOpts)
	if !reflect.DeepEqual(l.Labels, empty.Labels) {
		t.Fatal("the restriction label pass changed the feature label layout")
	}

	// Every mark stays hoverable, labelled or dropped: the tooltip query
	// answers at the mark centre — in the dense cluster neighbouring marks
	// sit closer than the hover tolerance, so the documented first-match
	// rule may name a neighbour, but a mark is always returned and its
	// centre always lies within the hover tolerance of the query.
	dropped := 0
	for _, m := range l.Restrictions {
		got := RestrictionMarkAt(l.Restrictions, Point{X: m.X, Y: m.Y})
		if got == nil || math.Hypot(got.X-m.X, got.Y-m.Y) > SiteMarkR+2 {
			t.Fatalf("mark of %q does not hover at its centre", m.Enzyme)
		}
		if !labelNearMark(l, m) {
			dropped++
		}
	}
	if dropped == 0 {
		t.Fatal("the dense ring dropped no label: the fixture no longer exercises the collision path")
	}

	// At least one nearby label remains where there is room: the quiet
	// cluster keeps at least one of its enzymes close to its marks.
	quiet := 0
	for _, m := range l.Restrictions {
		if m.Part.Start >= 3000 && labelNearMark(l, m) {
			quiet++
		}
	}
	if quiet == 0 {
		t.Fatal("the quiet cluster kept no label")
	}

	// Deterministic output: the same input lays out identically.
	again := testOptions(800, 600)
	again.Restriction = sites
	l2 := LayoutCircular(rec, "", again)
	if !reflect.DeepEqual(l.Restrictions, l2.Restrictions) ||
		!reflect.DeepEqual(l.RestrictionLabels, l2.RestrictionLabels) {
		t.Fatal("the layout is not deterministic")
	}
}

// labelNearMark reports whether l carries an accepted restriction label for
// the given mark: a label of the mark's own (unique) enzyme name whose
// centre stays within the largest candidate displacement of the mark.
func labelNearMark(l *CircularLayout, m RestrictionMark) bool {
	tw, th := runeMeasurer{}.Measure(m.Enzyme)
	bound := labelDisplacementBound(tw, th)
	for _, lab := range l.RestrictionLabels {
		if lab.Text == m.Enzyme &&
			math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y) <= bound {
			return true
		}
	}
	return false
}

// oldStyleDefaultLabelBox reproduces the pre-fix label geometry: the single
// candidate just outside the mark, checked only against the widget bounds
// and the other labels of its own layer — feature labels, diamonds and
// leaders were never consulted. It exists solely to prove the regression
// fixture below still reproduces the overlap the old placement drew.
func oldStyleDefaultLabelBox(l *CircularLayout, m RestrictionMark, meas TextMeasurer) Rect {
	tw, th := meas.Measure(m.Enzyme)
	ang, markR := PolarOf(l.Center, Point{X: m.X, Y: m.Y})
	c := PointAt(l.Center, ang, markR+SiteMarkR+circLabelPad+th/2)
	return textBox(c, tw, th, 0)
}

// TestRestrictionLabelRegressionYieldsToCallout reproduces the overlap the
// placement used to make: the enzyme label was built before the feature
// labels and checked only against its own layer, so it landed on the
// callout label at three o'clock. The fixed placement must keep the same
// fixture clear: the callout label stays exactly where it was, the
// restriction label is displaced to a nearby spot or omitted, and the mark
// keeps its coordinates and its hover.
func TestRestrictionLabelRegressionYieldsToCallout(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Коллизия-фикстура",
		Sequence: demo.PlaceholderSequence(4000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			// Short feature: a callout label at three o'clock.
			{ID: "gene1", Name: "Фикстура", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 950, End: 1050}}},
			// Site feature at the very same ring position: its diamond
			// joins the obstacle set between the ring and the
			// restriction track.
			{ID: "site1", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 997, End: 1003}}},
		},
	}
	opts := testOptions(800, 600)
	opts.Restriction = []RestrictionSite{{
		Enzyme: "SbfISbfISbfI", // wide, short text
		Parts:  []dnadata.Interval{{Start: 1000, End: 1006}},
	}}
	l := LayoutCircular(rec, "", opts)
	if len(l.Restrictions) != 1 || len(l.Sites) != 1 {
		t.Fatalf("fixture: %d restriction marks and %d site marks", len(l.Restrictions), len(l.Sites))
	}
	var callout *Label
	for i := range l.Labels {
		if len(l.Labels[i].Leader) == 2 {
			callout = &l.Labels[i]
		}
	}
	if callout == nil {
		t.Fatal("the fixture must carry a callout label")
	}

	// The previous placement: the single default spot just outside the
	// mark, inside the widget and clear of the other labels of its own
	// layer — it overlaps the callout box, which is exactly the overlap
	// the old code drew.
	oldBox := oldStyleDefaultLabelBox(l, l.Restrictions[0], runeMeasurer{})
	if oldBox.X0 < circPad || oldBox.X1 > l.Width-circPad ||
		oldBox.Y0 < circPad || oldBox.Y1 > l.Height-circPad {
		t.Fatalf("regression fixture broken: the old default box %+v leaves the widget", oldBox)
	}
	if !rectsOverlap(oldBox, callout.Box) {
		t.Fatalf("the regression fixture no longer reproduces the old overlap: "+
			"default box %+v vs callout box %+v", oldBox, callout.Box)
	}

	// The fixed placement: no overlap anywhere ...
	assertRestrictionLabelsClear(t, l)
	// ... the callout label itself never moved ...
	emptyOpts := testOptions(800, 600)
	emptyOpts.Restriction = []RestrictionSite{}
	empty := LayoutCircular(rec, "", emptyOpts)
	var emptyCallout *Label
	for i := range empty.Labels {
		if len(empty.Labels[i].Leader) == 2 {
			emptyCallout = &empty.Labels[i]
		}
	}
	if emptyCallout == nil || callout.Box != emptyCallout.Box {
		t.Fatal("the callout label moved: the feature label layout must stay authoritative")
	}
	// ... the mark keeps its coordinates and its hover ...
	m := l.Restrictions[0]
	if got := RestrictionMarkAt(l.Restrictions, Point{X: m.X, Y: m.Y}); got == nil || got.Enzyme != "SbfISbfISbfI" {
		t.Fatal("the mark must still hover")
	}
	// ... and the label, when placed, is displaced off the colliding
	// default spot yet stays nearby its mark.
	if len(l.RestrictionLabels) > 0 {
		lab := l.RestrictionLabels[0]
		if rectsOverlap(lab.Box, oldBox) {
			t.Fatal("the label kept the colliding default spot")
		}
		tw, th := runeMeasurer{}.Measure(lab.Text)
		if d := math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y); d > labelDisplacementBound(tw, th) {
			t.Fatalf("the label displaced too far: %v > %v", d, labelDisplacementBound(tw, th))
		}
	}
}
