// Package seqio reads GenBank and FASTA files into dnadata records.
//
// Both formats are parsed with the pinned upstream library
// github.com/bebop/poly v0.31.2 (io/genbank and io/fasta); there is no
// fallback parser. The upstream GenBank parser is demonstrably lossy or
// fatal on some valid GenBank input, so sanitize.go applies a narrowly
// isolated pre-scan repair to exactly those cases and genbank.go reports
// what it could not represent. The evidence for each repair is documented
// in sanitize.go and in the README.
//
// The viewer is read-only and local: nothing in this package performs
// network access, and every sequence it accepts is rendered as-is.
package seqio

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// Format is a supported input format.
type Format int

const (
	// FormatGenBank covers the .gb and .gbk extensions.
	FormatGenBank Format = iota
	// FormatFASTA covers the .fa, .fasta and .fna extensions.
	FormatFASTA
)

// String returns the format name used in error messages.
func (f Format) String() string {
	if f == FormatFASTA {
		return "FASTA"
	}
	return "GenBank"
}

// Result holds the parsed records plus non-fatal parse warnings.
type Result struct {
	// Format is the format the data was parsed as; it lets the UI attach
	// the detected source format to a committed record.
	Format Format
	// Records are ordered as they appear in the file.
	Records []dnadata.Record
	// Warnings describes every non-fatal parse warning of the file —
	// record warnings included — in parse order; warnings never prevent
	// the remaining records from loading. RecordWarnings and FileWarnings
	// together partition this list.
	Warnings []string
	// RecordWarnings[i] holds the warnings attributed to Records[i] —
	// locations or annotation parts that had to be skipped within that
	// record. It is aligned with Records (one entry per record, empty
	// for records without warnings) so the UI can attach warnings to the
	// record the user actually committed instead of the whole file.
	RecordWarnings [][]string
	// FileWarnings holds the warnings that cannot be attributed to a
	// single record — for example a truncated file whose last record was
	// dropped. They apply to the file as a whole.
	FileWarnings []string
	// RecordWarningsTyped is the typed bilingual form of RecordWarnings
	// (phase 4a): one entry per record, aligned with Records and
	// RecordWarnings (empty for records without warnings). Rendering a
	// typed warning in LangRussian equals the legacy string byte for
	// byte; the display layer renders the typed warnings in the current
	// interface language, so the record-info card can re-localize the
	// warnings of an already committed record after a language switch
	// without re-reading the file.
	RecordWarningsTyped [][]Warning
	// FileWarningsTyped is the typed bilingual form of FileWarnings,
	// aligned with it one-to-one.
	FileWarningsTyped []Warning
}

// FormatForPath maps a file path to a format by its extension. An
// unsupported extension fails with an *OpenError of
// CategoryUnsupportedExtension naming the file's base name.
func FormatForPath(path string) (Format, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gb", ".gbk":
		return FormatGenBank, nil
	case ".fa", ".fasta", ".fna":
		return FormatFASTA, nil
	default:
		return FormatGenBank, &OpenError{Category: CategoryUnsupportedExtension, Name: baseName(path)}
	}
}

// Open reads the file at path and parses it. The caller's state is never
// touched unless Open returns a nil error. Every failure is a classified
// *OpenError — unsupported extension, read failure or malformed content —
// carrying the file's base name and a user-facing Russian message; see
// openerror.go.
func Open(path string) (*Result, error) {
	format, err := FormatForPath(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &OpenError{Category: CategoryRead, Name: baseName(path), Cause: err}
	}
	res, err := Parse(data, format)
	if err != nil {
		return nil, WithFile(err, baseName(path))
	}
	return res, nil
}

// Parse parses data of the given format. An empty input is an error: the
// upstream parsers would silently return zero records for it. The detected
// format is recorded on the result. A content failure fails with an
// *OpenError of CategoryMalformed; the file name is not known here, so
// callers that know it attach it with WithFile.
func Parse(data []byte, format Format) (*Result, error) {
	if len(data) == 0 {
		return nil, &OpenError{Category: CategoryMalformed,
			Cause: newDiagError(nil, "входной файл пуст", "the input file is empty")}
	}
	var (
		res *Result
		err error
	)
	switch format {
	case FormatGenBank:
		res, err = parseGenBank(data)
	case FormatFASTA:
		res, err = parseFASTA(data)
	default:
		return nil, newDiagError(nil, "неизвестный формат %d", "unknown format %d", int(format))
	}
	if err != nil {
		return nil, &OpenError{Category: CategoryMalformed, Cause: err}
	}
	res.Format = format
	return res, nil
}
