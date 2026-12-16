package seqio

import (
	"os"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// This file pins the GenBank import behaviours documented in README.ru.md
// «Ограничения разбора» to the actual observable outcome of seqio.Parse:
// the repaired handling of "=" inside /label values (the old silent
// truncation is fixed; the assertions are the regression guard) and the
// intended coexistence of a genuine join(1..1) feature with a rewritten
// skip marker (the README bullet that called it a limitation was stale
// and has been corrected). The probes reuse the neutral partial_single.gb
// and multi.gb fixture bytes with annotation-text-only substitutions; no
// sequence data is generated.

// TestGenBankLabelEqualsInValuePreserved checks that a plain-text /label
// value containing "=" survives the import verbatim: Poly cuts a qualifier
// line at the first "=", and the sanitizer moves the rest of the line to a
// continuation line it reassembles in full (sanitize.go, labelEqualsRepair),
// with the double quotes of the moved remainder stripped so the value ends
// up exactly as ordinary one-line Poly quote handling would. Normal labels,
// the label→gene→product fallback, the neighbouring features and the record
// itself are untouched, and a valid label produces no warning. Attribution
// after a repaired label (following qualifier, existing continuation line)
// and Poly's own multi-line continuation semantics (trimmed and
// concatenated without a separator) are asserted too.
func TestGenBankLabelEqualsInValuePreserved(t *testing.T) {
	data, err := os.ReadFile("testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(data)

	// relabel replaces the /label line content; the original line indent
	// stays in place, so additional lines must carry qualifierIndent
	// themselves.
	relabel := func(newLabel string) string {
		probe := strings.Replace(base, `/label="Участок P1"`, newLabel, 1)
		if probe == base {
			t.Fatal("fixture setup: /label «Участок P1» not found")
		}
		return probe
	}
	// qualifierIndent is the fixture's own qualifier column, so an inserted
	// qualifier line classifies exactly like the fixture's.
	qualifierIndent := ""
	for _, ln := range strings.Split(base, "\n") {
		if strings.Contains(ln, `/label="Участок P1"`) {
			qualifierIndent = ln[:len(ln)-len(strings.TrimLeft(ln, " "))]
			break
		}
	}
	if qualifierIndent == "" {
		t.Fatal("fixture setup: no /label line for «Участок P1»")
	}

	parseSingle := func(t *testing.T, probe string) *dnadata.Record {
		t.Helper()
		res, err := Parse([]byte(probe), FormatGenBank)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(res.Warnings) != 0 {
			t.Errorf("warnings = %v, want none for a valid label", res.Warnings)
		}
		if len(res.Records) != 1 {
			t.Fatalf("records = %d, want 1", len(res.Records))
		}
		rec := &res.Records[0]
		if rec.Length() != 200 {
			t.Errorf("record length = %d, want 200: the record itself is retained", rec.Length())
		}
		return rec
	}

	// A single internal "=": the full text reaches the display name.
	rec := parseSingle(t, relabel(`/label="pv-mock = note"`))
	if f := mustFeature(t, rec, "pv-mock = note"); f.Type != "CDS" {
		t.Errorf("label type = %q, want CDS", f.Type)
	} else {
		assertIntervals(t, f, iv(41, 42))
	}
	// Neighbours and the rest of the record are untouched, and the feature
	// order maps one-to-one to the file order.
	if got := featureNames(rec); len(got) != 3 || got[0] != "source" ||
		got[1] != "pv-mock = note" || got[2] != "Участок P2" {
		t.Errorf("feature order = %v, want [source pv-mock = note «Участок P2»]", got)
	}
	if src := mustFeature(t, rec, "source"); len(src.Intervals) != 1 || src.Intervals[0] != iv(0, 200) {
		t.Errorf("source intervals = %v, want the full record [0,200)", src.Intervals)
	}
	assertIntervals(t, mustFeature(t, rec, "Участок P2"), iv(149, 150))

	// Multiple "=" in one value: every separator and the whitespace around
	// it survive verbatim.
	rec = parseSingle(t, relabel(`/label="a = b = c = d"`))
	assertIntervals(t, mustFeature(t, rec, "a = b = c = d"), iv(41, 42))

	// A moved remainder containing "/": Poly appends a continuation
	// containing "/" through its exception path verbatim, so the repair
	// strips the double quotes from the inserted continuation; the
	// reassembled value matches ordinary one-line Poly quote removal.
	rec = parseSingle(t, relabel(`/label="x=y/z"`))
	assertIntervals(t, mustFeature(t, rec, "x=y/z"), iv(41, 42))

	// Attribution after a repaired label: a following qualifier line still
	// starts a new attribute, and an existing continuation line of a
	// multi-line value still appends to the repaired one — the rewrite
	// keeps the qualifier indent, so Poly classifies both as it would
	// without the repair.
	rec = parseSingle(t, relabel(`/label="x=y/z"`+"\n"+qualifierIndent+`/note="n1"`))
	assertIntervals(t, mustFeature(t, rec, "x=y/z"), iv(41, 42))
	assertIntervals(t, mustFeature(t, rec, "Участок P2"), iv(149, 150))
	rec = parseSingle(t, relabel(`/label="x=y/z`+"\n"+qualifierIndent+`more`))
	assertIntervals(t, mustFeature(t, rec, "x=y/zmore"), iv(41, 42))

	// Whitespace around the internal "=" survives byte-exact: the label
	// still wins the display-name priority, with the trimmed "=" as its
	// name (a repaired value always contains "=", so it is never empty
	// after trimming).
	rec = parseSingle(t, relabel(`/label=" = "`))
	assertIntervals(t, mustFeature(t, rec, "="), iv(41, 42))

	// Control: an empty label (no "=" in the value, so no rewrite) is
	// still not stored, and the label→gene→product priority picks /gene —
	// the fallback logic is untouched by the repair.
	rec = parseSingle(t, relabel(`/label=""`+"\n"+qualifierIndent+`/gene="pv-gene"`))
	assertIntervals(t, mustFeature(t, rec, "pv-gene"), iv(41, 42))

	// Multi-line value: the rewrite splits only the first line and its
	// continuation precedes the existing ones, so Poly still appends
	// everything in file order. Continuation lines are trimmed and joined
	// without a separator — Poly's own multi-line qualifier semantics,
	// unchanged by the repair.
	rec = parseSingle(t, relabel(`/label="pv-mock = note`+"\n"+qualifierIndent+`continued"`))
	assertIntervals(t, mustFeature(t, rec, "pv-mock = notecontinued"), iv(41, 42))

	// Normal control: the same label without "=" is imported verbatim.
	rec = parseSingle(t, relabel(`/label="pv-mock note"`))
	assertIntervals(t, mustFeature(t, rec, "pv-mock note"), iv(41, 42))

	// Cross-record mapping: the repair is per-line, so a rewritten label in
	// one record never disturbs the other record's features. multi.gb also
	// carries a multi-line /label without "=" (Участок D), which must stay
	// exactly as Poly concatenates it.
	multi, err := os.ReadFile("testdata/multi.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	probe := string(multi)
	probe = strings.Replace(probe, `/label="Участок B"`, `/label="B = pv-mock"`, 1)
	probe = strings.Replace(probe, `/gene="Участок F"`, `/label="F = pv-mock"`, 1)
	if probe == string(multi) {
		t.Fatal("fixture setup: no label substitution applied")
	}
	res, err := Parse([]byte(probe), FormatGenBank)
	if err != nil {
		t.Fatalf("Parse multi: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("multi warnings = %v, want none", res.Warnings)
	}
	if len(res.Records) != 2 {
		t.Fatalf("multi records = %d, want 2", len(res.Records))
	}
	rec1, rec2 := &res.Records[0], &res.Records[1]
	b := mustFeature(t, rec1, "B = pv-mock")
	assertIntervals(t, b, iv(59, 80))
	if b.Direction != dnadata.DirectionReverse {
		t.Errorf("B direction = %v, want reverse", b.Direction)
	}
	assertIntervals(t, mustFeature(t, rec1, "Участок D second part"), iv(189, 200))
	f := mustFeature(t, rec2, "F = pv-mock")
	assertIntervals(t, f, iv(4, 15))
	g := mustFeature(t, rec2, "Участок G")
	assertIntervals(t, g, iv(19, 30))
	if g.Direction != dnadata.DirectionReverse {
		t.Errorf("G direction = %v, want reverse", g.Direction)
	}
}

// TestGenBankJoinOneOneCoexistsWithSkipMarker pins the intended behaviour
// of the degenerate one-base join "join(1..1)": the skip decision is
// per-feature (only features whose location the adapter itself rewrote are
// marked skip), so a genuine join(1..1) is a valid location and is
// imported as an ordinary forward one-base feature, while a rewritten
// marker of the same shape is dropped with a warning. The two coexist
// without a false skip. (The README used to claim a genuine join(1..1) is
// taken for the skip marker; that claim was wrong and has been removed.)
func TestGenBankJoinOneOneCoexistsWithSkipMarker(t *testing.T) {
	data, err := os.ReadFile("testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(data)
	label := `/label="Участок P1"`

	t.Run("genuine join(1..1) is retained without a warning", func(t *testing.T) {
		probe := insertFeatureLine(t, base, label, "misc_feature    join(1..1)", `/label="Участок J11"`)
		res, err := Parse([]byte(probe), FormatGenBank)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(res.Warnings) != 0 {
			t.Errorf("warnings = %v, want none: the genuine join(1..1) is not skipped", res.Warnings)
		}
		if len(res.Records) != 1 {
			t.Fatalf("records = %d, want 1", len(res.Records))
		}
		rec := &res.Records[0]
		j := mustFeature(t, rec, "Участок J11")
		if j.Type != "misc_feature" {
			t.Errorf("J11 type = %q, want misc_feature", j.Type)
		}
		assertIntervals(t, j, iv(0, 1))
		if j.Direction != dnadata.DirectionForward {
			t.Errorf("J11 direction = %v, want forward", j.Direction)
		}
		// The neighbouring features and the record are retained.
		assertIntervals(t, mustFeature(t, rec, "Участок P1"), iv(41, 42))
		assertIntervals(t, mustFeature(t, rec, "Участок P2"), iv(149, 150))
	})

	t.Run("rewritten marker is skipped beside a genuine join(1..1)", func(t *testing.T) {
		probe := insertFeatureLine(t, base, label, "misc_feature    join(1..1)", `/label="Участок J11"`)
		probe = insertFeatureLine(t, probe, `/label="Участок J11"`, "misc_feature    unknown(5..9)", `/label="Участок U1"`)
		res, err := Parse([]byte(probe), FormatGenBank)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(res.Warnings) != 1 {
			t.Fatalf("warnings = %v, want exactly the skip warning for «Участок U1»", res.Warnings)
		}
		w := res.Warnings[0]
		for _, want := range []string{"Участок U1", "не поддерживается", "unknown(5..9)"} {
			if !strings.Contains(w, want) {
				t.Errorf("warning %q = %q, want it to contain %q", w, w, want)
			}
		}
		if len(res.RecordWarnings) != 1 || len(res.RecordWarnings[0]) != 1 || res.RecordWarnings[0][0] != w {
			t.Errorf("record warnings = %v, want the single warning attributed to the record", res.RecordWarnings)
		}
		if len(res.FileWarnings) != 0 {
			t.Errorf("file warnings = %v, want none", res.FileWarnings)
		}
		if len(res.Records) != 1 {
			t.Fatalf("records = %d, want 1", len(res.Records))
		}
		rec := &res.Records[0]
		if len(rec.Features) != 4 {
			t.Fatalf("features = %d (%v), want 4 (source, P1, J11, P2): U1 must be skipped",
				len(rec.Features), featureNames(rec))
		}
		assertIntervals(t, mustFeature(t, rec, "Участок J11"), iv(0, 1))
		assertIntervals(t, mustFeature(t, rec, "Участок P1"), iv(41, 42))
		assertIntervals(t, mustFeature(t, rec, "Участок P2"), iv(149, 150))
		for _, f := range rec.Features {
			if f.Name == "Участок U1" {
				t.Error("feature «Участок U1» must be dropped with the rewritten marker")
			}
		}
	})
}
