package seqio

import (
	"os"
	"strings"
	"testing"

	polygb "github.com/bebop/poly/io/genbank"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

func openFixture(t *testing.T, name string) *Result {
	t.Helper()
	res, err := Open("testdata/" + name)
	if err != nil {
		t.Fatalf("Open(%q): unexpected error: %v", name, err)
	}
	return res
}

func mustFeature(t *testing.T, rec *dnadata.Record, name string) dnadata.Feature {
	t.Helper()
	for _, f := range rec.Features {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("record %q: feature %q not found (have %v)", rec.Name, name, featureNames(rec))
	return dnadata.Feature{}
}

func featureNames(rec *dnadata.Record) []string {
	names := make([]string, 0, len(rec.Features))
	for _, f := range rec.Features {
		names = append(names, f.Name)
	}
	return names
}

func iv(start, end int) dnadata.Interval { return dnadata.Interval{Start: start, End: end} }

func assertInterval(t *testing.T, got, want dnadata.Interval) {
	t.Helper()
	if got != want {
		t.Errorf("interval = %v, want %v", got, want)
	}
}

func assertIntervals(t *testing.T, f dnadata.Feature, want ...dnadata.Interval) {
	t.Helper()
	if len(f.Intervals) != len(want) {
		t.Fatalf("feature %q: %d intervals %v, want %d %v", f.Name, len(f.Intervals), f.Intervals, len(want), want)
	}
	for i := range want {
		assertInterval(t, f.Intervals[i], want[i])
	}
}

func TestMultiGenBankFixture(t *testing.T) {
	res := openFixture(t, "multi.gb")
	if len(res.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(res.Records))
	}
	if len(res.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", res.Warnings)
	}

	rec1 := &res.Records[0]
	if rec1.Name != "pv-multi-1" {
		t.Errorf("record 1 name = %q", rec1.Name)
	}
	if rec1.Topology != dnadata.TopologyCircular {
		t.Errorf("record 1 topology = %v, want circular", rec1.Topology)
	}
	if rec1.Length() != 200 {
		t.Errorf("record 1 length = %d, want 200", rec1.Length())
	}
	if want := strings.Repeat("ACGT", 50); rec1.Sequence != want {
		t.Errorf("record 1 sequence mismatch")
	}
	if len(rec1.Features) != 11 {
		t.Fatalf("record 1 features = %d (%v), want 11", len(rec1.Features), featureNames(rec1))
	}

	// source 1..200: full span, name falls back to the feature type.
	src := mustFeature(t, rec1, "source")
	assertIntervals(t, src, iv(0, 200))
	if src.Direction != dnadata.DirectionForward {
		t.Errorf("source direction = %v", src.Direction)
	}
	// The feature key feeds the annotation-search metadata (spec §3).
	if src.Type != "source" {
		t.Errorf("source type = %q, want «source»", src.Type)
	}

	// gene 10..50 /gene="Участок A": zero-based half-open.
	a := mustFeature(t, rec1, "Участок A")
	assertIntervals(t, a, iv(9, 50))
	if a.Direction != dnadata.DirectionForward {
		t.Errorf("A direction = %v", a.Direction)
	}
	if a.Type != "gene" {
		t.Errorf("A type = %q, want «gene»", a.Type)
	}

	// complement(60..80) with /label winning over /gene and /product.
	b := mustFeature(t, rec1, "Участок B")
	assertIntervals(t, b, iv(59, 80))
	if b.Direction != dnadata.DirectionReverse {
		t.Errorf("B direction = %v, want reverse", b.Direction)
	}
	if b.Type != "CDS" {
		t.Errorf("B type = %q, want «CDS»", b.Type)
	}

	// join(100..120,150..180) with /product: two intervals in file order.
	c := mustFeature(t, rec1, "Участок C")
	assertIntervals(t, c,
		iv(99, 120), iv(149, 180))

	// gene 42: single position becomes the one-base interval [41,42);
	// no qualifier means the name falls back to the feature type.
	single := mustFeature(t, rec1, "gene")
	if single.TotalLength() != 1 {
		t.Errorf("single-position feature length = %d, want 1", single.TotalLength())
	}
	assertIntervals(t, single, iv(41, 42))

	// <30..>50: partial at both ends, name falls back to the type.
	partialBoth := mustFeature(t, rec1, "CDS")
	assertIntervals(t, partialBoth, iv(29, 50))
	if !partialBoth.FivePrimePartial || !partialBoth.ThreePrimePartial {
		t.Errorf("partial both ends: 5'=%v 3'=%v, want both true",
			partialBoth.FivePrimePartial, partialBoth.ThreePrimePartial)
	}

	// misc_feature 40..60 overlaps the gene feature.
	misc := mustFeature(t, rec1, "misc_feature")
	assertIntervals(t, misc, iv(39, 60))

	// 190..200 with a multiline /label value.
	d := mustFeature(t, rec1, "Участок D second part")
	assertIntervals(t, d, iv(189, 200))

	// complement(join(20..30,100..110)): reverse strand, parts in file order.
	e := mustFeature(t, rec1, "Участок E")
	assertIntervals(t, e,
		iv(19, 30), iv(99, 110))
	if e.Direction != dnadata.DirectionReverse {
		t.Errorf("E direction = %v, want reverse", e.Direction)
	}

	// gene 195..>200: partial at the 3' end only. Two features share the
	// type-fallback name "gene", so find this one by its interval.
	var partial3 bool
	for _, f := range rec1.Features {
		if len(f.Intervals) == 1 && f.Intervals[0] == iv(194, 200) {
			partial3 = f.ThreePrimePartial && !f.FivePrimePartial
		}
	}
	if !partial3 {
		t.Error("feature 195..>200: expected 3' partial only")
	}

	// join(180..190,1..10): a join crossing the ring origin, parts kept in
	// file order (matching the demo record convention).
	h := mustFeature(t, rec1, "Участок H")
	assertIntervals(t, h,
		iv(179, 190), iv(0, 10))
	if h.Direction != dnadata.DirectionForward {
		t.Errorf("H direction = %v", h.Direction)
	}

	// Feature IDs are unique and hit-testable.
	seen := map[string]bool{}
	for _, f := range rec1.Features {
		if seen[f.ID] {
			t.Errorf("duplicate feature ID %q", f.ID)
		}
		seen[f.ID] = true
		if _, ok := rec1.FeatureByID(f.ID); !ok {
			t.Errorf("FeatureByID(%q) not found", f.ID)
		}
	}

	rec2 := &res.Records[1]
	if rec2.Name != "pv-multi-2" {
		t.Errorf("record 2 name = %q", rec2.Name)
	}
	if rec2.Topology != dnadata.TopologyLinear {
		t.Errorf("record 2 topology = %v, want linear", rec2.Topology)
	}
	if rec2.Length() != 100 {
		t.Errorf("record 2 length = %d, want 100", rec2.Length())
	}
	if len(rec2.Features) != 3 {
		t.Fatalf("record 2 features = %d (%v), want 3", len(rec2.Features), featureNames(rec2))
	}
	f := mustFeature(t, rec2, "Участок F")
	assertIntervals(t, f, iv(4, 15))
	g := mustFeature(t, rec2, "Участок G")
	assertIntervals(t, g, iv(19, 30))
	if g.Direction != dnadata.DirectionReverse {
		t.Errorf("G direction = %v, want reverse", g.Direction)
	}
	if !g.ThreePrimePartial || g.FivePrimePartial {
		t.Errorf("G partials: 5'=%v 3'=%v, want 3' only", g.FivePrimePartial, g.ThreePrimePartial)
	}
}

func TestGenBankUnsupportedLocationsWarn(t *testing.T) {
	res := openFixture(t, "warnloc.gb")
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := &res.Records[0]
	// source and the valid CDS survive; the four unsupported locations are
	// skipped with a warning each.
	if len(rec.Features) != 2 {
		t.Fatalf("features = %d (%v), want 2 (source, Участок OK)", len(rec.Features), featureNames(rec))
	}
	ok := mustFeature(t, rec, "Участок OK")
	assertIntervals(t, ok, iv(89, 120))

	if len(res.Warnings) != 4 {
		t.Fatalf("warnings = %d, want 4: %v", len(res.Warnings), res.Warnings)
	}
	for i, name := range []string{"Участок W1", "Участок W2", "Участок W3", "Участок W4"} {
		if !strings.Contains(res.Warnings[i], name) {
			t.Errorf("warning %d = %q, want it to name %q", i, res.Warnings[i], name)
		}
		if !strings.Contains(res.Warnings[i], "не поддерживается") {
			t.Errorf("warning %d = %q, want a 'не поддерживается' phrasing", i, res.Warnings[i])
		}
	}
	// The four warnings belong to the single record: they are attributed
	// to it and none of them is file-level.
	if len(res.RecordWarnings) != 1 || len(res.RecordWarnings[0]) != 4 {
		t.Fatalf("record warnings = %v, want one entry with 4 warnings", res.RecordWarnings)
	}
	for i, w := range res.RecordWarnings[0] {
		if w != res.Warnings[i] {
			t.Errorf("record warning %d = %q, want the flat warning %q", i, w, res.Warnings[i])
		}
	}
	if len(res.FileWarnings) != 0 {
		t.Errorf("file warnings = %v, want none", res.FileWarnings)
	}
}

// TestGenBankPerRecordWarningAttribution checks that the warnings of a
// multi-record file are attributed to the record they occurred in: the
// first entry carries the skipped-location warning, the clean second
// entry carries none, and nothing is file-level.
func TestGenBankPerRecordWarningAttribution(t *testing.T) {
	res := openFixture(t, "multiwarn.gb")
	if len(res.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(res.Records))
	}
	if len(res.RecordWarnings) != 2 {
		t.Fatalf("record warnings = %d entries, want one per record", len(res.RecordWarnings))
	}
	if len(res.RecordWarnings[0]) != 1 || !strings.Contains(res.RecordWarnings[0][0], "Участок W") {
		t.Errorf("first record warnings = %v, want the «Участок W» skip warning", res.RecordWarnings[0])
	}
	if len(res.RecordWarnings[1]) != 0 {
		t.Errorf("second record warnings = %v, want none", res.RecordWarnings[1])
	}
	if len(res.FileWarnings) != 0 {
		t.Errorf("file warnings = %v, want none", res.FileWarnings)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != res.RecordWarnings[0][0] {
		t.Errorf("flat warnings = %v, want the single record warning", res.Warnings)
	}
}

// TestGenBankTruncatedFileWarnsAtFileScope checks the truncated-file
// warning: the complete record loads, the dropped trailing record yields a
// file-level warning that is attributed to no record.
func TestGenBankTruncatedFileWarnsAtFileScope(t *testing.T) {
	res := openFixture(t, "truncated.gb")
	if len(res.Records) != 1 || res.Records[0].Name != "pv-trunc-1" {
		t.Fatalf("records = %v, want only the complete pv-trunc-1", res.Records)
	}
	if len(res.FileWarnings) != 1 || !strings.Contains(res.FileWarnings[0], "оборван") {
		t.Fatalf("file warnings = %v, want the truncation warning", res.FileWarnings)
	}
	if len(res.RecordWarnings) != 1 || len(res.RecordWarnings[0]) != 0 {
		t.Errorf("record warnings = %v, want one empty entry for the loaded record", res.RecordWarnings)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != res.FileWarnings[0] {
		t.Errorf("flat warnings = %v, want the single file-level warning", res.Warnings)
	}
	if res.Format != FormatGenBank {
		t.Errorf("format = %v, want GenBank", res.Format)
	}
}

func TestGenBankPartialSinglePositions(t *testing.T) {
	res := openFixture(t, "partial_single.gb")
	rec := &res.Records[0]
	p1 := mustFeature(t, rec, "Участок P1")
	assertIntervals(t, p1, iv(41, 42))
	if !p1.FivePrimePartial || p1.ThreePrimePartial {
		t.Errorf("P1 partials: 5'=%v 3'=%v, want 5' only", p1.FivePrimePartial, p1.ThreePrimePartial)
	}
	p2 := mustFeature(t, rec, "Участок P2")
	assertIntervals(t, p2, iv(149, 150))
	if p2.FivePrimePartial || !p2.ThreePrimePartial {
		t.Errorf("P2 partials: 5'=%v 3'=%v, want 3' only", p2.FivePrimePartial, p2.ThreePrimePartial)
	}
}

func TestGenBankJoinWithSpaces(t *testing.T) {
	res := openFixture(t, "spaces.gb")
	rec := &res.Records[0]
	s := mustFeature(t, rec, "Участок S")
	assertIntervals(t, s, iv(9, 20), iv(29, 40))
	if s.Direction != dnadata.DirectionForward {
		t.Errorf("S direction = %v", s.Direction)
	}
}

func TestGenBankAdjacentFeatureLinesSplit(t *testing.T) {
	res := openFixture(t, "adjacent.gb")
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := &res.Records[0]
	// The adapter splits the adjacent CDS line into its own feature with
	// a neutral inserted qualifier, so nothing is merged and nothing is
	// lost.
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings = %d, want 0: %v", len(res.Warnings), res.Warnings)
	}
	if len(rec.Features) != 3 {
		t.Fatalf("features = %d (%v), want 3 (source, gene, CDS)", len(rec.Features), featureNames(rec))
	}
	if rec.Features[0].Name != "source" {
		t.Errorf("first feature = %q, want source", rec.Features[0].Name)
	}
	gene := mustFeature(t, rec, "gene")
	assertIntervals(t, gene, iv(9, 20))
	cds := mustFeature(t, rec, "Участок adj2")
	assertIntervals(t, cds, iv(29, 40))
}

// TestGenBankAdjacentFeatureChain checks a chain of same-indent feature
// lines with qualifiers interleaved: every well-formed adjacent line is
// split into its own feature, in file order, without warnings.
func TestGenBankAdjacentFeatureChain(t *testing.T) {
	res := openFixture(t, "adjacent_chain.gb")
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings = %d, want 0: %v", len(res.Warnings), res.Warnings)
	}
	rec := &res.Records[0]
	if len(rec.Features) != 6 {
		t.Fatalf("features = %d (%v), want 6", len(rec.Features), featureNames(rec))
	}
	want := []string{"source", "gene", "Участок chain2", "misc_feature", "Участок chain4", "misc_feature"}
	for i, name := range want {
		if rec.Features[i].Name != name {
			t.Errorf("feature %d = %q, want %q", i, rec.Features[i].Name, name)
		}
	}
	assertIntervals(t, rec.Features[1], iv(9, 20))
	assertIntervals(t, rec.Features[5], iv(89, 100))
}

// TestGenBankAdjacentUnsupportedKeepsWarning documents the residual
// behaviour: an adjacent line whose location the parser cannot handle is
// not split (the shape check excludes it) and the merge is reported as a
// warning instead of passing silently.
func TestGenBankAdjacentUnsupportedKeepsWarning(t *testing.T) {
	res := openFixture(t, "adjacent_unfixed.gb")
	if len(res.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(res.Records))
	}
	rec := &res.Records[0]
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "объединены") {
		t.Fatalf("warnings = %v, want one 'объединены' warning", res.Warnings)
	}
	if len(rec.Features) != 2 {
		t.Fatalf("features = %d (%v), want 2 (source, gene)", len(rec.Features), featureNames(rec))
	}
	assertIntervals(t, mustFeature(t, rec, "gene"), iv(9, 20))
}

// TestGenBankQualifierContinuationNotSplit guards the shape check: a
// same-indent qualifier continuation line that happens to look like text
// must stay a qualifier continuation, not be split into a feature.
func TestGenBankQualifierContinuationNotSplit(t *testing.T) {
	res := openFixture(t, "adjacent_qualcont.gb")
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings = %d, want 0: %v", len(res.Warnings), res.Warnings)
	}
	rec := &res.Records[0]
	if len(rec.Features) != 2 {
		t.Fatalf("features = %d (%v), want 2 (source, gene)", len(rec.Features), featureNames(rec))
	}
	gene := mustFeature(t, rec, "Участок q")
	assertIntervals(t, gene, iv(9, 20))
}

func TestGenBankInlineEdgeCases(t *testing.T) {
	// A file whose only record is unterminated must be an error, not an
	// empty record list.
	unterminated := "LOCUS       pv-x                        20 bp    DNA     linear   UNF 01-JAN-2020\n" +
		"DEFINITION  unterminated\n" +
		"FEATURES             Location/Qualifiers\n" +
		"     source          1..20\n" +
		"                     /organism=\"probe\"\n" +
		"ORIGIN\n" +
		"        1 acgtacgtac gtacgtacgt\n"
	if _, err := Parse([]byte(unterminated), FormatGenBank); err == nil ||
		!strings.Contains(err.Error(), "не закрыта строкой //") {
		t.Errorf("unterminated record: error = %v, want an unterminated-record error", err)
	}

	// Garbage without a LOCUS line must be an error as well. (Note: both
	// Poly and the pre-scan treat any line containing "LOCUS" as a record
	// start, so the probe text must not contain that substring.)
	if _, err := Parse([]byte("просто текст без заголовка\n"), FormatGenBank); err == nil ||
		!strings.Contains(err.Error(), "нет разобранных записей") {
		t.Errorf("garbage input: error = %v, want a no-records error", err)
	}

	// CRLF line endings must parse identically to LF (real-world files
	// such as NCBI exports use CRLF).
	data, err := os.ReadFile("testdata/multi.gb")
	if err != nil {
		t.Fatalf("read multi.gb: %v", err)
	}
	crlf := strings.ReplaceAll(string(data), "\n", "\r\n")
	resLF, err := Parse(data, FormatGenBank)
	if err != nil {
		t.Fatalf("Parse LF: %v", err)
	}
	resCRLF, err := Parse([]byte(crlf), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse CRLF: %v", err)
	}
	if len(resLF.Records) != len(resCRLF.Records) {
		t.Fatalf("CRLF records = %d, LF records = %d", len(resCRLF.Records), len(resLF.Records))
	}
	for i := range resLF.Records {
		if resLF.Records[i].Sequence != resCRLF.Records[i].Sequence {
			t.Errorf("record %d: CRLF sequence differs from LF", i)
		}
		if len(resLF.Records[i].Features) != len(resCRLF.Records[i].Features) {
			t.Errorf("record %d: CRLF feature count differs from LF", i)
		}
	}
}

func TestGenBankFatalErrors(t *testing.T) {
	tests := []struct {
		fixture string
		want    string
	}{
		{"bad_oob.gb", "вне записи длиной 120"},
		{"bad_range.gb", "некорректное расположение"},
		{"bad_malformed.gb", "некорректное расположение"},
		{"bad_nofeat.gb", "отсутствует раздел FEATURES"},
		{"bad_emptyfeat.gb", "раздел FEATURES"},
		{"bad_emptyseq.gb", "пустая последовательность"},
		{"bad_len.gb", "заявленная длина"},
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

// TestGenBankCompoundTerminalPart checks the arrow-head metadata of parsed
// compound features: the terminal part follows the order of the location
// parts — the last part for a forward feature, the first part under an
// outer complement — and single-part features are their own terminal.
func TestGenBankCompoundTerminalPart(t *testing.T) {
	res := openFixture(t, "multi.gb")
	rec1 := &res.Records[0]

	// join(100..120,150..180), forward: the head sits on the last part.
	c := mustFeature(t, rec1, "Участок C")
	if c.TerminalPart != 1 {
		t.Errorf("C TerminalPart = %d, want 1 (last part of a forward join)", c.TerminalPart)
	}
	if got := c.Intervals[c.TerminalPart]; got != iv(149, 180) {
		t.Errorf("C terminal part = %v, want [149,180)", got)
	}

	// complement(join(20..30,100..110)): the outer complement puts the
	// biological 3' end on the first part in file order.
	e := mustFeature(t, rec1, "Участок E")
	if e.TerminalPart != 0 {
		t.Errorf("E TerminalPart = %d, want 0 (first part under an outer complement)", e.TerminalPart)
	}
	if got := e.Intervals[e.TerminalPart]; got != iv(19, 30) {
		t.Errorf("E terminal part = %v, want [19,30)", got)
	}

	// join(180..190,1..10): parts keep their file order even when the
	// second part has the lower coordinates, so the terminal is the last
	// part in file order — not the geometrically outermost one.
	h := mustFeature(t, rec1, "Участок H")
	if h.TerminalPart != 1 {
		t.Errorf("H TerminalPart = %d, want 1", h.TerminalPart)
	}
	if got := h.Intervals[h.TerminalPart]; got != iv(0, 10) {
		t.Errorf("H terminal part = %v, want [0,10)", got)
	}

	// Single-part features are their own terminal.
	for _, name := range []string{"Участок A", "Участок B", "Участок D second part"} {
		f := mustFeature(t, rec1, name)
		if f.TerminalPart != 0 {
			t.Errorf("%s TerminalPart = %d, want 0", name, f.TerminalPart)
		}
	}
}

// TestGenBankFeatureTypeColorStable checks that a GenBank feature type
// keeps its palette colour across records and parse runs: the index comes
// from a hash of the type name, not from the set of types around it (the
// old sorted-first-seen index shifted a type's colour whenever the
// surrounding types changed).
func TestGenBankFeatureTypeColorStable(t *testing.T) {
	const rec = `LOCUS       col-a                         60 bp    DNA     linear   UNF 01-JAN-2020
DEFINITION  colour stability record one
FEATURES             Location/Qualifiers
     source          1..60
                     /organism="neutral synthetic"
     CDS             5..20
                     /gene="g1"
     gene            25..40
                     /gene="g2"
ORIGIN
          1 acgtacgtac gtacgtacgt acgtacgtac gtacgtacgt acgtacgtac gtacgtacgt
//
LOCUS       col-b                         60 bp    DNA     linear   UNF 01-JAN-2020
DEFINITION  colour stability record two
FEATURES             Location/Qualifiers
     source          1..60
                     /organism="neutral synthetic"
     tRNA            3..12
                     /gene="g3"
     misc_feature    15..25
                     /gene="g4"
     gene            30..45
                     /gene="g5"
ORIGIN
          1 acgtacgtac gtacgtacgt acgtacgtac gtacgtacgt acgtacgtac gtacgtacgt
//
`
	res, err := Parse([]byte(rec), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(res.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(res.Records))
	}
	rec1, rec2 := &res.Records[0], &res.Records[1]

	// The same type in two records with different surrounding types keeps
	// one colour.
	gene1 := mustFeature(t, rec1, "g2")
	gene2 := mustFeature(t, rec2, "g5")
	if gene1.Color != gene2.Color {
		t.Errorf("type gene colour differs across records: %v vs %v", gene1.Color, gene2.Color)
	}
	// Types unique to one record still land inside the palette.
	cds := mustFeature(t, rec1, "g1")
	trna := mustFeature(t, rec2, "g3")
	misc := mustFeature(t, rec2, "g4")
	for name, f := range map[string]dnadata.Feature{"CDS": cds, "tRNA": trna, "misc_feature": misc} {
		inPalette := false
		for _, pal := range featurePalette {
			if f.Color == pal {
				inPalette = true
				break
			}
		}
		if !inPalette {
			t.Errorf("type %s colour %v is not in the palette", name, f.Color)
		}
	}

	// The index depends only on the type name, not on the record's type
	// set: the same name maps to the same index whatever surrounds it.
	idx1 := typeColorIndex([]polygb.Feature{{Type: "source"}, {Type: "CDS"}, {Type: "gene"}})
	idx2 := typeColorIndex([]polygb.Feature{{Type: "source"}, {Type: "tRNA"}, {Type: "misc_feature"}, {Type: "gene"}})
	if idx1["gene"] != idx2["gene"] {
		t.Errorf("gene index %d vs %d across different type sets", idx1["gene"], idx2["gene"])
	}
	for typ, idx := range idx1 {
		if idx != typeColor(typ) {
			t.Errorf("type %q index %d != typeColor %d", typ, idx, typeColor(typ))
		}
	}

	// Parsing the same data twice is deterministic.
	again, err := Parse([]byte(rec), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse again: %v", err)
	}
	for i := range again.Records {
		for j, f := range again.Records[i].Features {
			if f.Color != res.Records[i].Features[j].Color {
				t.Fatalf("record %d feature %q colour differs between parse runs", i, f.Name)
			}
		}
	}
}

// TestGenBankTranslationQualifierPassthrough checks the passive
// /translation metadata of the parser: the qualifier text reaches the model
// exactly as the parser supplies it — in order, with no character
// substitutions and no derivation — a feature without the qualifier keeps
// the field empty, and an empty quoted value carries no text. The probes
// reuse the neutral partial_single.gb record bytes with a test-only string
// substitution that inserts a clearly non-sequence sentinel; no sequence
// data is generated.
func TestGenBankTranslationQualifierPassthrough(t *testing.T) {
	data, err := os.ReadFile("testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(data)

	// The sentinel is inserted at the fixture's own qualifier indent so it
	// classifies exactly like the fixture's qualifier lines.
	indent := ""
	for _, ln := range strings.Split(base, "\n") {
		if strings.Contains(ln, `/label="Участок P1"`) {
			indent = ln[:len(ln)-len(strings.TrimLeft(ln, " "))]
			break
		}
	}
	if indent == "" {
		t.Fatal("fixture setup: no /label line for «Участок P1»")
	}
	insert := func(label, qualifier string) string {
		probe := strings.Replace(base, label, label+"\n"+indent+qualifier, 1)
		if probe == base {
			t.Fatalf("fixture setup: label %q not found", label)
		}
		return probe
	}
	parse := func(t *testing.T, probe string) *dnadata.Record {
		t.Helper()
		res, err := Parse([]byte(probe), FormatGenBank)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(res.Warnings) != 0 {
			t.Fatalf("Parse warnings = %v, want none", res.Warnings)
		}
		return &res.Records[0]
	}

	// Baseline: the untouched fixture carries no /translation qualifier, so
	// every feature keeps the empty passive field.
	for _, f := range parse(t, base).Features {
		if f.Translation != "" {
			t.Errorf("feature %q: Translation = %q, want empty on the untouched fixture", f.Name, f.Translation)
		}
	}

	// Single-line qualifier: the sentinel reaches the model verbatim and
	// the other CDS feature keeps the field empty.
	rec := parse(t, insert(`/label="Участок P1"`, `/translation="pv-mock-text"`))
	if got := mustFeature(t, rec, "Участок P1").Translation; got != "pv-mock-text" {
		t.Errorf("P1 Translation = %q, want the sentinel verbatim", got)
	}
	if got := mustFeature(t, rec, "Участок P2").Translation; got != "" {
		t.Errorf("P2 Translation = %q, want empty without the qualifier", got)
	}

	// Multi-line qualifier: the parser's generic qualifier handling
	// concatenates the continuation lines; the stored text keeps that order
	// exactly, characters untouched.
	multi := "/translation=\"pv-mock-text-1\n" + indent + "pv-mock-text-2\""
	rec = parse(t, insert(`/label="Участок P2"`, multi))
	if got, want := mustFeature(t, rec, "Участок P2").Translation, "pv-mock-text-1pv-mock-text-2"; got != want {
		t.Errorf("multi-line P2 Translation = %q, want %q", got, want)
	}

	// Empty quoted value: no text reaches the model.
	rec = parse(t, insert(`/label="Участок P1"`, `/translation=""`))
	if got := mustFeature(t, rec, "Участок P1").Translation; got != "" {
		t.Errorf("empty qualifier: Translation = %q, want empty", got)
	}
}

// parseProbe parses the neutral partial_single.gb fixture with a single
// qualifier line inserted at the fixture's own qualifier indent, so the
// probe classifies exactly like the fixture's qualifier lines. No sequence
// data is generated; the inserted strings are test sentinels.
func parseProbe(t *testing.T, base, label, qualifier string) *dnadata.Record {
	t.Helper()
	indent := ""
	for _, ln := range strings.Split(base, "\n") {
		if strings.Contains(ln, label) {
			indent = ln[:len(ln)-len(strings.TrimLeft(ln, " "))]
			break
		}
	}
	if indent == "" {
		t.Fatalf("fixture setup: label %q not found", label)
	}
	probe := strings.Replace(base, label, label+"\n"+indent+qualifier, 1)
	if probe == base {
		t.Fatalf("fixture setup: label %q not found", label)
	}
	res, err := Parse([]byte(probe), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("Parse warnings = %v, want none", res.Warnings)
	}
	return &res.Records[0]
}

// insertFeatureLine inserts a whole well-formed feature line with its own
// qualifier after the qualifier line of the given label; the sanitizer's
// pre-scan classifies it as a separate feature, so Poly sees it as an
// independent feature. The location forms below are the ones Poly itself
// can parse: a plain sub-location followed by a parenthesised one inside a
// join fails the Poly comma scan, and sanitize.go reports it as unsupported
// before parsing (covered by the sanitizer tests).
func insertFeatureLine(t *testing.T, base, label, featureLine string, qualifiers ...string) string {
	t.Helper()
	indent := ""
	featIndent := ""
	for _, ln := range strings.Split(base, "\n") {
		if strings.Contains(ln, label) {
			indent = ln[:len(ln)-len(strings.TrimLeft(ln, " "))]
		}
		if strings.HasPrefix(ln, "     source") {
			featIndent = ln[:len(ln)-len(strings.TrimLeft(ln, " "))]
		}
	}
	if indent == "" || featIndent == "" {
		t.Fatalf("fixture setup: label or source line not found")
	}
	added := label + "\n" + featIndent + featureLine
	for _, q := range qualifiers {
		added += "\n" + indent + q
	}
	return strings.Replace(base, label, added, 1)
}

// TestGenBankCodonStartMetadata checks the explicit /codon_start metadata
// the protein track consumes (spec §9): the qualifier value reaches the
// model verbatim, values outside 1..3 are reported as invalid instead of
// being repaired, and a feature without the qualifier keeps the format
// default marker. The probes reuse the neutral partial_single.gb record
// bytes with a test-only string substitution that inserts a clearly
// non-sequence qualifier; no sequence data is generated.
func TestGenBankCodonStartMetadata(t *testing.T) {
	data, err := os.ReadFile("testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(data)
	label := `/label="Участок P1"`

	// Baseline: the untouched fixture carries no /codon_start qualifier,
	// so every feature keeps the absent marker (GenBank default 1).
	for _, f := range parseProbe(t, base, label, `/translation="pv-mock-text"`).Features {
		if f.CodonStart != dnadata.CodonStartAbsent {
			t.Errorf("feature %q: CodonStart = %d, want CodonStartAbsent", f.Name, f.CodonStart)
		}
	}

	cases := []struct {
		qualifier string
		want      int
	}{
		{`/codon_start="1"`, 1},
		{`/codon_start="2"`, 2},
		{`/codon_start="3"`, 3},
		{`/codon_start=2`, 2}, // unquoted form: the parser strips quotes
		{`/codon_start="4"`, dnadata.CodonStartInvalid},
		{`/codon_start="0"`, dnadata.CodonStartInvalid},
		{`/codon_start="x"`, dnadata.CodonStartInvalid},
	}
	for _, tc := range cases {
		rec := parseProbe(t, base, label, tc.qualifier)
		if got := mustFeature(t, rec, "Участок P1").CodonStart; got != tc.want {
			t.Errorf("%s: CodonStart = %d, want %d", tc.qualifier, got, tc.want)
		}
		// The other feature is untouched: the metadata never leaks.
		if got := mustFeature(t, rec, "Участок P2").CodonStart; got != dnadata.CodonStartAbsent {
			t.Errorf("%s: P2 CodonStart = %d, want CodonStartAbsent", tc.qualifier, got)
		}
	}
}

// TestGenBankStrandMixedMetadata checks the strand-uniformity fact the
// protein track consumes (spec §9): a join with a complement part on any
// nesting depth is reported as strand-mixed, while complement(join(...))
// and a plain uniform join stay uniform. The order of the parts stays a
// file fact; the marker never reorders anything.
func TestGenBankStrandMixedMetadata(t *testing.T) {
	data, err := os.ReadFile("testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(data)
	label := `/label="Участок P2"`

	cases := []struct {
		location  string
		direction dnadata.Direction
		mixed     bool
	}{
		// A complemented part inside a join at any depth conflicts with the
		// join's own strand: the file order alone does not determine the
		// reading order of the text.
		{"join(complement(10..20),30..40)", dnadata.DirectionForward, true},
		{"join(complement(10..20),complement(30..40))", dnadata.DirectionForward, true},
		{"join(10..20,30..40)", dnadata.DirectionForward, false},
		{"complement(join(10..20,30..40))", dnadata.DirectionReverse, false},
		{"complement(join(complement(10..20),30..40))", dnadata.DirectionReverse, true},
	}
	for _, tc := range cases {
		feat := "CDS             " + tc.location
		probe := insertFeatureLine(t, base, label, feat, "/translation=\"pv-mock-text\"", `/label="Участок M1"`)
		rec, err := Parse([]byte(probe), FormatGenBank)
		if err != nil {
			t.Fatalf("Parse %s: %v", tc.location, err)
		}
		if len(rec.Warnings) != 0 {
			t.Fatalf("%s: Parse warnings = %v, want none", tc.location, rec.Warnings)
		}
		f := mustFeature(t, &rec.Records[0], "Участок M1")
		if f.Direction != tc.direction {
			t.Errorf("%s: Direction = %v, want %v", tc.location, f.Direction, tc.direction)
		}
		if f.StrandMixed != tc.mixed {
			t.Errorf("%s: StrandMixed = %v, want %v", tc.location, f.StrandMixed, tc.mixed)
		}
		if f.Translation != "pv-mock-text" {
			t.Errorf("%s: Translation = %q, want the sentinel verbatim", tc.location, f.Translation)
		}
	}

	// Baseline: the untouched fixture keeps the uniform marker everywhere.
	for _, f := range parseRaw(t, base).Records[0].Features {
		if f.StrandMixed {
			t.Errorf("feature %q: StrandMixed = true on the untouched fixture", f.Name)
		}
	}
}

// parseRaw parses raw probe bytes; it exists so the baseline probe can
// reuse the fixture bytes unchanged.
func parseRaw(t *testing.T, data string) *Result {
	t.Helper()
	res, err := Parse([]byte(data), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return res
}
