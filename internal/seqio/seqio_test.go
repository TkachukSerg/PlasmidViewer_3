package seqio

import (
	"os"
	"strings"
	"testing"
)

func TestFormatForPath(t *testing.T) {
	tests := []struct {
		path string
		want Format
	}{
		{"record.gb", FormatGenBank},
		{"record.gbk", FormatGenBank},
		{"RECORD.GB", FormatGenBank},
		{"record.fa", FormatFASTA},
		{"record.fasta", FormatFASTA},
		{"record.fna", FormatFASTA},
	}
	for _, tt := range tests {
		got, err := FormatForPath(tt.path)
		if err != nil {
			t.Errorf("FormatForPath(%q): unexpected error %v", tt.path, err)
			continue
		}
		if got != tt.want {
			t.Errorf("FormatForPath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
	for _, path := range []string{"record.txt", "record", "record.gb.txt", ""} {
		if _, err := FormatForPath(path); err == nil {
			t.Errorf("FormatForPath(%q): expected an error", path)
		}
	}
}

func TestOpenUnknownExtension(t *testing.T) {
	// The format check runs before the file is read, so the error names the
	// format, not the filesystem.
	_, err := Open("testdata/missing.gb.txt")
	if err == nil || !strings.Contains(err.Error(), "неизвестный формат") {
		t.Errorf("Open error = %v, want an unknown-format error", err)
	}
}

func TestOpenMissingFile(t *testing.T) {
	_, err := Open("testdata/no_such_file.gb")
	if err == nil || !strings.Contains(err.Error(), "не удалось прочитать файл") {
		t.Errorf("Open error = %v, want a read error", err)
	}
}

func TestParseEmptyInput(t *testing.T) {
	// Both upstream parsers would silently return zero records for empty
	// input, so Parse rejects it up front.
	for _, format := range []Format{FormatGenBank, FormatFASTA} {
		res, err := Parse(nil, format)
		if err == nil || !strings.Contains(err.Error(), "входной файл пуст") {
			t.Errorf("Parse(%v, nil) = %v, %v; want an empty-input error", format, res, err)
		}
	}
	// The empty fixture on disk goes through the same path.
	if _, err := Open("testdata/empty.fa"); err == nil || !strings.Contains(err.Error(), "входной файл пуст") {
		t.Errorf("Open(empty.fa) error = %v, want an empty-input error", err)
	}
}

func TestParseUnknownFormat(t *testing.T) {
	if _, err := Parse([]byte("x"), Format(42)); err == nil {
		t.Error("Parse with an unknown format: expected an error")
	}
}

func TestOpenGenBankRoundTrip(t *testing.T) {
	// Open and Parse agree on the same content.
	fromPath := openFixture(t, "single.fasta")
	data, err := os.ReadFile("testdata/single.fasta")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	fromBytes, err := Parse(data, FormatFASTA)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(fromPath.Records) != len(fromBytes.Records) {
		t.Fatalf("records %d vs %d", len(fromPath.Records), len(fromBytes.Records))
	}
	if fromPath.Records[0].Sequence != fromBytes.Records[0].Sequence {
		t.Error("sequences differ between Open and Parse")
	}
}

// TestParseRecordsFormat checks that the detected format is recorded on the
// result: the UI attaches it to the committed record, so it must name the
// parser that actually ran.
func TestParseRecordsFormat(t *testing.T) {
	if res := openFixture(t, "multi.gb"); res.Format != FormatGenBank {
		t.Errorf("multi.gb: format = %v, want GenBank", res.Format)
	}
	if res := openFixture(t, "single.fasta"); res.Format != FormatFASTA {
		t.Errorf("single.fasta: format = %v, want FASTA", res.Format)
	}
	// FASTA results carry no record or file warnings at all.
	res := openFixture(t, "single.fasta")
	if len(res.RecordWarnings) != 0 || len(res.FileWarnings) != 0 || len(res.Warnings) != 0 {
		t.Errorf("fasta warnings: record=%v file=%v flat=%v, want none", res.RecordWarnings, res.FileWarnings, res.Warnings)
	}
}
