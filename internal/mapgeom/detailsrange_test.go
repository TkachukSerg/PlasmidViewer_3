package mapgeom

// Details-panel visible-range marker tests (overview↔details link, first
// slice): the marker is a linear-map-only display band, clipped to the
// visible window exactly like the search and jump bands, omitted when the
// range is nil/empty or outside the window, and with a minimum width for a
// sub-pixel remainder.

import (
	"math"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// TestLinearDetailsMarkerClips checks the clipping contract: a range
// crossing a window edge is cut at it, a range covering the whole window
// spans the plot, a range wholly outside the window is dropped, and an nil,
// empty or reversed range produces no band at all.
func TestLinearDetailsMarkerClips(t *testing.T) {
	rec := demoRecord()
	view := View{Start: 1000, End: 1500}
	xOf := func(l *LinearLayout, bp float64) float64 { return l.BPToX(bp) }

	cases := []struct {
		name   string
		rng    *dnadata.Interval
		wantX0 float64 // BP position of the band start; -1 means "no band"
		wantX1 float64 // BP position of the band end
	}{
		{name: "crosses the window start", rng: &dnadata.Interval{Start: 900, End: 1100}, wantX0: 1000, wantX1: 1100},
		{name: "crosses the window end", rng: &dnadata.Interval{Start: 1450, End: 1600}, wantX0: 1450, wantX1: 1500},
		{name: "covers the whole window", rng: &dnadata.Interval{Start: 1000, End: 1500}, wantX0: 1000, wantX1: 1500},
		{name: "inside the window", rng: &dnadata.Interval{Start: 1100, End: 1200}, wantX0: 1100, wantX1: 1200},
		{name: "after the window", rng: &dnadata.Interval{Start: 2000, End: 2100}, wantX0: -1},
		{name: "before the window", rng: &dnadata.Interval{Start: 100, End: 200}, wantX0: -1},
		{name: "empty range", rng: &dnadata.Interval{Start: 1200, End: 1200}, wantX0: -1},
		{name: "reversed range", rng: &dnadata.Interval{Start: 1300, End: 1200}, wantX0: -1},
		{name: "nil range", rng: nil, wantX0: -1},
	}
	for _, tc := range cases {
		opts := testOptions(900, 700)
		opts.Details = tc.rng
		l := LayoutLinear(rec, "", view, opts)
		if tc.wantX0 < 0 {
			if len(l.Details) != 0 {
				t.Errorf("%s: %d bands, want none", tc.name, len(l.Details))
			}
			continue
		}
		if len(l.Details) != 1 {
			t.Errorf("%s: %d bands, want 1", tc.name, len(l.Details))
			continue
		}
		d := l.Details[0]
		if d.Current {
			t.Errorf("%s: marker band carries the current flag", tc.name)
		}
		if math.Abs(d.X0-xOf(l, tc.wantX0)) > 1e-9 || math.Abs(d.X1-xOf(l, tc.wantX1)) > 1e-9 {
			t.Errorf("%s: band %v..%v, want %v..%v", tc.name, d.X0, d.X1, xOf(l, tc.wantX0), xOf(l, tc.wantX1))
		}
	}
}

// TestLinearDetailsMarkerEdgePullBack checks the edge regression at both
// axis edges: a range whose in-window overlap is sub-pixel at the first or
// the last axis edge must not push the marker band — and the end caps the
// renderer paints at its edges — outside the plot. The band is pulled back
// inside at the full minimum width and pinned to the edge it grazes; a band
// already inside the plot keeps its exact clipped edges.
func TestLinearDetailsMarkerEdgePullBack(t *testing.T) {
	rec := demoRecord()
	view := View{Start: 1000, End: rec.Length()}
	cases := []struct {
		name  string
		rng   dnadata.Interval
		first bool // pin to the plot's first edge instead of the last
	}{
		{name: "grazes the first axis edge", rng: dnadata.Interval{Start: 999, End: 1001}, first: true},
		{name: "grazes the last axis edge", rng: dnadata.Interval{Start: rec.Length() - 1, End: rec.Length() + 1}},
	}
	for _, tc := range cases {
		opts := testOptions(900, 700)
		opts.Details = &tc.rng
		l := LayoutLinear(rec, "", view, opts)
		if len(l.Details) != 1 {
			t.Fatalf("%s: marker bands %d, want 1", tc.name, len(l.Details))
		}
		d := l.Details[0]
		if d.X0 < l.Plot.X0 || d.X1 > l.Plot.X1 {
			t.Fatalf("%s: band %v..%v leaves the plot %v..%v", tc.name, d.X0, d.X1, l.Plot.X0, l.Plot.X1)
		}
		if w := d.X1 - d.X0; w < linMinHighlightW {
			t.Fatalf("%s: marker width %v, want at least %v", tc.name, w, linMinHighlightW)
		}
		if tc.first {
			if math.Abs(d.X0-l.Plot.X0) > 1e-9 || math.Abs(d.X1-(l.Plot.X0+linMinHighlightW)) > 1e-9 {
				t.Fatalf("%s: band %v..%v, want %v..%v", tc.name, d.X0, d.X1, l.Plot.X0, l.Plot.X0+linMinHighlightW)
			}
		} else if math.Abs(d.X1-l.Plot.X1) > 1e-9 || math.Abs(d.X0-(l.Plot.X1-linMinHighlightW)) > 1e-9 {
			t.Fatalf("%s: band %v..%v, want %v..%v", tc.name, d.X0, d.X1, l.Plot.X1-linMinHighlightW, l.Plot.X1)
		}
	}
}

// TestLinearDetailsMarkerSubPixel checks that a range shorter than a pixel
// keeps the shared minimum band width (linMinHighlightW), so the marker
// stays findable on the overview like a short search match does.
func TestLinearDetailsMarkerSubPixel(t *testing.T) {
	rec := demoRecord()
	opts := testOptions(900, 700)
	opts.Details = &dnadata.Interval{Start: 100, End: 101}
	l := LayoutLinear(rec, "", View{Start: 0, End: rec.Length()}, opts)
	if len(l.Details) != 1 {
		t.Fatalf("marker bands: %d, want 1", len(l.Details))
	}
	if w := l.Details[0].X1 - l.Details[0].X0; w < linMinHighlightW {
		t.Fatalf("sub-pixel marker width %v, want at least %v", w, linMinHighlightW)
	}
}
