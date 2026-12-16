package bigfixture

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// TestGenBankDeterministic guards the byte-identical output guarantee: the
// fixture text must not depend on map iteration, time or platform.
func TestGenBankDeterministic(t *testing.T) {
	a, b := GenBank(), GenBank()
	if a != b {
		t.Fatalf("GenBank() is not deterministic (%d vs %d bytes)", len(a), len(b))
	}
	if got := strings.Count(a, "/label="); got != FeatureCount {
		t.Errorf("label qualifiers = %d, want %d", got, FeatureCount)
	}
}

// TestGenBankParses runs the fixture through the real parser: the record
// must load with the exact length, topology and annotation count the
// specification's acceptance check demands, and without warnings.
func TestGenBankParses(t *testing.T) {
	res, err := seqio.Parse([]byte(GenBank()), seqio.FormatGenBank)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", res.Warnings)
	}
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := &res.Records[0]
	if rec.Name != RecordName {
		t.Errorf("name = %q, want %q", rec.Name, RecordName)
	}
	if rec.Length() != Length {
		t.Errorf("length = %d, want %d", rec.Length(), Length)
	}
	if rec.Topology != dnadata.TopologyCircular {
		t.Errorf("topology = %v, want circular", rec.Topology)
	}
	if len(rec.Features) != FeatureCount {
		t.Fatalf("features = %d, want %d", len(rec.Features), FeatureCount)
	}
	// Every annotation must carry its neutral label, lie inside the record
	// and keep the generated shape mix (joins, partials, reverses).
	var joins, partials, reverses int
	for i, f := range rec.Features {
		want := fmt.Sprintf("Участок %03d", i+1)
		if f.Name != want {
			t.Errorf("feature %d: name = %q, want %q", i, f.Name, want)
		}
		for _, iv := range f.Intervals {
			if iv.Start < 0 || iv.End > Length || iv.Start >= iv.End {
				t.Errorf("feature %d: interval [%d,%d) outside record", i, iv.Start, iv.End)
			}
		}
		if len(f.Intervals) > 1 {
			joins++
		}
		if f.FivePrimePartial || f.ThreePrimePartial {
			partials++
		}
		if f.Direction == dnadata.DirectionReverse {
			reverses++
		}
	}
	if joins == 0 || partials == 0 || reverses == 0 {
		t.Errorf("fixture shapes missing: joins=%d partials=%d reverses=%d", joins, partials, reverses)
	}
}

// TestAnnotationsInBounds is a generator-level guard: every generated
// location must be a valid one-based range inside the record before the
// parser ever sees it.
func TestAnnotationsInBounds(t *testing.T) {
	for i, a := range buildAnnotations() {
		// Strip the operators and partial markers, then compare every
		// coordinate against the record bounds.
		loc := strings.NewReplacer("complement(", "", "join(", "", "(", "", ")", "", "<", "", ">", "").Replace(a.location)
		fields := strings.FieldsFunc(loc, func(r rune) bool { return r == ',' || r == '.' })
		if len(fields) < 2 {
			t.Errorf("annotation %d: unparsable location %q", i, a.location)
			continue
		}
		for _, f := range fields {
			n, err := strconv.Atoi(f)
			if err != nil || n < 1 || n > Length {
				t.Errorf("annotation %d: location %q outside 1..%d", i, a.location, Length)
				break
			}
		}
	}
}

// BenchmarkParse100k measures the parse-only cost of the acceptance
// fixture — the number to compare against full window interaction.
func BenchmarkParse100k(b *testing.B) {
	data := []byte(GenBank())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := seqio.Parse(data, seqio.FormatGenBank); err != nil {
			b.Fatal(err)
		}
	}
}
