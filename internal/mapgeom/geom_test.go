package mapgeom

import (
	"math"
	"strconv"
	"testing"
	"unicode/utf8"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// runeMeasurer is a deterministic stand-in for the renderer font metrics:
// 6 logical pixels per rune, 12 pixels high.
type runeMeasurer struct{}

func (runeMeasurer) Measure(s string) (float64, float64) {
	return 6 * float64(utf8.RuneCountInString(s)), 12
}

func testOptions(w, h float64) Options {
	return Options{Width: w, Height: h, Measure: runeMeasurer{}}
}

func demoRecord() *dnadata.Record { return demo.Record() }

// pointInArc returns a logical point at the middle of an arc band.
func pointInArc(l *CircularLayout, a Arc) Point {
	mid := (a.StartAngle + a.EndAngle) / 2
	return PointAt(l.Center, mid, (a.R0+a.R1)/2)
}

func arcByID(l *CircularLayout, id string) []Arc {
	var out []Arc
	for _, a := range l.Arcs {
		if a.FeatureID == id {
			out = append(out, a)
		}
	}
	return out
}

func TestBPAngleOrientation(t *testing.T) {
	const L = 5000
	if a := BPAngle(0, L); math.Abs(a+math.Pi/2) > 1e-9 {
		t.Fatalf("base 1 must sit at the top (-pi/2), got %v", a)
	}
	if a := BPAngle(L/4, L); math.Abs(a) > 1e-9 {
		t.Fatalf("quarter turn clockwise must be 0, got %v", a)
	}
	// Clockwise growth: later bases have larger screen angles (y down).
	if !(BPAngle(100, L) > BPAngle(0, L)) {
		t.Fatal("coordinates must grow clockwise")
	}
	p := PointAt(Point{X: 100, Y: 100}, -math.Pi/2, 50)
	if math.Abs(p.X-100) > 1e-9 || math.Abs(p.Y-50) > 1e-9 {
		t.Fatalf("top point misplaced: %v", p)
	}
}

func TestLaneAssignmentStableAndShared(t *testing.T) {
	rec := demoRecord()
	lanes := assignLanes(rec)
	// B and C overlap and must sit on different tracks.
	if lanes["B"] == lanes["C"] {
		t.Fatalf("overlapping features B and C share track %d", lanes["B"])
	}
	// The origin join starts at bp 0 and therefore takes track 0 first;
	// A overlaps it and moves to the next track, B does not.
	if lanes["E"] != 0 {
		t.Fatalf("origin join expected on track 0, got %d", lanes["E"])
	}
	if lanes["A"] == lanes["B"] {
		t.Fatalf("A blocked by E must differ from B, both on %d", lanes["A"])
	}
	// The join across the ring origin keeps one track for all its parts.
	l := LayoutCircular(rec, "", testOptions(800, 600))
	arcs := arcByID(l, "E")
	if len(arcs) != 2 {
		t.Fatalf("feature E must have two parts across the origin, got %d", len(arcs))
	}
	if arcs[0].Lane != arcs[1].Lane {
		t.Fatalf("join parts must share a track: %d vs %d", arcs[0].Lane, arcs[1].Lane)
	}
}

func TestHitJoinAcrossOriginSelectsWholeFeature(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "", testOptions(900, 700))
	for _, id := range []string{"E"} {
		for _, a := range arcByID(l, id) {
			got, ok := HitCircular(l, pointInArc(l, a))
			if !ok || got != id {
				t.Fatalf("part at %v must select %s, got (%s,%v)", a, id, got, ok)
			}
		}
	}
	// Outside the ring clears the selection.
	if got, ok := HitCircular(l, Point{X: 5, Y: 5}); ok {
		t.Fatalf("corner point must not hit anything, got %s", got)
	}
}

func TestForwardAndReverseHeadOrientation(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "", testOptions(900, 700))
	for _, a := range l.Arcs {
		f, _ := rec.FeatureByID(a.FeatureID)
		hasHead := len(a.Head) == 3
		if a.Direction == dnadata.DirectionUnknown {
			if hasHead {
				t.Fatalf("unknown direction %s must not get a head", a.FeatureID)
			}
			continue
		}
		terminal := a.Part == f.Intervals[terminalPartIndex(f)]
		// Heads only on the biological terminal part of a feature that is
		// long enough to carry one.
		if !terminal || a.EndAngle-a.StartAngle <= 0.0115 {
			if hasHead {
				t.Fatalf("arc %s %+v must not carry a head", a.FeatureID, a.Part)
			}
			continue
		}
		if !hasHead {
			t.Fatalf("feature %s must have a head", a.FeatureID)
		}
		tipAngle, _ := PolarOf(l.Center, a.Head[0])
		want := a.StartAngle
		if a.Direction == dnadata.DirectionForward {
			want = a.EndAngle
		}
		d := math.Mod(tipAngle-want, 2*math.Pi)
		if d < 0 {
			d += 2 * math.Pi
		}
		if d > 1e-6 && d < 2*math.Pi-1e-6 {
			t.Fatalf("feature %s head tip at wrong end: %v vs %v", a.FeatureID, tipAngle, want)
		}
		// The band body stops before the tip: the silhouette is one shape.
		if a.BodyEndAngle >= a.EndAngle && a.Direction == dnadata.DirectionForward {
			t.Fatalf("forward body must stop before the tip: %+v", a)
		}
		if a.BodyStartAngle <= a.StartAngle && a.Direction == dnadata.DirectionReverse {
			t.Fatalf("reverse body must start after the tip: %+v", a)
		}
	}
}

// TestCircularArrowHeadGapMissesHit checks that the hit model follows the
// arrow silhouette: the wedge beside the tapering head misses, the head
// itself hits.
func TestCircularArrowHeadGapMissesHit(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "", testOptions(900, 700))
	var a Arc
	for _, ar := range l.Arcs {
		if ar.FeatureID == "A" {
			a = ar
		}
	}
	if len(a.Head) != 3 {
		t.Fatal("A must carry a head")
	}
	tipAngle, _ := PolarOf(l.Center, a.Head[0])
	baseAngle, _ := PolarOf(l.Center, a.Head[1])
	mid := baseAngle + (tipAngle-baseAngle)/2
	if got, ok := HitCircular(l, PointAt(l.Center, mid, a.R0+0.5)); ok {
		t.Fatalf("point beside the arrow head must miss, got %s", got)
	}
	if got, ok := HitCircular(l, PointAt(l.Center, mid, (a.R0+a.R1)/2)); !ok || got != "A" {
		t.Fatalf("point inside the arrow head must hit A, got (%s,%v)", got, ok)
	}
}

// TestLinearTerminalPartOnlyHead checks both modes' rule: a multi-part
// feature gets exactly one tip, on its biological terminal part, and the
// tip disappears when that end leaves the visible window.
func TestLinearTerminalPartOnlyHead(t *testing.T) {
	rec := demoRecord()
	l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(1000, 400))
	headParts := 0
	for _, a := range l.Arrows {
		if a.FeatureID != "E" {
			continue
		}
		if len(a.Head) == 3 {
			headParts++
			if a.Part.End != 300 {
				t.Fatalf("E head must sit on the terminal part (End 300), got %+v", a.Part)
			}
		}
	}
	if headParts != 1 {
		t.Fatalf("E must have exactly one head, got %d", headParts)
	}
	for _, a := range l.Arrows {
		if a.FeatureID != "F" {
			continue
		}
		if len(a.Head) != 3 {
			t.Fatal("reverse feature F must carry a head")
		}
		if a.Head[0].X != a.X0 {
			t.Fatal("reverse tip must sit at the left end")
		}
	}
	// A window clipping E's terminal end hides the head there.
	l2 := LayoutLinear(rec, "", View{Start: 0, End: 200}, testOptions(1000, 400))
	for _, a := range l2.Arrows {
		if a.FeatureID == "E" && len(a.Head) != 0 {
			t.Fatalf("clipped terminal part must not carry a head, got %+v", a.Part)
		}
	}
}

// TestCompoundTerminalPartFromMetadata checks that the arrow head follows
// the feature's explicit TerminalPart metadata — the order of the source
// location's parts — and not the geometry. Both compound features below
// sit where the old largest-gap guess picked the other part, so the head
// must stay on the metadata part in both the ring and the linear view.
func TestCompoundTerminalPartFromMetadata(t *testing.T) {
	const L = 1000
	seq := demo.PlaceholderSequence(L)
	// Forward compound, file order [{300,400},{100,200}]: the largest ring
	// gap sits after {300,400}, so the old guess headed that part; the
	// metadata (last part of a forward join) heads {100,200}.
	recX := &dnadata.Record{
		Name: "meta-x", Topology: dnadata.TopologyCircular, Sequence: seq,
		Features: []dnadata.Feature{{
			ID: "X", Name: "X", Direction: dnadata.DirectionForward,
			Intervals:    []dnadata.Interval{{Start: 300, End: 400}, {Start: 100, End: 200}},
			TerminalPart: 1,
		}},
	}
	// Reverse compound (outer complement), same file order but the terminal
	// on the first part: the old guess headed {100,200}, the metadata heads
	// {300,400}.
	recY := &dnadata.Record{
		Name: "meta-y", Topology: dnadata.TopologyCircular, Sequence: seq,
		Features: []dnadata.Feature{{
			ID: "Y", Name: "Y", Direction: dnadata.DirectionReverse,
			Intervals:    []dnadata.Interval{{Start: 300, End: 400}, {Start: 100, End: 200}},
			TerminalPart: 0,
		}},
	}

	cases := []struct {
		name string
		rec  *dnadata.Record
		term dnadata.Interval // the part that must carry the head
	}{
		{"forward-last-part", recX, dnadata.Interval{Start: 100, End: 200}},
		{"reverse-first-part", recY, dnadata.Interval{Start: 300, End: 400}},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/ring", func(t *testing.T) {
			l := LayoutCircular(tc.rec, "", testOptions(900, 700))
			heads := 0
			for _, a := range l.Arcs {
				if len(a.Head) != 3 {
					continue
				}
				heads++
				if a.Part != tc.term {
					t.Fatalf("ring head on part %+v, want the metadata terminal %+v", a.Part, tc.term)
				}
			}
			if heads != 1 {
				t.Fatalf("ring heads = %d, want exactly 1 on the metadata terminal part", heads)
			}
		})
		t.Run(tc.name+"/linear", func(t *testing.T) {
			l := LayoutLinear(tc.rec, "", FullView(L), testOptions(1000, 400))
			heads := 0
			for _, a := range l.Arrows {
				if len(a.Head) != 3 {
					continue
				}
				heads++
				if a.Part != tc.term {
					t.Fatalf("linear head on part %+v, want the metadata terminal %+v", a.Part, tc.term)
				}
				// The tip sits at the biological end of the part: the right
				// end going forward, the left end going reverse.
				if tc.rec.Features[0].Direction == dnadata.DirectionForward {
					if a.Head[0].X != a.X1 {
						t.Fatal("forward tip must sit at the right end")
					}
				} else if a.Head[0].X != a.X0 {
					t.Fatal("reverse tip must sit at the left end")
				}
			}
			if heads != 1 {
				t.Fatalf("linear heads = %d, want exactly 1 on the metadata terminal part", heads)
			}
		})
	}
}

// TestLinearBlockCohesiveAndLabelSpace checks that tracks and scale form
// one block (no blank gap between last track and axis), that labels keep
// inside the widget and that the axis labels are not clipped.
func TestLinearBlockCohesiveAndLabelSpace(t *testing.T) {
	rec := demoRecord()
	sizes := [][2]float64{{800, 600}, {1280, 800}, {1000, 300}}
	for _, size := range sizes {
		l := LayoutLinear(rec, "", FullView(rec.Length()), testOptions(size[0], size[1]))
		if len(l.Arrows) == 0 {
			t.Fatalf("no arrows at %v", size)
		}
		maxBottom := 0.0
		for _, a := range l.Arrows {
			if a.Y1 > maxBottom {
				maxBottom = a.Y1
			}
			if a.Y0 < l.TopY {
				t.Fatalf("track %v starts above the reserved label zone", a)
			}
		}
		if gap := l.AxisY - maxBottom; gap < 4 || gap > 20 {
			t.Fatalf("axis too far from the tracks at %v: gap=%v", size, gap)
		}
		if l.AxisY+24 > l.Height {
			t.Fatalf("axis labels clipped at %v: axis=%v height=%v", size, l.AxisY, l.Height)
		}
		for _, lab := range l.Labels {
			if lab.Box.Y0 < 0 {
				t.Fatalf("label %q clipped at widget top at %v: %+v", lab.Text, size, lab.Box)
			}
		}
	}
}

func TestOneBaseFeatureIsSelectable(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "", testOptions(900, 700))
	arcs := arcByID(l, "D")
	if len(arcs) != 1 {
		t.Fatalf("one-base feature must have one arc, got %d", len(arcs))
	}
	a := arcs[0]
	if a.EndAngle-a.StartAngle <= 0 {
		t.Fatal("one-base arc must have positive span")
	}
	if len(a.Head) != 0 {
		t.Fatal("one-base arc must not carry an arrow head")
	}
	got, ok := HitCircular(l, pointInArc(l, a))
	if !ok || got != "D" {
		t.Fatalf("hit on one-base arc must select D, got (%s,%v)", got, ok)
	}
}

func TestHitScalingLogicalToRaster(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "C", testOptions(900, 700))
	a := arcByID(l, "C")[0]
	p := pointInArc(l, a)
	const dpr = 2.0
	dev := ScalePoint(p, dpr)
	back := Point{X: dev.X / dpr, Y: dev.Y / dpr}
	if got, ok := HitCircular(l, back); !ok || got != "C" {
		t.Fatalf("device-scaled point must map back to C, got (%s,%v)", got, ok)
	}
	// Linear: BPToX is logical; device coordinates are its scaled image and
	// round-trip through the same feature.
	view := FullView(rec.Length())
	ll := LayoutLinear(rec, "B", view, testOptions(1000, 400))
	arr := ll.Arrows[0]
	for _, ar := range ll.Arrows {
		if ar.FeatureID == "B" {
			arr = ar
		}
	}
	mid := Point{X: (arr.X0 + arr.X1) / 2, Y: (arr.Y0 + arr.Y1) / 2}
	devMid := ScalePoint(mid, 3.0)
	if got, ok := HitLinear(ll, Point{X: devMid.X / 3, Y: devMid.Y / 3}); !ok || got != "B" {
		t.Fatalf("scaled linear point must map back to B, got (%s,%v)", got, ok)
	}
}

func TestModeTransitionKeepsSelection(t *testing.T) {
	rec := demoRecord()
	circ := LayoutCircular(rec, "C", testOptions(900, 700))
	if got, ok := HitCircular(circ, pointInArc(circ, arcByID(circ, "C")[0])); !ok || got != "C" {
		t.Fatalf("circular hit on C failed: (%s,%v)", got, ok)
	}
	lin := LayoutLinear(rec, circ.Selected, FullView(rec.Length()), testOptions(900, 300))
	if lin.Selected != "C" {
		t.Fatalf("selection lost across mode transition: %q", lin.Selected)
	}
	var found bool
	for _, ar := range lin.Arrows {
		if ar.FeatureID == "C" {
			found = true
			if !ar.Selected {
				t.Fatal("linear arrow for selected feature must be marked")
			}
		}
	}
	if !found {
		t.Fatal("no linear arrow for C")
	}
	arr := lin.Arrows[0]
	for _, ar := range lin.Arrows {
		if ar.FeatureID == "C" {
			arr = ar
		}
	}
	mid := Point{X: (arr.X0 + arr.X1) / 2, Y: (arr.Y0 + arr.Y1) / 2}
	if got, ok := HitLinear(lin, mid); !ok || got != "C" {
		t.Fatalf("linear hit after transition must select C, got (%s,%v)", got, ok)
	}
}

func TestLinearZoomKeepsCursorBase(t *testing.T) {
	const L = 5000
	v := FullView(L)
	cursor := 2500.0
	z := ZoomAtBP(v, cursor, 0.5, L)
	if z.Span() != 2500 {
		t.Fatalf("zoom span wrong: %d", z.Span())
	}
	l := LayoutLinear(demoRecord(), "", z, testOptions(1000, 300))
	x := l.BPToX(cursor)
	want := (l.Plot.X0 + l.Plot.X1) / 2
	if math.Abs(x-want) > 2 {
		t.Fatalf("cursor base must stay under cursor: x=%v want=%v", x, want)
	}
	// Panning clamps at both ends.
	panned := PanBP(z, -1e6, L)
	if panned.Start != 0 {
		t.Fatalf("pan left must clamp to 0, got %d", panned.Start)
	}
	panned = PanBP(z, 1e6, L)
	if panned.End != L {
		t.Fatalf("pan right must clamp to length, got %d", panned.End)
	}
	tiny := ZoomAtBP(FullView(L), 100, 1e-6, L)
	if tiny.Span() < MinViewSpan {
		t.Fatalf("zoom must respect MinViewSpan, got %d", tiny.Span())
	}
}

func TestLinearTicksUseOneTwoFiveSeries(t *testing.T) {
	l := LayoutLinear(demoRecord(), "", FullView(5000), testOptions(1000, 300))
	if len(l.Ticks) == 0 {
		t.Fatal("no ticks")
	}
	if l.Ticks[0].BP != 0 || l.Ticks[0].Label != "1" {
		t.Fatalf("first tick must be coordinate 1, got %+v", l.Ticks[0])
	}
	var step int
	for i := 1; i < len(l.Ticks); i++ {
		if !l.Ticks[i].Major {
			continue
		}
		d := l.Ticks[i].BP - l.Ticks[i-1].BP
		if step == 0 {
			step = d
		} else if d != step {
			t.Fatalf("major tick spacing inconsistent: %d then %d", step, d)
		}
	}
	ok := step == 500 || step == 1000 || step == 200 || step == 250 || step == 50 || step == 100
	if !ok {
		t.Fatalf("step %d not in 1-2-5 series or expected range", step)
	}
	// One-based labels: coordinate = bp+1.
	for _, tk := range l.Ticks {
		if tk.Major && tk.Label != strconv.Itoa(tk.BP+1) {
			t.Fatalf("tick label %q must be one-based %d", tk.Label, tk.BP+1)
		}
	}
}

// TestLinearTicksNarrowSpanWideViewport reproduces the deep-zoom axis
// crash: a window narrower than plotW/32 selects major steps 1 or 2 of the
// 1-2-5 series, which have no integral fifth. The layout used to stride by
// the zero minor step (integer divide by zero in buildTicks); it must fall
// back to the major step and keep one-based labels.
func TestLinearTicksNarrowSpanWideViewport(t *testing.T) {
	cases := []struct {
		name     string
		width    float64
		view     View
		wantStep int
	}{
		{"major step 1", 4000, View{Start: 1234, End: 1284}, 1},
		{"major step 2", 2000, View{Start: 1001, End: 1051}, 2},
	}
	for _, c := range cases {
		plotW := c.width - linPadL - linPadR
		span := float64(c.view.Span())
		if got := TickStep(span * linTickMinPx / plotW); got != c.wantStep {
			t.Fatalf("%s: case must reproduce major step %d, TickStep gives %d", c.name, c.wantStep, got)
		}
		l := LayoutLinear(demoRecord(), "", c.view, testOptions(c.width, 300))
		if len(l.Ticks) == 0 {
			t.Fatalf("%s: no ticks", c.name)
		}
		for i, tk := range l.Ticks {
			if !tk.Major {
				t.Fatalf("%s: minor tick at bp %d must not appear without minor subdivision", c.name, tk.BP)
			}
			if tk.Label != strconv.Itoa(tk.BP+1) {
				t.Fatalf("%s: tick label %q must be one-based %d", c.name, tk.Label, tk.BP+1)
			}
			if i > 0 {
				if d := tk.BP - l.Ticks[i-1].BP; d != c.wantStep {
					t.Fatalf("%s: tick spacing %d, want major step %d", c.name, d, c.wantStep)
				}
			}
		}
	}
}

// TestLinearTickSpacingAcrossZoomScales walks the wheel-zoom sequence from
// the full record down to MinViewSpan at several widget widths and checks
// the graduations at every scale: ticks run on a positive stride that
// divides the major step, majors are exactly one step apart with one-based
// labels and are never skipped, and minor ticks carry no label.
func TestLinearTickSpacingAcrossZoomScales(t *testing.T) {
	rec := demoRecord()
	length := rec.Length()
	for _, width := range []float64{800, 1280, 2000, 4000} {
		v := FullView(length)
		prevSpan := -1
		for i := 0; i < 40 && v.Span() != prevSpan; i++ {
			prevSpan = v.Span()
			l := LayoutLinear(rec, "", v, testOptions(width, 300))
			plotW := l.Plot.X1 - l.Plot.X0
			spanBases := v.Span()
			span := float64(spanBases)
			step := TickStep(span * linTickMinPx / plotW)
			if step < 1 {
				step = 1
			}
			minorStep := step / 5
			showMinor := float64(minorStep)*plotW/span >= 8
			// The stride must stay positive and divide the major step, or the
			// axis would divide by zero (steps 1 and 2) or omit majors.
			stride := step
			if showMinor {
				stride = minorStep
			}
			if stride < 1 || step%stride != 0 {
				t.Fatalf("width %g span %d: stride %d does not divide step %d", width, spanBases, stride, step)
			}
			if len(l.Ticks) == 0 {
				t.Fatalf("width %g span %d: no ticks", width, spanBases)
			}
			seen := map[int]bool{}
			for k, tk := range l.Ticks {
				if k > 0 {
					if d := tk.BP - l.Ticks[k-1].BP; d != stride {
						t.Fatalf("width %g span %d: tick spacing %d, want stride %d", width, spanBases, d, stride)
					}
				}
				if tk.Major {
					if tk.Label != strconv.Itoa(tk.BP+1) {
						t.Fatalf("width %g span %d: label %q must be one-based", width, spanBases, tk.Label)
					}
					seen[tk.BP] = true
				} else if tk.Label != "" {
					t.Fatalf("width %g span %d: minor tick %d carries label %q", width, spanBases, tk.BP, tk.Label)
				}
			}
			// Every major of the window is present, none skipped. The tick
			// grid starts at the minor-aligned window edge, so the majors
			// start at the first multiple of the step at or after it.
			first := ((l.Ticks[0].BP + step - 1) / step) * step
			for bp := first; bp < l.ViewEnd; bp += step {
				if !seen[bp] {
					t.Fatalf("width %g span %d: major tick %d missing", width, spanBases, bp)
				}
			}
			v = ZoomAtBP(v, float64(v.Start+v.Span()/2), 0.8, length)
		}
		if v.Span() != MinViewSpan {
			t.Fatalf("width %g: zoom must reach the deepest limit %d, stuck at %d", width, MinViewSpan, v.Span())
		}
	}
}

func TestBPXRoundTrip(t *testing.T) {
	l := LayoutLinear(demoRecord(), "", View{Start: 1000, End: 2000}, testOptions(800, 300))
	for _, bp := range []float64{1000, 1250.5, 1750, 1999} {
		if got := l.XToBP(l.BPToX(bp)); math.Abs(got-bp) > 1e-6 {
			t.Fatalf("BPToX/XToBP round trip failed for %v: %v", bp, got)
		}
	}
}

// TestTickStepOneTwoFiveSeries pins the ruler spacing series: TickStep is
// the smallest 1, 2, 5 × 10ⁿ value >= x, which the details-panel ruler uses
// to space its ticks under each wrapped row.
func TestTickStepOneTwoFiveSeries(t *testing.T) {
	cases := []struct {
		x    float64
		want int
	}{
		{0, 1}, {0.5, 1}, {1, 1}, {1.5, 2}, {2, 2}, {2.5, 5}, {5, 5},
		{5.1, 10}, {10, 10}, {12, 20}, {20, 20}, {23, 50}, {50, 50},
		{51, 100}, {360, 500}, {500, 500}, {501, 1000},
	}
	for _, c := range cases {
		if got := TickStep(c.x); got != c.want {
			t.Errorf("TickStep(%g) = %d, want %d", c.x, got, c.want)
		}
	}
	// The details ruler: step*colW must reach the label spacing, and the
	// step must stay in the 1-2-5 series.
	for _, colW := range []float64{1.5, 3.9, 7.8, 15.6, 23.5} {
		step := TickStep(36 / colW)
		if float64(step)*colW < 36 {
			t.Errorf("step %d at colW %g gives labels %.1f px apart", step, colW, float64(step)*colW)
		}
		m := step
		for m%10 == 0 {
			m /= 10
		}
		if m != 1 && m != 2 && m != 5 {
			t.Errorf("step %d not in 1-2-5 series", step)
		}
	}
}

// TestCircularTickLabelsSuppressedAtTinyRadius checks the responsive tick
// labels: a ring squeezed to the minimum radius keeps the tick marks but
// suppresses the inner tick labels, so the centre text cannot cross them,
// while a roomy ring keeps the one-based labels.
func TestCircularTickLabelsSuppressedAtTinyRadius(t *testing.T) {
	rec := demoRecord()
	tiny := LayoutCircular(rec, "", testOptions(800, 150))
	if tiny.AxisRadius != circMinRad {
		t.Fatalf("tiny ring axis radius %v, want the %v floor", tiny.AxisRadius, circMinRad)
	}
	for _, tk := range tiny.Ticks {
		if tk.Label != "" {
			t.Fatalf("tiny ring must suppress tick labels, got %q at bp %d", tk.Label, tk.BP)
		}
	}
	roomy := LayoutCircular(rec, "", testOptions(900, 700))
	labeled := 0
	for _, tk := range roomy.Ticks {
		if tk.Major && tk.Label != "" {
			labeled++
		}
	}
	if labeled == 0 {
		t.Fatal("roomy ring must keep the tick labels")
	}
}
