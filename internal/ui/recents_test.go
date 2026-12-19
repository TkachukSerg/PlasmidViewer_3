package ui

// recents_test.go pins the «Недавние файлы» behaviour of the open
// workflow and the «Файл» menu: visible labels with safe disambiguation,
// non-local URIs skipped, commit-only persistence, reopen through the
// same transactional path on the worker (busy claimed before any disk
// I/O, second open rejected while busy, success moves the entry,
// cancel/failure keep state and list), the menu rebuild and refresh on
// the UI thread, and the disabled empty state. The recent list always
// runs on an injected fake store — the tests never touch real
// application preferences.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/recent"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// memRecentStore is the injected fake recent.Store for the UI tests.
type memRecentStore struct {
	paths []string
}

func (s *memRecentStore) Load() []string {
	out := make([]string, len(s.paths))
	copy(out, s.paths)
	return out
}

func (s *memRecentStore) Save(paths []string) {
	s.paths = nil
	s.paths = append(s.paths, paths...)
}

// newRecentList returns a recent list backed by a fresh fake store.
func newRecentList(t *testing.T) *recent.List {
	t.Helper()
	list, _ := newRecentListWithStore(t)
	return list
}

// newRecentListWithStore returns a recent list together with its fake
// store, for the tests that assert on the persisted state.
func newRecentListWithStore(t *testing.T) (*recent.List, *memRecentStore) {
	t.Helper()
	store := &memRecentStore{}
	return recent.NewList(store), store
}

// findMenuItem returns the menu item with the given label, nil when the
// menu has none.
func findMenuItem(menu *fyne.Menu, label string) *fyne.MenuItem {
	for _, item := range menu.Items {
		if item.Label == label {
			return item
		}
	}
	return nil
}

// menuLabels lists the menu item labels for failure messages.
func menuLabels(menu *fyne.Menu) []string {
	out := make([]string, len(menu.Items))
	for i, item := range menu.Items {
		out[i] = item.Label
	}
	return out
}

// attachRecents wires a recent list and a recording menu-refresh seam
// into the test workflow and returns the refresh counter.
func attachRecents(tw *testWorkflow, recents *recent.List) *int {
	refreshes := 0
	tw.wf.recents = recents
	tw.wf.menuChanged = func() { refreshes++ }
	return &refreshes
}

// TestRecentLabelsDisambiguateDuplicates checks the visible labels: a
// unique base name stays plain, colliding base names gain their parent
// directory and stay unique.
func TestRecentLabelsDisambiguateDuplicates(t *testing.T) {
	paths := []string{
		"/data/plasmids/alpha.gb",
		"/backup/alpha.gb",
		"/data/reads.fasta", // unique base name
	}
	labels := recentLabels(paths)
	if labels[2] != "reads.fasta" {
		t.Errorf("unique base name label = %q, want the plain base name", labels[2])
	}
	seen := map[string]bool{}
	for _, l := range labels {
		if seen[l] {
			t.Fatalf("duplicate recent label %q in %v", l, labels)
		}
		seen[l] = true
	}
	if !strings.Contains(labels[0], "plasmids") || !strings.Contains(labels[1], "backup") {
		t.Errorf("colliding labels must name their parent directory: %v", labels)
	}
	for i, l := range labels[:2] {
		if !strings.HasPrefix(l, "alpha.gb") {
			t.Errorf("label %d = %q, want the base name first", i, l)
		}
	}
}

// TestRecentLabelsNestedCollision walks the disambiguation up a level
// when the parent directory names collide too.
func TestRecentLabelsNestedCollision(t *testing.T) {
	paths := []string{"/work/docs/alpha.gb", "/archive/docs/alpha.gb"}
	labels := recentLabels(paths)
	seen := map[string]bool{}
	for _, l := range labels {
		if seen[l] {
			t.Fatalf("duplicate recent label %q in %v", l, labels)
		}
		seen[l] = true
	}
	if !strings.Contains(labels[0], "work") || !strings.Contains(labels[1], "archive") {
		t.Errorf("labels must disambiguate one level up: %v", labels)
	}
}

// TestLocalPathFromURISkipsNonLocal checks the local-only gate: the file
// scheme yields its path, every other scheme is rejected so it can never
// be persisted or re-opened from the recent list.
func TestLocalPathFromURISkipsNonLocal(t *testing.T) {
	// The URI is built from a native absolute path (drive-lettered on
	// Windows) — the shape the file dialog and the recent-list round trip
	// (storage.NewFileURI) actually produce, so the gate is exercised with
	// an app-accepted URI on every platform. localPathFromURI returns the
	// URI path form: slash-separated, as a file URI carries it.
	native := filepath.Join(t.TempDir(), "plasmid.gb")
	fileURI := storage.NewFileURI(native)
	if p, ok := localPathFromURI(fileURI); !ok || p != filepath.ToSlash(native) {
		t.Errorf("file URI = %q, %v; want the path with ok", p, ok)
	}
	httpURI, err := storage.ParseURI("http://share.example/plasmid.gb")
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := localPathFromURI(httpURI); ok {
		t.Errorf("a non-local URI must be rejected, got %q", p)
	}
	if _, ok := localPathFromURI(nil); ok {
		t.Error("a nil URI must be rejected")
	}
}

// fakeURI is a minimal fyne.URI for the authority/path gate tests. The
// pinned storage constructors never yield a file URI with a host
// authority (fyne's file-URI parsing folds the authority into the path),
// so the gate is also exercised against hand-built URIs.
type fakeURI struct {
	scheme, authority, path string
}

func (u fakeURI) String() string    { return u.scheme + "://" + u.authority + u.path }
func (u fakeURI) Extension() string { return "" }
func (u fakeURI) Name() string {
	if i := strings.LastIndex(u.path, "/"); i >= 0 {
		return u.path[i+1:]
	}
	return u.path
}
func (u fakeURI) MimeType() string  { return "" }
func (u fakeURI) Scheme() string    { return u.scheme }
func (u fakeURI) Authority() string { return u.authority }
func (u fakeURI) Path() string      { return u.path }
func (u fakeURI) Query() string     { return "" }
func (u fakeURI) Fragment() string  { return "" }

// TestLocalPathFromURIAuthorityGate pins the local-authority gate: within
// the file scheme only a missing authority or the explicit localhost is
// translated into a local path; remote authorities and unsafe path
// structures (empty or relative) are rejected instead of translated.
func TestLocalPathFromURIAuthorityGate(t *testing.T) {
	// The path side uses a native absolute path in URI form (slash
	// separated, drive-lettered on Windows), so the accepted cases stay
	// accepted on every platform; the rejection cases below are
	// platform-independent.
	native := filepath.ToSlash(filepath.Join(t.TempDir(), "x.gb"))
	if p, ok := localPathFromURI(fakeURI{scheme: "file", path: native}); !ok || p != native {
		t.Errorf("no-authority file URI = %q, %v; want the path with ok", p, ok)
	}
	if p, ok := localPathFromURI(fakeURI{scheme: "file", authority: "localhost", path: native}); !ok || p != native {
		t.Errorf("localhost file URI = %q, %v; want the path with ok", p, ok)
	}
	for _, authority := range []string{"share", "files.example.com", "user@share", "192.168.0.5", "[::1]"} {
		if p, ok := localPathFromURI(fakeURI{scheme: "file", authority: authority, path: native}); ok {
			t.Errorf("remote authority %q must be rejected, got path %q", authority, p)
		}
	}
	if p, ok := localPathFromURI(fakeURI{scheme: "file", path: ""}); ok {
		t.Errorf("empty path must be rejected, got %q", p)
	}
	if p, ok := localPathFromURI(fakeURI{scheme: "file", path: "plasmid.gb"}); ok {
		t.Errorf("relative path must be rejected, got %q", p)
	}
	// fyne's own file-URI parsing folds "file://host/..." authorities into
	// the path: the parsed URI arrives with a relative path, which the
	// absolute-path gate must reject rather than translate.
	parsed, err := storage.ParseURI("file://share/plasmid.gb")
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := localPathFromURI(parsed); ok {
		t.Errorf("a folded share authority must not translate to a local path, got %q", p)
	}
}

// TestCommitRecordsRecentAndMovesOnReopen drives the full recent cycle
// through the workflow: a committed open records the file, another open
// puts the newer file first, and re-opening the older one moves it back
// to the front. The committed record and its provenance follow the
// existing transactional path throughout.
func TestCommitRecordsRecentAndMovesOnReopen(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents, store := newRecentListWithStore(t)
	refreshes := attachRecents(tw, recents)

	single := absTestPath(t, "../seqio/testdata/single.fasta")
	multi := absTestPath(t, "../seqio/testdata/multi.gb")

	// Single-record open: recorded, menu refresh scheduled.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)
	if got := recents.Entries(); len(got) != 1 || got[0] != single {
		t.Fatalf("entries = %v, want [%s]", got, single)
	}
	if *refreshes != 1 {
		t.Fatalf("menu refreshes = %d, want 1", *refreshes)
	}
	if len(store.paths) != 1 {
		t.Fatalf("the change must be persisted, store = %v", store.paths)
	}

	// Multi-record open with an explicit choice: recorded on the commit.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/multi.gb"), nil)
	if got := recents.Entries(); len(got) != 2 || got[0] != multi || got[1] != single {
		t.Fatalf("entries = %v, want the newest file first: [%s %s]", got, multi, single)
	}

	// Re-open of the older file moves it to the front, same record path.
	tw.wf.reopen(single)
	if got := recents.Entries(); len(got) != 2 || got[0] != single || got[1] != multi {
		t.Fatalf("entries after reopen = %v, want [%s %s]", got, single, multi)
	}
	if got := tw.ctrl.Record().Name; got != "pv-one" {
		t.Fatalf("reopened record = %q, want pv-one", got)
	}
	if got := tw.ctrl.RecordInfo().Format; got != FormatGenBank && got != FormatFASTA {
		t.Fatalf("reopened provenance = %+v, want the committed record's format", tw.ctrl.RecordInfo())
	}
}

// TestCommitSkipsNonLocalURI checks that a non-local URI still opens but
// never reaches the recent list.
func TestCommitSkipsNonLocalURI(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)

	httpURI, err := storage.ParseURI("http://share.example/single.fasta")
	if err != nil {
		t.Fatal(err)
	}
	f, oerr := os.Open("../seqio/testdata/single.fasta")
	if oerr != nil {
		t.Fatal(oerr)
	}
	tw.wf.handleDialogResult(&localFileReader{File: f, uri: httpURI}, nil)

	if got := tw.ctrl.Record().Name; got != "pv-one" {
		t.Fatalf("record = %q, want the file still to open", got)
	}
	if got := recents.Entries(); len(got) != 0 {
		t.Fatalf("a non-local URI must not be persisted, entries = %v", got)
	}
}

// TestReopenMissingFile keeps the transactional contract: a missing or
// moved file shows the classified read diagnostic, leaves the displayed
// record, selection, zoom and provenance untouched, and keeps the list
// entry — the user may restore the file at the same path. The fixture is
// copied into a temp directory first, so the repository testdata is never
// modified.
func TestReopenMissingFile(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)

	data, err := os.ReadFile("../seqio/testdata/single.fasta")
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "single.fasta")
	if err := os.WriteFile(missing, data, 0o644); err != nil {
		t.Fatal(err)
	}
	// Seed the list with a committed open, then move the file away.
	tw.wf.handleDialogResult(openLocalFile(t, missing), nil)
	if err := os.Rename(missing, missing+".gone"); err != nil {
		t.Fatal(err)
	}
	before := snapshotState(tw)

	tw.wf.reopen(missing)

	assertOpenFailure(t, tw, seqio.CategoryRead, "single.fasta")
	msg := tw.errs[0].Error()
	for _, want := range []string{"не удалось прочитать файл", "не найден"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	assertStateUntouched(t, tw, before)
	if got := recents.Entries(); len(got) != 1 || got[0] != missing {
		t.Fatalf("a missing file must keep its list entry: %v", got)
	}
}

// TestReopenBusyShowsInfo checks the one-open-at-a-time guard for recent
// entries: while an open is in flight no file is read and the user is
// asked to wait.
func TestReopenBusyShowsInfo(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	tw.wf.busy.Store(true)
	before := snapshotState(tw)

	tw.wf.reopen(absTestPath(t, "../seqio/testdata/single.fasta"))

	if len(tw.infos) != 1 || !strings.Contains(tw.infos[0][1], "загрузк") {
		t.Fatalf("info dialogs = %v, want the wait notice", tw.infos)
	}
	if len(tw.errs) != 0 {
		t.Fatalf("errors = %v, want none", tw.errs)
	}
	assertStateUntouched(t, tw, before)
}

// TestReopenDefersFileAccessToWorker pins the reopen threading contract
// through the injected spawner: reopen only claims busy and queues the
// worker — the file is not touched on the UI thread — and the open and
// commit happen only when the queued worker runs. The test points reopen
// at a path that does not exist yet; an eager disk access would surface
// the read error before the worker runs.
func TestReopenDefersFileAccessToWorker(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)

	var queued []func()
	tw.wf.spawn = func(fn func()) { queued = append(queued, fn) }
	before := snapshotState(tw)

	missing := filepath.Join(t.TempDir(), "later.fasta")
	tw.wf.reopen(missing)

	if len(queued) != 1 {
		t.Fatalf("queued workers = %d, want exactly 1", len(queued))
	}
	if len(tw.errs) != 0 || len(tw.infos) != 0 {
		t.Fatalf("reopen must not touch the disk or report before the worker runs: errs=%v infos=%v", tw.errs, tw.infos)
	}
	if !tw.wf.busy.Load() {
		t.Fatal("busy must be claimed before the worker is queued")
	}
	assertStateUntouched(t, tw, before)

	// The open happens only inside the queued worker: create the file now
	// and run the worker.
	if err := os.WriteFile(missing, []byte(">pv-later\nACGTACGT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	queued[0]()

	if got := tw.ctrl.Record().Name; got != "pv-later" {
		t.Fatalf("record after the worker = %q, want pv-later", got)
	}
	if got := recents.Entries(); len(got) != 1 || got[0] != missing {
		t.Fatalf("entries = %v, want [%s]", got, missing)
	}
	if tw.wf.busy.Load() {
		t.Fatal("busy must be released when the worker finishes")
	}
}

// TestReopenRejectsSecondOpenWhileBusy pins the one-open-at-a-time guard
// on the reopen path: while the first reopen is queued but not yet run,
// a second reopen is dropped with the wait notice instead of starting
// overlapping disk I/O; after the first worker finishes, new reopens are
// accepted again.
func TestReopenRejectsSecondOpenWhileBusy(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)

	var queued []func()
	tw.wf.spawn = func(fn func()) { queued = append(queued, fn) }

	dir := t.TempDir()
	first := filepath.Join(dir, "a.fasta")
	second := filepath.Join(dir, "b.fasta")
	data := []byte(">pv-x\nACGTACGT\n")
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tw.wf.reopen(first)
	tw.wf.reopen(second) // dropped: the first open is still in flight

	if len(queued) != 1 {
		t.Fatalf("queued workers = %d, want 1 — the second reopen must be dropped while busy", len(queued))
	}
	if len(tw.infos) != 1 || !strings.Contains(tw.infos[0][1], "загрузк") {
		t.Fatalf("info dialogs = %v, want the wait notice", tw.infos)
	}
	if len(tw.errs) != 0 {
		t.Fatalf("errors = %v, want none", tw.errs)
	}

	queued[0]() // the first open commits and releases busy

	tw.wf.reopen(second)
	if len(queued) != 2 {
		t.Fatalf("queued workers = %d, want 2 — a new reopen must be accepted after busy is released", len(queued))
	}
}

// holdChooser replaces the workflow's chooser seam with a held answer:
// the chooser invocation is recorded and the onChoice callback is kept
// for the test to fire later. It returns a function that delivers the
// held answer.
func holdChooser(t *testing.T, tw *testWorkflow) func(idx int, ok bool) {
	t.Helper()
	var held func(idx int, ok bool)
	tw.wf.chooseRecord = func(records []dnadata.Record, preselect int, onChoice func(int, bool)) {
		tw.chooserCalls++
		tw.lastRecords = records
		tw.lastPreselect = preselect
		held = onChoice
	}
	return func(idx int, ok bool) {
		t.Helper()
		if held == nil {
			t.Fatal("the chooser has not been invoked yet")
		}
		held(idx, ok)
	}
}

// TestReopenHeldChooserBlocksSecondReopen pins the busy ownership across
// a pending record chooser through the injected spawner: after the
// worker ran but before the chooser answered, busy stays held — a second
// reopen is rejected with the wait notice and the state stays untouched —
// and the confirm answer finalizes the open (commit, record, release),
// after which the next reopen is accepted. A stale duplicate answer from
// the already-answered chooser must not release the busy flag a newer
// open has claimed.
func TestReopenHeldChooserBlocksSecondReopen(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	multi := absTestPath(t, "../seqio/testdata/multi.gb")

	var queued []func()
	tw.wf.spawn = func(fn func()) { queued = append(queued, fn) }
	answer := holdChooser(t, tw)
	before := snapshotState(tw)

	tw.wf.reopen(multi)
	if len(queued) != 1 {
		t.Fatalf("queued workers = %d, want 1", len(queued))
	}
	queued[0]() // the worker runs: read+parse, then finishOpen reaches the held chooser

	if tw.chooserCalls != 1 {
		t.Fatalf("chooser calls = %d, want 1", tw.chooserCalls)
	}
	if !tw.wf.busy.Load() {
		t.Fatal("busy must stay held while the chooser answer is pending")
	}

	// A second reopen while the chooser is pending: rejected, state untouched.
	tw.wf.reopen(multi)
	if len(queued) != 1 {
		t.Fatal("a second reopen must be rejected while the chooser is pending")
	}
	if len(tw.infos) != 1 || !strings.Contains(tw.infos[0][1], "загрузк") {
		t.Fatalf("info dialogs = %v, want the wait notice", tw.infos)
	}
	assertStateUntouched(t, tw, before)

	// The confirm answer finalizes the open: commit, record, release.
	answer(0, true)
	if tw.wf.busy.Load() {
		t.Fatal("the chooser answer must release busy")
	}
	if got := tw.ctrl.Record().Name; got != "pv-multi-1" {
		t.Fatalf("record = %q, want pv-multi-1", got)
	}
	if got := recents.Entries(); len(got) != 1 || got[0] != multi {
		t.Fatalf("entries = %v, want [%s]", got, multi)
	}

	// The next reopen is accepted and claims busy again; a stale duplicate
	// answer from the answered chooser must not release it.
	tw.wf.reopen(multi)
	if len(queued) != 2 {
		t.Fatalf("queued workers = %d, want 2 — the next reopen must be accepted after the answer", len(queued))
	}
	if !tw.wf.busy.Load() {
		t.Fatal("the accepted reopen must claim busy")
	}
	answer(0, true)
	if !tw.wf.busy.Load() {
		t.Fatal("a stale duplicate chooser answer must not release the newer open")
	}
}

// TestReopenHeldChooserCancelReleasesBusy pins the cancel side of the
// same contract: while the chooser is pending a second reopen is
// rejected, the cancel answer releases busy without touching the state
// or the recent list, and the next reopen is accepted.
func TestReopenHeldChooserCancelReleasesBusy(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	multi := absTestPath(t, "../seqio/testdata/multi.gb")

	var queued []func()
	tw.wf.spawn = func(fn func()) { queued = append(queued, fn) }
	answer := holdChooser(t, tw)
	before := snapshotState(tw)

	tw.wf.reopen(multi)
	queued[0]()
	if !tw.wf.busy.Load() {
		t.Fatal("busy must stay held while the chooser answer is pending")
	}
	tw.wf.reopen(multi) // rejected while the chooser is pending
	if len(queued) != 1 {
		t.Fatal("a second reopen must be rejected while the chooser is pending")
	}

	answer(0, false) // cancel: nothing commits, nothing records
	if tw.wf.busy.Load() {
		t.Fatal("the chooser cancel must release busy")
	}
	assertStateUntouched(t, tw, before)
	if got := recents.Entries(); len(got) != 0 {
		t.Fatalf("a cancelled chooser must not record, entries = %v", got)
	}

	tw.wf.reopen(multi)
	if len(queued) != 2 {
		t.Fatalf("queued workers = %d, want 2 — the next reopen must be accepted after the cancel", len(queued))
	}
}

// TestReopenMultiRecordCancelAndChoice checks the multi-record chooser on
// the reopen path: a cancel keeps the record state and the recent list
// untouched; the explicit choice commits and records like any open.
func TestReopenMultiRecordCancelAndChoice(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	multi := absTestPath(t, "../seqio/testdata/multi.gb")
	before := snapshotState(tw)

	// Cancel: nothing commits, nothing records.
	tw.choseOK = false
	tw.wf.reopen(multi)
	if tw.chooserCalls != 1 {
		t.Fatalf("chooser calls = %d, want 1", tw.chooserCalls)
	}
	assertStateUntouched(t, tw, before)
	if got := recents.Entries(); len(got) != 0 {
		t.Fatalf("a cancelled reopen must not record, entries = %v", got)
	}

	// Choice: commits and records.
	tw.choseOK = true
	tw.wf.reopen(multi)
	if got := tw.ctrl.Record().Name; got != "pv-multi-1" {
		t.Fatalf("record = %q, want pv-multi-1", got)
	}
	if got := recents.Entries(); len(got) != 1 || got[0] != multi {
		t.Fatalf("entries = %v, want [%s]", got, multi)
	}
}

// TestReopenFailedParseKeepsListAndState checks that a file failing the
// parse on reopen is reported with the classified malformed error, keeps
// the current state and never records the file.
func TestReopenFailedParseKeepsListAndState(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	recents := newRecentList(t)
	attachRecents(tw, recents)
	bad := absTestPath(t, "../seqio/testdata/bad_oob.gb")
	before := snapshotState(tw)

	tw.wf.reopen(bad)

	assertOpenFailure(t, tw, seqio.CategoryMalformed, "bad_oob.gb")
	assertStateUntouched(t, tw, before)
	if got := recents.Entries(); len(got) != 0 {
		t.Fatalf("a failed reopen must not record, entries = %v", got)
	}
}

// TestFileMenuRebuildsOnCommitAndClear drives the menu itself: the empty
// state shows the disabled placeholder and a disabled «Очистить список»;
// a committed open rebuilds the items with the file entry (the native
// menu Refresh runs on the test driver without error); «Очистить
// список» empties the list and restores the empty state.
func TestFileMenuRebuildsOnCommitAndClear(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("recent-menu-test")
	content, _ := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Show()

	recents, store := newRecentListWithStore(t)
	wf, fm := newFileMenu(ctrl, w, recents)
	// Run the worker inline so the assertions below stay synchronous;
	// the production goroutine wiring is covered by the workflow tests.
	wf.spawn = func(fn func()) { fn() }
	w.SetMainMenu(fyne.NewMainMenu(fm.menu))

	// The menu is built in the default Russian; the expected labels come
	// from the locale table so they stay pinned to it.
	placeholderLabel := LanguageRussian.Text(TextRecentEmpty)
	clearLabel := LanguageRussian.Text(TextRecentClear)

	// Empty state: disabled placeholder and disabled clear.
	placeholder := findMenuItem(fm.menu, placeholderLabel)
	clearItem := findMenuItem(fm.menu, clearLabel)
	if placeholder == nil || !placeholder.Disabled {
		t.Fatalf("empty state must show a disabled placeholder: %v", menuLabels(fm.menu))
	}
	if clearItem == nil || !clearItem.Disabled {
		t.Fatalf("«Очистить список» must be disabled while empty: %v", menuLabels(fm.menu))
	}

	// A committed open rebuilds the items and refreshes the menu.
	fasta := filepath.Join(t.TempDir(), "recent.fasta")
	fastaData := ">pv-recent\nACGTACGT\n"
	if err := os.WriteFile(fasta, []byte(fastaData), 0o644); err != nil {
		t.Fatal(err)
	}
	wf.handleDialogResult(openLocalFile(t, fasta), nil)
	if got := twRecordName(wf); got != "pv-recent" {
		t.Fatalf("record = %q, want pv-recent", got)
	}
	entry := findMenuItem(fm.menu, "recent.fasta")
	if entry == nil || entry.Disabled {
		t.Fatalf("the committed file must appear as an enabled entry: %v", menuLabels(fm.menu))
	}
	if findMenuItem(fm.menu, placeholderLabel) != nil {
		t.Fatal("the placeholder must disappear once the list has entries")
	}
	clearItem = findMenuItem(fm.menu, clearLabel)
	if clearItem == nil || clearItem.Disabled {
		t.Fatal("«Очистить список» must be enabled with entries")
	}
	if got := recents.Entries(); len(got) != 1 || got[0] != fasta {
		t.Fatalf("entries = %v, want [%s]", got, fasta)
	}
	if len(store.paths) != 1 {
		t.Fatalf("the commit must persist, store = %v", store.paths)
	}

	// The entry re-opens through the workflow.
	wf.reopen(fasta)
	if got := twRecordName(wf); got != "pv-recent" {
		t.Fatalf("record after reopen = %q, want pv-recent", got)
	}

	// «Очистить список» empties the list and restores the empty state.
	clearItem.Action()
	if got := recents.Entries(); len(got) != 0 {
		t.Fatalf("entries after clear = %v, want empty", got)
	}
	if len(store.paths) != 0 {
		t.Fatalf("clear must persist, store = %v", store.paths)
	}
	placeholder = findMenuItem(fm.menu, placeholderLabel)
	if placeholder == nil || !placeholder.Disabled {
		t.Fatalf("the empty state must return: %v", menuLabels(fm.menu))
	}
	clearItem = findMenuItem(fm.menu, clearLabel)
	if clearItem == nil || !clearItem.Disabled {
		t.Fatal("«Очистить список» must be disabled again")
	}
	if w.MainMenu() == nil {
		t.Fatal("the window must keep its main menu through the refresh")
	}
}

// absTestPath resolves a testdata-relative fixture path to its absolute
// form, the form the recent list stores.
func absTestPath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// twRecordName reads the workflow's committed record name.
func twRecordName(wf *openWorkflow) string { return wf.ctrl.Record().Name }
