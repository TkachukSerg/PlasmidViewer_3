package seqsearch

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// rec builds a record with the given topology around a literal sequence.
func rec(topology dnadata.Topology, seq string) *dnadata.Record {
	return &dnadata.Record{Name: "test", Topology: topology, Sequence: seq}
}

// starts extracts the start positions of the matches for comparison.
func starts(ms []Match) []int {
	out := make([]int, len(ms))
	for i, m := range ms {
		out[i] = m.Start
	}
	return out
}

func wantStarts(t *testing.T, got []Match, want ...int) {
	t.Helper()
	g := starts(got)
	if len(g) != len(want) {
		t.Fatalf("matches %v, want starts %v", g, want)
	}
	for i := range g {
		if g[i] != want[i] {
			t.Fatalf("matches %v, want starts %v", g, want)
		}
	}
}

func TestNormalizeTrimsCaseAndValidates(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"atg", "ATG"},
		{"  acgtG  ", "ACGTG"},
		{"\tggg\t", "GGG"},
		{"", ""},
		{"   ", ""},
	}
	for _, tc := range cases {
		got, err := Normalize(tc.raw)
		if err != nil {
			t.Errorf("Normalize(%q): unexpected error %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Normalize(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	for _, bad := range []string{"ATGU", "A1", "A C", "A-T", "АТГ", "A\nC", "N"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%q): expected rejection", bad)
		}
	}
}

// TestNormalizeRejectionCarriesTypedCause pins the typed cause of the
// query rejection: UI layers match *QueryCharError and the rejected
// character instead of the message text, and the legacy Russian message
// stays on Error for callers that only need a string.
func TestNormalizeRejectionCarriesTypedCause(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		char byte
	}{
		{"ATGU", 'U'},
		{"A1", '1'},
		{"A C", ' '},
		{"N", 'N'},
		{"АТГ", 0xD0}, // the first UTF-8 byte of the Cyrillic «А»
	} {
		_, err := Normalize(tc.raw)
		var qce *QueryCharError
		if !errors.As(err, &qce) {
			t.Fatalf("Normalize(%q): error %v is not a *QueryCharError", tc.raw, err)
		}
		if qce.Char != tc.char {
			t.Errorf("Normalize(%q): Char = %q, want %q", tc.raw, qce.Char, tc.char)
		}
		if got, want := err.Error(), fmt.Sprintf("допустимы только буквы A, C, G, T; найден символ %q", tc.char); got != want {
			t.Errorf("Normalize(%q): legacy message %q, want %q", tc.raw, got, want)
		}
	}
}

func TestFindOverlappingMatches(t *testing.T) {
	// «GATATATC»: the query ATAT overlaps itself at 1 and 3.
	r := rec(dnadata.TopologyLinear, "GATATATC")
	wantStarts(t, Find(r, "ATAT"), 1, 3)

	r2 := rec(dnadata.TopologyLinear, "AAAA")
	wantStarts(t, Find(r2, "AA"), 0, 1, 2)
}

func TestFindNoMatchAndEmpty(t *testing.T) {
	r := rec(dnadata.TopologyLinear, "ACGTACGT")
	if got := Find(r, "TTTT"); len(got) != 0 {
		t.Fatalf("no-match query returned %v", got)
	}
	if got := Find(r, ""); len(got) != 0 {
		t.Fatalf("empty query returned %v", got)
	}
}

func TestFindCaseInsensitive(t *testing.T) {
	r := rec(dnadata.TopologyLinear, "acGTtgcA")
	wantStarts(t, Find(r, "GC"), 5)
}

func TestFindRingOriginWrap(t *testing.T) {
	// Ring «GGGTCA»: query AGGG occurs once, across the origin
	// (start 5), reported as a single match split into two parts.
	ring := rec(dnadata.TopologyCircular, "GGGTCA")
	ms := Find(ring, "AGGG")
	wantStarts(t, ms, 5)
	if len(ms[0].Parts) != 2 ||
		ms[0].Parts[0] != (dnadata.Interval{Start: 5, End: 6}) ||
		ms[0].Parts[1] != (dnadata.Interval{Start: 0, End: 3}) {
		t.Fatalf("wrapped match parts %v", ms[0].Parts)
	}
	// A match fully inside the record stays a single part, next to a
	// wrapped one on the same ring «TGGTAA»: TAA occurs at 3 (inner),
	// AAT occurs at 4 (wrapped across the origin).
	ring2 := rec(dnadata.TopologyCircular, "TGGTAA")
	ms2 := Find(ring2, "TAA")
	wantStarts(t, ms2, 3)
	if len(ms2[0].Parts) != 1 {
		t.Fatalf("inner match parts %v", ms2[0].Parts)
	}
	ms3 := Find(ring2, "AAT")
	wantStarts(t, ms3, 4)
	if len(ms3[0].Parts) != 2 ||
		ms3[0].Parts[0] != (dnadata.Interval{Start: 4, End: 6}) ||
		ms3[0].Parts[1] != (dnadata.Interval{Start: 0, End: 1}) {
		t.Fatalf("wrapped match parts %v", ms3[0].Parts)
	}
}

func TestFindLinearNeverWrapsEvenWhenShownAsRing(t *testing.T) {
	// Same text as the ring case, linear topology: the origin junction is
	// not a match — AAT occurs nowhere, only the inner TAA counts.
	r := rec(dnadata.TopologyLinear, "TGGTAA")
	if got := Find(r, "AAT"); len(got) != 0 {
		t.Fatalf("linear record must not wrap at the origin: %v", got)
	}
	wantStarts(t, Find(r, "TAA"), 3)
}

func TestFindLengthBoundaries(t *testing.T) {
	r := rec(dnadata.TopologyCircular, "ACGT")
	// A query as long as the record matches exactly at the origin
	// (start 0, covering the whole record as one part) and nowhere else.
	ms := Find(r, "ACGT")
	wantStarts(t, ms, 0)
	if len(ms) != 1 || len(ms[0].Parts) != 1 {
		t.Fatalf("full-length match: %v", ms)
	}
	// A query longer than the record cannot match.
	if got := Find(r, "ACGTA"); len(got) != 0 {
		t.Fatalf("over-length query returned %v", got)
	}
}

func TestFindAmbiguousBasesAreNotWildcards(t *testing.T) {
	// The record carries ambiguous bases; they never stand in for query
	// letters and never create matches of their own.
	if got := Find(rec(dnadata.TopologyLinear, "NNNN"), "A"); len(got) != 0 {
		t.Fatalf("N must not wildcard: %v", got)
	}
	// In «ACNTA» only the plain A/C/T bases match: TA occurs at 3, AT
	// nowhere — the N at 2 extends nothing.
	r := rec(dnadata.TopologyLinear, "ACNTA")
	wantStarts(t, Find(r, "TA"), 3)
	if got := Find(r, "AT"); len(got) != 0 {
		t.Fatalf("record N must not bridge A and T: %v", got)
	}
}

func TestFindDistinctStartsCountedOnce(t *testing.T) {
	// Every distinct start appears exactly once even when many matches
	// overlap heavily.
	seq := strings.Repeat("A", 100)
	r := rec(dnadata.TopologyCircular, seq)
	ms := Find(r, "AAA")
	if len(ms) != 100 {
		t.Fatalf("ring of 100 A: %d matches, want 100", len(ms))
	}
	for i, m := range ms {
		if m.Start != i {
			t.Fatalf("match %d has start %d", i, m.Start)
		}
	}
}
