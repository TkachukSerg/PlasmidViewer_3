package mapgeom

// The restriction spacing tests pin the display-only contracts of the two
// spacing options (Options.RestrictionLabelOffset, Options.RestrictionTrackOffset):
// the zero values reproduce the current layout exactly; the label offset
// moves only the enzyme-name labels (radially on the ring, horizontally in
// the linear view) while the marks, the tracks and the ring axis stay put;
// the track offset moves only the ring's restriction track (and its marks
// and labels together) away from the outer annotation tracks while the axis
// radius stays untouched — the gap to the arcs genuinely changes instead of
// the ring shrinking with it — and the linear view ignores it. The
// fixtures fabricate screen/interval inputs only — no sequence content, no
// motif scan, no catalog.

import (
	"math"
	"reflect"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// gapEps is the float tolerance of the exact-pixel spacing assertions.
const gapEps = 1e-9

// gapSites fabricates one synthetic neutral occurrence — a two-rune name,
// no biology, no catalog — at the three-o'clock position of the ring
// (base ≈ L/4): the mark sits on the right of the widget where the label
// has room to move radially, and the short name keeps the default label
// spot clear of the mark's own clearance box at every bounded offset, so
// the tests measure the intended candidate spot and not a fallback one.
func gapSites() []RestrictionSite {
	return []RestrictionSite{{
		Enzyme:  "X1",
		Color:   restrictionColorOf,
		Parts:   []dnadata.Interval{{Start: 1250, End: 1256}},
		Reverse: false,
	}}
}

// markRadius returns the distance of a mark from the layout centre.
func markRadius(l *CircularLayout, m RestrictionMark) float64 {
	return math.Hypot(m.X-l.Center.X, m.Y-l.Center.Y)
}

// labelMarkDistance returns the distance between the single accepted
// restriction label and the mark carrying its enzyme.
func labelMarkDistance(t *testing.T, l *CircularLayout) float64 {
	t.Helper()
	if len(l.RestrictionLabels) != 1 || len(l.Restrictions) != 1 {
		t.Fatalf("fixture: %d labels and %d marks: want exactly one of each",
			len(l.RestrictionLabels), len(l.Restrictions))
	}
	lab, m := l.RestrictionLabels[0], l.Restrictions[0]
	if lab.Text != m.Enzyme {
		t.Fatalf("label %q does not belong to mark %q", lab.Text, m.Enzyme)
	}
	return math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y)
}

// TestRestrictionGapZeroKeepsCurrentLayout pins the default contract: the
// zero values of both spacing options reproduce the current layout
// exactly — the explicitly-zeroed options and the untouched options lay
// out identically on the ring and on the linear map.
func TestRestrictionGapZeroKeepsCurrentLayout(t *testing.T) {
	rec := layerRecord()
	view := FullView(rec.Length())

	ring := testOptions(800, 600)
	ring.Restriction = gapSites()
	want := LayoutCircular(rec, "", ring)
	zero := ring
	zero.RestrictionLabelOffset = 0
	zero.RestrictionTrackOffset = 0
	if got := LayoutCircular(rec, "", zero); !reflect.DeepEqual(got, want) {
		t.Fatal("explicit zero spacing options changed the ring layout")
	}

	lin := testOptions(800, 600)
	lin.Restriction = gapSites()
	wantLin := LayoutLinear(rec, "", view, lin)
	zeroLin := lin
	zeroLin.RestrictionLabelOffset = 0
	zeroLin.RestrictionTrackOffset = 0
	if got := LayoutLinear(rec, "", view, zeroLin); !reflect.DeepEqual(got, wantLin) {
		t.Fatal("explicit zero spacing options changed the linear layout")
	}
}

// gapPair returns the single accepted restriction label and the mark
// carrying its enzyme.
func gapPair(t *testing.T, l *CircularLayout) (Label, RestrictionMark) {
	t.Helper()
	if len(l.RestrictionLabels) != 1 || len(l.Restrictions) != 1 {
		t.Fatalf("fixture: %d labels and %d marks: want exactly one of each",
			len(l.RestrictionLabels), len(l.Restrictions))
	}
	lab, m := l.RestrictionLabels[0], l.Restrictions[0]
	if lab.Text != m.Enzyme {
		t.Fatalf("label %q does not belong to mark %q", lab.Text, m.Enzyme)
	}
	return lab, m
}

// diamondGap returns the exact separation of a diamond mark from an
// axis-aligned label box: the nearest horizontal and vertical distances
// from the mark centre to the box. The diamond |u|+|v| <= R clears the
// box when the two distances sum to at least R — touching allowed — so
// this checks the painted footprint, not the conservative bounding box.
func diamondGap(m RestrictionMark, box Rect) float64 {
	dx := 0.0
	if box.X0 > m.X {
		dx = box.X0 - m.X
	} else if box.X1 < m.X {
		dx = m.X - box.X1
	}
	dy := 0.0
	if box.Y0 > m.Y {
		dy = box.Y0 - m.Y
	} else if box.Y1 < m.Y {
		dy = m.Y - box.Y1
	}
	return dx + dy
}

// labelFlushFloor returns the radial distance the negative-offset clamp
// targets: the nearest radius at which the axis-aligned label box clears
// the conservative box of its own diamond along the mark angle — the
// closest safe spot, the flush floor of the slider.
func labelFlushFloor(l *CircularLayout, lab Label, m RestrictionMark) float64 {
	ang := math.Atan2(m.Y-l.Center.Y, m.X-l.Center.X)
	tw, th := lab.Box.X1-lab.Box.X0, lab.Box.Y1-lab.Box.Y0
	flush := math.Inf(1)
	if c := math.Abs(math.Cos(ang)); c > 0 {
		if v := (tw/2 + m.R) / c; v < flush {
			flush = v
		}
	}
	if s := math.Abs(math.Sin(ang)); s > 0 {
		if v := (th/2 + m.R) / s; v < flush {
			flush = v
		}
	}
	return flush
}

// TestRestrictionLabelOffsetRingRadial covers the ring label spacing:
// positive offsets shift the label radially away from its mark by exactly
// the value, while the marks, the tracks and the ring axis stay where they
// are, so the adjustment changes the actual spacing instead of shrinking
// the ring with it. Negative offsets place the label at the flush floor:
// the closest safe spot against the mark's own painted footprint —
// measurably closer than the default spot, never overlapping the diamond.
func TestRestrictionLabelOffsetRingRadial(t *testing.T) {
	rec := layerRecord()
	base := testOptions(800, 600)
	base.Restriction = gapSites()
	lay0 := LayoutCircular(rec, "", base)
	d0 := labelMarkDistance(t, lay0)

	for _, off := range []float64{20} {
		opts := base
		opts.RestrictionLabelOffset = off
		lay := LayoutCircular(rec, "", opts)
		// The marks themselves never move with the label spacing.
		if !reflect.DeepEqual(lay.Restrictions, lay0.Restrictions) {
			t.Fatalf("offset %v: the label spacing moved the restriction marks", off)
		}
		if lay.AxisRadius != lay0.AxisRadius {
			t.Fatalf("offset %v: the label spacing shrank the ring (axis %v vs %v)",
				off, lay.AxisRadius, lay0.AxisRadius)
		}
		if !reflect.DeepEqual(arcSignature(lay), arcSignature(lay0)) {
			t.Fatalf("offset %v: the label spacing moved the feature arcs", off)
		}
		got := labelMarkDistance(t, lay)
		if math.Abs(got-d0-off) > gapEps {
			t.Fatalf("offset %v: label-mark distance %v, want %v (the default spot ± the offset)", off, got, d0+off)
		}
	}

	// Negative offsets: the label stays placed at the flush floor instead
	// of being rejected to the fallback candidate. The floor is reached at
	// -3 — the slider minimum, where the clearance padding bottoms out at
	// zero — so -5 (defensive, below the UI minimum) lands on the identical
	// geometry; the tightening over the old behaviour is that the label now
	// sits at the closest safe distance instead of +15 px farther out.
	for _, off := range []float64{-3, -5} {
		opts := base
		opts.RestrictionLabelOffset = off
		lay := LayoutCircular(rec, "", opts)
		if !reflect.DeepEqual(lay.Restrictions, lay0.Restrictions) {
			t.Fatalf("offset %v: the label spacing moved the restriction marks", off)
		}
		if lay.AxisRadius != lay0.AxisRadius {
			t.Fatalf("offset %v: the label spacing shrank the ring (axis %v vs %v)",
				off, lay.AxisRadius, lay0.AxisRadius)
		}
		if !reflect.DeepEqual(arcSignature(lay), arcSignature(lay0)) {
			t.Fatalf("offset %v: the label spacing moved the feature arcs", off)
		}
		lab, m := gapPair(t, lay)
		got := math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y)
		if got >= d0 {
			t.Fatalf("offset %v: label-mark distance %v, want measurably closer than the default %v",
				off, got, d0)
		}
		// The painted diamond footprint is never overlapped: the exact
		// nearest-corner separation must reach at least the diamond radius.
		if g := diamondGap(m, lab.Box); g < m.R-1e-6 {
			t.Fatalf("offset %v: label box overlaps its own diamond footprint (exact separation %.4f < R %.1f)",
				off, g, m.R)
		}
		// And it sits exactly on the flush floor — no farther, no closer.
		if want := labelFlushFloor(lay, lab, m); math.Abs(got-want) > 0.01 {
			t.Fatalf("offset %v: label-mark distance %v, want the flush floor %v", off, got, want)
		}
	}
	// The two spacings are independent options: moving the track leaves
	// the label spacing to the mark untouched (the label simply travels
	// with its mark).
	onlyTrack := base
	onlyTrack.RestrictionTrackOffset = 20
	trk := LayoutCircular(rec, "", onlyTrack)
	if got := labelMarkDistance(t, trk); math.Abs(got-d0) > gapEps {
		t.Fatalf("the track spacing changed the label spacing from %v to %v", d0, got)
	}
}

// TestRestrictionLabelOffsetRingAngled pins the flush floor at an angled
// ring position: the mark near 45° exercises the axis-aligned label box
// against the diamond diagonally, where the conservative clamp sits well
// outside the exact diamond contact but is still the closest spot safe for
// every other obstacle. The negative offset must place the label closer
// than the default spot, never overlap the diamond's painted footprint,
// and land on the conservative flush floor.
func TestRestrictionLabelOffsetRingAngled(t *testing.T) {
	rec := layerRecord()
	base := testOptions(800, 600)
	base.Restriction = []RestrictionSite{{
		Enzyme:  "X1",
		Color:   restrictionColorOf,
		Parts:   []dnadata.Interval{{Start: 1875, End: 1881}},
		Reverse: false,
	}}
	lay0 := LayoutCircular(rec, "", base)
	d0 := labelMarkDistance(t, lay0)

	opts := base
	opts.RestrictionLabelOffset = -5
	lay := LayoutCircular(rec, "", opts)
	if !reflect.DeepEqual(lay.Restrictions, lay0.Restrictions) {
		t.Fatal("the label spacing moved the restriction marks")
	}
	if lay.AxisRadius != lay0.AxisRadius {
		t.Fatalf("the label spacing shrank the ring (axis %v vs %v)", lay.AxisRadius, lay0.AxisRadius)
	}
	if !reflect.DeepEqual(arcSignature(lay), arcSignature(lay0)) {
		t.Fatal("the label spacing moved the feature arcs")
	}
	lab, m := gapPair(t, lay)
	got := math.Hypot(lab.Center.X-m.X, lab.Center.Y-m.Y)
	if got >= d0 {
		t.Fatalf("angled offset -5: label-mark distance %v, want measurably closer than the default %v", got, d0)
	}
	if g := diamondGap(m, lab.Box); g < m.R-1e-6 {
		t.Fatalf("angled offset -5: label box overlaps its own diamond footprint (exact separation %.4f < R %.1f)", g, m.R)
	}
	if want := labelFlushFloor(lay, lab, m); math.Abs(got-want) > 0.01 {
		t.Fatalf("angled offset -5: label-mark distance %v, want the flush floor %v", got, want)
	}
}

// TestRestrictionLabelOffsetLinearHorizontal covers the linear label
// spacing: the offset shifts the label horizontally by exactly the value
// while the marks stay put, and the ring-only track spacing is ignored on
// the linear map entirely.
func TestRestrictionLabelOffsetLinearHorizontal(t *testing.T) {
	rec := layerRecord()
	view := FullView(rec.Length())
	base := testOptions(800, 600)
	base.Restriction = gapSites()
	lay0 := LayoutLinear(rec, "", view, base)
	if len(lay0.RestrictionLabels) != 1 || len(lay0.Restrictions) != 1 {
		t.Fatalf("fixture: %d labels and %d marks", len(lay0.RestrictionLabels), len(lay0.Restrictions))
	}
	x0 := lay0.RestrictionLabels[0].Center.X

	for _, off := range []float64{20, -3} {
		opts := base
		opts.RestrictionLabelOffset = off
		lay := LayoutLinear(rec, "", view, opts)
		if !reflect.DeepEqual(lay.Restrictions, lay0.Restrictions) {
			t.Fatalf("offset %v: the label spacing moved the restriction marks", off)
		}
		if len(lay.RestrictionLabels) != 1 {
			t.Fatalf("offset %v: %d labels: the default spot must stay placed at every bounded value", off, len(lay.RestrictionLabels))
		}
		if got := lay.RestrictionLabels[0].Center.X - x0; math.Abs(got-off) > gapEps {
			t.Fatalf("offset %v: label shifted by %v, want exactly the offset", off, got)
		}
	}

	// Below the flush floor the linear label cannot tighten further: at the
	// new minimum -5 the label box already sits tip-to-tip with the diamond
	// (cx clamped to x + SiteMarkR + tw/2), so the shift saturates at the
	// floor value instead of following the offset one pixel further.
	floorOpts := base
	floorOpts.RestrictionLabelOffset = -5
	floorLay := LayoutLinear(rec, "", view, floorOpts)
	if len(floorLay.RestrictionLabels) != 1 {
		t.Fatalf("offset -5: %d labels: the flush floor must stay placed", len(floorLay.RestrictionLabels))
	}
	if got := floorLay.RestrictionLabels[0].Center.X - x0; math.Abs(got-(-3)) > gapEps {
		t.Fatalf("offset -5: linear label shifted by %v, want the flush floor shift -3", got)
	}

	// The track spacing is ring-only: the linear layout ignores it.
	opts := base
	opts.RestrictionTrackOffset = 20
	if got := LayoutLinear(rec, "", view, opts); !reflect.DeepEqual(got, lay0) {
		t.Fatal("the ring-only track spacing changed the linear layout")
	}
}

// TestRestrictionTrackOffsetRingPushesMarksOut covers the ring track
// spacing: the marks move radially away from the outer annotation tracks
// by exactly the value — up and down — while the axis radius and every
// feature arc stay untouched, the labels keep their distance to their own
// marks, the highlight bands track the moved track and the mark hit region
// follows the drawn position.
func TestRestrictionTrackOffsetRingPushesMarksOut(t *testing.T) {
	rec := layerRecord()
	base := testOptions(800, 600)
	base.Restriction = gapSites()
	base.Highlight = []HighlightReq{{Parts: []dnadata.Interval{{Start: 0, End: 100}}}}
	lay0 := LayoutCircular(rec, "", base)
	r0 := markRadius(lay0, lay0.Restrictions[0])
	d0 := labelMarkDistance(t, lay0)
	axis0, arcs0 := lay0.AxisRadius, arcSignature(lay0)
	hl0 := lay0.Highlight[0].R0

	for _, off := range []float64{20, -6} {
		opts := base
		opts.RestrictionTrackOffset = off
		lay := LayoutCircular(rec, "", opts)
		if lay.AxisRadius != axis0 {
			t.Fatalf("offset %v: the track spacing shrank the ring (axis %v vs %v): "+
				"the gap to the arcs must change, not the whole ring move", off, lay.AxisRadius, axis0)
		}
		if !reflect.DeepEqual(arcSignature(lay), arcs0) {
			t.Fatalf("offset %v: the track spacing moved the feature arcs", off)
		}
		if got := markRadius(lay, lay.Restrictions[0]) - r0; math.Abs(got-off) > gapEps {
			t.Fatalf("offset %v: the mark moved by %v, want exactly the offset", off, got)
		}
		// The labels travel with their marks: the mark-to-label spacing
		// is unchanged by the track offset.
		if got := labelMarkDistance(t, lay); math.Abs(got-d0) > gapEps {
			t.Fatalf("offset %v: the label spacing changed from %v to %v", off, d0, got)
		}
		// The highlight bands stay just outside the moved track.
		if got := lay.Highlight[0].R0 - hl0; math.Abs(got-off) > gapEps {
			t.Fatalf("offset %v: the highlight band moved by %v, want the track offset", off, got)
		}
		// The hit region follows the drawn position: the mark hovers at
		// its new centre and no longer at the old one.
		m := lay.Restrictions[0]
		if got := RestrictionMarkAt(lay.Restrictions, Point{X: m.X, Y: m.Y}); got == nil {
			t.Fatalf("offset %v: the mark does not hover at its new drawn position", off)
		}
		_, oldR := PolarOf(lay0.Center, Point{X: lay0.Restrictions[0].X, Y: lay0.Restrictions[0].Y})
		old := PointAt(lay0.Center, BPAngle((m.Part.Start+m.Part.End)/2, rec.Length()), oldR)
		if got := RestrictionMarkAt(lay.Restrictions, old); got != nil {
			t.Fatalf("offset %v: the old mark position still hits", off)
		}
	}
}

// TestRestrictionTrackOffsetFloorFromPaintedEnvelope pins the
// painted-envelope floor of the negative track offset with one fixture
// pair: on a record whose only feature carries no strand direction — no
// arrow head is painted, so the band is the only painted envelope near the
// track — a -8 request applies in full, an actual decrease over the old
// -6 bound; on headed arcs the head envelope holds the floor at -6 even
// for a -8 request, and the highlight bands follow the applied offset,
// never the request.
func TestRestrictionTrackOffsetFloorFromPaintedEnvelope(t *testing.T) {
	// Safe fixture: an unknown-strand feature never carries an arrow head
	// (terminalPartIndex returns -1), so only the band is painted outside
	// the axis and the band envelope leaves the track room to approach.
	tiny := &dnadata.Record{
		Name:     "Микро",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "tiny", Name: "Микро", Type: "CDS", Direction: dnadata.DirectionUnknown,
				Intervals: []dnadata.Interval{{Start: 100, End: 108}}},
		},
	}
	base := testOptions(800, 600)
	base.Restriction = gapSites()
	lay0 := LayoutCircular(tiny, "", base)
	r0 := markRadius(lay0, lay0.Restrictions[0])
	opts := base
	opts.RestrictionTrackOffset = -8
	safe := LayoutCircular(tiny, "", opts)
	if got := markRadius(safe, safe.Restrictions[0]) - r0; math.Abs(got+8) > gapEps {
		t.Fatalf("headless-band fixture: mark moved by %v, want -8 (the band envelope leaves clearance)", got)
	}

	// Worst head geometry: layerRecord's arcs all carry arrow heads whose
	// envelope reaches circHeadOverhang beyond the band, so the floor holds
	// at the old -6 bound for a -8 request.
	base.Highlight = []HighlightReq{{Parts: []dnadata.Interval{{Start: 0, End: 100}}}}
	h0 := LayoutCircular(layerRecord(), "", base)
	hr0 := markRadius(h0, h0.Restrictions[0])
	hl0 := h0.Highlight[0].R0
	opts = base
	opts.RestrictionTrackOffset = -8
	headed := LayoutCircular(layerRecord(), "", opts)
	if got := markRadius(headed, headed.Restrictions[0]) - hr0; math.Abs(got+6) > gapEps {
		t.Fatalf("headed-arc fixture: mark moved by %v, want the -6 head-envelope fallback", got)
	}
	// The highlight bands follow the applied offset, not the -8 request.
	if got := headed.Highlight[0].R0 - hl0; math.Abs(got+6) > gapEps {
		t.Fatalf("headed-arc fixture: highlight band moved by %v, want the applied offset -6", got)
	}
}
