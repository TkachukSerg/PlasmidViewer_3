package seqio

import (
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

func TestMultiFASTAFixture(t *testing.T) {
	res := openFixture(t, "multi.fa")
	if len(res.Records) != 3 {
		t.Fatalf("records = %d, want 3", len(res.Records))
	}
	if len(res.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", res.Warnings)
	}

	// Header names keep only the first token; descriptions are dropped.
	wantNames := []string{"pv-fa-1", "pv-fa-2", "pv-fa-3"}
	for i, want := range wantNames {
		if res.Records[i].Name != want {
			t.Errorf("record %d name = %q, want %q", i, res.Records[i].Name, want)
		}
	}
	// Sequences are upper-cased; lengths follow the wrapped lines.
	wantLens := []int{200, 100, 45}
	for i, want := range wantLens {
		if res.Records[i].Length() != want {
			t.Errorf("record %d length = %d, want %d", i, res.Records[i].Length(), want)
		}
	}
	if res.Records[0].Sequence[100] != 'N' {
		t.Errorf("record 0 position 100 = %q, want N", res.Records[0].Sequence[100])
	}
	for i, rec := range res.Records {
		if rec.Topology != dnadata.TopologyLinear {
			t.Errorf("record %d topology = %v, want linear", i, rec.Topology)
		}
		if len(rec.Features) != 0 {
			t.Errorf("record %d has %d features, want 0", i, len(rec.Features))
		}
		if strings.ContainsAny(rec.Sequence, "acgtn") {
			t.Errorf("record %d sequence is not upper-cased", i)
		}
	}
}

func TestSingleFASTAFixture(t *testing.T) {
	res := openFixture(t, "single.fasta")
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := res.Records[0]
	if rec.Name != "pv-one" {
		t.Errorf("name = %q, want pv-one", rec.Name)
	}
	if rec.Length() != 75 {
		t.Errorf("length = %d, want 75", rec.Length())
	}
	// The IUPAC ambiguity codes survive validation.
	for _, c := range "RYKMSWBDHVN" {
		if !strings.ContainsRune(rec.Sequence, c) {
			t.Errorf("sequence lacks IUPAC code %q", c)
		}
	}
}

func TestFnAFixture(t *testing.T) {
	res := openFixture(t, "multi.fna")
	if len(res.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(res.Records))
	}
	if res.Records[0].Name != "pv-fna-a" || res.Records[0].Length() != 80 {
		t.Errorf("record 0 = %q/%d", res.Records[0].Name, res.Records[0].Length())
	}
	if res.Records[1].Name != "pv-fna-b" || res.Records[1].Length() != 120 {
		t.Errorf("record 1 = %q/%d", res.Records[1].Name, res.Records[1].Length())
	}
}

func TestCRLFFASTA(t *testing.T) {
	res := openFixture(t, "crlf.fa")
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := res.Records[0]
	if rec.Name != "pv-crlf" {
		t.Errorf("name = %q, want pv-crlf", rec.Name)
	}
	if rec.Length() != 120 {
		t.Errorf("length = %d, want 120", rec.Length())
	}
	if strings.ContainsRune(rec.Sequence, '\r') {
		t.Error("sequence contains a carriage return")
	}
}

func TestFASTAFatalErrors(t *testing.T) {
	tests := []struct {
		fixture string
		want    string
	}{
		{"bad_char.fa", `недопустимый символ "Z" в позиции 10`},
		{"noheader.fa", "FASTA"},
		{"emptyentry.fa", "FASTA"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			res, err := Open("testdata/" + tt.fixture)
			if err == nil {
				t.Fatalf("Open(%q): expected an error, got %d records", tt.fixture, len(res.Records))
			}
			if res != nil {
				t.Errorf("Open(%q): result must be nil on error", tt.fixture)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Open(%q) error = %q, want it to contain %q", tt.fixture, err.Error(), tt.want)
			}
		})
	}
}
