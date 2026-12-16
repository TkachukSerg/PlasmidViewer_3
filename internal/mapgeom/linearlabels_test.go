package mapgeom

import (
	"fmt"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// These regressions cover the linear-label placement policy: a label never
// covers another visible arrow (or an inside label of another feature), never
// covers another label, stays inside the canvas and the plot, and selected
// features win contested positions. All fixtures are synthetic geometry only.

// heightMeasurer is a runeMeasurer with a tunable text height, for the tall
// and spilling font cases.
type heightMeasurer struct{ h float64 }

func (m heightMeasurer) Measure(s string) (float64, float64) {
	return 6 * float64(len([]rune(s))), m.h
}

// twoTrackRecord puts a wide feature on the upper track and a narrow one on
// the lower track: the narrow feature's name is too wide for its arrow, so it
// must be labelled above it without covering the upper track.
func twoTrackRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Два трека",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "top", Name: "Верхний участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 900}}},
			{ID: "bottom", Name: "Нижний участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 400, End: 500}}},
		},
	}
}

func labelByID(l *LinearLayout, id string) (Label, bool) {
	for _, lab := range l.Labels {
		if lab.FeatureID == id {
			return lab, true
		}
	}
	return Label{}, false
}

// TestLinearLabelAboveNeverCoversUpperTrack pins that the above-label of a
// lower-track feature does not sit on the upper-track arrow, including when
// the upper track carries an inside label of its own. Before the fix the
// collision check only knew about earlier external labels, so this label was
// painted over the upper arrow.
func TestLinearLabelAboveNeverCoversUpperTrack(t *testing.T) {
	rec := twoTrackRecord()
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))

	top, ok := labelByID(l, "top")
	if !ok {
		t.Fatal("the wide upper feature must keep its label")
	}
	if !top.Inside {
		t.Fatalf("the wide upper feature must be labelled inside its arrow, got %+v", top)
	}
	bottom, ok := labelByID(l, "bottom")
	if !ok {
		t.Fatal("the narrow lower feature must still get a label (a safe position exists)")
	}
	topArrows := arrowByID(l, "top")
	if len(topArrows) == 0 {
		t.Fatal("fixture: the upper feature must draw arrows")
	}
	for _, a := range topArrows {
		ab := Rect{X0: a.X0, Y0: a.Y0, X1: a.X1, Y1: a.Y1}
		if rectsOverlap(bottom.Box, ab) {
			t.Fatalf("lower label %q covers the upper-track arrow %+v: %+v", bottom.Text, a, bottom.Box)
		}
	}
	if rectsOverlap(bottom.Box, top.Box) {
		t.Fatalf("lower label %q covers the upper inside label %q: %+v vs %+v",
			bottom.Text, top.Text, bottom.Box, top.Box)
	}
	if bottom.Inside {
		t.Fatal("the narrow lower feature must not be labelled inside its arrow")
	}
	if bottom.Box.Y0 < 0 || bottom.Box.Y1 > l.Height {
		t.Fatalf("lower label %q escapes the canvas: %+v (Height=%v)", bottom.Text, bottom.Box, l.Height)
	}
	// The label must also clear the arrow-head vertices, which the renderer
	// paints 3px beyond the lane on both sides: it stays strictly above the
	// head band of the upper arrow.
	for _, a := range topArrows {
		if len(a.Head) != 3 {
			continue
		}
		head := Rect{
			X0: min(a.Head[0].X, a.Head[1].X, a.Head[2].X),
			Y0: min(a.Head[0].Y, a.Head[1].Y, a.Head[2].Y),
			X1: max(a.Head[0].X, a.Head[1].X, a.Head[2].X),
			Y1: max(a.Head[0].Y, a.Head[1].Y, a.Head[2].Y),
		}
		if rectsOverlap(bottom.Box, head) {
			t.Fatalf("lower label %q covers the upper arrow-head band %+v: %+v", bottom.Text, head, bottom.Box)
		}
	}
	// The label keeps its horizontal anchor: centred on its own arrow.
	bottomArrows := arrowByID(l, "bottom")
	if len(bottomArrows) != 1 {
		t.Fatalf("fixture: want one lower arrow, got %d", len(bottomArrows))
	}
	wantCx := (bottomArrows[0].X0 + bottomArrows[0].X1) / 2
	if diff := bottom.Center.X - wantCx; diff < -0.001 || diff > 0.001 {
		t.Fatalf("lower label centre X=%v drifted from its arrow centre %v", bottom.Center.X, wantCx)
	}
}

// TestLinearInsideLabelCentresOnBodyExcludingHead pins that an inside label
// is centred on the usable body — the arrow minus its head — instead of the
// whole arrow, so the text never leans onto the head.
func TestLinearInsideLabelCentresOnBodyExcludingHead(t *testing.T) {
	rec := twoTrackRecord()
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	top, ok := labelByID(l, "top")
	if !ok || !top.Inside {
		t.Fatal("fixture: the wide upper feature must carry an inside label")
	}
	a := arrowByID(l, "top")[0]
	if len(a.Head) != 3 {
		t.Fatal("fixture: the upper arrow must carry a head")
	}
	bodyCx := (a.BodyX0 + a.BodyX1) / 2
	if diff := top.Center.X - bodyCx; diff < -0.001 || diff > 0.001 {
		t.Fatalf("inside label centre X=%v is not the body centre %v", top.Center.X, bodyCx)
	}
	// Forward head sits at the right end: the body centre must be left of
	// the whole-arrow centre, which the old placement used.
	arrowCx := (a.X0 + a.X1) / 2
	if top.Center.X >= arrowCx {
		t.Fatalf("inside label centre %v is not left of the arrow centre %v (head not excluded)", top.Center.X, arrowCx)
	}
	box := Rect{X0: a.BodyX0, Y0: a.Y0, X1: a.BodyX1, Y1: a.Y1}
	if top.Box.X0 < box.X0-0.001 || top.Box.X1 > box.X1+0.001 {
		t.Fatalf("inside label %+v leaves the usable body %+v", top.Box, box)
	}
}

// TestLinearSelectedLabelWinsContendedRowAndStaysInBounds pins that in a
// crowded stack the selected feature's label is placed while the unselected
// one yields, and that no placed label leaves the plot horizontally or the
// reserved zone vertically.
func TestLinearSelectedLabelWinsContendedRowAndStaysInBounds(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Тесно",
		Sequence: strings.Repeat("A", 200),
		Features: []dnadata.Feature{
			{ID: "p", Name: "Первый участок XX", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 100}}},
			{ID: "q", Name: "Второй участок XX", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 200}}},
		},
	}
	l := LayoutLinear(rec, "q", FullView(rec.Length()), testOptions(1000, 400))
	if _, ok := labelByID(l, "q"); !ok {
		t.Fatal("the selected feature must keep its label in a contested stack")
	}
	for i := 0; i < len(l.Labels); i++ {
		for j := i + 1; j < len(l.Labels); j++ {
			if rectsOverlap(l.Labels[i].Box, l.Labels[j].Box) {
				t.Fatalf("labels %q and %q overlap: %+v vs %+v",
					l.Labels[i].Text, l.Labels[j].Text, l.Labels[i].Box, l.Labels[j].Box)
			}
		}
		for _, lab := range l.Labels {
			if lab.Box.X0 < l.Plot.X0-0.001 || lab.Box.X1 > l.Plot.X1+0.001 {
				t.Fatalf("label %q leaves the plot horizontally: %+v (plot %+v)", lab.Text, lab.Box, l.Plot)
			}
			if lab.Box.Y0 < -0.001 || lab.Box.Y1 > l.Height+0.001 {
				t.Fatalf("label %q escapes the canvas: %+v (Height=%v)", lab.Text, lab.Box, l.Height)
			}
		}
	}
}

// TestLinearEdgeLabelClampsIntoPlot pins that a label whose anchor is near
// the right edge is clamped inside the plot instead of being clipped by the
// widget edge, and that a safe label still appears.
func TestLinearEdgeLabelClampsIntoPlot(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Край",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "edge", Name: strings.Repeat("я", 30), Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 900, End: 1000}}},
		},
	}
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	lab, ok := labelByID(l, "edge")
	if !ok {
		t.Fatal("the edge feature must keep its label (a safe clamped position exists)")
	}
	if lab.Box.X0 < l.Plot.X0-0.001 || lab.Box.X1 > l.Plot.X1+0.001 {
		t.Fatalf("edge label %+v leaves the plot %+v", lab.Box, l.Plot)
	}
	if lab.Box.Y0 < -0.001 || lab.Box.Y1 > l.Height+0.001 {
		t.Fatalf("edge label %+v escapes the canvas (Height=%v)", lab.Box, l.Height)
	}
}

// TestLinearAboveLabelClearsArrowHeadBand pins the conservative obstacle
// bound: the rendered arrow head reaches 3px beyond the lane, so a label of
// another feature stacked above a lower arrow must not sit on the head band
// of the upper arrow even when the plain body rects would leave a gap.
func TestLinearAboveLabelClearsArrowHeadBand(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Голова",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "top", Name: "Верхний участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 900}}},
			{ID: "bottom", Name: "Нижний участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 800, End: 900}}},
		},
	}
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	bottom, ok := labelByID(l, "bottom")
	if !ok {
		t.Fatal("the lower feature must keep its label (a safe position above the head exists)")
	}
	for _, a := range arrowByID(l, "top") {
		if len(a.Head) != 3 {
			continue
		}
		head := Rect{
			X0: min(a.Head[0].X, a.Head[1].X, a.Head[2].X),
			Y0: min(a.Head[0].Y, a.Head[1].Y, a.Head[2].Y),
			X1: max(a.Head[0].X, a.Head[1].X, a.Head[2].X),
			Y1: max(a.Head[0].Y, a.Head[1].Y, a.Head[2].Y),
		}
		if rectsOverlap(bottom.Box, head) {
			t.Fatalf("lower label %q covers the upper arrow-head band %+v: %+v", bottom.Text, head, bottom.Box)
		}
		if bottom.Box.Y1 > head.Y0+0.001 && bottom.Box.X1 > head.X0 && bottom.Box.X0 < head.X1 {
			t.Fatalf("lower label %q reaches into the head band %+v: %+v", bottom.Text, head, bottom.Box)
		}
	}
}

// TestLinearTallLabelOmitsRatherThanPlaceUnsafe pins the candidate bounds for
// a text taller than the canvas space above its arrow: the label is dropped
// instead of being painted below or across its own arrow, while the same
// record with room above keeps a safely placed label.
func TestLinearTallLabelOmitsRatherThanPlaceUnsafe(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Высокий",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "tall", Name: "Участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 200}}},
		},
	}
	opts := Options{Width: 1000, Height: 80, Measure: heightMeasurer{30}}
	l := LayoutLinear(rec, "", FullView(rec.Length()), opts)
	if _, ok := labelByID(l, "tall"); ok {
		t.Fatal("a 30px text cannot fit above the only track in an 80px canvas: the label must be dropped")
	}
	for _, lab := range l.Labels {
		if rectsOverlap(lab.Box, arrowObstacle(arrowByID(l, lab.FeatureID)[0])) {
			t.Fatalf("label %q overlaps its own arrow obstacle: %+v", lab.Text, lab.Box)
		}
	}
	// A 14px text still fits above the track in the same tight canvas: the
	// pinned-top candidate must keep the label-gap to the arrow's painted
	// footprint (head included) instead of painting across the head band.
	l = LayoutLinear(rec, "", FullView(rec.Length()), Options{Width: 1000, Height: 80, Measure: heightMeasurer{14}})
	lab, ok := labelByID(l, "tall")
	if !ok {
		t.Fatal("a 14px text fits above the only track in an 80px canvas: the label must appear")
	}
	own14 := arrowObstacle(arrowByID(l, "tall")[0])
	if lab.Box.Y1 > own14.Y0-linLabelGap+0.001 || lab.Box.Y0 < 0 || lab.Box.Y1 > l.Height {
		t.Fatalf("14px label %+v is not strictly above its arrow obstacle %+v with the label gap inside the canvas", lab.Box, own14)
	}
	opts.Height = 400
	l = LayoutLinear(rec, "", FullView(rec.Length()), opts)
	lab, ok = labelByID(l, "tall")
	if !ok {
		t.Fatal("with room above the track the label must still appear")
	}
	own := arrowObstacle(arrowByID(l, "tall")[0])
	if lab.Box.Y1 > own.Y0-linLabelGap+0.001 || lab.Box.Y0 < 0 || lab.Box.Y1 > l.Height {
		t.Fatalf("tall label %+v is not strictly above its arrow obstacle %+v with the label gap inside the canvas", lab.Box, own)
	}
}

// TestLinearInsideLabelStaysInLaneBand pins the inside-label safety policy:
// a standard-height text keeps its inside label (the padded box may spill at
// most the selection halo beyond the arrow), while a text whose padded box
// would spill further is not painted inside but falls through to the
// above-arrow placement.
func TestLinearInsideLabelStaysInLaneBand(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Внутри",
		Sequence: strings.Repeat("A", 1000),
		Features: []dnadata.Feature{
			{ID: "wide", Name: "Участок", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 900}}},
		},
	}
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	a := arrowByID(l, "wide")[0]
	lab, ok := labelByID(l, "wide")
	if !ok || !lab.Inside {
		t.Fatal("a standard-height text must keep its inside label on a wide arrow")
	}
	if lab.Box.Y0 < a.Y0-linSelHaloPad-0.001 || lab.Box.Y1 > a.Y1+linSelHaloPad+0.001 {
		t.Fatalf("inside label %+v spills out of its lane band %+v", lab.Box, a)
	}
	opts := Options{Width: 1000, Height: 400, Measure: heightMeasurer{14}}
	l = LayoutLinear(rec, "", FullView(rec.Length()), opts)
	lab, ok = labelByID(l, "wide")
	if !ok {
		t.Fatal("the spilling candidate must fall through, not disappear")
	}
	if lab.Inside {
		t.Fatalf("a 14px text spills its padded box out of the 12px lane band and must not be painted inside: %+v", lab.Box)
	}
}

// TestLinearCrowdedLabelsStayClearOfArrowsAndEachOther runs a crowded
// single-track record and checks the generic invariants: every label stays
// inside the plot and the reserved zone, no two labels overlap, no above
// label covers any arrow, and every inside label sits in its own arrow body.
func TestLinearCrowdedLabelsStayClearOfArrowsAndEachOther(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "Толпа",
		Sequence: strings.Repeat("A", 3000),
	}
	for i := 0; i < 30; i++ {
		rec.Features = append(rec.Features, dnadata.Feature{
			ID: fmt.Sprintf("f%d", i), Name: fmt.Sprintf("Участок %02d", i),
			Direction: dnadata.DirectionForward,
			Intervals: []dnadata.Interval{{Start: i * 100, End: i*100 + 100}},
		})
	}
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	if len(l.Labels) == 0 {
		t.Fatal("at least one label must survive the crowd")
	}
	arrowBoxes := make([]Rect, 0, len(l.Arrows))
	for _, a := range l.Arrows {
		arrowBoxes = append(arrowBoxes, Rect{X0: a.X0, Y0: a.Y0, X1: a.X1, Y1: a.Y1})
	}
	for i := 0; i < len(l.Labels); i++ {
		lab := l.Labels[i]
		if lab.Box.X0 < l.Plot.X0-0.001 || lab.Box.X1 > l.Plot.X1+0.001 {
			t.Fatalf("label %q leaves the plot: %+v", lab.Text, lab.Box)
		}
		if lab.Box.Y0 < -0.001 || lab.Box.Y1 > l.Height+0.001 {
			t.Fatalf("label %q escapes the canvas vertically: %+v (Height=%v)", lab.Text, lab.Box, l.Height)
		}
		for j := i + 1; j < len(l.Labels); j++ {
			if rectsOverlap(lab.Box, l.Labels[j].Box) {
				t.Fatalf("labels %q and %q overlap: %+v vs %+v", lab.Text, l.Labels[j].Text, lab.Box, l.Labels[j].Box)
			}
		}
		if lab.Inside {
			// Inside label: must sit in the body of one of its own arrows.
			found := false
			for _, a := range l.Arrows {
				if a.FeatureID != lab.FeatureID {
					continue
				}
				body := Rect{X0: a.BodyX0, Y0: a.Y0, X1: a.BodyX1, Y1: a.Y1}
				if lab.Box.X0 >= body.X0-0.001 && lab.Box.X1 <= body.X1+0.001 &&
					lab.Box.Y0 >= body.Y0-0.001 && lab.Box.Y1 <= body.Y1+0.001 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("inside label %q does not sit inside its own arrow body: %+v", lab.Text, lab.Box)
			}
			continue
		}
		for _, ab := range arrowBoxes {
			if rectsOverlap(lab.Box, ab) {
				t.Fatalf("above label %q covers an arrow: %+v vs %+v", lab.Text, lab.Box, ab)
			}
		}
	}
}
