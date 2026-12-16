package ui

// locale_phase4a_test.go pins the phase-4a localized diagnostic bodies:
// the classified open-failure text rendered for the error dialog, the
// parse-warning notice of the open workflow, and the record-info card's
// warning sections. The contract: the app-authored diagnostics follow
// the interface language — including re-localizing the warnings of an
// already committed record after a language switch, without re-reading
// the file — while the data facts inside them (feature names, lines,
// locations), the legacy Russian provenance strings and any third-party
// cause text stay verbatim.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/seqio"
)

// TestOpenErrorTextLocalized checks the display seam of the open
// workflow: a classified seqio.OpenError — or any error wrapping one —
// renders its full diagnostic in the interface language, while any other
// error is shown verbatim so its technical detail survives untouched.
func TestOpenErrorTextLocalized(t *testing.T) {
	_, err := seqio.Open("../seqio/testdata/bad_oob.gb")
	if err == nil {
		t.Fatal("Open(bad_oob.gb): expected an error")
	}
	var openErr *seqio.OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want a classified seqio.OpenError", err, err)
	}
	if got := openErrorText(LanguageEnglish, err); got != openErr.Text(seqio.LangEnglish) {
		t.Errorf("English text = %q, want the classified English diagnostic", got)
	}
	for _, want := range []string{"bad_oob.gb", "could not be parsed", "check the file content"} {
		if !strings.Contains(openErrorText(LanguageEnglish, err), want) {
			t.Errorf("English text lacks %q: %q", want, openErrorText(LanguageEnglish, err))
		}
	}
	if got := openErrorText(LanguageRussian, err); got != err.Error() {
		t.Errorf("Russian text = %q, want the legacy message %q", got, err.Error())
	}

	// A wrapped classified error still renders in the interface language.
	wrapped := fmt.Errorf("open workflow context: %w", err)
	if got := openErrorText(LanguageEnglish, wrapped); got != openErr.Text(seqio.LangEnglish) {
		t.Errorf("wrapped English text = %q, want the classified English diagnostic", got)
	}

	// Any other error — a dialog failure, an arbitrary third-party
	// message — passes through verbatim in both languages.
	other := errors.New("dialog failure: сбой устройства")
	if got := openErrorText(LanguageEnglish, other); got != other.Error() {
		t.Errorf("foreign English text = %q, want it verbatim", got)
	}
	if got := openErrorText(LanguageRussian, other); got != other.Error() {
		t.Errorf("foreign Russian text = %q, want it verbatim", got)
	}

	// An already-localized framing passes through untouched.
	framed := errors.New(LanguageEnglish.Text(TextOpenNoRecords))
	if got := openErrorText(LanguageEnglish, framed); got != "the file contains no records" {
		t.Errorf("framing text = %q, want it untouched", got)
	}

	if got := openErrorText(LanguageEnglish, nil); got != "" {
		t.Errorf("nil error text = %q, want the empty string", got)
	}
}

// TestOpenWorkflowWarningsEnglish checks the commit dialog in English:
// the notice title and the app-authored warning bodies follow the
// interface language, the feature names and the dependency name stay
// verbatim, and the committed provenance keeps its legacy Russian
// strings alongside the typed ones.
func TestOpenWorkflowWarningsEnglish(t *testing.T) {
	tw := demoWorkflow(t)
	tw.ctrl.SetLanguage(LanguageEnglish)

	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/warnloc.gb"), nil)
	if len(tw.infos) != 1 {
		t.Fatalf("warning dialogs = %v, want one", tw.infos)
	}
	if tw.infos[0][0] != "Parse warnings" {
		t.Errorf("warning title = %q, want the English framing", tw.infos[0][0])
	}
	body := tw.infos[0][1]
	if !strings.Contains(body, "Участок W1") || !strings.Contains(body, "Участок W4") {
		t.Errorf("the feature names must stay verbatim: %q", body)
	}
	if !strings.Contains(body, "skipped — syntax not supported by parser poly v0.31.2") {
		t.Errorf("the warning bodies must follow the interface language: %q", body)
	}
	if strings.Contains(body, "не поддерживается") {
		t.Errorf("the Russian warning wording must not leak into the English notice: %q", body)
	}

	// The committed provenance: the legacy strings stay Russian (the
	// input surface is untouched) and the typed form is attached.
	info := tw.ctrl.RecordInfo()
	if len(info.RecordWarnings) != 4 || !strings.Contains(info.RecordWarnings[0], "не поддерживается") {
		t.Errorf("legacy record warnings = %v, want the untouched Russian strings", info.RecordWarnings)
	}
	if len(info.RecordWarningsTyped) != 4 {
		t.Errorf("typed record warnings = %d, want 4", len(info.RecordWarningsTyped))
	}
	if len(info.FileWarnings) != 0 || len(info.FileWarningsTyped) != 0 {
		t.Errorf("file warnings = %v / %v, want none for warnloc.gb", info.FileWarnings, info.FileWarningsTyped)
	}
}

// TestRecordCardWarningsRelocalizeAfterLanguageSwitch is the phase-4a
// card contract: the record committed in Russian re-localizes its record
// warnings in the record-info card after a language switch — without
// re-reading the file — the data facts stay verbatim, the committed
// record and its legacy provenance are untouched, and switching back
// restores the Russian card byte for byte.
func TestRecordCardWarningsRelocalizeAfterLanguageSwitch(t *testing.T) {
	tw := demoWorkflow(t)
	// The startup default is Russian: the record commits with Russian
	// warnings on the card.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/warnloc.gb"), nil)
	rec := tw.ctrl.Record()
	ruCard := recordInfoText(tw.ctrl)
	if !strings.Contains(ruCard, "Предупреждения записи:") || !strings.Contains(ruCard, "не поддерживается") {
		t.Fatalf("the Russian card must carry the legacy warnings:\n%s", ruCard)
	}

	tw.ctrl.SetLanguage(LanguageEnglish)
	enCard := recordInfoText(tw.ctrl)
	if !strings.Contains(enCard, "Record warnings:") {
		t.Errorf("the English card lacks the record-warning heading:\n%s", enCard)
	}
	if !strings.Contains(enCard, "Участок W1") || !strings.Contains(enCard, "Участок W4") {
		t.Errorf("the feature names must stay verbatim:\n%s", enCard)
	}
	if !strings.Contains(enCard, "skipped — syntax not supported by parser poly v0.31.2") {
		t.Errorf("the warnings must re-localize without re-reading the file:\n%s", enCard)
	}
	if strings.Contains(enCard, "не поддерживается") || strings.Contains(enCard, "Предупреждения записи:") {
		t.Errorf("the Russian warning wording must not leak into the English card:\n%s", enCard)
	}

	// No re-read: the committed record is the same object, and its
	// legacy provenance strings are still the Russian ones.
	if tw.ctrl.Record() != rec || rec.Name != "pv-warn" {
		t.Errorf("the language switch must not touch the committed record: %v", tw.ctrl.Record())
	}
	if info := tw.ctrl.RecordInfo(); len(info.RecordWarnings) != 4 ||
		!strings.Contains(info.RecordWarnings[0], "не поддерживается") {
		t.Errorf("the legacy provenance must stay untouched: %v", info.RecordWarnings)
	}

	// Switching back restores the Russian card byte for byte.
	tw.ctrl.SetLanguage(LanguageRussian)
	if got := recordInfoText(tw.ctrl); got != ruCard {
		t.Errorf("the Russian card must be restored byte for byte:\n%s\nwant:\n%s", got, ruCard)
	}
}

// TestRecordCardFileWarningsRelocalize checks the file-scope warnings on
// the card: the truncated-file warning of an already committed record
// re-localizes after a language switch under the English file-scope
// heading, and the legacy string stays untouched in the provenance.
func TestRecordCardFileWarningsRelocalize(t *testing.T) {
	tw := demoWorkflow(t)
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/truncated.gb"), nil)
	ruCard := recordInfoText(tw.ctrl)
	if !strings.Contains(ruCard, "Предупреждения файла (не привязаны к записи):") ||
		!strings.Contains(ruCard, "файл оборван") {
		t.Fatalf("the Russian card must carry the file warning:\n%s", ruCard)
	}

	tw.ctrl.SetLanguage(LanguageEnglish)
	enCard := recordInfoText(tw.ctrl)
	if !strings.Contains(enCard, "File warnings (not tied to the record):") {
		t.Errorf("the English card lacks the file-warning heading:\n%s", enCard)
	}
	if !strings.Contains(enCard, "file truncated") || !strings.Contains(enCard, "was dropped") {
		t.Errorf("the file warning must re-localize:\n%s", enCard)
	}
	if strings.Contains(enCard, "оборван") {
		t.Errorf("the Russian file-warning wording must not leak:\n%s", enCard)
	}
	info := tw.ctrl.RecordInfo()
	if len(info.FileWarnings) != 1 || !strings.Contains(info.FileWarnings[0], "оборван") {
		t.Errorf("the legacy file warning must stay untouched: %v", info.FileWarnings)
	}
	if len(info.FileWarningsTyped) != 1 {
		t.Errorf("typed file warnings = %d, want 1", len(info.FileWarningsTyped))
	}
}

// TestRecordCardLegacyWarningsVerbatim checks the fallback: provenance
// built without typed data (no parse result — hand-built RecordInfo)
// shows its legacy strings verbatim in every language, only the section
// headings follow the interface language.
func TestRecordCardLegacyWarningsVerbatim(t *testing.T) {
	tw := demoWorkflow(t)
	rec := tw.ctrl.Record()
	tw.ctrl.SetRecordWithInfo(rec, RecordInfo{
		Format:         FormatGenBank,
		RecordWarnings: []string{"legacy record warning"},
		FileWarnings:   []string{"файл оборван"},
	})
	tw.ctrl.SetLanguage(LanguageEnglish)
	text := recordInfoText(tw.ctrl)
	if !strings.Contains(text, "Record warnings:\n• legacy record warning\n") {
		t.Errorf("the English card must show the legacy record warning verbatim:\n%s", text)
	}
	if !strings.Contains(text, "File warnings (not tied to the record):\n• файл оборван\n") {
		t.Errorf("the English card must show the legacy file warning verbatim:\n%s", text)
	}
}
