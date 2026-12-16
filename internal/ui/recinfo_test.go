package ui

// The «О записи» tests (spec §5) cover the read-only record card without a
// display server: the card text is built from the controller state, so its
// fields, scopes and selection updates are asserted as plain strings, and
// the dialog itself is checked for appearing over the window and for
// fitting a small window. The provenance tests drive the real open workflow
// with the neutral fixtures under ../seqio/testdata.

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/seqio"
)

// demoController builds a controller for the demo record with the
// provenance the application attaches to it. The interface language is
// pinned to Russian explicitly: the card scenarios built on this helper
// assert the legacy Russian wording, and the final phase made English the
// startup default.
func demoController(t *testing.T) *Controller {
	t.Helper()
	rec := demo.Record()
	ctrl := NewController(rec)
	ctrl.SetLanguage(LanguageRussian)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatDemo})
	return ctrl
}

// demoWorkflow builds the open-workflow test bundle over the demo record
// with the provenance the application attaches to it.
func demoWorkflow(t *testing.T) *testWorkflow {
	t.Helper()
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.SetRecordWithInfo(tw.ctrl.Record(), RecordInfo{Format: FormatDemo})
	return tw
}

// TestRecordInfoTextDemoCard checks the card fields of the demo record:
// name, length, original topology, format, annotation count, no warnings
// section and the «нет» selection line.
func TestRecordInfoTextDemoCard(t *testing.T) {
	ctrl := demoController(t)
	text := recordInfoText(ctrl)

	for _, want := range []string{
		"Имя: Демо-запись PV-1",
		"Длина: 5000 bp",
		"Исходная топология: кольцевая",
		"Формат: встроенная демо-запись",
		"Аннотаций: 7",
		"Выбранный участок: нет",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Предупреждения") {
		t.Errorf("the demo record has no load warnings, card must not invent a section:\n%s", text)
	}
}

// TestRecordInfoTextSelectedFeature checks the selected-feature block of
// demo features: the type is unavailable (indicated, not invented), the
// strand comes from the model, and the composite feature crossing the ring
// origin lists both parts in file order with 1-based inclusive coordinates.
func TestRecordInfoTextSelectedFeature(t *testing.T) {
	ctrl := demoController(t)

	ctrl.Select("E") // forward join {4600,5000}+{0,300} across the ring origin
	text := recordInfoText(ctrl)
	for _, want := range []string{
		"Выбранный участок: Участок E",
		"Тип: не указан в источнике",
		"Направление: прямая цепь",
		"Интервалы (составной, 2 части в порядке файла): 4601–5000, 1–300",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Неполные границы") {
		t.Errorf("the demo feature carries no partial bounds:\n%s", text)
	}

	// A single-part feature keeps the plain interval line, and the unknown
	// strand is reported as such.
	ctrl.Select("G")
	text = recordInfoText(ctrl)
	if !strings.Contains(text, "Интервалы: 3951–4500") {
		t.Errorf("card lacks the single interval:\n%s", text)
	}
	if !strings.Contains(text, "Направление: направление не указано") {
		t.Errorf("card lacks the unknown strand:\n%s", text)
	}

	// Clearing the selection drops the feature block again.
	ctrl.Select("")
	if !strings.Contains(recordInfoText(ctrl), "Выбранный участок: нет") {
		t.Fatal("cleared selection did not reset the feature block")
	}
}

// TestRecordInfoTextTopologyIsRecordNotMode pins the spec §5 requirement
// that the card shows the original record topology: switching the display
// mode must not change the topology line.
func TestRecordInfoTextTopologyIsRecordNotMode(t *testing.T) {
	ctrl := demoController(t)
	if !strings.Contains(recordInfoText(ctrl), "Исходная топология: кольцевая") {
		t.Fatal("setup: the ring demo record must show a circular topology")
	}
	ctrl.SetMode(ModeLine)
	if text := recordInfoText(ctrl); !strings.Contains(text, "Исходная топология: кольцевая") {
		t.Errorf("mode switch changed the topology line:\n%s", text)
	}
}

// TestRecordInfoTextWarningScopes checks that record-attributed and
// file-level warnings are shown under their own accurately scoped headings,
// and that a record without warnings shows no warning sections at all.
func TestRecordInfoTextWarningScopes(t *testing.T) {
	rec := demo.Record()
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{
		Format:         FormatGenBank,
		RecordWarnings: []string{"участок «X», строка 12: расположение пропущено"},
		FileWarnings:   []string{"файл оборван: последняя запись не закрыта строкой // и пропущена"},
	})
	text := recordInfoText(ctrl)
	if !strings.Contains(text, "Предупреждения записи:\n• участок «X», строка 12: расположение пропущено") {
		t.Errorf("card lacks the record-scoped warning:\n%s", text)
	}
	if !strings.Contains(text, "Предупреждения файла (не привязаны к записи):\n• файл оборван") {
		t.Errorf("card lacks the file-scoped warning:\n%s", text)
	}
	// Each section must carry exactly its own warnings: the record section
	// must not present a file-level warning as record specific.
	recordSection := text[strings.Index(text, "Предупреждения записи:"):strings.Index(text, "Предупреждения файла")]
	if strings.Contains(recordSection, "оборван") {
		t.Errorf("record warning section leaked a file-level warning:\n%s", recordSection)
	}

	// No warnings: no sections.
	clean := newRussianController(rec)
	clean.SetRecordWithInfo(rec, RecordInfo{Format: FormatFASTA})
	if text := recordInfoText(clean); strings.Contains(text, "Предупреждения") {
		t.Errorf("a record without warnings must not show warning sections:\n%s", text)
	}
}

// TestRecordInfoTextPartialBounds checks the partial-boundary line built
// from the model flags of real GenBank features (single 5′, single 3′ and
// both).
func TestRecordInfoTextPartialBounds(t *testing.T) {
	res, err := seqio.Open("../seqio/testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	// P1 is <42 (5′ partial only), P2 is 150> (3′ partial only); the
	// source feature comes first, so their IDs are 2 and 3.
	rec0 := &res.Records[0]
	ctrl := newRussianController(rec0)
	ctrl.SetRecordWithInfo(rec0, NewRecordInfo(res, 0))

	ctrl.Select("2") // Участок P1
	if text := recordInfoText(ctrl); !strings.Contains(text, "Неполные границы: 5′ <\n") ||
		strings.Contains(text, "3′ >") {
		t.Errorf("P1 partial line wrong:\n%s", text)
	}
	ctrl.Select("3") // Участок P2
	if text := recordInfoText(ctrl); !strings.Contains(text, "Неполные границы: 3′ >\n") {
		t.Errorf("P2 partial line wrong:\n%s", text)
	}

	// multi.gb record one carries a <30..>50 CDS: both markers at once.
	mres, err := seqio.Open("../seqio/testdata/multi.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	mrec := &mres.Records[0]
	var both string
	for _, f := range mrec.Features {
		if f.Name == "CDS" && f.FivePrimePartial && f.ThreePrimePartial {
			both = f.ID
		}
	}
	if both == "" {
		t.Fatal("fixture setup: no both-partial CDS in multi.gb record one")
	}
	mctrl := newRussianController(mrec)
	mctrl.SetRecordWithInfo(mrec, NewRecordInfo(mres, 0))
	mctrl.Select(both)
	if text := recordInfoText(mctrl); !strings.Contains(text, "Неполные границы: 5′ < и 3′ >") {
		t.Errorf("both-partial line wrong:\n%s", text)
	}
}

// TestRecordInfoTextRealRecordFields checks the record block for real
// parsed records: detected format, annotation count, a typed GenBank
// feature and a feature-less FASTA record.
func TestRecordInfoTextRealRecordFields(t *testing.T) {
	res, err := seqio.Open("../seqio/testdata/multi.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	rec := &res.Records[0] // pv-multi-1, circular, 200 bp
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, NewRecordInfo(res, 0))
	text := recordInfoText(ctrl)
	for _, want := range []string{
		"Имя: pv-multi-1",
		"Длина: 200 bp",
		"Исходная топология: кольцевая",
		"Формат: GenBank",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "Аннотаций: 11") {
		t.Errorf("card lacks the annotation count:\n%s", text)
	}

	// «Участок B» is a complement(60..80) CDS: typed, reverse strand,
	// one-based inclusive interval.
	ctrl.Select("3")
	text = recordInfoText(ctrl)
	for _, want := range []string{
		"Выбранный участок: Участок B",
		"Тип: CDS",
		"Направление: обратная цепь",
		"Интервалы: 60–80",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}

	// FASTA records: linear, format FASTA, zero annotations.
	fres, err := seqio.Open("../seqio/testdata/single.fasta")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	frec := &fres.Records[0]
	fctrl := newRussianController(frec)
	fctrl.SetRecordWithInfo(frec, NewRecordInfo(fres, 0))
	text = recordInfoText(fctrl)
	for _, want := range []string{
		"Имя: pv-one",
		"Исходная топология: линейная",
		"Формат: FASTA",
		"Аннотаций: 0",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("FASTA card lacks %q:\n%s", want, text)
		}
	}
}

// TestRecordInfoProvenanceFollowsCommit pins the controller contract: the
// provenance is committed atomically with the record, a plain SetRecord
// resets it to unknown, and a new commit replaces it — provenance never
// outlives the record it belongs to.
func TestRecordInfoProvenanceFollowsCommit(t *testing.T) {
	ctrl := demoController(t)
	if got := ctrl.RecordInfo(); got.Format != FormatDemo {
		t.Fatalf("info format = %v, want the demo label", got.Format)
	}

	res, err := seqio.Open("../seqio/testdata/warnloc.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	warnRec := &res.Records[0]
	ctrl.Select("C") // a selection the commit must clear
	ctrl.SetRecordWithInfo(warnRec, NewRecordInfo(res, 0))

	info := ctrl.RecordInfo()
	if info.Format != FormatGenBank {
		t.Errorf("info format = %v, want GenBank", info.Format)
	}
	if len(info.RecordWarnings) != 4 {
		t.Errorf("info record warnings = %d, want 4", len(info.RecordWarnings))
	}
	if ctrl.Selected() != "" {
		t.Error("the provenance commit must clear the selection like any other commit")
	}

	// A commit without provenance resets the info: the previous file's
	// format and warnings must not leak into it.
	other := demo.Record()
	ctrl.SetRecord(other)
	if got := ctrl.RecordInfo(); !sameRecordInfo(got, RecordInfo{}) {
		t.Errorf("plain SetRecord kept stale provenance: %+v", got)
	}
}

// sameRecordInfo compares two provenance values field by field; the
// warning slices make RecordInfo non-comparable with ==.
func sameRecordInfo(a, b RecordInfo) bool {
	return a.Format == b.Format &&
		strings.Join(a.RecordWarnings, "\n") == strings.Join(b.RecordWarnings, "\n") &&
		strings.Join(a.FileWarnings, "\n") == strings.Join(b.FileWarnings, "\n")
}

// TestOpenWorkflowAttachesProvenance drives the open workflow with the real
// fixtures: the committed record carries the detected format and its own
// warnings, the warnings of the records the user did not choose never
// attach, a truncated file yields a file-scoped warning, and a failed or
// cancelled open keeps the previous provenance.
func TestOpenWorkflowAttachesProvenance(t *testing.T) {
	tw := demoWorkflow(t)

	// A single FASTA file: FASTA provenance, no warnings, no notice.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	info := tw.ctrl.RecordInfo()
	if info.Format != FormatFASTA {
		t.Errorf("fasta open: format = %v, want FASTA", info.Format)
	}
	if len(info.RecordWarnings) != 0 || len(info.FileWarnings) != 0 {
		t.Errorf("fasta open: warnings attached: %+v", info)
	}
	if len(tw.infos) != 0 {
		t.Errorf("fasta open: unexpected notices %v", tw.infos)
	}

	// A GenBank file whose warnings belong to its only record.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/warnloc.gb"), nil)
	info = tw.ctrl.RecordInfo()
	if info.Format != FormatGenBank {
		t.Errorf("warnloc open: format = %v, want GenBank", info.Format)
	}
	if len(info.RecordWarnings) != 4 || len(info.FileWarnings) != 0 {
		t.Errorf("warnloc open: info = %+v, want 4 record warnings", info)
	}

	// A multi-record file: the warnings of the record the user did NOT
	// choose must not attach to the committed one.
	tw.choseIdx = 1
	tw.infos = nil
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multiwarn.gb"), nil)
	if got := tw.ctrl.Record().Name; got != "pv-multiwarn-2" {
		t.Fatalf("committed record = %q, want pv-multiwarn-2", got)
	}
	info = tw.ctrl.RecordInfo()
	if len(info.RecordWarnings) != 0 || len(info.FileWarnings) != 0 {
		t.Errorf("clean second entry inherited warnings: %+v", info)
	}
	if len(tw.infos) != 0 {
		t.Errorf("clean second entry triggered a warning notice: %v", tw.infos)
	}
	tw.choseIdx = 0
	tw.infos = nil
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multiwarn.gb"), nil)
	info = tw.ctrl.RecordInfo()
	if len(info.RecordWarnings) != 1 || !strings.Contains(info.RecordWarnings[0], "Участок W") {
		t.Errorf("first entry: info = %+v, want its own warning", info)
	}
	if len(tw.infos) != 1 || !strings.Contains(tw.infos[0][1], "Участок W") {
		t.Errorf("first entry: notices = %v, want the record warning", tw.infos)
	}

	// A truncated file: the file-level warning attaches with its scope.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/truncated.gb"), nil)
	info = tw.ctrl.RecordInfo()
	if len(info.FileWarnings) != 1 || !strings.Contains(info.FileWarnings[0], "оборван") {
		t.Errorf("truncated open: info = %+v, want the file-level warning", info)
	}
	if len(info.RecordWarnings) != 0 {
		t.Errorf("truncated open: the file-level warning was attributed to the record: %+v", info)
	}

	// A failed open keeps the previous record's provenance untouched.
	before := tw.ctrl.RecordInfo()
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/bad_oob.gb"), nil)
	if got := tw.ctrl.RecordInfo(); !sameRecordInfo(got, before) {
		t.Errorf("a failed open changed the provenance: %+v -> %+v", before, got)
	}
	// A chooser cancel does too.
	recBefore := tw.ctrl.Record()
	tw.choseOK = false
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multiwarn.gb"), nil)
	if tw.ctrl.Record() != recBefore || !sameRecordInfo(tw.ctrl.RecordInfo(), before) {
		t.Error("a chooser cancel must keep record and provenance")
	}
}

// TestRecordInfoDialogShowsOverWindow checks the menu entry point: the
// «О записи…» item shows the read-only dialog over the window without
// touching the record state, and the dialog closes again.
func TestRecordInfoDialogShowsOverWindow(t *testing.T) {
	tw := demoWorkflow(t)
	before := tw.ctrl.Record()
	menu := NewOpenMenu(tw.ctrl, tw.w, newRecentList(t))
	infoItem := findMenuItem(menu, "О записи…")
	if infoItem == nil {
		t.Fatalf("menu items = %v, want an «О записи…» item", menuLabels(menu))
	}
	infoItem.Action()

	top := tw.w.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("«О записи…» did not show a dialog")
	}
	if tw.ctrl.Record() != before || tw.ctrl.Selected() != "" {
		t.Fatal("showing the dialog must not touch the record state")
	}
	// Dismiss the dialog so the window is clean afterwards.
	if popup, ok := top.(*widget.PopUp); ok {
		popup.Hide()
	} else {
		tw.w.Canvas().Overlays().Remove(top)
	}
	if tw.w.Canvas().Overlays().Top() != nil {
		t.Fatal("the dialog did not close")
	}
}

// TestRecordInfoDialogFitsSmallWindow checks the dialog against the small
// acceptance window: even a record with a long name, many warnings and a
// composite selection keeps the dialog inside 800×600 — the content scrolls
// within the capped size instead of growing the dialog.
func TestRecordInfoDialogFitsSmallWindow(t *testing.T) {
	tw := demoWorkflow(t)

	// A heavy synthetic record: long name, many warnings, composite selection.
	var warnings []string
	for i := 0; i < 200; i++ {
		warnings = append(warnings, "участок «длинное имя участка», строка 1234: расположение пропущено — синтаксис не поддерживается парсером")
	}
	rec := &dnadata.Record{
		Name:     "pv-длинное-имя-" + strings.Repeat("x", 200),
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(1000),
		Features: []dnadata.Feature{{
			ID:        "1",
			Name:      "Участок составной",
			Type:      "CDS",
			Direction: dnadata.DirectionReverse,
			Intervals: []dnadata.Interval{{Start: 900, End: 1000}, {Start: 0, End: 100}},
		}},
	}
	ctrl := NewController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank, RecordWarnings: warnings, FileWarnings: []string{"файл оборван"}})
	ctrl.Select("1")

	dlg := NewRecordInfoDialog(ctrl, tw.w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("dialog min size %v overflows 800×600", size)
	}
	// The caps must leave room for the dialog title and the dismiss button
	// inside the 800×600 window, with the dialog centered on screen.
	if size := recordInfoDialogMaxSize; size.Width > 520 || size.Height > 440 {
		t.Fatalf("dialog caps %v leave too little room for the dialog chrome in 800×600", size)
	}
}

// TestRecordInfoDialogRebuildsOnSelection mirrors the spec §5 requirement
// that the card reflects the current state: the card built after a
// selection shows the feature block, and rebuilding it after a record
// change shows the new record.
func TestRecordInfoDialogRebuildsOnSelection(t *testing.T) {
	tw := demoWorkflow(t)

	card, _ := newTestCard(tw.ctrl)
	if text := cardContentText(card); !strings.Contains(text, "Выбранный участок: нет") {
		t.Fatalf("fresh card must show no selection:\n%s", text)
	}
	tw.ctrl.Select("E") // forward join {4600,5000}+{0,300} across the ring origin
	card, _ = newTestCard(tw.ctrl)
	text := cardContentText(card)
	for _, want := range []string{
		"Выбранный участок: Участок E",
		"Направление: прямая цепь",
		"Интервалы (составной, 2 части в порядке файла): 4601–5000, 1–300",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("rebuilt card lacks %q:\n%s", want, text)
		}
	}

	// A record switch rebuilds the card from the new record: the old
	// selection block is gone.
	res, err := seqio.Open("../seqio/testdata/multi.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	tw.ctrl.SetRecordWithInfo(&res.Records[0], NewRecordInfo(res, 0))
	card, _ = newTestCard(tw.ctrl)
	text = cardContentText(card)
	if strings.Contains(text, "Участок E") || !strings.Contains(text, "Выбранный участок: нет") {
		t.Errorf("card after a record switch kept the old selection:\n%s", text)
	}
}

// mockTranslationRecord builds the neutral mock record for the «О записи»
// translation block tests. The metadata is mock UI text only: the sentinel
// values are not sequences and nothing is derived from them. Feature «1» is
// a forward CDS carrying the sentinel and «5» the same sentinel on a
// reverse strand; «2» is a non-CDS feature carrying the sentinel; «3» is a
// CDS without the qualifier; «4» is a CDS whose qualifier is whitespace.
func mockTranslationRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "pv-mok",
		Topology: dnadata.TopologyLinear,
		Sequence: demo.PlaceholderSequence(100),
		Features: []dnadata.Feature{
			{ID: "1", Name: "Участок мок-1", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 20}}, Translation: "pv-mock-text"},
			{ID: "2", Name: "Участок мок-2", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 20, End: 40}}, Translation: "pv-mock-text"},
			{ID: "3", Name: "Участок мок-3", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 40, End: 60}}},
			{ID: "4", Name: "Участок мок-4", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 60, End: 80}}, Translation: "   "},
			{ID: "5", Name: "Участок мок-5", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 80, End: 100}}, Translation: "pv-mock-text"},
		},
	}
}

// mockTranslationController builds a controller over the mock record with
// GenBank provenance.
func mockTranslationController(t *testing.T) *Controller {
	t.Helper()
	rec := mockTranslationRecord()
	ctrl := newRussianController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	return ctrl
}

// TestRecordInfoTranslationBlock checks the imported-translation block of
// the «О записи» card: a selected CDS whose source carries a /translation
// qualifier shows the block under the selection block — the file origin
// stated explicitly in the label and the qualifier text verbatim — in a
// monospaced word-wrapping label. The mock CDS [0,20) claims 12 letters
// against 6 codon slots, so the block also carries the mapper's fallback
// reason between the label and the text.
func TestRecordInfoTranslationBlock(t *testing.T) {
	ctrl := mockTranslationController(t)
	ctrl.Select("1")
	card, _ := newTestCard(ctrl)

	trans, ok := cardTranslationLabel(card)
	if !ok {
		t.Fatalf("card lacks the translation label:\n%s", cardContentText(card))
	}
	want := "Перевод (импортирован из файла, qualifier /translation):\n" +
		"перевод не согласован с координатами участка: 12 букв против 6 кодонов\n" +
		"pv-mock-text"
	if trans.Text != want {
		t.Errorf("translation block = %q, want %q", trans.Text, want)
	}
	if !trans.TextStyle.Monospace {
		t.Error("the translation block must render monospaced")
	}
	if trans.Wrapping != fyne.TextWrapWord {
		t.Error("the translation block must wrap")
	}
	// The main card keeps the selection block above it.
	main := cardContentText(card)
	if !strings.Contains(main, "Выбранный участок: Участок мок-1") ||
		!strings.Contains(main, "Тип: CDS") {
		t.Errorf("main card lacks the selection block:\n%s", main)
	}
}

// TestRecordInfoTranslationFallbackReason checks that the «О записи»
// block carries the brief fallback reason exactly when the passive
// coordinate mapper cannot tie the text to the record coordinates: the
// reason stays reachable in the dialog even when the panel's fallback
// line has scrolled away with the detail rows, and a drawable track shows
// the text alone without a reason.
func TestRecordInfoTranslationFallbackReason(t *testing.T) {
	// Inconsistent text (TooLong): the reason sits between the label and
	// the raw text, and matches the panel's own wording for the mapper
	// result.
	ctrl := mockTranslationController(t)
	ctrl.Select("1")
	card, _ := newTestCard(ctrl)
	trans, ok := cardTranslationLabel(card)
	if !ok {
		t.Fatal("setup: the selected CDS must carry the block")
	}
	f, _ := ctrl.FeatureByID("1")
	track := mapgeom.ProteinTrackLayout(f)
	if track.Fallback != mapgeom.ProteinFallbackTooLong {
		t.Fatalf("mapper fallback = %v, want TooLong", track.Fallback)
	}
	reason := proteinFallbackText(LanguageRussian, track.Fallback, track.TextLen, track.Slots)
	want := "Перевод (импортирован из файла, qualifier /translation):\n" + reason + "\n" + f.Translation
	if trans.Text != want {
		t.Errorf("translation block = %q, want %q", trans.Text, want)
	}

	// Drawable text: the block shows the header and the text alone, no
	// reason line.
	rec := mockTranslationRecord()
	rec.Features = append(rec.Features, dnadata.Feature{
		ID: "6", Name: "Участок мок-6", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 0, End: 20}}, Translation: "pv-mok",
	})
	ctrl2 := newRussianController(rec)
	ctrl2.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	ctrl2.Select("6")
	card2, _ := newTestCard(ctrl2)
	trans2, ok := cardTranslationLabel(card2)
	if !ok {
		t.Fatal("the drawable CDS must carry the block")
	}
	if want := "Перевод (импортирован из файла, qualifier /translation):\npv-mok"; trans2.Text != want {
		t.Errorf("drawable translation block = %q, want %q", trans2.Text, want)
	}
}

// TestRecordInfoTranslationBlockOmitted checks the omission rules: no
// selection, a non-CDS feature and a stale selection ID — in every case the
// card carries no translation line at all. A selected CDS without imported
// text is not omitted: it shows the not-specified status (see
// TestRecordInfoTranslationNotSpecified).
func TestRecordInfoTranslationBlockOmitted(t *testing.T) {
	for _, id := range []string{"", "2", "no-such-id"} {
		ctrl := mockTranslationController(t)
		ctrl.Select(id)
		card, _ := newTestCard(ctrl)
		if _, ok := cardTranslationLabel(card); ok {
			t.Errorf("selection %q: card carries a translation block that must be omitted", id)
		}
		if _, ok := cardCopyButton(card); ok {
			t.Errorf("selection %q: card carries a copy action that must be omitted", id)
		}
	}
}

// TestRecordInfoTranslationNotSpecified checks the status of a selected
// CDS whose source carries no imported /translation text — the qualifier
// missing entirely or whitespace-only: the card shows the exact
// «Перевод не указан в файле» status in place of the block, not monospaced
// (it is a status, not imported text) and without a copy action — there is
// no text to copy.
func TestRecordInfoTranslationNotSpecified(t *testing.T) {
	for _, id := range []string{"3", "4"} {
		ctrl := mockTranslationController(t)
		ctrl.Select(id)
		card, _ := newTestCard(ctrl)
		trans, ok := cardTranslationLabel(card)
		if !ok {
			t.Fatalf("selection %q: card lacks the not-specified status", id)
		}
		if trans.Text != ctrl.Language().Text(TextTranslationNotSpecified) {
			t.Errorf("selection %q: status = %q, want %q", id, trans.Text, ctrl.Language().Text(TextTranslationNotSpecified))
		}
		if trans.TextStyle.Monospace {
			t.Errorf("selection %q: the status must not render as imported text", id)
		}
		if _, ok := cardCopyButton(card); ok {
			t.Errorf("selection %q: the card must not offer a copy action without text", id)
		}
	}
	if LanguageRussian.Text(TextTranslationNotSpecified) != "Перевод не указан в файле" {
		t.Fatalf("status wording changed: %q", LanguageRussian.Text(TextTranslationNotSpecified))
	}
}

// TestRecordInfoTranslationCopyAction checks the «Копировать трансляцию»
// action: the card of a selected CDS with imported text carries the button,
// and tapping it copies Feature.Translation exactly — the sentinel verbatim,
// without the file-origin caption, the fallback reason or any inserted
// wraps — to the clipboard the card was built with.
func TestRecordInfoTranslationCopyAction(t *testing.T) {
	test.NewApp() // the test driver the tap and the clipboard run on
	ctrl := mockTranslationController(t)
	f, _ := ctrl.FeatureByID("1")

	ctrl.Select("1")
	card, clip := newTestCard(ctrl)
	button, ok := cardCopyButton(card)
	if !ok {
		t.Fatal("the selected CDS card must carry the copy action")
	}
	if button.Text != "Копировать трансляцию" {
		t.Errorf("copy button label = %q, want «Копировать трансляцию»", button.Text)
	}
	test.Tap(button)
	if got := clip.Content(); got != f.Translation {
		t.Errorf("clipboard = %q, want the qualifier verbatim %q", got, f.Translation)
	}

	// Without imported text the action does not exist, so it cannot copy
	// anything: the whitespace-only and the missing-qualifier CDS, the
	// non-CDS feature and the empty selection all carry no button.
	for _, id := range []string{"3", "4", "2", ""} {
		ctrl.Select(id)
		card, _ := newTestCard(ctrl)
		if _, ok := cardCopyButton(card); ok {
			t.Errorf("selection %q: card carries a copy action that must be omitted", id)
		}
	}
}

// TestRecordInfoTranslationTextIndependentOfOrientation checks that the
// displayed qualifier text does not depend on the feature strand: the same
// sentinel on a forward and a reverse CDS yields the identical block, text
// order and characters untouched.
func TestRecordInfoTranslationTextIndependentOfOrientation(t *testing.T) {
	ctrl := mockTranslationController(t)
	ctrl.Select("1")
	card, _ := newTestCard(ctrl)
	forward, ok := cardTranslationLabel(card)
	if !ok {
		t.Fatal("setup: the forward CDS must carry the block")
	}
	ctrl.Select("5")
	card, _ = newTestCard(ctrl)
	reverse, ok := cardTranslationLabel(card)
	if !ok {
		t.Fatal("setup: the reverse CDS must carry the block")
	}
	if forward.Text != reverse.Text {
		t.Errorf("orientation changed the block text:\nforward: %q\nreverse: %q", forward.Text, reverse.Text)
	}
}

// TestRecordInfoTranslationBlockFollowsRecord checks that the block state
// does not outlive its record or selection: committing another record
// clears the selection and the rebuilt card shows no block, and clearing
// the selection drops the block on the same record.
func TestRecordInfoTranslationBlockFollowsRecord(t *testing.T) {
	ctrl := mockTranslationController(t)
	ctrl.Select("1")
	card, _ := newTestCard(ctrl)
	if _, ok := cardTranslationLabel(card); !ok {
		t.Fatal("setup: the selected CDS must carry the block")
	}

	// A record commit clears the selection like any other commit.
	other := demo.Record()
	ctrl.SetRecordWithInfo(other, RecordInfo{Format: FormatDemo})
	if ctrl.Selected() != "" {
		t.Fatal("the record commit must clear the selection")
	}
	card, _ = newTestCard(ctrl)
	if _, ok := cardTranslationLabel(card); ok {
		t.Error("the card after a record switch kept a stale translation block")
	}

	// Clearing the selection on the same record drops the block again.
	ctrl.SetRecordWithInfo(mockTranslationRecord(), RecordInfo{Format: FormatGenBank})
	ctrl.Select("1")
	card, _ = newTestCard(ctrl)
	if _, ok := cardTranslationLabel(card); !ok {
		t.Fatal("setup: the selected CDS must carry the block")
	}
	ctrl.Select("")
	card, _ = newTestCard(ctrl)
	if _, ok := cardTranslationLabel(card); ok {
		t.Error("clearing the selection kept the translation block")
	}
}

// TestRecordInfoDialogFitsSmallWindowWithTranslation checks the block
// against the small acceptance window: a long mock qualifier keeps the
// dialog inside 800×600 — the card scrolls within the capped size instead
// of growing the dialog.
func TestRecordInfoDialogFitsSmallWindowWithTranslation(t *testing.T) {
	tw := demoWorkflow(t)
	rec := mockTranslationRecord()
	rec.Features[0].Translation = strings.Repeat("pv-mock-text-", 40)
	ctrl := NewController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	ctrl.Select("1")

	dlg := NewRecordInfoDialog(ctrl, tw.w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("dialog min size %v overflows 800×600", size)
	}
}

// TestRecordInfoDialogFitsSmallWindowWithLongUnbrokenTranslation checks
// the acceptance size against the hardest qualifier shape: one long mock
// token without a single space or break, which the monospaced label must
// break at character level inside the capped card. The dialog keeps its
// 800×600 footprint — the card scrolls instead of growing — and the copy
// action still fits in the card.
func TestRecordInfoDialogFitsSmallWindowWithLongUnbrokenTranslation(t *testing.T) {
	tw := demoWorkflow(t)
	rec := mockTranslationRecord()
	// No spaces anywhere: word wrapping has nothing to wrap on, so the
	// label must break the token itself to stay inside the card width.
	rec.Features[0].Translation = strings.Repeat("pv-mok", 300)
	ctrl := NewController(rec)
	ctrl.SetRecordWithInfo(rec, RecordInfo{Format: FormatGenBank})
	ctrl.Select("1")

	dlg := NewRecordInfoDialog(ctrl, tw.w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("dialog min size %v overflows 800×600", size)
	}
	card, clip := newTestCard(ctrl)
	if _, ok := cardCopyButton(card); !ok {
		t.Fatal("the long-text card must still carry the copy action")
	}
	button, _ := cardCopyButton(card)
	test.Tap(button)
	if got := clip.Content(); got != rec.Features[0].Translation {
		t.Errorf("clipboard = %q, want the long qualifier verbatim", got)
	}
}

// cardScroll unwraps the card's scrolling text area: the card is either
// the scroll itself (no copy action) or a box pinning the scroll above the
// «Копировать трансляцию» button.
func cardScroll(card fyne.CanvasObject) *container.Scroll {
	switch c := card.(type) {
	case *container.Scroll:
		return c
	case *fyne.Container:
		for _, obj := range c.Objects {
			if s, ok := obj.(*container.Scroll); ok {
				return s
			}
		}
	}
	panic("record info card carries no scroll area")
}

// cardLabels extracts the card's scrolling labels in order: the main record
// text and, when the card carries one, the imported-translation line.
func cardLabels(card fyne.CanvasObject) []*widget.Label {
	labels := make([]*widget.Label, 0, len(cardContentObjects(card)))
	for _, obj := range cardContentObjects(card) {
		l, ok := obj.(*widget.Label)
		if !ok {
			panic("record info card content contains a non-label object")
		}
		labels = append(labels, l)
	}
	return labels
}

// cardContentObjects returns the scrolling text area's content objects in
// order.
func cardContentObjects(card fyne.CanvasObject) []fyne.CanvasObject {
	box, ok := cardScroll(card).Content.(*fyne.Container)
	if !ok {
		panic("record info card content is not a box")
	}
	return box.Objects
}

// cardCopyButton returns the card's «Копировать трансляцию» button and whether
// the card carries one: the button is pinned below the scrolling text, a
// sibling of the scroll area, so a long qualifier never scrolls it away.
func cardCopyButton(card fyne.CanvasObject) (*widget.Button, bool) {
	box, ok := card.(*fyne.Container)
	if !ok {
		return nil, false
	}
	for _, obj := range box.Objects {
		if b, ok := obj.(*widget.Button); ok {
			return b, true
		}
	}
	return nil, false
}

// newTestCard builds the «О записи» card for ctrl over a fresh in-memory
// clipboard. The fyne test driver hands out a new clipboard per window call,
// so clipboard assertions need the instance the card was built with; the
// second return value carries it.
func newTestCard(ctrl *Controller) (fyne.CanvasObject, fyne.Clipboard) {
	clip := test.NewClipboard()
	return newRecordInfoCard(ctrl, clip), clip
}

// cardContentText extracts the card's main text from the built card content,
// the same way the dialog shows it.
func cardContentText(card fyne.CanvasObject) string {
	return cardLabels(card)[0].Text
}

// cardTranslationLabel returns the card's imported-translation label and
// whether the card carries one.
func cardTranslationLabel(card fyne.CanvasObject) (*widget.Label, bool) {
	labels := cardLabels(card)
	if len(labels) < 2 {
		return nil, false
	}
	return labels[1], true
}
