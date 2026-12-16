package mapgeom

import (
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// The protein-track tests (spec §9) check the placement of an imported
// /translation text onto record coordinates: the letters follow the
// model's explicit part order and strand, the /codon_start metadata is the
// only offset applied, and every ambiguous or inconsistent metadata case
// reports a fallback instead of a misleading track. The features are
// neutral mock intervals — no sequence exists in these tests and none is
// read; the sentinel letters are UI text, not amino acids.

func anchors(track ProteinTrack) []int {
	out := make([]int, len(track.Glyphs))
	for i, g := range track.Glyphs {
		out[i] = g.Base
	}
	return out
}

func letters(track ProteinTrack) string {
	s := ""
	for _, g := range track.Glyphs {
		s += g.Letter
	}
	return s
}

func eqInts(a, b []int) bool {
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

// TestProteinTrackForwardSingle checks the plain forward case: with the
// /codon_start qualifier absent the GenBank default of 1 applies (no
// offset), each letter lands on the anchor base of its codon in ascending
// coordinates, and a text shorter than the codon space is a faithful
// prefix (the terminal stop codon stays untranslated).
func TestProteinTrackForwardSingle(t *testing.T) {
	f := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 10, End: 25}}, // 5 codon slots
	}
	track := ProteinTrackLayout(withText(f, "pv-m"))
	if track.Fallback != ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", track.Fallback)
	}
	if want := []int{10, 13, 16, 19}; !eqInts(anchors(track), want) {
		t.Errorf("anchors = %v, want %v", anchors(track), want)
	}
	if got := letters(track); got != "pv-m" {
		t.Errorf("letters = %q, want the sentinel verbatim", got)
	}
	if track.NBase != 10 || track.CBase != 19 {
		t.Errorf("N/C anchors = %d/%d, want 10/19", track.NBase, track.CBase)
	}
	// The full codon space: five letters fill all five slots.
	track = ProteinTrackLayout(withText(f, "pv-mk"))
	if got := anchors(track); !eqInts(got, []int{10, 13, 16, 19, 22}) {
		t.Errorf("full-space anchors = %v, want 10..22 step 3", got)
	}
	// One letter past the codon space is inconsistent: fallback with the
	// measured lengths for the explanation.
	track = ProteinTrackLayout(withText(f, "pv-mk1"))
	if track.Fallback != ProteinFallbackTooLong {
		t.Fatalf("fallback = %v, want TooLong", track.Fallback)
	}
	if track.TextLen != 6 || track.Slots != 5 {
		t.Errorf("TextLen/Slots = %d/%d, want 6/5", track.TextLen, track.Slots)
	}
	if len(track.Glyphs) != 0 {
		t.Errorf("fallback track carries %d glyphs, want none", len(track.Glyphs))
	}
}

// TestProteinTrackCodonStart checks the explicit offset metadata: 2 and 3
// shift the reading frame by one and two bases, the invalid value falls
// back and the absent value keeps the format default.
func TestProteinTrackCodonStart(t *testing.T) {
	f := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 0, End: 12}}, // 4 slots
	}
	for _, cs := range []int{dnadata.CodonStartAbsent, 1} {
		fe := f
		fe.CodonStart = cs
		if got := anchors(ProteinTrackLayout(withText(fe, "abcd"))); !eqInts(got, []int{0, 3, 6, 9}) {
			t.Errorf("codon_start %d: anchors = %v, want 0..9 step 3", cs, got)
		}
	}
	for _, cs := range []int{2, 3} {
		fe := f
		fe.CodonStart = cs
		want := []int{cs - 1, cs + 2, cs + 5}
		if got := anchors(ProteinTrackLayout(withText(fe, "abc"))); !eqInts(got, want) {
			t.Errorf("codon_start %d: anchors = %v, want %v", cs, got, want)
		}
	}
	fe := f
	fe.CodonStart = dnadata.CodonStartInvalid
	if track := ProteinTrackLayout(withText(fe, "abc")); track.Fallback != ProteinFallbackBadCodonStart {
		t.Errorf("invalid codon_start: fallback = %v, want BadCodonStart", track.Fallback)
	}
	// An offset that leaves no complete codon slot cannot place any
	// letter: fallback, not a dropped or shifted letter.
	fe = dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 0, End: 4}}, CodonStart: 3,
	}
	track := ProteinTrackLayout(withText(fe, "a"))
	if track.Fallback != ProteinFallbackTooLong {
		t.Fatalf("fallback = %v, want TooLong", track.Fallback)
	}
	if track.Slots != 0 || track.TextLen != 1 {
		t.Errorf("TextLen/Slots = %d/%d, want 1/0", track.TextLen, track.Slots)
	}
}

// TestProteinTrackReverse checks the reverse strand: the reading order
// follows the model's explicit semantics — the bases within a part descend
// — so the N-terminus sits at the high-coordinate end and the letters stay
// sorted by ascending record coordinate for the row scans.
func TestProteinTrackReverse(t *testing.T) {
	f := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionReverse,
		Intervals: []dnadata.Interval{{Start: 10, End: 25}},
	}
	track := ProteinTrackLayout(withText(f, "abcd"))
	if track.Fallback != ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", track.Fallback)
	}
	if want := []int{15, 18, 21, 24}; !eqInts(anchors(track), want) {
		t.Errorf("anchors = %v, want %v", anchors(track), want)
	}
	if track.NBase != 24 || track.CBase != 15 {
		t.Errorf("N/C anchors = %d/%d, want 24/15", track.NBase, track.CBase)
	}
	// A codon_start offset on the reverse strand shifts from the
	// biological start (the high-coordinate end).
	f.CodonStart = 2
	if got := anchors(ProteinTrackLayout(withText(f, "ab"))); !eqInts(got, []int{20, 23}) {
		t.Errorf("codon_start 2: anchors = %v, want 20,23", got)
	}
}

// TestProteinTrackJoins checks composite features: a forward join reads
// the parts in file order (a codon may cross the part junction — its
// anchor stays the first base of the codon), a reverse join reads the
// parts in reversed file order with descending coordinates, and a
// strand-mixed location falls back.
func TestProteinTrackJoins(t *testing.T) {
	join := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward, TerminalPart: 1,
		Intervals: []dnadata.Interval{{Start: 9, End: 20}, {Start: 29, End: 40}},
	}
	track := ProteinTrackLayout(withText(join, "abcdefg"))
	if track.Fallback != ProteinFallbackNone {
		t.Fatalf("forward join: fallback = %v, want none", track.Fallback)
	}
	// Part 1 holds 11 bases: codons at s=0,3,6,9 stay inside it (anchors
	// 9,12,15,18), the codon at s=12 crosses the junction into part 2
	// (anchor 30), then 33 and 36.
	if want := []int{9, 12, 15, 18, 30, 33, 36}; !eqInts(anchors(track), want) {
		t.Errorf("forward join anchors = %v, want %v", anchors(track), want)
	}
	if track.NBase != 9 || track.CBase != 36 {
		t.Errorf("N/C anchors = %d/%d, want 9/36", track.NBase, track.CBase)
	}

	rev := join
	rev.Direction = dnadata.DirectionReverse
	rev.TerminalPart = 0
	track = ProteinTrackLayout(withText(rev, "abcdefg"))
	if track.Fallback != ProteinFallbackNone {
		t.Fatalf("reverse join: fallback = %v, want none", track.Fallback)
	}
	// Reversed file order: part 2 first, descending (39,36,33,30), then
	// part 1 descending (18,15,12).
	if want := []int{12, 15, 18, 30, 33, 36, 39}; !eqInts(anchors(track), want) {
		t.Errorf("reverse join anchors = %v, want %v", anchors(track), want)
	}
	if track.NBase != 39 || track.CBase != 12 {
		t.Errorf("N/C anchors = %d/%d, want 39/12", track.NBase, track.CBase)
	}

	mixed := join
	mixed.StrandMixed = true
	if track := ProteinTrackLayout(withText(mixed, "abcdefg")); track.Fallback != ProteinFallbackMixedStrand {
		t.Errorf("mixed join: fallback = %v, want MixedStrand", track.Fallback)
	}
}

// TestProteinTrackFallbacks covers the remaining metadata boundaries: an
// empty text, an unknown strand and an invalid /codon_start each report
// their reason and place no letter.
func TestProteinTrackFallbacks(t *testing.T) {
	base := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 0, End: 30}},
	}
	cases := []struct {
		name string
		f    dnadata.Feature
		want ProteinFallback
	}{
		{"empty text", withText(base, ""), ProteinFallbackNoText},
		{"whitespace text", withText(base, "   "), ProteinFallbackNoText},
		{"unknown direction", withText(dnadata.Feature{
			ID: "1", Type: "CDS", Direction: dnadata.DirectionUnknown,
			Intervals: []dnadata.Interval{{Start: 0, End: 30}},
		}, "abc"), ProteinFallbackUnknownDirection},
		{"invalid codon_start", func() dnadata.Feature {
			f := withText(base, "abc")
			f.CodonStart = dnadata.CodonStartInvalid
			return f
		}(), ProteinFallbackBadCodonStart},
	}
	for _, tc := range cases {
		track := ProteinTrackLayout(tc.f)
		if track.Fallback != tc.want {
			t.Errorf("%s: fallback = %v, want %v", tc.name, track.Fallback, tc.want)
		}
		if len(track.Glyphs) != 0 {
			t.Errorf("%s: fallback track carries %d glyphs", tc.name, len(track.Glyphs))
		}
	}
}

// withText returns f carrying the sentinel text; the tests never touch a
// sequence, so the feature stays pure metadata.
func withText(f dnadata.Feature, text string) dnadata.Feature {
	f.Translation = text
	return f
}
