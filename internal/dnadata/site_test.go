package dnadata

import (
	"strings"
	"testing"
)

// The site classification (spec §6, sites from the file) is deliberately
// conservative: only the two documented explicit GenBank feature keys name
// an already-annotated site, matched exactly and case-insensitively — never
// inferred from names, qualifiers, sequence or length, and never computed.

func TestIsSiteTypeExplicitKeysOnly(t *testing.T) {
	sites := []string{
		"misc_binding",
		"protein_bind",
		"MISC_BINDING", // the GenBank key table is case-insensitive
		"Protein_Bind",
	}
	for _, typ := range sites {
		if !IsSiteType(typ) {
			t.Fatalf("%q must classify as an explicit site key", typ)
		}
	}
	notSites := []string{
		"regulatory",    // a regulatory element, not automatically a site
		"misc_feature",  // deliberately not a site
		"misc_signal",   // deliberately not a site
		"CDS",           //
		"gene",          //
		"misc_bindings", // not an exact key match
		"misc_binding_2",
		"", // producers without a source type never form a site layer
	}
	for _, typ := range notSites {
		if IsSiteType(typ) {
			t.Fatalf("%q must not classify as a site", typ)
		}
	}
}

func TestHasSiteFeatures(t *testing.T) {
	withSites := &Record{
		Name:     "с-сайтами",
		Sequence: strings.Repeat("ACGT", 25),
		Features: []Feature{
			{ID: "s1", Type: "misc_feature", Intervals: []Interval{{Start: 0, End: 10}}},
			{ID: "s2", Type: "protein_bind", Intervals: []Interval{{Start: 20, End: 30}}},
		},
	}
	if !withSites.HasSiteFeatures() {
		t.Fatal("a record with a protein_bind feature must report site features")
	}
	without := &Record{
		Name:     "без-сайтов",
		Sequence: strings.Repeat("ACGT", 25),
		Features: []Feature{
			{ID: "g1", Type: "gene", Intervals: []Interval{{Start: 0, End: 10}}},
			{ID: "r1", Type: "regulatory", Intervals: []Interval{{Start: 20, End: 30}}},
		},
	}
	if without.HasSiteFeatures() {
		t.Fatal("a record without explicit site types must not report site features")
	}
	empty := &Record{Name: "fasta", Sequence: "ACGT"}
	if empty.HasSiteFeatures() {
		t.Fatal("an unannotated record must not report site features")
	}
}
