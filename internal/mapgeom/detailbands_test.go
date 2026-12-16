package mapgeom

import (
	"math"
	"reflect"
	"testing"
	"unicode/utf8"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// The details-panel band layout must be deterministic and non-overlapping:
// overlapping annotations stack on separate lanes (the same lanes the map
// views use), every part of a composite stays on one lane and selects the
// whole feature from any visible part, and a band end shows an arrow head
// only at a visible biological end — every clipped end gets a continuation
// mark instead, with the gap left empty.

const (
	testBandGutter = 10.0
	testBandColW   = 1.0
)

// shortMeasurer measures like runeMeasurer but with the height of the band
// label font, so the fit test can actually place labels.
type shortMeasurer struct{}

func (shortMeasurer) Measure(s string) (float64, float64) {
	return 6 * float64(utf8.RuneCountInString(s)), 8
}

func detailBandsOptions() DetailBandsOptions {
	return DetailBandsOptions{Gutter: testBandGutter, ColW: testBandColW, BandLaneH: 10}
}

func layoutDemoRows(rec *dnadata.Record, rows []DetailBandRow) int {
	return LayoutDetailBands(rec, rows, detailBandsOptions())
}

func bandsByID(rows []DetailBandRow, id string) []DetailBand {
	var out []DetailBand
	for ri := range rows {
		for bi := range rows[ri].Bands {
			if rows[ri].Bands[bi].FeatureID == id {
				out = append(out, rows[ri].Bands[bi])
			}
		}
	}
	return out
}

func midOf(b DetailBand) Point {
	return Point{X: (b.X0 + b.X1) / 2, Y: (b.Y0 + b.Y1) / 2}
}

// TestDetailBandsLanesMatchMapAndDoNotOverlap checks the shared lane
// assignment: the bands reuse the map lanes, composite parts stay together
// and no two bands of a row overlap.
func TestDetailBandsLanesMatchMapAndDoNotOverlap(t *testing.T) {
	rec := demoRecord()
	lanes := assignLanes(rec)
	rows := []DetailBandRow{{Start: 0, End: rec.Length()}}
	n := layoutDemoRows(rec, rows)
	if n < 2 {
		t.Fatalf("the overlapping demo features must need at least 2 lanes, got %d", n)
	}
	for ri := range rows {
		for bi := range rows[ri].Bands {
			b := rows[ri].Bands[bi]
			if b.Lane != lanes[b.FeatureID] {
				t.Fatalf("band %s lane %d, map lanes give %d", b.FeatureID, b.Lane, lanes[b.FeatureID])
			}
		}
		// No overlap inside the row on the same lane: overlapping features
		// stack on separate lanes instead of merging.
		for i := 0; i < len(rows[ri].Bands); i++ {
			for j := i + 1; j < len(rows[ri].Bands); j++ {
				a, c := rows[ri].Bands[i], rows[ri].Bands[j]
				if a.FeatureID == c.FeatureID || a.Lane != c.Lane {
					continue // parts of one feature; different lanes may overlap in x
				}
				if a.X0 < c.X1 && c.X0 < a.X1 {
					t.Fatalf("bands %s and %s overlap on lane %d in row [%d,%d)",
						a.FeatureID, c.FeatureID, a.Lane, rows[ri].Start, rows[ri].End)
				}
			}
		}
	}
	// The origin join keeps one lane for all its parts.
	parts := bandsByID(rows, "E")
	if len(parts) != 2 {
		t.Fatalf("feature E must show two parts, got %d", len(parts))
	}
	if parts[0].Lane != parts[1].Lane {
		t.Fatalf("join parts must share a lane: %d vs %d", parts[0].Lane, parts[1].Lane)
	}
	// A and E's first part overlap in bases 100..300: they must sit on
	// different lanes, which is what keeps the row readable.
	a := bandsByID(rows, "A")[0]
	var ePart1 DetailBand
	for _, b := range parts {
		if b.Part.Start == 0 {
			ePart1 = b
		}
	}
	if !(a.X0 < ePart1.X1 && ePart1.X0 < a.X1) {
		t.Fatal("A and E's first part must overlap in x")
	}
	if a.Lane == ePart1.Lane {
		t.Fatalf("overlapping A and E must stack on different lanes, both %d", a.Lane)
	}
}

// TestDetailBandsDeterministic checks that the layout depends only on the
// record and the row windows: two passes produce identical geometry.
func TestDetailBandsDeterministic(t *testing.T) {
	rec := demoRecord()
	rowsA := []DetailBandRow{{Start: 0, End: rec.Length()}}
	rowsB := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rowsA)
	layoutDemoRows(rec, rowsB)
	AssignDetailBandLabels(rowsA, rec, 10, shortMeasurer{})
	AssignDetailBandLabels(rowsB, rec, 10, shortMeasurer{})
	if !reflect.DeepEqual(rowsA, rowsB) {
		t.Fatal("two layout passes of the same record must be identical")
	}
	// Relayouting the same rows must not duplicate bands.
	layoutDemoRows(rec, rowsA)
	if len(rowsA[0].Bands) != len(rowsB[0].Bands) {
		t.Fatalf("relayout changed the band count: %d vs %d", len(rowsA[0].Bands), len(rowsB[0].Bands))
	}
}

// TestDetailBandsHitEitherPartSelectsWholeFeature checks the hit bounds:
// any visible part of a composite feature selects the whole feature, and a
// point off the bands hits nothing.
func TestDetailBandsHitEitherPartSelectsWholeFeature(t *testing.T) {
	rec := demoRecord()
	rows := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rows)
	for _, b := range bandsByID(rows, "E") {
		if id, ok := HitDetailBands(rows, midOf(b)); !ok || id != "E" {
			t.Fatalf("hitting E's part %v must select E, got (%s,%v)", b.Part, id, ok)
		}
	}
	// Single-part feature: the band body hits.
	b := bandsByID(rows, "B")[0]
	if id, ok := HitDetailBands(rows, midOf(b)); !ok || id != "B" {
		t.Fatalf("hitting B's band must select B, got (%s,%v)", id, ok)
	}
	// A point below the band area hits nothing.
	below := Point{X: midOf(b).X, Y: b.Y1 + 1}
	if _, ok := HitDetailBands(rows, below); ok {
		t.Fatal("a point below the bands must not hit")
	}
	// The gutter left of the first column hits nothing.
	if _, ok := HitDetailBands(rows, Point{X: testBandGutter - 2, Y: b.Y0 + 1}); ok {
		t.Fatal("the coordinate gutter must not hit a band")
	}
}

// TestDetailBandsHeadAtVisibleBiologicalEnd checks the arrow heads: the
// head sits at the biological terminal end (from the strand and the
// feature's TerminalPart), only while that end lies inside the row.
func TestDetailBandsHeadAtVisibleBiologicalEnd(t *testing.T) {
	rec := demoRecord()
	rows := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rows)

	// A: forward, fully visible — head at the right end, body trimmed.
	a := bandsByID(rows, "A")[0]
	if len(a.Head) != 3 || math.Abs(a.Head[0].X-a.X1) > 1e-9 || a.Head[0].Y != (a.Y0+a.Y1)/2 {
		t.Fatalf("A must carry a right-end head, got %v", a.Head)
	}
	if a.BodyX1 >= a.X1 || a.BodyX0 != a.X0 {
		t.Fatalf("A body must stop at the head: %v..%v of %v..%v", a.BodyX0, a.BodyX1, a.X0, a.X1)
	}
	// F: reverse — head at the left end.
	f := bandsByID(rows, "F")[0]
	if len(f.Head) != 3 || math.Abs(f.Head[0].X-f.X0) > 1e-9 {
		t.Fatalf("F must carry a left-end head, got %v", f.Head)
	}
	if f.BodyX0 <= f.X0 || f.BodyX1 != f.X1 {
		t.Fatalf("F body must start at the head: %v..%v of %v..%v", f.BodyX0, f.BodyX1, f.X0, f.X1)
	}
	// G: unknown direction — no head at all.
	if g := bandsByID(rows, "G")[0]; len(g.Head) != 0 {
		t.Fatalf("unknown direction must not get a head, got %v", g.Head)
	}
	// E part 1 is the biological terminal part (TerminalPart=1, forward):
	// head at its right end even though it joins the ring origin.
	eParts := bandsByID(rows, "E")
	var term, join DetailBand
	for _, b := range eParts {
		if b.Part.Start == 0 {
			term = b
		} else {
			join = b
		}
	}
	if len(term.Head) != 3 || math.Abs(term.Head[0].X-term.X1) > 1e-9 {
		t.Fatalf("terminal part of E must carry a right-end head, got %v", term.Head)
	}
	if len(join.Head) != 0 {
		t.Fatalf("non-terminal part of E must not carry a head, got %v", join.Head)
	}
}

// TestDetailBandsClippedEndsGetContinuationNotHead checks the row-edge
// clips: an end clipped by the row window gets a continuation mark and no
// head, and the gap at the clipped edge stays empty.
func TestDetailBandsClippedEndsGetContinuationNotHead(t *testing.T) {
	rec := demoRecord()

	// Row [1000,2000): B is clipped at its left (start 950) and reverse,
	// so its biological end is outside the row: no head, left notch only.
	rows := []DetailBandRow{{Start: 1000, End: 2000}}
	layoutDemoRows(rec, rows)
	b := bandsByID(rows, "B")[0]
	if !b.ContLeft || b.ContRight {
		t.Fatalf("B clipped at the row start: ContLeft=%v ContRight=%v", b.ContLeft, b.ContRight)
	}
	if len(b.Head) != 0 {
		t.Fatalf("B's clipped biological end must not get a head, got %v", b.Head)
	}
	if math.Abs(b.X0-(testBandGutter+(1000-1000)*testBandColW)) > 1e-9 {
		t.Fatalf("B must be clipped to the row: X0=%v", b.X0)
	}
	// C is clipped at its right (end 2300) and forward: no head, right
	// notch only.
	c := bandsByID(rows, "C")[0]
	if !c.ContRight || c.ContLeft {
		t.Fatalf("C clipped at the row end: ContLeft=%v ContRight=%v", c.ContLeft, c.ContRight)
	}
	if len(c.Head) != 0 {
		t.Fatalf("C's clipped biological end must not get a head, got %v", c.Head)
	}
	if math.Abs(c.X1-(testBandGutter+(2000-1000)*testBandColW)) > 1e-9 {
		t.Fatalf("C must be clipped to the row: X1=%v", c.X1)
	}

	// Row [800,1600): A shows its real right end (head) while its left end
	// is clipped (notch) — head and continuation coexist, never swapped.
	rows = []DetailBandRow{{Start: 800, End: 1600}}
	layoutDemoRows(rec, rows)
	a := bandsByID(rows, "A")[0]
	if !a.ContLeft {
		t.Fatal("A's left end clipped at the row start must get a continuation mark")
	}
	if a.ContRight {
		t.Fatal("A's right end is its real biological end: no continuation mark")
	}
	if len(a.Head) != 3 || math.Abs(a.Head[0].X-a.X1) > 1e-9 {
		t.Fatalf("A must keep its real head at the visible end, got %v", a.Head)
	}
}

// TestDetailBandsJoinContinuationMarks checks the join ends of a composite:
// the part boundaries inside the feature get continuation marks, and the
// biological ends keep their heads.
func TestDetailBandsJoinContinuationMarks(t *testing.T) {
	rec := demoRecord()
	rows := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rows)
	eParts := bandsByID(rows, "E")
	var join, term DetailBand
	for _, b := range eParts {
		if b.Part.Start == 0 {
			term = b
		} else {
			join = b
		}
	}
	// The first part ends at the record edge and joins the second: right
	// notch, no head (it is not the terminal part), no left mark.
	if !join.ContRight || join.ContLeft || len(join.Head) != 0 {
		t.Fatalf("E join part: ContLeft=%v ContRight=%v head=%v", join.ContLeft, join.ContRight, join.Head)
	}
	// The terminal part joins the first at its left: left notch next to the
	// head at its right end.
	if !term.ContLeft || term.ContRight {
		t.Fatalf("E terminal part: ContLeft=%v ContRight=%v", term.ContLeft, term.ContRight)
	}
	if len(term.Head) != 3 {
		t.Fatalf("E terminal part must keep its head, got %v", term.Head)
	}
	// A fully visible single-part feature carries no marks at all.
	if g := bandsByID(rows, "G")[0]; g.ContLeft || g.ContRight {
		t.Fatalf("G fully visible: ContLeft=%v ContRight=%v", g.ContLeft, g.ContRight)
	}
}

// TestDetailBandsLaneCountBoundedByVisibleRows checks that the row block is
// not inflated to the whole-record lane maximum: a record needing three
// lanes overall shows one lane on a row that only sees a single band.
func TestDetailBandsLaneCountBoundedByVisibleRows(t *testing.T) {
	rec := &dnadata.Record{
		Name:     "lanes",
		Topology: dnadata.TopologyLinear,
		Sequence: "ACGT",
		Features: []dnadata.Feature{
			{ID: "1", Name: "one", Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 0, End: 100}}},
			{ID: "2", Name: "two", Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 50, End: 150}}},
			{ID: "3", Name: "three", Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 80, End: 200}}},
			{ID: "4", Name: "four", Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 9000, End: 9100}}},
			{ID: "5", Name: "five", Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 9500, End: 9600}}},
		},
	}
	maxLane := 0
	for _, l := range assignLanes(rec) {
		if l+1 > maxLane {
			maxLane = l + 1
		}
	}
	if maxLane != 3 {
		t.Fatalf("fixture must need 3 lanes overall, got %d", maxLane)
	}
	// The far row sees only feature 4, alone on its lane.
	rows := []DetailBandRow{{Start: 9000, End: 9200}}
	if n := layoutDemoRows(rec, rows); n != 1 {
		t.Fatalf("row seeing one band must use 1 lane, got %d (record max %d)", n, maxLane)
	}
	// The near row sees features 1, 2 and 3 on three lanes.
	rows = []DetailBandRow{{Start: 0, End: 300}}
	if n := layoutDemoRows(rec, rows); n != 3 {
		t.Fatalf("row seeing the overlapping trio must use 3 lanes, got %d", n)
	}
}

// TestDetailBandsLabelFitsOnlyWhenMeasured checks the label rule: the name
// is drawn inside the widest band of a feature only when the measured text
// fits; a feature without a fitting band gets no label (the tooltip
// carries the name on hover instead).
func TestDetailBandsLabelFitsOnlyWhenMeasured(t *testing.T) {
	rec := demoRecord()
	rows := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rows)
	AssignDetailBandLabels(rows, rec, 10, shortMeasurer{})

	// «Участок A» is 9 runes → 54 px wide; A's band is 800 px: it fits.
	a := bandsByID(rows, "A")[0]
	if a.Label == nil {
		t.Fatal("A's wide band must carry its label")
	}
	if a.Label.Text != "Участок A" {
		t.Fatalf("label text = %q", a.Label.Text)
	}
	if a.Label.X < a.X0 || a.Label.X+a.Label.W > a.X1 {
		t.Fatalf("label must stay inside the band: %v in %v..%v", a.Label, a.X0, a.X1)
	}
	// A composite gets exactly one label, on its widest band (E part 0,
	// 400 bases, vs 300 bases for the terminal part).
	eParts := bandsByID(rows, "E")
	labeled := 0
	for _, b := range eParts {
		if b.Label != nil {
			labeled++
			if b.Part.Start != 4600 {
				t.Fatalf("E's label must sit on the widest band, got part %v", b.Part)
			}
		}
	}
	if labeled != 1 {
		t.Fatalf("a composite feature must carry exactly one label, got %d", labeled)
	}
	// D is one base wide: with a 1px column its band is ~1px, far below
	// the measured text width: no label.
	if d := bandsByID(rows, "D")[0]; d.Label != nil {
		t.Fatalf("D's one-base band must not carry a label, got %v", d.Label)
	}
	// A measurer that reports text too wide for every band leaves all
	// bands unlabeled.
	wide := wideMeasurer{}
	rows2 := []DetailBandRow{{Start: 0, End: rec.Length()}}
	layoutDemoRows(rec, rows2)
	AssignDetailBandLabels(rows2, rec, 10, wide)
	for ri := range rows2 {
		for bi := range rows2[ri].Bands {
			if rows2[ri].Bands[bi].Label != nil {
				t.Fatalf("no label may fit a too-wide measurer: %v", rows2[ri].Bands[bi].Label)
			}
		}
	}
}

type wideMeasurer struct{}

func (wideMeasurer) Measure(string) (float64, float64) { return 1e6, 8 }

// TestDetailBandsAlignedWithColumns checks the one-to-one mapping onto the
// sequence columns: a band [s,e) inside a row starts at the same x as the
// base letter and keeps the column width.
func TestDetailBandsAlignedWithColumns(t *testing.T) {
	rec := demoRecord()
	rows := []DetailBandRow{{Start: 500, End: 700}}
	layoutDemoRows(rec, rows)
	a := bandsByID(rows, "A")[0]
	// A covers 100..900, clipped to the row 500..700.
	if a.Part.Start != 500 || a.Part.End != 700 {
		t.Fatalf("A must be clipped to the row: %v", a.Part)
	}
	if math.Abs(a.X0-testBandGutter) > 1e-9 {
		t.Fatalf("band must start at the row's first column: X0=%v", a.X0)
	}
	if math.Abs(a.X1-(testBandGutter+200*testBandColW)) > 1e-9 {
		t.Fatalf("band must end at the row's last column: X1=%v", a.X1)
	}
}
