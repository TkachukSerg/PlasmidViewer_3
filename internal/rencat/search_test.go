package rencat

import (
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// rec builds a record of the given topology over seq.
func rec(topo dnadata.Topology, seq string) *dnadata.Record {
	return &dnadata.Record{Topology: topo, Sequence: seq}
}

// TestFindForwardLinear pins the plain case: a linear record reports every
// forward match at its zero-based start.
func TestFindForwardLinear(t *testing.T) {
	// Synthetic neutral pattern: the record is a shuffle of A/T/G/C with
	// one planted motif.
	seq := "TTAGC" + "GATC" + "TTA" // GATC at 5
	hits := Find(rec(dnadata.TopologyLinear, seq), "GATC")
	if len(hits) != 1 || hits[0].Start != 5 {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Reverse {
		t.Error("forward match must not be marked reverse")
	}
	if len(hits[0].Parts) != 1 || hits[0].Parts[0].Start != 5 || hits[0].Parts[0].End != 9 {
		t.Fatalf("parts = %+v", hits[0].Parts)
	}
}

// TestFindReverseComplement pins the orientation search: a linear record
// reports a reverse match only where the reverse complement of the motif
// occurs, and marks Reverse.
func TestFindReverseComplement(t *testing.T) {
	// Motif AACC (not palindromic, reverse complement GGTT).
	seq := "TTGGTTAA" // GGTT at 2 → reverse match at 2
	hits := Find(rec(dnadata.TopologyLinear, seq), "AACC")
	if len(hits) != 1 {
		t.Fatalf("hits = %+v", hits)
	}
	if !hits[0].Reverse || hits[0].Start != 2 {
		t.Fatalf("hit = %+v", hits[0])
	}
	// The forward occurrence of AACC is reported without the reverse flag.
	hits = Find(rec(dnadata.TopologyLinear, strings.ReplaceAll("TTAACC TT", " ", "")), "AACC")
	if len(hits) != 1 || hits[0].Reverse || hits[0].Start != 2 {
		t.Fatalf("hits = %+v", hits)
	}
}

// TestFindPalindromeDedup pins the palindrome rule: a palindromic motif
// matches both orientations at the same window, which is one result.
func TestFindPalindromeDedup(t *testing.T) {
	hits := Find(rec(dnadata.TopologyLinear, "TTGAATTCAA"), "GAATTC")
	if len(hits) != 1 {
		t.Fatalf("palindrome must dedup to one hit: %+v", hits)
	}
	if hits[0].Reverse {
		t.Error("palindromic match must report the forward orientation")
	}
}

// TestFindOverlaps pins that overlapping occurrences at different starts
// are all reported.
func TestFindOverlaps(t *testing.T) {
	// AAAA contains AAA at 0 and 1.
	hits := Find(rec(dnadata.TopologyLinear, "AAAA"), "AAA")
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	for i, h := range hits {
		if h.Start != i {
			t.Fatalf("hit %d start = %d", i, h.Start)
		}
	}
}

// TestFindCircularWrap pins the circular rule: a motif spanning the origin
// is one hit with two parts, and a circular record tries every start.
func TestFindCircularWrap(t *testing.T) {
	// Circular record "ACGTA": motif "TAAC" matches at 3, wrapping over
	// the origin into bases 0..1.
	hits := Find(rec(dnadata.TopologyCircular, "ACGTA"), "TAAC")
	if len(hits) != 1 {
		t.Fatalf("hits = %+v", hits)
	}
	h := hits[0]
	if h.Start != 3 {
		t.Fatalf("start = %d", h.Start)
	}
	if len(h.Parts) != 2 || h.Parts[0] != (dnadata.Interval{Start: 3, End: 5}) ||
		h.Parts[1] != (dnadata.Interval{Start: 0, End: 2}) {
		t.Fatalf("parts = %+v", h.Parts)
	}
	// A linear record with the same sequence must not report the wrap.
	if h := Find(rec(dnadata.TopologyLinear, "ACGTA"), "TAAC"); len(h) != 0 {
		t.Fatalf("linear must not wrap: %+v", h)
	}
}

// TestFindEdgeCases pins the degenerate inputs: empty motif, motif longer
// than the record, unsupported alphabet and an empty record.
func TestFindEdgeCases(t *testing.T) {
	r := rec(dnadata.TopologyLinear, "ACGT")
	if h := Find(r, ""); len(h) != 0 {
		t.Errorf("empty motif: %+v", h)
	}
	if h := Find(r, "ACGTA"); len(h) != 0 {
		t.Errorf("longer than record: %+v", h)
	}
	if h := Find(r, "ANNT"); len(h) != 0 {
		t.Errorf("unsupported alphabet must not match: %+v", h)
	}
	if h := Find(rec(dnadata.TopologyCircular, ""), "A"); len(h) != 0 {
		t.Errorf("empty record: %+v", h)
	}
	if h := Find(nil, "A"); len(h) != 0 {
		t.Errorf("nil record: %+v", h)
	}
}

// TestFindDoesNotMutateRecord pins that the search only reads the record.
func TestFindDoesNotMutateRecord(t *testing.T) {
	r := rec(dnadata.TopologyCircular, "GGATCCGGATCC")
	before := r.Sequence
	Find(r, "GGATCC")
	if r.Sequence != before {
		t.Fatal("sequence mutated")
	}
}

// TestFindAllOrderAndVisibility pins the catalog-level search: catalog
// order, ascending starts within an enzyme, and the visibility filter.
func TestFindAllOrderAndVisibility(t *testing.T) {
	cat := &Catalog{Enzymes: []Enzyme{
		{Name: "Alpha", Motif: "AACC"},
		{Name: "Beta", Motif: "AGGC"},
	}}
	// TTAACCTTTTTTAGGC: AACC at 2, AGGC at 12, no cross-orientation hits.
	r := rec(dnadata.TopologyLinear, "TTAACCTTTTTTAGGC")
	all := cat.FindAll(r, nil)
	if len(all) != 2 {
		t.Fatalf("all = %+v", all)
	}
	if all[0].Enzyme != "Alpha" || all[0].Start != 2 || all[0].Reverse ||
		all[1].Enzyme != "Beta" || all[1].Start != 12 || all[1].Reverse {
		t.Fatalf("all = %+v", all)
	}
	only := cat.FindAll(r, func(name string) bool { return name == "Beta" })
	if len(only) != 1 || only[0].Enzyme != "Beta" {
		t.Fatalf("filtered = %+v", only)
	}
	if h := cat.FindAll(r, func(string) bool { return false }); len(h) != 0 {
		t.Fatalf("hidden = %+v", h)
	}
}

// TestReverseComplement pins the complement table.
func TestReverseComplement(t *testing.T) {
	cases := map[string]string{
		"A": "T", "T": "A", "G": "C", "C": "G",
		"GAATTC":   "GAATTC",
		"GCGGCCGC": "GCGGCCGC",
		"AACC":     "GGTT",
		"N":        "",
	}
	for in, want := range cases {
		if got := ReverseComplement(in); got != want {
			t.Errorf("ReverseComplement(%q) = %q, want %q", in, got, want)
		}
	}
}
