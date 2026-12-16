package mapgeom

import (
	"fmt"
	"math"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// TestCircularHighlightBands checks that search-match requests become ring
// bands outside the outermost feature track: one band per interval, a
// wrapped match contributing two bands, and the current flag preserved.
func TestCircularHighlightBands(t *testing.T) {
	rec := demoRecord()
	L := rec.Length()
	opts := testOptions(900, 700)
	opts.Highlight = []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 110}}, Current: false},
		{Parts: []dnadata.Interval{{Start: L - 3, End: L}, {Start: 0, End: 2}}, Current: true},
	}
	l := LayoutCircular(rec, "", opts)
	if len(l.Highlight) != 3 {
		t.Fatalf("highlight bands: %d, want 3 (one wrapped match splits in two)", len(l.Highlight))
	}
	// Bands sit outside the outermost track and inside the callout zone.
	for _, h := range l.Highlight {
		if h.R0 <= l.AxisRadius || h.R1 <= h.R0 {
			t.Fatalf("band radii %v/%v not outside the axis radius %v", h.R0, h.R1, l.AxisRadius)
		}
		if h.EndAngle <= h.StartAngle {
			t.Fatalf("band angles not increasing: %v..%v", h.StartAngle, h.EndAngle)
		}
	}
	// The first band starts at the query start, one full turn per record.
	h0 := l.Highlight[0]
	if want := BPAngle(100, L); math.Abs(h0.StartAngle-want) > 1e-9 {
		t.Fatalf("band start angle %v, want %v", h0.StartAngle, want)
	}
	if !l.Highlight[1].Current || !l.Highlight[2].Current {
		t.Fatal("wrapped match bands lost the current flag")
	}
	// The wrap split: the first band starts near the record end and runs
	// to the origin, the second band starts at zero.
	if h1 := l.Highlight[1]; math.Abs(h1.StartAngle-BPAngle(L-3, L)) > 1e-9 {
		t.Fatalf("wrapped band start angle %v, want %v", h1.StartAngle, BPAngle(L-3, L))
	} else if h1.EndAngle <= h1.StartAngle {
		t.Fatalf("wrapped band spans backwards: %v..%v", h1.StartAngle, h1.EndAngle)
	}
	if h2 := l.Highlight[2]; math.Abs(h2.StartAngle-BPAngle(0, L)) > 1e-9 {
		t.Fatalf("wrap second band starts at %v, want %v", h2.StartAngle, BPAngle(0, L))
	} else if h2.EndAngle <= h2.StartAngle {
		t.Fatalf("wrap second band spans backwards: %v..%v", h2.StartAngle, h2.EndAngle)
	}
}

// TestLinearHighlightClips checks that linear match bands are clipped to
// the visible window: a part crossing an edge is cut at it, a part wholly
// outside the window is dropped.
func TestLinearHighlightClips(t *testing.T) {
	rec := demoRecord()
	view := View{Start: 1000, End: 1500}
	opts := testOptions(900, 700)
	opts.Highlight = []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 900, End: 1100}}, Current: false},
		{Parts: []dnadata.Interval{{Start: 1450, End: 1600}}, Current: false},
		{Parts: []dnadata.Interval{{Start: 2000, End: 2100}}, Current: false},
	}
	l := LayoutLinear(rec, "", view, opts)
	if len(l.Highlight) != 2 {
		t.Fatalf("highlight bands: %d, want 2 (the third part is outside the window)", len(l.Highlight))
	}
	xOf := func(bp float64) float64 { return l.BPToX(bp) }
	if h := l.Highlight[0]; math.Abs(h.X0-xOf(1000)) > 1e-9 || math.Abs(h.X1-xOf(1100)) > 1e-9 {
		t.Fatalf("band crossing the window start: %v..%v, want %v..%v", h.X0, h.X1, xOf(1000), xOf(1100))
	}
	if h := l.Highlight[1]; math.Abs(h.X0-xOf(1450)) > 1e-9 || math.Abs(h.X1-xOf(1500)) > 1e-9 {
		t.Fatalf("band crossing the window end: %v..%v, want %v..%v", h.X0, h.X1, xOf(1450), xOf(1500))
	}
	// A one-base match is sub-pixel on the overview: it keeps a minimum
	// width, and the current match a wider one.
	view2 := View{Start: 0, End: 5000}
	opts2 := testOptions(900, 700)
	opts2.Highlight = []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 101}}, Current: false},
		{Parts: []dnadata.Interval{{Start: 200, End: 201}}, Current: true},
	}
	l2 := LayoutLinear(rec, "", view2, opts2)
	if len(l2.Highlight) != 2 {
		t.Fatalf("short-match bands: %d, want 2", len(l2.Highlight))
	}
	wNorm := l2.Highlight[0].X1 - l2.Highlight[0].X0
	wCur := l2.Highlight[1].X1 - l2.Highlight[1].X0
	if wNorm <= 0 || wCur <= wNorm {
		t.Fatalf("short-match widths %v/%v: the normal match needs a minimum width and the current one a wider mark", wNorm, wCur)
	}

	// No highlight requests means no bands.
	if l3 := LayoutLinear(rec, "", view, testOptions(900, 700)); len(l3.Highlight) != 0 {
		t.Fatalf("layout without highlights produced %d bands", len(l3.Highlight))
	}
}

// minPxHighlight mirrors the minimum band widths buildHighlights gives the
// search bands: the wider current minimum and the plain one.
func minPxHighlight(h HighlightReq) float64 {
	if h.Current {
		return circCurrentMinBandPx
	}
	return circMinBandPx
}

// TestRingBandsMergesTouchingAndOverlappingRuns checks that plain parts
// whose drawn bands touch or overlap become one band per run: touching
// intervals join, overlapping intervals join, duplicate coordinates
// collapse, and a far-apart part stays its own band. The merged bands keep
// the exact record-space angles of the run boundaries.
func TestRingBandsMergesTouchingAndOverlappingRuns(t *testing.T) {
	const L, r0 = 10000, 100.0
	reqs := []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 300}}},
		{Parts: []dnadata.Interval{{Start: 300, End: 500}}}, // touches the first
		{Parts: []dnadata.Interval{{Start: 600, End: 800}}},
		{Parts: []dnadata.Interval{{Start: 700, End: 900}}}, // overlaps the third
		{Parts: []dnadata.Interval{{Start: 1000, End: 1200}}},
		{Parts: []dnadata.Interval{{Start: 1000, End: 1200}}}, // duplicate
		{Parts: []dnadata.Interval{{Start: 5000, End: 5200}}}, // far away
	}
	before := fmt.Sprint(reqs)
	got := ringBands(L, r0, reqs, minPxHighlight)
	if after := fmt.Sprint(reqs); after != before {
		t.Fatalf("ringBands mutated the caller's requests: %s", after)
	}
	if len(got) != 4 {
		t.Fatalf("bands: %d, want 4 (two merges and one dedup)", len(got))
	}
	want := [][2]int{{100, 500}, {600, 900}, {1000, 1200}, {5000, 5200}}
	for i, w := range want {
		h := got[i]
		if math.Abs(h.StartAngle-BPAngle(w[0], L)) > 1e-9 {
			t.Fatalf("band %d start %v, want %v", i, h.StartAngle, BPAngle(w[0], L))
		}
		if math.Abs(h.EndAngle-BPAngle(w[1], L)) > 1e-9 {
			t.Fatalf("band %d end %v, want %v", i, h.EndAngle, BPAngle(w[1], L))
		}
		if h.Current {
			t.Fatalf("band %d of a plain merge is marked current", i)
		}
		if h.R0 != r0 || math.Abs(h.R1-(r0+circHighlightW)) > 1e-9 {
			t.Fatalf("band %d radii %v/%v, want %v/%v", i, h.R0, h.R1, r0, r0+circHighlightW)
		}
	}
}

// TestRingBandsKeepsGapsVisible checks the visual floor rule: a gap the
// minimum band width does not cover stays visible as a gap between two
// bands, while a gap the floor covers merges — the union of the two drawn
// bands is exactly what the merged band spans.
func TestRingBandsKeepsGapsVisible(t *testing.T) {
	const L, r0 = 100000, 120.0
	floor := circMinBandPx / (r0 + circHighlightW/2)   // radians
	floorBP := int(floor * float64(L) / (2 * math.Pi)) // in bases, truncated
	// A gap of floorBP bases: the drawn bands touch and merge into one
	// band spanning from the first start to the second drawn end (the
	// last part's floor reaches furthest).
	second := 1000 + floorBP
	touching := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 1000, End: 1001}}},
		{Parts: []dnadata.Interval{{Start: second, End: second + 1}}},
	}, minPxHighlight)
	if len(touching) != 1 {
		t.Fatalf("floor-covered gap: %d bands, want 1 (the drawn bands touch)", len(touching))
	}
	if b := touching[0]; math.Abs(b.StartAngle-BPAngle(1000, L)) > 1e-9 ||
		math.Abs(b.EndAngle-(BPAngle(second, L)+floor)) > 1e-9 {
		t.Fatalf("merged band %v..%v, want %v..%v (first start to last floor end)",
			b.StartAngle, b.EndAngle, BPAngle(1000, L), BPAngle(second, L)+floor)
	}
	// A gap twice the floor keeps both bands and the gap between them.
	split := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 1000, End: 1001}}},
		{Parts: []dnadata.Interval{{Start: 1000 + 2*floorBP, End: 1001 + 2*floorBP}}},
	}, minPxHighlight)
	if len(split) != 2 {
		t.Fatalf("floor-uncovered gap: %d bands, want 2", len(split))
	}
	if gap := split[1].StartAngle - split[0].EndAngle; gap <= 0 {
		t.Fatalf("bands %v..%v and %v..%v: the visible gap vanished (%v)",
			split[0].StartAngle, split[0].EndAngle, split[1].StartAngle, split[1].EndAngle, gap)
	}
}

// TestRingBandsMergeIsOrderIndependent checks that any input order of the
// same plain parts produces the same merged bands, and that the caller's
// slices keep their order and contents.
func TestRingBandsMergeIsOrderIndependent(t *testing.T) {
	const L, r0 = 20000, 110.0
	sorted := []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 500, End: 700}}},
		{Parts: []dnadata.Interval{{Start: 700, End: 900}}},
		{Parts: []dnadata.Interval{{Start: 3000, End: 3200}}},
		{Parts: []dnadata.Interval{{Start: 5000, End: 5100}}},
	}
	scrambled := []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 5000, End: 5100}}},
		{Parts: []dnadata.Interval{{Start: 700, End: 900}}},
		{Parts: []dnadata.Interval{{Start: 500, End: 700}}},
		{Parts: []dnadata.Interval{{Start: 3000, End: 3200}}},
	}
	a := ringBands(L, r0, sorted, minPxHighlight)
	b := ringBands(L, r0, scrambled, minPxHighlight)
	if len(a) != len(b) {
		t.Fatalf("band counts differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if math.Abs(a[i].StartAngle-b[i].StartAngle) > 1e-9 || math.Abs(a[i].EndAngle-b[i].EndAngle) > 1e-9 {
			t.Fatalf("band %d differs: %v..%v vs %v..%v", i,
				a[i].StartAngle, a[i].EndAngle, b[i].StartAngle, b[i].EndAngle)
		}
	}
	// The caller's request order survives untouched.
	if scrambled[0].Parts[0].Start != 5000 || scrambled[2].Parts[0].Start != 500 {
		t.Fatalf("caller's request order changed: %v", scrambled)
	}
}

// TestRingBandsCurrentStaysSeparateOnTop checks the current match: it is
// never merged into a plain run, keeps its wider minimum width, and is
// emitted after the merged plain bands so it stays visible on top — even
// when the current request came first in the input.
func TestRingBandsCurrentStaysSeparateOnTop(t *testing.T) {
	const L, r0 = 50000, 115.0
	reqs := []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 20000, End: 20001}}, Current: true},
		{Parts: []dnadata.Interval{{Start: 10000, End: 10001}}},
		{Parts: []dnadata.Interval{{Start: 10001, End: 10002}}}, // touches the previous
	}
	got := ringBands(L, r0, reqs, minPxHighlight)
	if len(got) != 2 {
		t.Fatalf("bands: %d, want 2 (one merged plain run plus the current band)", len(got))
	}
	plain, cur := got[0], got[1]
	if plain.Current || !cur.Current {
		t.Fatalf("current flags lost: plain=%v current=%v", plain.Current, cur.Current)
	}
	if math.Abs(plain.StartAngle-BPAngle(10000, L)) > 1e-9 {
		t.Fatalf("plain band starts at %v, want %v", plain.StartAngle, BPAngle(10000, L))
	}
	if math.Abs(cur.StartAngle-BPAngle(20000, L)) > 1e-9 {
		t.Fatalf("current band starts at %v, want %v", cur.StartAngle, BPAngle(20000, L))
	}
	// The current band keeps the wider minimum: on a sub-base-pixel match
	// its span is the current floor, wider than the plain floor. The plain
	// run of two touching one-base parts spans the floor plus one base —
	// the second part's floor reaches one base past the first.
	plainFloor := circMinBandPx / (r0 + circHighlightW/2)
	curFloor := circCurrentMinBandPx / (r0 + circHighlightW/2)
	oneBase := 2 * math.Pi / float64(L)
	if sp := plain.EndAngle - plain.StartAngle; math.Abs(sp-(plainFloor+oneBase)) > 1e-9 {
		t.Fatalf("plain band span %v, want plain floor plus one base %v", sp, plainFloor+oneBase)
	}
	if sp := cur.EndAngle - cur.StartAngle; math.Abs(sp-curFloor) > 1e-9 {
		t.Fatalf("current band span %v, want the current floor %v", sp, curFloor)
	}
}

// TestRingBandsOriginAndFullTurn checks the ring geometry at the origin and
// at a full turn: parts of wrapped matches never merge across the origin,
// and a run covering the whole record becomes exactly one full-turn band
// whose annulus polygon closes without a slit.
func TestRingBandsOriginAndFullTurn(t *testing.T) {
	const L, r0 = 30000, 105.0
	// Wrapped parts from two different requests stay separate.
	wrapped := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: L - 5, End: L}}},
		{Parts: []dnadata.Interval{{Start: 0, End: 5}}},
	}, minPxHighlight)
	if len(wrapped) != 2 {
		t.Fatalf("wrapped parts: %d bands, want 2 (never merged across the origin)", len(wrapped))
	}
	if math.Abs(wrapped[0].StartAngle-BPAngle(L-5, L)) > 1e-9 {
		t.Fatalf("wrapped band start %v, want %v", wrapped[0].StartAngle, BPAngle(L-5, L))
	}
	if math.Abs(wrapped[1].StartAngle-BPAngle(0, L)) > 1e-9 {
		t.Fatalf("wrap second band start %v, want %v", wrapped[1].StartAngle, BPAngle(0, L))
	}
	// Two touching half-record parts merge into exactly one full turn.
	full := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 0, End: L / 2}}},
		{Parts: []dnadata.Interval{{Start: L / 2, End: L}}},
	}, minPxHighlight)
	if len(full) != 1 {
		t.Fatalf("full-turn merge: %d bands, want 1", len(full))
	}
	span := full[0].EndAngle - full[0].StartAngle
	if math.Abs(span-2*math.Pi) > 1e-9 {
		t.Fatalf("full-turn band span %v, want exactly %v (no overlap, no slit)", span, 2*math.Pi)
	}
	// A run whose floor reaches past the origin — the coordinate union is
	// 45 bases short of the record, the drawn union is more than a full
	// turn — also clamps to exactly one turn.
	past := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 0, End: 29000}}},
		{Parts: []dnadata.Interval{{Start: 28900, End: 29950}}},
		{Parts: []dnadata.Interval{{Start: 29950, End: 29955}}},
	}, minPxHighlight)
	if len(past) != 1 {
		t.Fatalf("floor-overshoot merge: %d bands, want 1", len(past))
	}
	if span := past[0].EndAngle - past[0].StartAngle; math.Abs(span-2*math.Pi) > 1e-9 {
		t.Fatalf("overshoot band span %v, want exactly %v", span, 2*math.Pi)
	}
}

// TestRingBandsCurrentOnTopWhenNothingMerges checks the no-merge paths:
// when the plain bands do not merge with each other — exactly one plain
// part, or several parts far apart — the current band is still emitted
// last, on top. SearchHighlights orders requests genomically, so with the
// current match first a later plain band would otherwise overlap and
// partly paint over the wider current band.
func TestRingBandsCurrentOnTopWhenNothingMerges(t *testing.T) {
	const L, r0 = 50000, 115.0
	plainFloor := circMinBandPx / (r0 + circHighlightW/2)
	curFloor := circCurrentMinBandPx / (r0 + circHighlightW/2)
	// Exactly one plain part, adjacent to the current match: one base is
	// far below the plain floor, so its drawn band starts inside the
	// current band and the two overlap.
	single := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 20000, End: 20001}}, Current: true},
		{Parts: []dnadata.Interval{{Start: 20001, End: 20002}}},
	}, minPxHighlight)
	if len(single) != 2 {
		t.Fatalf("bands: %d, want 2 (one plain plus the current band)", len(single))
	}
	plain, cur := single[0], single[1]
	if plain.Current || !cur.Current {
		t.Fatalf("current band is not last: plain=%v current=%v", plain.Current, cur.Current)
	}
	if cur.EndAngle <= plain.StartAngle {
		t.Fatalf("no overlap to regress: current ends at %v, plain starts at %v", cur.EndAngle, plain.StartAngle)
	}
	if math.Abs(plain.StartAngle-BPAngle(20001, L)) > 1e-9 ||
		math.Abs(plain.EndAngle-(BPAngle(20001, L)+plainFloor)) > 1e-9 {
		t.Fatalf("plain band %v..%v, want %v..%v", plain.StartAngle, plain.EndAngle,
			BPAngle(20001, L), BPAngle(20001, L)+plainFloor)
	}
	if math.Abs(cur.StartAngle-BPAngle(20000, L)) > 1e-9 ||
		math.Abs(cur.EndAngle-(BPAngle(20000, L)+curFloor)) > 1e-9 {
		t.Fatalf("current band %v..%v, want %v..%v", cur.StartAngle, cur.EndAngle,
			BPAngle(20000, L), BPAngle(20000, L)+curFloor)
	}
	// Two plain parts far apart do not merge with each other either; the
	// one adjacent to the current match still overlaps it and stays below
	// the current band in draw order.
	pairs := ringBands(L, r0, []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 20000, End: 20001}}, Current: true},
		{Parts: []dnadata.Interval{{Start: 20001, End: 20002}}},
		{Parts: []dnadata.Interval{{Start: 30000, End: 30001}}},
	}, minPxHighlight)
	if len(pairs) != 3 {
		t.Fatalf("bands: %d, want 3 (two plain bands plus the current band)", len(pairs))
	}
	if pairs[1].StartAngle <= pairs[0].EndAngle {
		t.Fatalf("plain bands %v..%v and %v..%v touch: they should not merge here",
			pairs[0].StartAngle, pairs[0].EndAngle, pairs[1].StartAngle, pairs[1].EndAngle)
	}
	if pairs[0].Current || pairs[1].Current || !pairs[2].Current {
		t.Fatal("current band is not last")
	}
	if math.Abs(pairs[0].StartAngle-BPAngle(20001, L)) > 1e-9 ||
		math.Abs(pairs[1].StartAngle-BPAngle(30000, L)) > 1e-9 ||
		math.Abs(pairs[2].StartAngle-BPAngle(20000, L)) > 1e-9 {
		t.Fatalf("band starts %v/%v/%v, want %v/%v/%v",
			pairs[0].StartAngle, pairs[1].StartAngle, pairs[2].StartAngle,
			BPAngle(20001, L), BPAngle(30000, L), BPAngle(20000, L))
	}
	if pairs[2].EndAngle <= pairs[0].StartAngle {
		t.Fatal("current band does not overlap the adjacent plain band")
	}
}
