package ui

// selectrecord_test.go pins the «Файл → Выбрать запись…» workflow: the
// switch item is available only for a committed record from a loaded
// multi-record source; the chooser preselects the committed record;
// cancel, dismiss and confirm-same are no-ops; a confirmed different
// record commits through the same record+provenance path with its own
// attributed warnings; the switch never re-reads the file and never
// touches the recent list; the busy guard covers the chooser; and the
// startup -file seeding (NewOpenMenuWithSource) makes the startup file
// switchable without a second parse.

import (
	"os"
	"path/filepath"
	"reflect"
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

// tempFixture copies a testdata fixture into a fresh temporary file and
// returns its absolute path. The copy lets a test remove the file after
// the open committed and still drive a record switch, proving the switch
// never reads the disk again.
func tempFixture(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read fixture %s: %v", rel, err)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(rel))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write temp fixture: %v", err)
	}
	return path
}

// overlayFind returns the first object in the window's top overlay
// matching pred, unwrapping fyne's internal overlay container the same
// way overlayTexts does. It fails the test when no overlay is shown or
// no match exists.
func overlayFind(t *testing.T, w fyne.Window, pred func(fyne.CanvasObject) bool) fyne.CanvasObject {
	t.Helper()
	top := w.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("no dialog is shown over the window")
	}
	rv := reflect.ValueOf(top)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	field := rv.FieldByName("Content")
	if !field.IsValid() {
		t.Fatalf("overlay %T carries no content", top)
	}
	obj, _ := field.Interface().(fyne.CanvasObject)
	if obj == nil {
		t.Fatal("overlay content is nil")
	}
	root := obj
	if popup, ok := obj.(*widget.PopUp); ok {
		root = popup.Content
	}
	var found fyne.CanvasObject
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if found != nil {
			return
		}
		if pred(o) {
			found = o
			return
		}
		switch v := o.(type) {
		case *fyne.Container:
			for _, child := range v.Objects {
				walk(child)
			}
		case *container.Scroll:
			walk(v.Content)
		}
	}
	walk(root)
	if found == nil {
		t.Fatal("no matching object in the shown dialog")
	}
	return found
}

// overlayRadio finds the record chooser's radio group in the shown
// dialog, so the preselection assertion walks the very widget the user
// sees.
func overlayRadio(t *testing.T, w fyne.Window) *widget.RadioGroup {
	t.Helper()
	radio, ok := overlayFind(t, w, func(o fyne.CanvasObject) bool {
		_, ok := o.(*widget.RadioGroup)
		return ok
	}).(*widget.RadioGroup)
	if !ok {
		t.Fatal("the shown dialog has no radio group")
	}
	return radio
}

// overlayButton finds a button with the given text in the shown dialog.
func overlayButton(t *testing.T, w fyne.Window, text string) *widget.Button {
	t.Helper()
	btn, ok := overlayFind(t, w, func(o fyne.CanvasObject) bool {
		b, ok := o.(*widget.Button)
		return ok && b.Text == text
	}).(*widget.Button)
	if !ok {
		t.Fatalf("the shown dialog has no %q button", text)
	}
	return btn
}

// TestSelectRecordItemAvailability pins the switch item's availability
// across the lifecycle of the loaded source: disabled for the demo
// record and for a single-record open, enabled while a multi-record
// source is committed, kept enabled across a record switch and cleared
// again by a single-record open. Failed and cancelled opens keep the old
// source and the current selection. The menu rebuilds with every commit,
// so the item always reflects the committed source.
func TestSelectRecordItemAvailability(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("select-record-availability")
	w.SetContent(NewContent(ctrl, faces))
	w.Show()

	recents := newRecentList(t)
	wf, fm := newFileMenu(ctrl, w, recents)
	// The availability test only needs the menu wiring: the chooser is
	// replaced by an immediate confirm of the first record so no dialog
	// stays pending and the multi-record open commits, and the diagnostic
	// seams record into local slices.
	var errs []error
	wf.showError = func(err error) { errs = append(errs, err) }
	wf.chooseRecord = func(records []dnadata.Record, preselect int, onChoice func(int, bool)) {
		onChoice(0, true)
	}
	// The production spawner starts a goroutine; the test runs the worker
	// inline so every open below stays synchronous.
	wf.spawn = func(fn func()) { fn() }
	w.SetMainMenu(fyne.NewMainMenu(fm.menu))

	selectItem := func() *fyne.MenuItem { return findMenuItem(fm.menu, "Выбрать запись…") }
	item := selectItem()
	if item == nil {
		t.Fatalf("the file menu lacks the «Выбрать запись…» item: %v", menuLabels(fm.menu))
	}
	if !item.Disabled {
		t.Fatal("the item must be disabled for the demo record")
	}

	wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	if item := selectItem(); item == nil || !item.Disabled {
		t.Fatalf("a single-record open must keep the item disabled: %v", menuLabels(fm.menu))
	}

	wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)
	item = selectItem()
	if item == nil || item.Disabled {
		t.Fatalf("a multi-record open must enable the item: %v", menuLabels(fm.menu))
	}

	// The switch item stays available across a switch (a cancel keeps
	// the source).
	wf.selectRecord()
	if item := selectItem(); item == nil || item.Disabled {
		t.Fatal("a record switch must keep the item enabled")
	}

	// A cancelled dialog result and a failed open keep the old source and
	// the current selection.
	wf.handleDialogResult(nil, nil)
	wf.ctrl.Select("2")
	wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/empty.fa"), nil)
	if len(errs) != 1 {
		t.Fatalf("the empty-file open must fail: %v", errs)
	}
	if item := selectItem(); item == nil || item.Disabled {
		t.Fatalf("a failed open must keep the item enabled: %v", menuLabels(fm.menu))
	}
	if got := wf.ctrl.Record().Name; got != "pv-multi-1" {
		t.Errorf("the failed open replaced the record: %q", got)
	}
	if got := wf.ctrl.Selected(); got != "2" {
		t.Errorf("the failed open reset the selection: %q", got)
	}

	// A single-record open clears the ability again.
	wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	if item := selectItem(); item == nil || !item.Disabled {
		t.Fatalf("a single-record open must clear the ability: %v", menuLabels(fm.menu))
	}
}

// TestSelectRecordRoundtripSwitch drives the full switch roundtrip on a
// real multi-record GenBank file: after the open, the switch chooser
// preselects the committed record; confirming a different record commits
// it through the same record+provenance path — record, natural mode,
// window title, toolbar title, provenance — resets the record-scoped
// state like any record replacement while the display preferences and
// the language survive, and leaves the recent list untouched. The file
// is removed from disk before the switch, proving the switch never reads
// the disk again.
func TestSelectRecordRoundtripSwitch(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	multi := tempFixture(t, "../seqio/testdata/multi.gb")

	// Open the file and commit the second (linear) entry.
	tw.choseIdx = 1
	tw.wf.handleDialogResult(openLocalFile(t, multi), nil)
	if got := tw.ctrl.Record().Name; got != "pv-multi-2" {
		t.Fatalf("after the open: record = %q, want pv-multi-2", got)
	}
	entriesBefore := recents.Entries()
	if len(entriesBefore) != 1 || entriesBefore[0] != multi {
		t.Fatalf("the open must record the file once: %v", entriesBefore)
	}

	// Record-scoped state the switch must reset, and display preferences
	// it must preserve.
	tw.ctrl.SetSeqScalePct(150)
	tw.ctrl.SetShowComplement(false)
	tw.ctrl.SetShowCoords(false)
	tw.ctrl.Select("2") // a CDS of pv-multi-2
	if err := tw.ctrl.RunSearch("tgca"); err != nil {
		t.Fatalf("search: %v", err)
	}
	if err := tw.ctrl.RunJump("5"); err != nil {
		t.Fatalf("jump: %v", err)
	}
	if groups := tw.ctrl.AnnGroups(); len(groups) > 0 {
		tw.ctrl.SetAnnGroupVisible(groups[0].Key, false)
	}
	tw.ctrl.SetView(mapgeom.ZoomAtBP(mapgeom.FullView(100), 10, 0.5, 100))

	// Remove the file: the switch must not need it.
	if err := os.Remove(multi); err != nil {
		t.Fatalf("remove temp fixture: %v", err)
	}

	// The switch chooser preselects the committed record (index 1) and
	// confirms the first (circular) one.
	tw.choseIdx = 0
	tw.wf.selectRecord()
	if tw.lastPreselect != 1 {
		t.Fatalf("switch preselect = %d, want the committed index 1", tw.lastPreselect)
	}
	if got := tw.ctrl.Record().Name; got != "pv-multi-1" {
		t.Fatalf("after the switch: record = %q, want pv-multi-1", got)
	}
	if tw.ctrl.RecordInfo().Format != FormatGenBank {
		t.Errorf("provenance format = %v, want GenBank", tw.ctrl.RecordInfo().Format)
	}
	if tw.ctrl.Mode() != ModeRing {
		t.Errorf("mode = %v, want the natural ring mode of the circular record", tw.ctrl.Mode())
	}
	if got, want := tw.w.Title(), "PlasmidViewer — pv-multi-1"; got != want {
		t.Errorf("window title = %q, want %q", got, want)
	}
	if got := tw.ctl.Title.Text; got != "pv-multi-1" {
		t.Errorf("toolbar title = %q, want %q", got, "pv-multi-1")
	}
	// Record-scoped state reset like any record replacement.
	if got := tw.ctrl.Selected(); got != "" {
		t.Errorf("selection survived the switch: %q", got)
	}
	if got := tw.ctrl.SearchQuery(); got != "" {
		t.Errorf("search query survived the switch: %q", got)
	}
	if tw.ctrl.SearchMatches() != nil {
		t.Error("search matches survived the switch")
	}
	if _, ok := tw.ctrl.NavRange(); ok {
		t.Error("jump marker survived the switch")
	}
	if _, ok := tw.ctrl.DetailsRange(); ok {
		t.Error("details range survived the switch")
	}
	for _, g := range tw.ctrl.AnnGroups() {
		if !tw.ctrl.AnnGroupVisible(g.Key) {
			t.Errorf("hidden annotation layer %q survived the switch", g.Key)
		}
	}
	if want := mapgeom.FullView(tw.ctrl.Record().Length()); tw.ctrl.View() != want {
		t.Errorf("zoom window survived the switch: %v, want %v", tw.ctrl.View(), want)
	}
	// Display preferences and the language survive.
	if tw.ctrl.SeqScalePct() != 150 {
		t.Errorf("sequence scale = %d, want the preserved 150", tw.ctrl.SeqScalePct())
	}
	if tw.ctrl.ShowComplement() {
		t.Error("complement preference was reset")
	}
	if tw.ctrl.ShowCoords() {
		t.Error("coordinates preference was reset")
	}
	if tw.ctrl.Language() != LanguageRussian {
		t.Errorf("language = %v, want the preserved Russian", tw.ctrl.Language())
	}
	// The repaint after the switch keeps the details panel reset like any
	// record replacement.
	tw.w.Canvas().Capture()
	if tw.ctl.Details.TopBP() != 0 {
		t.Errorf("details scroll = %d after the switch, want 0", tw.ctl.Details.TopBP())
	}
	// The switch never touches the recent list.
	after := recents.Entries()
	if !reflect.DeepEqual(after, entriesBefore) {
		t.Errorf("recent list changed on switch: %v, want %v", after, entriesBefore)
	}
	if tw.wf.busy.Load() {
		t.Fatal("busy must be released after the switch")
	}
}

// TestSelectRecordCancelAndSameAreNoops pins the chooser's non-switch
// outcomes on a real multi-record source: a cancel and a confirm on the
// already-committed record change nothing — no record reset (the
// selection survives), no warning re-show, no recent-list reorder — and
// both answers release the in-flight flag.
func TestSelectRecordCancelAndSameAreNoops(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)

	tw.choseIdx = 1
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)
	committed := tw.ctrl.Record()
	entriesBefore := recents.Entries()
	tw.ctrl.Select("2")
	titleBefore := tw.w.Title()

	// A cancel changes nothing.
	tw.choseOK = false
	tw.wf.selectRecord()
	if tw.lastPreselect != 1 {
		t.Fatalf("cancel preselect = %d, want the committed index 1", tw.lastPreselect)
	}
	if tw.ctrl.Record() != committed {
		t.Fatal("cancel changed the committed record")
	}
	if got := tw.ctrl.Selected(); got != "2" {
		t.Errorf("cancel reset the selection: %q", got)
	}
	if tw.w.Title() != titleBefore {
		t.Errorf("cancel retitled the window: %q, want %q", tw.w.Title(), titleBefore)
	}
	if len(tw.infos) != 0 {
		t.Errorf("cancel showed warnings: %v", tw.infos)
	}
	if tw.wf.busy.Load() {
		t.Fatal("the cancel answer must release the in-flight flag")
	}

	// Confirming the already-committed record is a no-op too.
	tw.choseOK = true
	tw.choseIdx = 1
	tw.wf.selectRecord()
	if tw.lastPreselect != 1 {
		t.Fatalf("confirm-same preselect = %d, want the committed index 1", tw.lastPreselect)
	}
	if tw.ctrl.Record() != committed {
		t.Fatal("confirm-same changed the committed record")
	}
	if got := tw.ctrl.Selected(); got != "2" {
		t.Errorf("confirm-same reset the selection: %q", got)
	}
	if tw.w.Title() != titleBefore {
		t.Errorf("confirm-same retitled the window: %q, want %q", tw.w.Title(), titleBefore)
	}
	if len(tw.infos) != 0 {
		t.Errorf("confirm-same re-showed warnings: %v", tw.infos)
	}
	after := recents.Entries()
	if !reflect.DeepEqual(after, entriesBefore) {
		t.Errorf("confirm-same reordered the recent list: %v, want %v", after, entriesBefore)
	}
	if tw.wf.busy.Load() {
		t.Fatal("the confirm-same answer must release the in-flight flag")
	}
}

// TestSelectRecordWarningAttribution pins the warning attribution of a
// switch on a multi-record file whose first record carries a parse
// warning and the second is clean: the warning shows with its own
// record's commit and attaches to that record's provenance; switching to
// the clean record shows nothing and clears the record-level warnings;
// confirming the already-committed record re-warns nothing; and an
// English switch renders the localized framing around the verbatim
// feature name.
func TestSelectRecordWarningAttribution(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())

	// Open and commit the warning-carrying first record.
	tw.choseIdx = 0
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multiwarn.gb"), nil)
	if len(tw.infos) != 1 {
		t.Fatalf("the open must show the record warning once: %v", tw.infos)
	}
	if tw.infos[0][0] != "Предупреждения разбора" {
		t.Errorf("warning title = %q, want the Russian framing", tw.infos[0][0])
	}
	if !strings.Contains(tw.infos[0][1], "Участок W") {
		t.Errorf("the open warning lacks the feature name: %q", tw.infos[0][1])
	}
	if rw := tw.ctrl.RecordInfo().RecordWarnings; len(rw) != 1 || !strings.Contains(rw[0], "Участок W") {
		t.Errorf("provenance warnings = %v, want the record's own warning", rw)
	}

	// Confirming the already-committed record re-warns nothing.
	tw.choseOK = true
	tw.choseIdx = 0
	tw.wf.selectRecord()
	if len(tw.infos) != 1 {
		t.Fatalf("confirm-same must not re-show the warning: %v", tw.infos)
	}

	// Switching to the clean second record shows nothing and clears the
	// record-level warnings.
	tw.choseIdx = 1
	tw.wf.selectRecord()
	if len(tw.infos) != 1 {
		t.Fatalf("the clean record must not warn: %v", tw.infos)
	}
	if rw := tw.ctrl.RecordInfo().RecordWarnings; len(rw) != 0 {
		t.Errorf("the clean record carries warnings: %v", rw)
	}
	if got, want := tw.w.Title(), "PlasmidViewer — pv-multiwarn-2"; got != want {
		t.Errorf("window title = %q, want %q", got, want)
	}

	// Switching back re-commits the warning-carrying record with its own
	// warning, attributed the same way as the open.
	tw.choseIdx = 0
	tw.wf.selectRecord()
	if len(tw.infos) != 2 {
		t.Fatalf("the switch back must show the record warning: %v", tw.infos)
	}
	if !strings.Contains(tw.infos[1][1], "Участок W") {
		t.Errorf("the switch-back warning lacks the feature name: %q", tw.infos[1][1])
	}
	if rw := tw.ctrl.RecordInfo().RecordWarnings; len(rw) != 1 || !strings.Contains(rw[0], "Участок W") {
		t.Errorf("provenance warnings = %v, want the record's own warning", rw)
	}

	// The English pass: the localized framing around the verbatim feature
	// name, no Russian leak.
	tw.ctrl.SetLanguage(LanguageEnglish)
	tw.infos = nil
	tw.choseIdx = 1
	tw.wf.selectRecord()
	if len(tw.infos) != 0 {
		t.Fatalf("the clean record must not warn in English: %v", tw.infos)
	}
	tw.choseIdx = 0
	tw.wf.selectRecord()
	if len(tw.infos) != 1 {
		t.Fatalf("the English switch back must show the record warning: %v", tw.infos)
	}
	if tw.infos[0][0] != "Parse warnings" {
		t.Errorf("warning title = %q, want the English framing", tw.infos[0][0])
	}
	if !strings.Contains(tw.infos[0][1], "Участок W") ||
		!strings.Contains(tw.infos[0][1], "skipped — syntax not supported by parser poly v0.31.2") {
		t.Errorf("the warning must carry the English wording around the verbatim feature name: %q", tw.infos[0][1])
	}
	if strings.Contains(tw.infos[0][1], "не поддерживается") {
		t.Errorf("the Russian warning wording must not leak into the English notice: %q", tw.infos[0][1])
	}
}

// TestSelectRecordBusyPolicy pins the one-operation-at-a-time guard for
// the switch item: while another operation is in flight the action only
// asks the user to wait, and while the switch chooser is pending an open
// or a reopen is rejected the same way; the cancel answer releases the
// flag and the next switch is accepted.
func TestSelectRecordBusyPolicy(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	multi := absTestPath(t, "../seqio/testdata/multi.gb")

	// Install a multi-record source (the fake chooser commits record 0).
	tw.wf.handleDialogResult(openLocalFile(t, multi), nil)
	if tw.wf.busy.Load() {
		t.Fatal("setup: busy must be released after the open")
	}

	// While another operation is in flight the switch only asks to wait.
	tw.wf.busy.Store(true)
	chooserBefore := tw.chooserCalls
	tw.wf.selectRecord()
	if len(tw.infos) != 1 || tw.infos[0][0] != "Открытие файла" ||
		tw.infos[0][1] != "Дождитесь окончания текущей загрузки файла." {
		t.Fatalf("busy switch = %v, want the wait notice", tw.infos)
	}
	if tw.chooserCalls != chooserBefore {
		t.Fatal("a busy switch must not open the chooser")
	}
	if tw.wf.busy.Load() != true {
		t.Fatal("a busy switch must not touch the in-flight flag")
	}
	tw.wf.busy.Store(false)
	tw.infos = nil

	// While the switch chooser is pending, opens and reopens are rejected
	// with the same wait notice and no dialog opens.
	answer := holdChooser(t, tw)
	tw.wf.selectRecord()
	if !tw.wf.busy.Load() {
		t.Fatal("the switch chooser must hold the in-flight flag")
	}
	infosBefore := len(tw.infos)
	tw.wf.runOpen()
	tw.wf.reopen(multi)
	if len(tw.infos) != infosBefore+2 {
		t.Fatalf("runOpen/reopen while the switch chooser is pending must show the wait notice: %v", tw.infos[infosBefore:])
	}
	if tw.w.Canvas().Overlays().Top() != nil {
		t.Fatal("no dialog may open while the switch chooser is pending")
	}
	if tw.wf.busy.Load() != true {
		t.Fatal("the rejected operations must not release the in-flight flag")
	}

	// The cancel answer releases the flag; the next switch is accepted.
	answer(0, false)
	if tw.wf.busy.Load() {
		t.Fatal("the cancel answer must release the in-flight flag")
	}
	chooserAccepted := tw.chooserCalls
	tw.wf.selectRecord()
	if tw.chooserCalls != chooserAccepted+1 {
		t.Fatal("the next switch must open the chooser")
	}
	if !tw.wf.busy.Load() {
		t.Fatal("the held chooser must keep busy until it answers")
	}
}

// TestSelectRecordStartupSource seeds the file menu with an already-
// parsed result the way the -file startup does (NewOpenMenuWithSource):
// the switch item is available immediately, the real chooser opens with
// the committed record preselected, and confirming another record
// commits it without any recent-list entry — the startup file is never
// read or parsed a second time.
func TestSelectRecordStartupSource(t *testing.T) {
	res, err := seqio.Open("../seqio/testdata/multi.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(res.Records) != 2 {
		t.Fatalf("fixture records = %d, want 2", len(res.Records))
	}

	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	// The startup commits the first record before the menu exists.
	ctrl.SetRecordWithInfo(&res.Records[0], NewRecordInfo(res, 0))
	w := test.NewApp().NewWindow("select-record-startup")
	w.SetContent(NewContent(ctrl, faces))
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	recents := newRecentList(t)
	menu := NewOpenMenuWithSource(ctrl, w, recents, res, 0)
	item := findMenuItem(menu, "Выбрать запись…")
	if item == nil || item.Disabled {
		t.Fatalf("the seeded source must enable the item: %v", menuLabels(menu))
	}

	// Drive the very menu action: the real chooser opens over the window.
	item.Action()
	labels := recordChooserLabels(LanguageRussian, res.Records)
	radio := overlayRadio(t, w)
	if radio.Selected != labels[0] {
		t.Fatalf("chooser preselection = %q, want the committed record %q", radio.Selected, labels[0])
	}

	// Confirm the second record through the dialog's own confirm button.
	radio.SetSelected(labels[1])
	test.Tap(overlayButton(t, w, "Открыть"))
	if got := ctrl.Record().Name; got != "pv-multi-2" {
		t.Fatalf("after the startup switch: record = %q, want pv-multi-2", got)
	}
	if got, want := w.Title(), "PlasmidViewer — pv-multi-2"; got != want {
		t.Errorf("window title = %q, want %q", got, want)
	}
	if entries := recents.Entries(); len(entries) != 0 {
		t.Errorf("the startup switch touched the recent list: %v", entries)
	}
}
