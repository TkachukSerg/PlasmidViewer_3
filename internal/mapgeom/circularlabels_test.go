package mapgeom

import (
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// Overlapping annotation tracks must not steal each other's labels: an
// on-arc label placed radially outside its own arc, or a callout leader/box
// reaching across the ring, is omitted when it would land on the drawn
// footprint of another visible arc — the text would otherwise read as the
// neighbouring track's annotation. The hover tooltip and the hit geometry
// never depend on labels, so an omitted label changes nothing but the
// paint. All fixtures are synthetic geometry only.

// neighbourTrackRecord stacks the overlapping tracks of the reported
// symptom: «inner» and «outer» overlap, so they draw on adjacent lanes;
// «clear» shares inner's lane far away from outer's angles; «tiny» is a
// short inner-lane feature the ring labels with a callout that stays
// angularly clear of every outer arc.
func neighbourTrackRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Соседние-треки",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "inner", Name: "inner", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 500}}},
			{ID: "outer", Name: "outer", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 250, End: 650}}},
			{ID: "clear", Name: "clear", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 700, End: 950}}},
			{ID: "tiny", Name: "tiny", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 50, End: 70}}},
		},
	}
}

func labelFor(l *CircularLayout, id string) (Label, bool) {
	for _, lab := range l.Labels {
		if lab.FeatureID == id {
			return lab, true
		}
	}
	return Label{}, false
}

// bandMid returns a point inside the drawn band of the feature's widest
// arc: the hover target of the feature.
func bandMid(l *CircularLayout, id string) Point {
	var best Arc
	for _, a := range l.Arcs {
		if a.FeatureID != id {
			continue
		}
		if best.R0 == 0 || a.EndAngle-a.StartAngle > best.EndAngle-best.StartAngle {
			best = a
		}
	}
	return PointAt(l.Center, (best.StartAngle+best.EndAngle)/2, (best.R0+best.R1)/2)
}

// TestCircularOnArcLabelHiddenOnNeighbouringTrack reproduces the reported
// symptom: «inner»'s on-arc label sits radially outside its own arc, right
// where the overlapping «outer» track draws its band, so the label reads as
// outer's annotation and must be omitted. «outer» itself — the outermost
// track — keeps its label, «clear» keeps its label because it is angularly
// clear of every competing arc, and «tiny» keeps its callout for the same
// reason. The omission is paint-only: the band still hits and would still
// hover.
func TestCircularOnArcLabelHiddenOnNeighbouringTrack(t *testing.T) {
	rec := neighbourTrackRecord()
	l := LayoutCircular(rec, "", testOptions(800, 600))
	if _, ok := labelFor(l, "inner"); ok {
		t.Fatal("inner's label would land on the neighbouring outer track: it must be omitted")
	}
	for _, id := range []string{"outer", "clear"} {
		lab, ok := labelFor(l, id)
		if !ok {
			t.Fatalf("%s is safe (no competing arc under its label): the label must stay", id)
		}
		if !lab.OnArc {
			t.Fatalf("%s must keep an on-arc label", id)
		}
	}
	if _, ok := labelFor(l, "tiny"); !ok {
		t.Fatal("tiny's callout stays angularly clear of the outer arcs: it must stay")
	}
	// Paint-only: the hit geometry still answers at inner's band.
	if id, ok := HitCircular(l, bandMid(l, "inner")); !ok || id != "inner" {
		t.Fatalf("hiding the label changed the hit geometry: (%q, %v)", id, ok)
	}
}

// TestCircularSelectedLabelStillHiddenOnNeighbouringTrack pins that the
// omission is not bypassed by the selection: a selected feature whose label
// would land on another visible arc keeps its label omitted (the selection
// halo and the tooltip still mark it), while a selected feature with a safe
// label keeps it.
func TestCircularSelectedLabelStillHiddenOnNeighbouringTrack(t *testing.T) {
	rec := neighbourTrackRecord()
	l := LayoutCircular(rec, "inner", testOptions(800, 600))
	if _, ok := labelFor(l, "inner"); ok {
		t.Fatal("a selected feature is still hidden where its label would land on a neighbouring arc")
	}
	if _, ok := labelFor(l, "clear"); !ok {
		t.Fatal("the safe label of a selected feature must stay")
	}
}

// crossingCalloutRecord stacks four overlapping features onto lanes 0..3
// around the 270..450 bp sector, plus a short feature squeezed onto lane 2
// inside them. «small»'s callout is the reported misattribution: its box
// lands on the «q3» band of the outermost lane. «safe» is a short feature
// whose callout stays clear of every arc and must survive.
func crossingCalloutRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Колл-аут-пересечение",
		Sequence: demo.PlaceholderSequence(1000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "p1", Name: "p1", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 260, End: 310}}},
			{ID: "p0", Name: "p0", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 270, End: 300}}},
			{ID: "small", Name: "SMALL-CALLOUT", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 275, End: 290}}},
			// Reverse strand: the arrow head — and its overhang — sits at
			// the start end, the end the callout box leans on.
			{ID: "q3", Name: "q3", Type: "gene", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 285, End: 450}}},
			{ID: "safe", Name: "SAFE-OUT", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 600, End: 615}}},
		},
	}
}

// TestCircularCalloutHiddenWhenItLandsOnOtherArc reproduces the callout
// half of the symptom: «small» sits on an inner lane, its callout box
// reaches across to the «q3» band of the outermost lane, so the text would
// read as q3's annotation and must be omitted — selected or not. A callout
// that stays clear of every visible arc («safe») survives, q3 keeps its own
// on-arc label, and the hit geometry is untouched.
func TestCircularCalloutHiddenWhenItLandsOnOtherArc(t *testing.T) {
	rec := crossingCalloutRecord()
	l := LayoutCircular(rec, "", testOptions(800, 600))
	if _, ok := labelFor(l, "small"); ok {
		t.Fatal("small's callout lands on the q3 band: it must be omitted")
	}
	safe, ok := labelFor(l, "safe")
	if !ok {
		t.Fatal("safe's callout stays clear of every visible arc: it must stay")
	}
	if len(safe.Leader) != 2 {
		t.Fatal("safe's label must be a callout")
	}
	if _, ok := labelFor(l, "q3"); !ok {
		t.Fatal("q3 is the outermost track under its own mid: its label must stay")
	}
	if id, ok := HitCircular(l, bandMid(l, "small")); !ok || id != "small" {
		t.Fatalf("hiding the callout changed the hit geometry: (%q, %v)", id, ok)
	}
	// The selection bypasses callout-vs-callout stacking only; a callout
	// that lands on another arc stays hidden even when selected.
	sel := LayoutCircular(rec, "small", testOptions(800, 600))
	if _, ok := labelFor(sel, "small"); ok {
		t.Fatal("a selected callout is still omitted when it lands on another visible arc")
	}
}

// TestCircularLabelOmissionRotationInvariant pins the wrap/rotation half of
// the contract: the omission judges angles modulo a full turn, so a turned
// view — including one that puts the competing arcs across the atan2 seam —
// hides exactly the same on-arc labels as the canonical view. Callouts sit
// in screen space and are deliberately not covered here: their presence may
// legitimately differ between view angles (see rotation_test.go).
func TestCircularLabelOmissionRotationInvariant(t *testing.T) {
	rec := neighbourTrackRecord()
	canon := LayoutCircular(rec, "", testOptions(800, 600))
	for _, ang := range []float64{1.1, 3.5, -0.7} {
		opts := testOptions(800, 600)
		opts.Angle = ang
		rot := LayoutCircular(rec, "", opts)
		for _, cl := range canon.Labels {
			if !cl.OnArc {
				continue
			}
			_, inRot := labelFor(rot, cl.FeatureID)
			if !inRot {
				t.Fatalf("angle %v: on-arc label %q of the canonical view vanished under a rigid turn", ang, cl.FeatureID)
			}
		}
		for _, rl := range rot.Labels {
			if !rl.OnArc {
				continue
			}
			if _, ok := labelFor(canon, rl.FeatureID); !ok {
				t.Fatalf("angle %v: on-arc label %q appeared only in the turned view", ang, rl.FeatureID)
			}
		}
		if _, ok := labelFor(rot, "inner"); ok {
			t.Fatalf("angle %v: inner's unsafe label came back under rotation", ang)
		}
		for _, id := range []string{"outer", "clear"} {
			if _, ok := labelFor(rot, id); !ok {
				t.Fatalf("angle %v: the safe on-arc label %q vanished under rotation", ang, id)
			}
		}
	}
}
