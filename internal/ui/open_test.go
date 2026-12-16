package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// The open-workflow tests drive the workflow with the neutral real files
// under ../seqio/testdata. The native file dialog cannot be driven
// headlessly down to its list items, so the tests enter at
// handleDialogResult — the exact callback the dialog invokes — and replace
// the dialog seams with recording fakes. The dialog's visibility contract
// is covered separately against the real storage filter and real URIs
// (TestOpenExtensionsFilter), and the real dialog itself is checked for
// appearing over the window without touching state
// (TestFileDialogOpensOverWindow).

// localFileReader adapts an *os.File to the fyne.URIReadCloser the file
// dialog hands to its callback.
type localFileReader struct {
	*os.File
	uri fyne.URI
}

func (r *localFileReader) URI() fyne.URI { return r.uri }

func openLocalFile(t *testing.T, rel string) fyne.URIReadCloser {
	t.Helper()
	f, err := os.Open(rel)
	if err != nil {
		t.Fatalf("open %s: %v", rel, err)
	}
	return &localFileReader{File: f, uri: storage.NewFileURI(rel)}
}

// testWorkflow bundles the open workflow under test with recording fakes
// for its dialog seams, plus the window and content the tests assert on.
// The worker runs synchronously (spawn calls fn directly), which keeps
// every assertion deterministic; tests that exercise the real goroutine
// set events and wait with settle.
type testWorkflow struct {
	wf    *openWorkflow
	w     fyne.Window
	ctrl  *Controller
	ctl   *Controls
	faces *maprender.Faces

	errs         []error
	infos        [][2]string
	chooserCalls int
	lastRecords  []dnadata.Record
	// lastPreselect records the preselect index of the most recent
	// chooser invocation; -1 keeps "never invoked" distinct from the
	// legitimate preselect 0.
	lastPreselect int

	// canned chooser answer, applied when the workflow opens a
	// multi-entry file.
	choseIdx int
	choseOK  bool

	// events receives one signal per terminal UI event (commit
	// notification, error dialog, warning dialog, chooser invocation) when
	// the test opted into asynchronous worker runs; nil keeps the
	// synchronous tests allocation-free.
	events chan struct{}
}

func newTestWorkflow(t *testing.T, initial *dnadata.Record) *testWorkflow {
	t.Helper()
	faces := testFaces(t)
	ctrl := NewController(initial)
	// The interface language is pinned to Russian explicitly: the
	// workflow scenarios built on this helper assert the legacy Russian
	// dialog framing, and the final phase made English the startup
	// default. Tests that drive the English surface switch the language
	// explicitly (the phase-3/4a locale tests do exactly that).
	ctrl.SetLanguage(LanguageRussian)
	w := test.NewApp().NewWindow("open-test")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture() // first paint: panel metrics and layout ready

	tw := &testWorkflow{w: w, ctrl: ctrl, ctl: ctl, faces: faces, choseOK: true, lastPreselect: -1}
	tw.wf = &openWorkflow{
		ctrl: ctrl,
		w:    w,
		showError: func(err error) {
			tw.errs = append(tw.errs, err)
			tw.signal()
		},
		showInfo: func(title, message string) {
			tw.infos = append(tw.infos, [2]string{title, message})
			tw.signal()
		},
		chooseRecord: func(records []dnadata.Record, preselect int, onChoice func(int, bool)) {
			tw.chooserCalls++
			tw.lastRecords = records
			tw.lastPreselect = preselect
			tw.signal()
			onChoice(tw.choseIdx, tw.choseOK)
		},
		// The production spawner starts a goroutine; tests run the worker
		// inline so handleDialogResult stays synchronous.
		spawn: func(fn func()) { fn() },
	}
	return tw
}

// signal marks one terminal UI event. It is a no-op while the worker runs
// synchronously (events == nil).
func (tw *testWorkflow) signal() {
	if tw.events == nil {
		return
	}
	select {
	case tw.events <- struct{}{}:
	default:
	}
}

// settle waits for n terminal UI events, so assertions after it are
// ordered after the writes the worker made before signalling them.
func (tw *testWorkflow) settle(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-tw.events:
		case <-time.After(5 * time.Second):
			t.Fatal("the open worker did not finish in time")
		}
	}
}

// waitForBusyIdle polls until the in-flight flag is released; the release
// happens on the worker goroutine after the last UI event.
func (tw *testWorkflow) waitForBusyIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for tw.wf.busy.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if tw.wf.busy.Load() {
		t.Fatal("busy was not released after the worker finished")
	}
}

// TestOpenWorkflowLoadsSingleRecord checks the successful path for a
// single-entry FASTA file: the record replaces the demo one, its natural
// (linear) mode is chosen, selection/zoom/complement/scroll/titles reset
// and no dialog beyond the commit fires.
func TestOpenWorkflowLoadsSingleRecord(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.Select("C") // scrolls the demo panel; the open must reset it
	if tw.ctl.Details.TopBP() <= 0 {
		t.Fatalf("setup: the panel did not scroll (TopBP=%d)", tw.ctl.Details.TopBP())
	}
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)

	if len(tw.errs) != 0 {
		t.Fatalf("unexpected errors: %v", tw.errs)
	}
	if tw.chooserCalls != 0 {
		t.Fatal("the record chooser must not run for a single-entry file")
	}
	rec := tw.ctrl.Record()
	if rec.Name != "pv-one" {
		t.Fatalf("record name = %q, want pv-one", rec.Name)
	}
	if rec.Topology != dnadata.TopologyLinear {
		t.Fatalf("topology = %v, want linear", rec.Topology)
	}
	if tw.ctrl.Mode() != ModeLine {
		t.Fatalf("mode = %v, want the natural line mode for a linear record", tw.ctrl.Mode())
	}
	if tw.ctrl.Selected() != "" {
		t.Fatalf("selection = %q, want it cleared", tw.ctrl.Selected())
	}
	if want := mapgeom.FullView(rec.Length()); tw.ctrl.View() != want {
		t.Fatalf("view = %+v, want the full view %+v", tw.ctrl.View(), want)
	}
	if got, want := tw.ctrl.Complement(), dnadata.Complement(rec.Sequence); got != want {
		t.Fatal("cached complement was not rebuilt for the new record")
	}
	if tw.ctl.Details.TopBP() != 0 {
		t.Fatalf("details scroll = %d, want it reset to 0", tw.ctl.Details.TopBP())
	}
	if tw.w.Title() != "PlasmidViewer — pv-one" {
		t.Fatalf("window title = %q", tw.w.Title())
	}
	if tw.ctl.Title.Text != "pv-one" {
		t.Fatalf("toolbar title = %q, want pv-one", tw.ctl.Title.Text)
	}
}

// TestOpenWorkflowCircularRecordGetsRingMode checks the natural mode for a
// circular record and that neither the open nor later mode toggles mutate
// the record's topology.
func TestOpenWorkflowCircularRecordGetsRingMode(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.SetMode(ModeLine) // a user preference the open must override
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)

	rec := tw.ctrl.Record()
	if rec.Name != "pv-multi-1" {
		t.Fatalf("record = %q, want the first entry pv-multi-1", rec.Name)
	}
	if rec.Topology != dnadata.TopologyCircular {
		t.Fatalf("topology = %v, want circular", rec.Topology)
	}
	if tw.ctrl.Mode() != ModeRing {
		t.Fatalf("mode = %v, want the natural ring mode for a circular record", tw.ctrl.Mode())
	}
	tw.ctrl.SetMode(ModeLine)
	if rec.Topology != dnadata.TopologyCircular {
		t.Fatal("a mode toggle must not mutate the record topology")
	}
	tw.ctrl.SetMode(ModeRing)
	if rec.Topology != dnadata.TopologyCircular {
		t.Fatal("a mode toggle must not mutate the record topology")
	}
}

// TestOpenWorkflowMultiEntryChoiceAndCancel drives a two-entry GenBank
// file: an explicit chooser choice commits that entry, a chooser cancel
// keeps the current state.
func TestOpenWorkflowMultiEntryChoiceAndCancel(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	const multi = "../seqio/testdata/multi.gb"

	// Explicit choice of the second entry (linear).
	tw.choseIdx = 1
	tw.wf.handleDialogResult(openLocalFile(t, multi), nil)
	if tw.chooserCalls != 1 {
		t.Fatalf("chooser calls = %d, want 1", tw.chooserCalls)
	}
	if len(tw.lastRecords) != 2 {
		t.Fatalf("chooser received %d records, want 2", len(tw.lastRecords))
	}
	if got := tw.ctrl.Record().Name; got != "pv-multi-2" {
		t.Fatalf("record = %q, want pv-multi-2", got)
	}
	if tw.ctrl.Mode() != ModeLine {
		t.Fatalf("mode = %v, want line for the linear second entry", tw.ctrl.Mode())
	}
	if want := "PlasmidViewer — pv-multi-2"; tw.w.Title() != want {
		t.Fatalf("window title = %q, want %q", tw.w.Title(), want)
	}

	// A chooser cancel keeps the committed record and all view state.
	recBefore, viewBefore, titleBefore := tw.ctrl.Record(), tw.ctrl.View(), tw.w.Title()
	tw.choseOK = false
	tw.wf.handleDialogResult(openLocalFile(t, multi), nil)
	if tw.ctrl.Record() != recBefore {
		t.Fatal("a chooser cancel must keep the current record")
	}
	if tw.ctrl.View() != viewBefore {
		t.Fatal("a chooser cancel must keep the linear window")
	}
	if tw.w.Title() != titleBefore {
		t.Fatal("a chooser cancel must keep the window title")
	}
}

// TestOpenWorkflowBadFileRetainsState checks that a fatal parse error is
// surfaced and leaves record, selection, zoom, panel scroll and both titles
// untouched.
func TestOpenWorkflowBadFileRetainsState(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.Select("C") // scrolls the details panel to feature C
	if tw.ctl.Details.TopBP() <= 0 {
		t.Fatalf("setup: the panel did not scroll to C (TopBP=%d)", tw.ctl.Details.TopBP())
	}
	full := mapgeom.FullView(tw.ctrl.Record().Length())
	tw.ctrl.SetView(mapgeom.ZoomAtBP(full, 2500, 0.5, tw.ctrl.Record().Length()))

	recBefore, viewBefore := tw.ctrl.Record(), tw.ctrl.View()
	topBefore, titleBefore, barBefore := tw.ctl.Details.TopBP(), tw.w.Title(), tw.ctl.Title.Text

	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/bad_oob.gb"), nil)

	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw.errs)
	}
	if tw.ctrl.Record() != recBefore {
		t.Fatal("a failed open must keep the current record")
	}
	if tw.ctrl.Selected() != "C" {
		t.Fatalf("selection = %q, want it kept as C", tw.ctrl.Selected())
	}
	if tw.ctrl.View() != viewBefore {
		t.Fatal("a failed open must keep the linear window")
	}
	if tw.ctl.Details.TopBP() != topBefore {
		t.Fatal("a failed open must keep the details scroll")
	}
	if tw.w.Title() != titleBefore || tw.ctl.Title.Text != barBefore {
		t.Fatal("a failed open must keep both titles")
	}
	if tw.chooserCalls != 0 || len(tw.infos) != 0 {
		t.Fatal("a failed open must not reach the chooser or the warning dialog")
	}
}

// TestOpenWorkflowCancelRetainsState checks both dialog non-outcomes: the
// user cancel (nil reader, nil error) and a dialog error. Neither may touch
// the state, and only the error is surfaced.
func TestOpenWorkflowCancelRetainsState(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.ctrl.Select("C")
	recBefore, topBefore, titleBefore := tw.ctrl.Record(), tw.ctl.Details.TopBP(), tw.w.Title()

	tw.wf.handleDialogResult(nil, nil) // cancel
	if tw.ctrl.Record() != recBefore || tw.ctl.Details.TopBP() != topBefore || tw.w.Title() != titleBefore {
		t.Fatal("a cancel must keep record, scroll and title")
	}
	if len(tw.errs) != 0 || tw.chooserCalls != 0 {
		t.Fatal("a cancel must stay silent")
	}

	tw.wf.handleDialogResult(nil, errors.New("сбой диалога")) // dialog error
	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw.errs)
	}
	if tw.ctrl.Record() != recBefore || tw.ctl.Details.TopBP() != topBefore || tw.w.Title() != titleBefore {
		t.Fatal("a dialog error must keep record, scroll and title")
	}
}

// TestOpenWorkflowShowsParseWarnings checks that non-fatal parse warnings
// reach the user after the record committed.
func TestOpenWorkflowShowsParseWarnings(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/warnloc.gb"), nil)

	if len(tw.errs) != 0 {
		t.Fatalf("unexpected errors: %v", tw.errs)
	}
	if got := tw.ctrl.Record().Name; got != "pv-warn" {
		t.Fatalf("record = %q, want pv-warn", got)
	}
	if len(tw.infos) != 1 {
		t.Fatalf("info dialogs = %d, want 1", len(tw.infos))
	}
	if msg := tw.infos[0][1]; !strings.Contains(msg, "не поддерживается") {
		t.Fatalf("warning message lacks the parser note: %q", msg)
	}
	if want := "PlasmidViewer — pv-warn"; tw.w.Title() != want {
		t.Fatalf("window title = %q, want %q", tw.w.Title(), want)
	}
}

// TestRecordChooserLabelsDistinguishDuplicates checks that the chooser
// labels stay unique even for records sharing a name, via the one-based
// ordinal, and carry length and topology.
func TestRecordChooserLabelsDistinguishDuplicates(t *testing.T) {
	records := []dnadata.Record{
		{Name: "pv-x", Topology: dnadata.TopologyCircular, Sequence: strings.Repeat("A", 100)},
		{Name: "pv-x", Topology: dnadata.TopologyLinear, Sequence: strings.Repeat("C", 50)},
		{Name: "pv-x", Topology: dnadata.TopologyLinear, Sequence: strings.Repeat("G", 10)},
	}
	labels := recordChooserLabels(LanguageRussian, records)
	seen := map[string]bool{}
	for _, l := range labels {
		if seen[l] {
			t.Fatalf("duplicate chooser label %q", l)
		}
		seen[l] = true
	}
	for i, want := range []string{"1. pv-x", "2. pv-x", "3. pv-x"} {
		if !strings.Contains(labels[i], want) {
			t.Fatalf("label %d = %q, want it to contain %q", i, labels[i], want)
		}
	}
	if !strings.Contains(labels[0], "кольцевая") || !strings.Contains(labels[1], "линейная") {
		t.Fatalf("labels lack the topology word: %v", labels)
	}
	if !strings.Contains(labels[0], "100 bp") {
		t.Fatalf("labels lack the length: %v", labels)
	}
}

// TestMapSelectionSyncAfterReplacement loads a real circular record and
// checks that tapping the map still selects and scrolls the details panel
// afterwards, with no stale state from the replaced record.
func TestMapSelectionSyncAfterReplacement(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)
	tw.w.Canvas().Capture() // repaint with the replaced record

	rec := tw.ctrl.Record()
	if tw.ctl.Details.TopBP() != 0 {
		t.Fatalf("details scroll = %d after replacement, want 0", tw.ctl.Details.TopBP())
	}
	// Feature «2» (gene 10..50) sits near the end of the 200 bp record's
	// first half; find its arc and tap the middle of its body.
	size := tw.ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: tw.faces.Measurer(),
	})
	var p mapgeom.Point
	found := false
	for _, a := range l.Arcs {
		if a.FeatureID == "2" {
			mid := (a.BodyStartAngle + a.BodyEndAngle) / 2
			p = mapgeom.PointAt(l.Center, mid, (a.R0+a.R1)/2)
			found = true
		}
	}
	if !found {
		t.Fatal("no arc drawn for feature 2")
	}
	test.TapAt(tw.ctl.Map, fyne.NewPos(float32(p.X), float32(p.Y)))
	if tw.ctrl.Selected() != "2" {
		t.Fatalf("tap selected %q, want 2", tw.ctrl.Selected())
	}
	feat, ok := rec.FeatureByID("2")
	if !ok {
		t.Fatal("feature 2 missing from the replaced record")
	}
	start := feat.Intervals[0].Start
	lo, hi := tw.ctl.Details.VisibleRange()
	if start < lo || start >= hi {
		t.Fatalf("panel not scrolled to feature 2: start %d outside [%d,%d)", start, lo, hi)
	}
}

// TestSetRecordResetsControllerState pins the controller contract directly:
// SetRecord swaps the record, clears selection and zoom, follows the new
// topology, rebuilds the complement and never mutates the record.
func TestSetRecordResetsControllerState(t *testing.T) {
	demoRec := demo.Record()
	ctrl := NewController(demoRec)
	ctrl.Select("C")
	full := mapgeom.FullView(demoRec.Length())
	ctrl.SetView(mapgeom.ZoomAtBP(full, 2500, 0.5, demoRec.Length()))
	if ctrl.View().Span() >= demoRec.Length() {
		t.Fatal("setup: the zoom did not shrink the window")
	}

	res, err := seqio.Open("../seqio/testdata/single.fasta")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	linear := &res.Records[0]
	ctrl.SetRecord(linear)

	if ctrl.Record() != linear {
		t.Fatal("SetRecord did not swap the record")
	}
	if ctrl.Selected() != "" {
		t.Fatal("SetRecord must clear the selection")
	}
	if want := mapgeom.FullView(linear.Length()); ctrl.View() != want {
		t.Fatalf("view = %+v, want the full view %+v", ctrl.View(), want)
	}
	if ctrl.Mode() != ModeLine {
		t.Fatalf("mode = %v, want line for a linear record", ctrl.Mode())
	}
	if got, want := ctrl.Complement(), dnadata.Complement(linear.Sequence); got != want {
		t.Fatal("SetRecord did not rebuild the complement cache")
	}
	ctrl.SetMode(ModeRing)
	if linear.Topology != dnadata.TopologyLinear {
		t.Fatal("mode handling must not mutate the record topology")
	}
}

// TestOpenWorkflowWorkerSpawn exercises the production threading: the
// read/parse worker runs on a real goroutine, the dialog callback returns
// immediately, and the commit lands through fyne.Do — synchronous under
// the test driver. The settle channel orders the assertions after the
// worker's writes; a failed open keeps the state untouched the same way.
func TestOpenWorkflowWorkerSpawn(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.wf.spawn = func(fn func()) { go fn() }
	tw.events = make(chan struct{}, 16)
	tw.ctrl.OnChange(func() { tw.signal() })

	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	tw.settle(t, 1)
	if got := tw.ctrl.Record().Name; got != "pv-one" {
		t.Fatalf("record = %q, want pv-one after the worker open", got)
	}
	if tw.w.Title() != "PlasmidViewer — pv-one" {
		t.Fatalf("window title = %q", tw.w.Title())
	}
	tw.waitForBusyIdle(t)

	// A portal-like callback arriving on a foreign goroutine behaves the
	// same: the failure surfaces and the state stays untouched.
	initial := demo.Record()
	tw2 := newTestWorkflow(t, initial)
	tw2.wf.spawn = func(fn func()) { go fn() }
	tw2.events = make(chan struct{}, 16)
	bad := openLocalFile(t, "../seqio/testdata/bad_oob.gb")
	go tw2.wf.handleDialogResult(bad, nil)
	tw2.settle(t, 1)
	if len(tw2.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw2.errs)
	}
	if tw2.ctrl.Record() != initial {
		t.Fatal("a failed worker open must keep the current record")
	}
	tw2.waitForBusyIdle(t)
}

// TestNewOpenMenuWiring checks the menu the app installs: «Файл» with
// «Открыть…», whose action runs the workflow — here it shows the real file
// dialog over the window (HOME pinned to a controlled directory) — and
// «О записи…», whose action shows the read-only record dialog (spec §5).
// The recent-list part is covered by recents_test.go.
func TestNewOpenMenuWiring(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plasmid.gb"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)

	tw := newTestWorkflow(t, demo.Record())
	menu := NewOpenMenu(tw.ctrl, tw.w, newRecentList(t))
	if menu.Label != "Файл" {
		t.Fatalf("menu label = %q, want «Файл»", menu.Label)
	}
	openItem := findMenuItem(menu, "Открыть…")
	infoItem := findMenuItem(menu, "О записи…")
	if openItem == nil || infoItem == nil {
		t.Fatalf("menu items = %v, want «Открыть…» and «О записи…»", menuLabels(menu))
	}
	openItem.Action()
	if tw.w.Canvas().Overlays().Top() == nil {
		t.Fatal("the menu action must show the file dialog")
	}
	if tw.ctrl.Record() == nil || len(tw.errs) != 0 {
		t.Fatal("showing the dialog must not touch the state")
	}

	// «О записи…» shows the read-only dialog and touches nothing either.
	before := tw.ctrl.Record()
	infoItem.Action()
	top := tw.w.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("«О записи…» must show a dialog")
	}
	if tw.ctrl.Record() != before {
		t.Fatal("«О записи…» must not replace the record")
	}
	if popup, ok := top.(*widget.PopUp); ok {
		popup.Hide()
	} else {
		tw.w.Canvas().Overlays().Remove(top)
	}
}

// TestOpenExtensionsFilter pins the dialog's visibility contract against
// the real storage filter and real file URIs: fyne's ExtensionFileFilter
// compares uri.Extension() — which carries the leading period — with
// EqualFold, so every supported extension must be admitted regardless of
// case, and nothing else may through. The same extensions must stay
// readable by seqio.FormatForPath, keeping dialog and parser in sync.
func TestOpenExtensionsFilter(t *testing.T) {
	filter := openFileFilter()

	admit := []string{
		"plasmid.gb", "plasmid.GB", "plasmid.Gb",
		"plasmid.gbk", "plasmid.GBK",
		"reads.fa", "reads.FA", "reads.Fa",
		"reads.fasta", "reads.FASTA",
		"reads.fna", "reads.FNA", "Reads.Fna",
	}
	for _, name := range admit {
		if !filter.Matches(storage.NewFileURI("/tmp/" + name)) {
			t.Errorf("filter must admit %q", name)
		}
	}

	reject := []string{
		"notes.txt", "archive.tar.gz", "data", "plasmid.gb.txt",
		"plasmid.gbo", "read1.fastq", "image.png", "sequence.fasta.bak",
	}
	for _, name := range reject {
		if filter.Matches(storage.NewFileURI("/tmp/" + name)) {
			t.Errorf("filter must exclude %q", name)
		}
	}

	for _, name := range admit {
		if _, err := seqio.FormatForPath(name); err != nil {
			t.Errorf("filter admits %q but the parser rejects it: %v", name, err)
		}
	}
}

// TestFileDialogOpensOverWindow drives the real file dialog: runOpen shows
// Fyne's in-process file dialog over the window, the dialog appears on the
// canvas overlay stack, and no state changes until a file is chosen. The
// dialog starts in $HOME, so the test pins HOME to a directory it
// controls; the library applies the extension filter to every URI of that
// directory listing (dialog/file.go refresh), a contract covered against
// the real filter by TestOpenExtensionsFilter.
func TestFileDialogOpensOverWindow(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plasmid.gb", "reads.fasta", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", dir)

	tw := newTestWorkflow(t, demo.Record())
	before := tw.ctrl.Record()
	tw.wf.runOpen()

	if tw.w.Canvas().Overlays().Top() == nil {
		t.Fatal("the file dialog did not appear over the window")
	}
	if tw.ctrl.Record() != before || tw.ctrl.Selected() != "" ||
		tw.ctrl.View() != mapgeom.FullView(before.Length()) {
		t.Fatal("opening the dialog must not change the record state")
	}
	if len(tw.errs) != 0 || len(tw.infos) != 0 || tw.chooserCalls != 0 {
		t.Fatal("opening the dialog must not run any workflow step")
	}
}

// TestRunOpenBusyShowsInfo checks that a second «Открыть…» while an open
// is in flight opens no dialog and tells the user to wait.
func TestRunOpenBusyShowsInfo(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.wf.busy.Store(true)

	tw.wf.runOpen()

	if tw.w.Canvas().Overlays().Top() != nil {
		t.Fatal("no dialog may open while another open is in flight")
	}
	if len(tw.infos) != 1 {
		t.Fatalf("info dialogs = %d, want the wait notice", len(tw.infos))
	}
	if !strings.Contains(tw.infos[0][1], "загрузк") {
		t.Fatalf("wait notice text = %q", tw.infos[0][1])
	}
}

// TestFinishOpenZeroRecords checks that a parse result without records
// shows an error instead of opening a record chooser over an empty option
// list (which would panic on the first label).
func TestFinishOpenZeroRecords(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	before := tw.ctrl.Record()

	tw.wf.finishOpen(&seqio.Result{}, "")

	if len(tw.errs) != 1 || !strings.Contains(tw.errs[0].Error(), "нет записей") {
		t.Fatalf("errs = %v, want the no-records error", tw.errs)
	}
	if tw.chooserCalls != 0 || len(tw.infos) != 0 {
		t.Fatal("no chooser and no info dialog may appear")
	}
	if tw.ctrl.Record() != before {
		t.Fatal("the current record must stay untouched")
	}
}

// TestOpenDropsStaleCallbackWhileBusy checks the stale-overlap safety net:
// a callback arriving while another open is in flight is dropped — its
// reader closed, no state touched, and the in-flight flag left set.
func TestOpenDropsStaleCallbackWhileBusy(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	before := tw.ctrl.Record()
	tw.wf.busy.Store(true)

	reader := openLocalFile(t, "../seqio/testdata/single.fasta")
	tw.wf.handleDialogResult(reader, nil)

	if _, rerr := reader.(*localFileReader).File.Read(make([]byte, 1)); rerr == nil {
		t.Fatal("a dropped callback must close its reader")
	}
	if tw.ctrl.Record() != before || len(tw.errs) != 0 || tw.chooserCalls != 0 {
		t.Fatal("a dropped stale callback must keep the state untouched")
	}
	if !tw.wf.busy.Load() {
		t.Fatal("dropping a stale callback must not release the in-flight open")
	}
}

// TestOpenSequentialFiles checks that the in-flight guard is released
// after a finished open: two opens back to back both commit.
func TestOpenSequentialFiles(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	if got := tw.ctrl.Record().Name; got != "pv-one" {
		t.Fatalf("first open: record = %q, want pv-one", got)
	}
	if tw.wf.busy.Load() {
		t.Fatal("busy must be released after the first open")
	}

	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)
	if tw.chooserCalls != 1 {
		t.Fatalf("second open: chooser calls = %d, want 1", tw.chooserCalls)
	}
	if got := tw.ctrl.Record().Name; got != "pv-multi-1" {
		t.Fatalf("second open: record = %q, want pv-multi-1", got)
	}
	if tw.wf.busy.Load() {
		t.Fatal("busy must be released after the second open")
	}
}

// TestRecordChooserContentBoundedHeight checks that the chooser stays
// window-sized for files with many records: the option area is capped and
// scrolls, while a small file keeps a compact dialog.
func TestRecordChooserContentBoundedHeight(t *testing.T) {
	small, _ := recordChooserContent([]string{
		"1. a — 10 bp, линейная",
		"2. b — 20 bp, кольцевая",
	}, 0)
	if h := small.MinSize().Height; h >= chooserMaxSize.Height {
		t.Fatalf("small chooser height = %v, want it to stay compact", h)
	}

	many := make([]string, 500)
	for i := range many {
		many[i] = fmt.Sprintf("%d. pv-%d — 100 bp, линейная", i+1, i)
	}
	big, radio := recordChooserContent(many, 0)
	if got := big.MinSize().Height; got != chooserMaxSize.Height {
		t.Fatalf("large chooser height = %v, want it capped at %v", got, chooserMaxSize.Height)
	}
	if len(radio.Options) != 500 {
		t.Fatalf("radio options = %d, want 500", len(radio.Options))
	}
	if radio.Selected != many[0] {
		t.Fatalf("first option %q must be preselected, got %q", many[0], radio.Selected)
	}
}
