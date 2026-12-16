package ui

// open_diag_test.go pins the user-facing open diagnostics in the workflow:
// every failure kind arrives as the classified seqio.OpenError the CLI
// renders too — read, unsupported extension, malformed — with the file's
// base name, no directory path or raw internal cause in the message, and
// record/selection/metadata untouched. Dialog failures stay unclassified
// and cancellations stay silent, and the error dialog of a long parse
// reason fits the small 800×600 acceptance window.

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/seqio"
)

// failingReader is a fyne.URIReadCloser whose Read always fails and whose
// Close is recorded: it drives the open workflow's read-error path without
// touching the filesystem.
type failingReader struct {
	uri    fyne.URI
	closed bool
}

func (r *failingReader) Read([]byte) (int, error) {
	return 0, errors.New("сбой чтения устройства")
}
func (r *failingReader) Close() error  { r.closed = true; return nil }
func (r *failingReader) URI() fyne.URI { return r.uri }

// workflowState snapshots everything a failed open must leave alone.
type workflowState struct {
	rec      *dnadata.Record
	selected string
	view     mapgeom.View
	topBP    int
	title    string
	barTitle string
	info     RecordInfo
}

func snapshotState(tw *testWorkflow) workflowState {
	return workflowState{
		rec:      tw.ctrl.Record(),
		selected: tw.ctrl.Selected(),
		view:     tw.ctrl.View(),
		topBP:    tw.ctl.Details.TopBP(),
		title:    tw.w.Title(),
		barTitle: tw.ctl.Title.Text,
		info:     tw.ctrl.RecordInfo(),
	}
}

// assertOpenFailure checks the shared contract of every failed open:
// exactly one classified error of the given category naming the given base
// name, none of the banned strings in the message, the in-flight flag
// released, and no chooser or warning dialog.
func assertOpenFailure(t *testing.T, tw *testWorkflow, category seqio.Category, name string, banned ...string) {
	t.Helper()
	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw.errs)
	}
	err := tw.errs[0]
	var openErr *seqio.OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want a classified seqio.OpenError", err, err)
	}
	if openErr.Category != category {
		t.Errorf("category = %d, want %d", openErr.Category, category)
	}
	if openErr.Name != name {
		t.Errorf("name = %q, want %q", openErr.Name, name)
	}
	msg := err.Error()
	for _, b := range banned {
		if strings.Contains(msg, b) {
			t.Errorf("message %q must not contain %q", msg, b)
		}
	}
	if tw.wf.busy.Load() {
		t.Error("a finished open must release the in-flight flag")
	}
	if tw.chooserCalls != 0 || len(tw.infos) != 0 {
		t.Fatal("a failed open must not reach the chooser or the warning dialog")
	}
}

// assertStateUntouched checks the transactional contract: a failed open
// keeps record, selection, zoom window, details scroll, both titles and
// the committed record's provenance.
func assertStateUntouched(t *testing.T, tw *testWorkflow, before workflowState) {
	t.Helper()
	if tw.ctrl.Record() != before.rec {
		t.Error("a failed open must keep the current record")
	}
	if tw.ctrl.Selected() != before.selected {
		t.Error("a failed open must keep the selection")
	}
	if tw.ctrl.View() != before.view {
		t.Error("a failed open must keep the zoom window")
	}
	if tw.ctl.Details.TopBP() != before.topBP {
		t.Error("a failed open must keep the details scroll")
	}
	if tw.w.Title() != before.title || tw.ctl.Title.Text != before.barTitle {
		t.Error("a failed open must keep both titles")
	}
	if got := tw.ctrl.RecordInfo(); !reflect.DeepEqual(got, before.info) {
		t.Errorf("record info = %+v, want the previous provenance %+v", got, before.info)
	}
}

// TestOpenWorkflowReadErrorClassified drives the read-error path with a
// reader whose Read always fails: the failure is classified as a read
// error naming the file's base name, the raw I/O cause stays out of the
// message, the reader is closed, and the state stays untouched.
func TestOpenWorkflowReadErrorClassified(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.Select("C") // scrolls the details panel; the failed open must keep it
	before := snapshotState(tw)

	dir := t.TempDir()
	reader := &failingReader{uri: storage.NewFileURI(filepath.Join(dir, "broken.gb"))}
	tw.wf.handleDialogResult(reader, nil)

	if !reader.closed {
		t.Fatal("the worker must close the reader on a read failure")
	}
	assertOpenFailure(t, tw, seqio.CategoryRead, "broken.gb",
		"сбой чтения устройства", // the raw cause must not be echoed
		dir) // nor the directory path
	msg := tw.errs[0].Error()
	for _, want := range []string{"не удалось прочитать файл", "broken.gb", "проверьте"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	assertStateUntouched(t, tw, before)
}

// TestOpenWorkflowUnsupportedExtensionClassified drives the dialog callback
// with a non-supported extension: the failure is classified as an
// unsupported extension, the message lists the supported extensions, and
// the state stays untouched.
func TestOpenWorkflowUnsupportedExtensionClassified(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	before := snapshotState(tw)

	reader := &failingReader{uri: storage.NewFileURI(filepath.Join(t.TempDir(), "notes.txt"))}
	tw.wf.handleDialogResult(reader, nil)

	if !reader.closed {
		t.Fatal("the workflow must close the reader of a rejected extension")
	}
	assertOpenFailure(t, tw, seqio.CategoryUnsupportedExtension, "notes.txt")
	msg := tw.errs[0].Error()
	for _, want := range []string{"неизвестный формат", ".gb", ".fasta", "выберите файл"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	assertStateUntouched(t, tw, before)
}

// TestOpenWorkflowMalformedClassified drives the dialog callback with the
// neutral bad-coordinate fixture: the failure is classified as malformed,
// the parser's useful reason survives in the message, the fixture directory
// path does not leak, and the state stays untouched.
func TestOpenWorkflowMalformedClassified(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	before := snapshotState(tw)

	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/bad_oob.gb"), nil)

	assertOpenFailure(t, tw, seqio.CategoryMalformed, "bad_oob.gb", "testdata")
	msg := tw.errs[0].Error()
	for _, want := range []string{"bad_oob.gb", "вне записи длиной 120", "проверьте содержимое файла"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	assertStateUntouched(t, tw, before)
}

// TestOpenWorkflowDialogFailureNotMisclassified checks the dialog seams
// themselves: a dialog error is shown as-is and never dressed up as a file
// open category, and a user cancellation stays completely silent.
func TestOpenWorkflowDialogFailureNotMisclassified(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	before := snapshotState(tw)

	tw.wf.handleDialogResult(nil, errors.New("сбой диалога"))
	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw.errs)
	}
	var openErr *seqio.OpenError
	if errors.As(tw.errs[0], &openErr) {
		t.Errorf("a dialog failure must not be classified as a file open error: %v", tw.errs[0])
	}
	assertStateUntouched(t, tw, before)

	tw.wf.handleDialogResult(nil, nil) // the user cancelled
	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want the dialog error only", tw.errs)
	}
	if tw.chooserCalls != 0 {
		t.Fatal("a cancellation must not reach the record chooser")
	}
	assertStateUntouched(t, tw, before)
}

// TestErrorDialogFitsSmallWindowForLongParseReason checks the modal-fit
// protection of the parse diagnostics: a parser cause that would echo a
// whole raw input line is capped by the classified message, so the error
// dialog keeps fitting the 800×600 acceptance window instead of growing
// past it.
func TestErrorDialogFitsSmallWindowForLongParseReason(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.w.Resize(fyne.NewSize(800, 600))
	tw.w.Canvas().Capture()

	huge := strings.Repeat(" acgtacgtac gtacgtacgt", 200) // ~4800 runes of raw line echo
	err := &seqio.OpenError{Category: seqio.CategoryMalformed, Name: "big.gb", Cause: errors.New(huge)}
	if strings.Contains(err.Error(), huge) {
		t.Fatal("the classified message must not carry the whole raw reason")
	}

	dlg := dialog.NewError(err, tw.w)
	dlg.Show()
	tw.w.Canvas().Capture()
	defer func() {
		top := tw.w.Canvas().Overlays().Top()
		if popup, ok := top.(*widget.PopUp); ok {
			popup.Hide()
			return
		}
		if top != nil {
			tw.w.Canvas().Overlays().Remove(top)
		}
	}()

	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("error dialog min size %v overflows the 800×600 window", size)
	}
}
