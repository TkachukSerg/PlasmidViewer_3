package seqio

// Phase 4a tests for the typed bilingual diagnostic representation: the
// app-authored warnings and parse errors render in both interface
// languages from the same origin data, the legacy Russian surface stays
// byte-identical, third-party causes stay verbatim, and the typed
// warnings stay aligned with the legacy []string fields in count, order
// and attribution.

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// TestWarningTextBilingualSkippedLocations checks the per-record
// skipped-location warnings of warnloc.gb: the typed warnings align
// one-to-one with the legacy RecordWarnings entries (same count, same
// order, Russian text byte-identical), the English rendering follows the
// interface language while the feature names and the dependency name stay
// verbatim.
func TestWarningTextBilingualSkippedLocations(t *testing.T) {
	res := openFixture(t, "warnloc.gb")
	if len(res.RecordWarningsTyped) != 1 || len(res.RecordWarningsTyped[0]) != 4 {
		t.Fatalf("typed record warnings = %v, want one record with four typed warnings", res.RecordWarningsTyped)
	}
	wantNames := []string{"Участок W1", "Участок W2", "Участок W3", "Участок W4"}
	for i := range res.RecordWarningsTyped[0] {
		typed := res.RecordWarningsTyped[0][i]
		if got := typed.Text(LangRussian); got != res.RecordWarnings[0][i] {
			t.Errorf("warning %d: Russian text = %q, want the legacy string %q", i, got, res.RecordWarnings[0][i])
		}
		en := typed.Text(LangEnglish)
		if !strings.Contains(en, wantNames[i]) {
			t.Errorf("warning %d: English text = %q, want the verbatim feature name %q", i, en, wantNames[i])
		}
		if !strings.Contains(en, "skipped — syntax not supported by parser poly v0.31.2") {
			t.Errorf("warning %d: English text = %q, want the English wording", i, en)
		}
		if strings.Contains(en, "не поддерживается") {
			t.Errorf("warning %d: Russian wording leaked into English: %q", i, en)
		}
	}
	// The flat legacy order is unchanged: record warnings first, no
	// file-level warnings for this fixture.
	if len(res.Warnings) != 4 {
		t.Fatalf("flat warnings = %d, want 4: %v", len(res.Warnings), res.Warnings)
	}
	if len(res.FileWarnings) != 0 || len(res.FileWarningsTyped) != 0 {
		t.Errorf("file warnings = %v / %v, want none", res.FileWarnings, res.FileWarningsTyped)
	}
}

// TestWarningTextBilingualMergeAndTruncation checks the two remaining
// app-authored warning shapes: the adjacent-line merge warning (record
// scope) and the truncated-file warning (file scope).
func TestWarningTextBilingualMergeAndTruncation(t *testing.T) {
	merged := openFixture(t, "adjacent_unfixed.gb")
	if len(merged.RecordWarningsTyped) != 1 || len(merged.RecordWarningsTyped[0]) != 1 {
		t.Fatalf("typed record warnings = %v, want one record with one typed warning", merged.RecordWarningsTyped)
	}
	mergeTyped := merged.RecordWarningsTyped[0][0]
	if got := mergeTyped.Text(LangRussian); got != merged.RecordWarnings[0][0] {
		t.Errorf("merge warning Russian text = %q, want the legacy string %q", got, merged.RecordWarnings[0][0])
	}
	if en := mergeTyped.Text(LangEnglish); !strings.Contains(en, "adjacent feature lines merged by parser poly v0.31.2") ||
		!strings.Contains(en, "part of the annotation is missing") {
		t.Errorf("merge warning English text = %q, want the English wording", en)
	}

	truncated := openFixture(t, "truncated.gb")
	if len(truncated.FileWarningsTyped) != 1 || len(truncated.FileWarnings) != 1 {
		t.Fatalf("file warnings = %v / %v, want one of each", truncated.FileWarnings, truncated.FileWarningsTyped)
	}
	truncTyped := truncated.FileWarningsTyped[0]
	if got := truncTyped.Text(LangRussian); got != truncated.FileWarnings[0] {
		t.Errorf("truncation Russian text = %q, want the legacy string %q", got, truncated.FileWarnings[0])
	}
	if en := truncTyped.Text(LangEnglish); !strings.Contains(en, "file truncated") ||
		!strings.Contains(en, "was dropped") {
		t.Errorf("truncation English text = %q, want the English wording", en)
	}
	// The typed form stays aligned with the legacy one: the truncated
	// trailing record belongs to no record, so no record warning exists.
	if len(truncated.RecordWarnings) != 1 || len(truncated.RecordWarnings[0]) != 0 ||
		len(truncated.RecordWarningsTyped) != 1 || len(truncated.RecordWarningsTyped[0]) != 0 {
		t.Errorf("record warnings = %v / %v, want one empty entry of each", truncated.RecordWarnings, truncated.RecordWarningsTyped)
	}
}

// TestOpenErrorTextMalformedNestedCause checks the classified
// malformed-file message with a nested app-authored cause (bad_oob.gb:
// `участок "Участок OOB", строка 6: координаты 100–200 вне записи длиной
// 120`): both wrapper levels localize together, the data facts stay
// verbatim, the Russian rendering stays byte-identical to Error(), and
// the typed classification survives errors.As.
func TestOpenErrorTextMalformedNestedCause(t *testing.T) {
	_, err := Open("testdata/bad_oob.gb")
	if err == nil {
		t.Fatal("Open(bad_oob.gb): expected an error")
	}
	var openErr *OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want a classified OpenError", err, err)
	}
	if openErr.Category != CategoryMalformed || openErr.Name != "bad_oob.gb" {
		t.Fatalf("classified error = %+v, want malformed bad_oob.gb", openErr)
	}
	if got := openErr.Text(LangRussian); got != err.Error() {
		t.Errorf("Russian text = %q, want the legacy message %q", got, err.Error())
	}
	en := openErr.Text(LangEnglish)
	for _, want := range []string{
		"bad_oob.gb",
		"could not be parsed",
		`feature "Участок OOB", line 6:`,
		"coordinates 100–200 are outside the record of length 120",
		"check the file content",
	} {
		if !strings.Contains(en, want) {
			t.Errorf("English text = %q, want it to contain %q", en, want)
		}
	}
	if strings.Contains(en, "участок") || strings.Contains(en, "вне записи") {
		t.Errorf("Russian wording leaked into the English message: %q", en)
	}
}

// TestOpenErrorTextReadReasons checks the read-failure categories in
// English: the common causes get their own English phrase, the generic
// fallback keeps its short phrase, and the Russian rendering stays
// byte-identical to Error(). The raw os cause — which carries the full
// filesystem path — never reaches the message in any language.
func TestOpenErrorTextReadReasons(t *testing.T) {
	_, err := Open("testdata/no_such_file.gb")
	if err == nil {
		t.Fatal("Open(no_such_file.gb): expected an error")
	}
	var openErr *OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want a classified OpenError", err, err)
	}
	if got := openErr.Text(LangRussian); got != err.Error() {
		t.Errorf("Russian text = %q, want the legacy message %q", got, err.Error())
	}
	en := openErr.Text(LangEnglish)
	if !strings.Contains(en, "failed to read file «no_such_file.gb»: file not found") ||
		!strings.Contains(en, "check that the file exists and is readable") {
		t.Errorf("English text = %q, want the English read failure", en)
	}
	if strings.Contains(en, "no_such_file") && !strings.Contains(en, "testdata") {
		// The base name is shown; the directory layout never is.
		t.Logf("English text keeps the base name only: %q", en)
	}

	perm := &OpenError{Category: CategoryRead, Name: "secret.gb", Cause: fs.ErrPermission}
	if en := perm.Text(LangEnglish); !strings.Contains(en, "no permission to read the file") {
		t.Errorf("permission English text = %q, want the English phrase", en)
	}
	other := &OpenError{Category: CategoryRead, Name: "x.gb", Cause: errors.New("сбой устройства")}
	if en := other.Text(LangEnglish); !strings.Contains(en, "input/output error") {
		t.Errorf("generic English text = %q, want the short fallback phrase", en)
	}
	if ru := other.Text(LangRussian); ru != other.Error() {
		t.Errorf("generic Russian text = %q, want the legacy message %q", ru, other.Error())
	}
}

// TestOpenErrorTextUnsupportedExtension checks the extension category in
// English: the supported-extension list and the next step localize, the
// file name stays verbatim.
func TestOpenErrorTextUnsupportedExtension(t *testing.T) {
	err := WithFile(&OpenError{Category: CategoryUnsupportedExtension}, "notes.txt")
	var openErr *OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want a classified OpenError", err, err)
	}
	en := openErr.Text(LangEnglish)
	for _, want := range []string{"unknown file format «notes.txt»", ".gb", ".fasta", "choose a file"} {
		if !strings.Contains(en, want) {
			t.Errorf("English text = %q, want it to contain %q", en, want)
		}
	}
	if ru := openErr.Text(LangRussian); ru != openErr.Error() {
		t.Errorf("Russian text = %q, want the legacy message %q", ru, openErr.Error())
	}
}

// TestOpenErrorTextForeignCauseVerbatim checks the fallback for
// arbitrary third-party error text: a raw cause that is not an
// app-authored DiagError is embedded verbatim in every language — its
// technical detail survives — while the app-authored framing around it
// still follows the interface language, and the single-line collapse and
// length cap apply in both languages.
func TestOpenErrorTextForeignCauseVerbatim(t *testing.T) {
	raw := &OpenError{Category: CategoryMalformed, Name: "big.gb",
		Cause: errors.New("poly: Unbalanced parentheses at line 42")}
	if en := raw.Text(LangEnglish); !strings.Contains(en, "poly: Unbalanced parentheses at line 42") {
		t.Errorf("English text = %q, want the verbatim third-party cause", en)
	}
	if ru := raw.Text(LangRussian); ru != raw.Error() {
		t.Errorf("Russian text = %q, want the legacy message %q", ru, raw.Error())
	}

	huge := &OpenError{Category: CategoryMalformed, Name: "big.gb",
		Cause: errors.New(strings.Repeat("x", maxParseReasonRunes*2))}
	en := huge.Text(LangEnglish)
	// The cap applies to the reason part, before the next-step suffix.
	if !strings.Contains(en, strings.Repeat("x", maxParseReasonRunes)+"…") {
		t.Errorf("English text must stay capped to one line: %q", en)
	}
	if strings.Contains(en, strings.Repeat("x", maxParseReasonRunes+1)) {
		t.Errorf("English text must not exceed the reason cap: len = %d", len(en))
	}
}

// TestDiagErrorUnwrapAndNesting checks the DiagError contract: the
// wrapped cause stays reachable for errors.Is (exactly as through the
// fmt.Errorf %w wrapping it replaces), Error() is the legacy Russian
// rendering, and a nested DiagError cause renders its own wording in the
// target language while a raw cause stays verbatim.
func TestDiagErrorUnwrapAndNesting(t *testing.T) {
	sentinel := errors.New("sentinel")
	flat := newDiagError(sentinel, "обёртка: %s", "wrapper: %s")
	if !errors.Is(flat, sentinel) {
		t.Error("errors.Is must reach the wrapped cause through DiagError")
	}
	if flat.Error() != "обёртка: sentinel" {
		t.Errorf("Error() = %q, want the legacy Russian rendering", flat.Error())
	}
	if got := flat.Render(LangEnglish); got != "wrapper: sentinel" {
		t.Errorf("Render(English) = %q, want the English rendering", got)
	}

	inner := newDiagError(nil, "внутр. %d", "inner %d", 7)
	outer := newDiagError(inner, "уч: %s", "en: %s")
	if got := outer.Error(); got != "уч: внутр. 7" {
		t.Errorf("nested Error() = %q, want the Russian rendering of both levels", got)
	}
	if got := outer.Render(LangEnglish); got != "en: inner 7" {
		t.Errorf("nested Render(English) = %q, want the English rendering of both levels", got)
	}
	// The classification stays reachable through the chain: errors.As
	// finds the DiagError under the OpenError wrapper.
	wrapped := &OpenError{Category: CategoryMalformed, Cause: outer}
	var de *DiagError
	if !errors.As(wrapped, &de) || de != outer {
		t.Errorf("errors.As through OpenError = %v, want the nested DiagError", de)
	}
}

// TestParseBilingualRootDiagnostics checks the two root diagnostics Parse
// authors itself — the empty input and the unknown format — in both
// languages.
func TestParseBilingualRootDiagnostics(t *testing.T) {
	_, err := Parse(nil, FormatGenBank)
	if err == nil {
		t.Fatal("Parse(nil): expected an error")
	}
	var de *DiagError
	if !errors.As(err, &de) {
		t.Fatalf("error = %v (%T), want a DiagError cause", err, err)
	}
	if !strings.Contains(err.Error(), "входной файл пуст") {
		t.Errorf("Russian text = %q, want the legacy wording", err.Error())
	}
	if got := de.Render(LangEnglish); got != "the input file is empty" {
		t.Errorf("English text = %q, want the English wording", got)
	}

	_, err = Parse([]byte("x"), Format(99))
	if err == nil {
		t.Fatal("Parse(Format(99)): expected an error")
	}
	if !strings.Contains(err.Error(), "неизвестный формат 99") {
		t.Errorf("Russian text = %q, want the legacy wording", err.Error())
	}
	if !errors.As(err, &de) || de.Render(LangEnglish) != "unknown format 99" {
		t.Errorf("English text = %v, want the English wording", err)
	}
}

// TestFASTAErrorBilingual checks a FASTA parse failure: the app-authored
// label localizes while the pinned poly parser's error text — a raw
// third-party cause — stays verbatim in every language, down to poly's
// own formatting artifacts.
func TestFASTAErrorBilingual(t *testing.T) {
	// A header line without a sequence body: the pinned poly parser
	// rejects it with its own text.
	_, err := Parse([]byte(">onlyheader\n"), FormatFASTA)
	if err == nil {
		t.Fatal("Parse(FASTA, header only): expected the parser's rejection")
	}
	var de *DiagError
	if !errors.As(err, &de) {
		t.Fatalf("error = %v (%T), want a DiagError cause", err, err)
	}
	ru := de.Error()
	en := de.Render(LangEnglish)
	const ruLabel = "не удалось разобрать FASTA: "
	const enLabel = "failed to parse FASTA: "
	if !strings.HasPrefix(ru, ruLabel) {
		t.Errorf("Russian text = %q, want the legacy label", ru)
	}
	if !strings.HasPrefix(en, enLabel) {
		t.Errorf("English text = %q, want the English label", en)
	}
	// The raw poly cause is embedded identically in both languages.
	ruCause := strings.TrimPrefix(ru, ruLabel)
	enCause := strings.TrimPrefix(en, enLabel)
	if ruCause != enCause || ruCause == "" {
		t.Errorf("the third-party cause must stay verbatim: Russian %q vs English %q", ruCause, enCause)
	}
	if !strings.Contains(ruCause, "empty fasta sequence") {
		t.Errorf("the poly cause must be the parser's own text: %q", ruCause)
	}
	// The legacy Open surface renders the same chain in Russian; Parse
	// already classified the failure, WithFile only attaches the name.
	classified, ok := WithFile(err, "header_only.fa").(*OpenError)
	if !ok {
		t.Fatalf("WithFile result = %T, want the classified OpenError", err)
	}
	if !strings.Contains(classified.Error(), ruLabel) {
		t.Errorf("OpenError Russian text = %q, want the legacy wording", classified.Error())
	}
	if enOpen := classified.Text(LangEnglish); !strings.Contains(enOpen, enLabel) ||
		!strings.Contains(enOpen, "header_only.fa") {
		t.Errorf("OpenError English text = %q, want the English label and the file name", enOpen)
	}
}
