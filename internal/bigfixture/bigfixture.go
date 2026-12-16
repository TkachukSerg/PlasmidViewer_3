// Package bigfixture deterministically generates the acceptance fixture
// required by the specification: a neutral, non-functional record of
// 100 000 bases carrying exactly 200 annotations, used to check that a
// large file opens and scrolls without noticeable hangs.
//
// The sequence is an arbitrary deterministic placeholder (a seeded PRNG
// over ACGT, the same construction the demo record uses) and every label
// is neutral («Участок 001», «neutral synthetic annotation 001»); the
// fixture carries no biological meaning and no functional designs. The
// generator is pure code with a fixed seed, so every run — and every
// machine — produces byte-identical text.
package bigfixture

import (
	"fmt"
	"math/rand"
	"strings"
)

const (
	// Length is the fixture sequence length in bases.
	Length = 100_000
	// FeatureCount is the number of annotations in the fixture.
	FeatureCount = 200
	// RecordName is the LOCUS name of the fixture record.
	RecordName = "pv-big"
	// fixtureSeed fixes the placeholder sequence and the annotation layout.
	fixtureSeed = 20250613
)

// featureKeys cycles through common GenBank feature types so the fixture
// exercises several type colours and lane assignments.
var featureKeys = []string{
	"gene", "CDS", "misc_feature", "tRNA",
	"rRNA", "regulatory", "repeat_region", "ncRNA",
}

// annotation is one generated feature: a key, a location and a neutral
// label qualifier.
type annotation struct {
	key      string
	location string
	label    string
}

// buildAnnotations lays out the 200 annotations deterministically from the
// fixture seed. The mix deliberately covers the geometry the viewer must
// handle at scale: forward and reverse features, one-base intervals,
// partial bounds, two-part forward joins and heavy overlap (the map
// separates overlaps into lanes). Locations are always whole ranges with
// coordinates inside the record, so the fixture parses without warnings.
func buildAnnotations() []annotation {
	r := rand.New(rand.NewSource(fixtureSeed))
	out := make([]annotation, 0, FeatureCount)
	for i := 0; i < FeatureCount; i++ {
		key := featureKeys[i%len(featureKeys)]
		label := fmt.Sprintf("Участок %03d", i+1)
		var loc string
		switch {
		case i%25 == 9:
			// Composite feature: two forward parts 5 kb apart.
			s1 := 100 + r.Intn(Length-11_000)
			e1 := s1 + 40 + r.Intn(300) - 1
			s2 := s1 + 5000
			e2 := s2 + 40 + r.Intn(300) - 1
			loc = fmt.Sprintf("join(%d..%d,%d..%d)", s1, e1, s2, e2)
		case i%20 == 0:
			// One-base interval.
			s := 1 + r.Intn(Length-1)
			loc = fmt.Sprintf("%d..%d", s, s)
		default:
			s := 1 + r.Intn(Length-700)
			e := s + 40 + r.Intn(560) - 1
			switch {
			case i%17 == 0:
				loc = fmt.Sprintf("<%d..%d", s, e) // 5' partial bound
			case i%17 == 8:
				loc = fmt.Sprintf("%d..>%d", s, e) // 3' partial bound
			case i%3 == 2:
				loc = fmt.Sprintf("complement(%d..%d)", s, e)
			default:
				loc = fmt.Sprintf("%d..%d", s, e)
			}
		}
		out = append(out, annotation{key: key, location: loc, label: label})
	}
	return out
}

// Sequence returns the deterministic placeholder sequence of Length bases.
func Sequence() string {
	r := rand.New(rand.NewSource(fixtureSeed))
	bases := []byte{'A', 'C', 'G', 'T'}
	out := make([]byte, Length)
	for i := range out {
		out[i] = bases[r.Intn(len(bases))]
	}
	return string(out)
}

// GenBank returns the complete text of the fixture: a circular record of
// Length bases with exactly FeatureCount neutral annotations. The text is
// byte-identical on every run.
func GenBank() string {
	seq := Sequence()
	anns := buildAnnotations()
	var b strings.Builder
	fmt.Fprintf(&b, "LOCUS       %-8s%9d bp    DNA     circular UNF 01-JAN-2020\n", RecordName, Length)
	b.WriteString("DEFINITION  pv-big acceptance fixture: neutral synthetic sequence, 200 annotations\n")
	b.WriteString("ACCESSION   pv-big\n")
	b.WriteString("VERSION     pv-big.1\n")
	b.WriteString("KEYWORDS    .\n")
	b.WriteString("SOURCE      synthetic\n")
	b.WriteString("  ORGANISM  neutral synthetic\n")
	b.WriteString("FEATURES             Location/Qualifiers\n")
	for _, a := range anns {
		fmt.Fprintf(&b, "     %-14s%s\n", a.key, a.location)
		fmt.Fprintf(&b, "                     /label=\"%s\"\n", a.label)
		fmt.Fprintf(&b, "                     /note=\"neutral synthetic annotation\"\n")
	}
	b.WriteString("ORIGIN\n")
	for i := 0; i < len(seq); i += 60 {
		chunk := seq[i:min(i+60, len(seq))]
		var groups []string
		for j := 0; j < len(chunk); j += 10 {
			groups = append(groups, chunk[j:min(j+10, len(chunk))])
		}
		fmt.Fprintf(&b, "%9d %s\n", i+1, strings.Join(groups, " "))
	}
	b.WriteString("//\n")
	return b.String()
}
