package ui

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/recent"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// openExtensions lists the file extensions the «Открыть…» dialog accepts;
// they match the formats seqio.FormatForPath recognises. The entries carry
// the leading period on purpose: fyne's storage.ExtensionFileFilter
// compares uri.Extension() — which includes the dot — verbatim, so an
// extension without it would never match.
var openExtensions = []string{".gb", ".gbk", ".fa", ".fasta", ".fna"}

// openFileFilter builds the file dialog's extension filter from
// openExtensions. Tests assert against the real filter, so the dialog's
// visibility rules cannot drift from the supported formats.
func openFileFilter() storage.FileFilter {
	return storage.NewExtensionFileFilter(openExtensions)
}

// NewOpenMenu builds the file menu: the Open item (TextMenuOpen) reads a
// GenBank/FASTA file through the native file dialog and replaces the
// controller's record, the record-select item (TextMenuSelectRecord)
// switches between the records of the committed loaded source without
// re-reading the file, the recent-file entries re-open recently committed
// local files (recents), the clear-list item empties that list and the
// record-info item (TextMenuRecordInfo) opens the read-only record card
// (spec §5). A failed or cancelled open never touches the current record,
// selection, zoom window, panel scroll or titles.
func NewOpenMenu(ctrl *Controller, w fyne.Window, recents *recent.List) *fyne.Menu {
	_, fm := newFileMenu(ctrl, w, recents)
	return fm.menu
}

// NewOpenMenuWithSource builds the file menu like NewOpenMenu and
// installs the already-parsed startup source: a successful -file open
// commits its first record through the controller before the menu exists,
// and «Файл → Выбрать запись…» must list the records of that very parse
// result — never a second read or parse of the file. idx is the index of
// the committed record inside res.Records.
func NewOpenMenuWithSource(ctrl *Controller, w fyne.Window, recents *recent.List, res *seqio.Result, idx int) *fyne.Menu {
	wf, fm := newFileMenu(ctrl, w, recents)
	wf.src = &loadedSource{res: res, idx: idx}
	// The switch item's availability follows the installed source, and
	// the menu was built before it existed: rebuild the items once so the
	// item reflects the startup source.
	fm.refresh()
	return fm.menu
}

// newFileMenu builds the workflow and the menu together and wires the
// menu refresh into the workflow: every commit that changes the recent
// list rebuilds the file-menu items on the UI thread and refreshes the
// native menu. A language switch rebuilds the same menu in place — the
// menu object keeps its place in the menu bar, the recent entries and
// their actions are untouched, only the labels change — so no second
// menu is ever installed and no state is reset. Tests use it to drive
// the very workflow the menu actions run.
func newFileMenu(ctrl *Controller, w fyne.Window, recents *recent.List) (*openWorkflow, *fileMenu) {
	wf := &openWorkflow{
		ctrl:    ctrl,
		w:       w,
		recents: recents,
		showError: func(err error) {
			// The seam keeps receiving the original typed error (tests
			// classify it with errors.As); only the displayed text is
			// localized here, in the interface language at show time.
			dialog.ShowError(errors.New(openErrorText(ctrl.Language(), err)), w)
		},
		showInfo: func(title, message string) {
			dialog.ShowInformation(title, message, w)
		},
		spawn: func(fn func()) { go fn() },
	}
	wf.chooseRecord = wf.showRecordChooser
	l := ctrl.Language()
	fm := &fileMenu{wf: wf, lang: l, menu: fyne.NewMenu(l.Text(TextMenuFile))}
	wf.menuChanged = fm.refresh
	menu := fm.menu
	menu.Items = fm.items()
	ctrl.OnChange(func() {
		if l := ctrl.Language(); l != fm.lang {
			fm.lang = l
			fm.refresh()
		}
	})
	return wf, fm
}

// openWorkflow holds everything the open action needs: the controller to
// commit records into, the window the dialogs attach to, the recent-file
// list, the loaded source behind the record switch, and the interaction
// seams — error display, warning display, the record chooser, the worker
// spawner and the menu refresh. NewOpenMenu wires the seams to the native
// Fyne dialogs, a goroutine and the «Файл»
// menu rebuild; headless tests replace them, which is also how the
// workflow stays testable without a display server.
type openWorkflow struct {
	ctrl    *Controller
	w       fyne.Window
	recents *recent.List

	// src is the already-parsed source of the committed record, backing
	// the «Файл → Выбрать запись…» action. It is installed only by a
	// successful open commit (commit) and by the startup seeding
	// (NewOpenMenuWithSource); switching records updates only src.idx, so
	// a switch never reads or parses anything. A failed or cancelled open
	// leaves it untouched, and records committed outside the open
	// workflow (the demo record, a direct SetRecord) never install one.
	src *loadedSource

	showError func(err error)
	showInfo  func(title, message string)
	// chooseRecord shows the record chooser for a list of records:
	// preselect is the index the chooser opens with selected (the first
	// record for a fresh open, the committed record for a switch), and
	// onChoice receives the confirmed index and whether the chooser was
	// confirmed at all. The production implementation is the modal chooser
	// dialog; headless tests replace it, which is also how the workflow
	// stays testable without a display server.
	chooseRecord func(records []dnadata.Record, preselect int, onChoice func(idx int, ok bool))
	// spawn starts the read/parse worker. Production runs it on a new
	// goroutine so the dialog callback never blocks on file I/O; tests
	// replace it with a direct call to keep assertions synchronous.
	spawn func(fn func())
	// menuChanged rebuilds the «Файл» menu after the recent list
	// changed; newFileMenu wires it to fileMenu.refresh. It runs on the
	// UI thread like every commit. Tests that build the workflow without
	// a menu leave it nil.
	menuChanged func()

	// busy marks one open in flight, from the moment it is claimed (file
	// dialog callback or recent entry) until its result is finalized on
	// the UI thread: a single-record commit, a presented failure, or a
	// multi-record chooser answer. The worker never releases it —
	// fyne.Do only queues the UI callback — so an early release would
	// let a second open slip in between the worker exit and the commit
	// and race the MRU. Every finalization releases exactly once.
	busy atomic.Bool
}

// loadedSource is the already-parsed source behind the «Файл → Выбрать
// запись…» action: the parse result whose records the chooser lists, and
// the index of the record currently committed inside it. It is installed
// only by a successful open commit (wf.commit) and by the startup seeding
// (NewOpenMenuWithSource); switching records updates idx only, so a switch
// never touches the disk. A result without more than one record never
// offers a switch (see canSelectRecord).
type loadedSource struct {
	res *seqio.Result
	idx int
}

// runOpen shows the native file dialog restricted to the supported
// extensions. While another open is in flight it opens no second dialog
// and tells the user to wait.
func (wf *openWorkflow) runOpen() {
	if wf.busy.Load() {
		l := wf.ctrl.Language()
		wf.showInfo(l.Text(TextOpenBusyTitle), l.Text(TextOpenBusyMessage))
		return
	}
	dlg := dialog.NewFileOpen(wf.handleDialogResult, wf.w)
	dlg.SetFilter(openFileFilter())
	// The app-owned labels of the stock dialog — the title and the two
	// buttons — follow the window locale through the documented setters.
	// The remaining stock chrome (favorites, breadcrumbs, the new-folder
	// form, the view toggle) is Fyne-internal: it follows Fyne's own
	// system-locale translations and has no supported per-window API, so
	// it stays out of the application's locale scope (documented in the
	// README). The labels are composed once here: the dialog is modal
	// over the window, so the language cannot change while it is open.
	l := wf.ctrl.Language()
	dlg.SetTitleText(l.Text(TextFileDialogTitle))
	dlg.SetConfirmText(l.Text(TextFileDialogOpen))
	dlg.SetDismissText(l.Text(TextFileDialogCancel))
	dlg.Show()
}

// handleDialogResult processes one file-dialog callback. It is split out
// from runOpen so tests can drive it with a real file, a bad file or the
// cancel signal (nil reader, nil error). The callback itself stays light:
// reading and parsing run on a background worker, and every UI change is
// deferred to the Fyne UI thread with fyne.Do, because the dialog callback
// may arrive from a background goroutine (for example a portal/D-Bus
// backed dialog). The worker owns the reader and always closes it.
func (wf *openWorkflow) handleDialogResult(reader fyne.URIReadCloser, err error) {
	if err != nil {
		if reader != nil {
			reader.Close()
		}
		fyne.Do(func() { wf.showError(err) })
		return
	}
	if reader == nil {
		return // the user cancelled: keep the current state untouched
	}
	// The recent list stores explicit local paths only: a non-local URI
	// (network share, portal) still opens through the same workflow but is
	// never persisted or re-opened, so its path stays empty.
	localPath, _ := localPathFromURI(reader.URI())
	// The format comes from the extension of the URI base name: the dialog
	// filter admits only the supported formats, and a base name stays safe
	// to interpret for non-local URIs too.
	name := reader.URI().Name()
	format, ferr := seqio.FormatForPath(name)
	if ferr != nil {
		reader.Close()
		fyne.Do(func() { wf.showError(ferr) })
		return
	}
	if !wf.busy.CompareAndSwap(false, true) {
		// A stale callback from an already-dismissed dialog: drop the
		// file instead of starting a second overlapping open.
		reader.Close()
		return
	}
	// The worker does not release busy: the flag stays held until the
	// result is finalized on the UI thread (openWorker's UI callbacks
	// release it on every terminal path).
	wf.spawn(func() {
		wf.openWorker(reader, format, localPath)
	})
}

// openWorker is the read/parse body of one background open, shared by the
// file dialog callback and the recent-file reopen: it owns the reader and
// always closes it, read and parse failures surface as the same classified
// diagnostics the -file startup gets, and the successful result reaches
// finishOpen on the UI thread. Every terminal path queues exactly one UI
// callback that finalizes the open and releases busy there — the worker
// itself never releases the flag, because fyne.Do only queues the
// callback and the result is not final until the UI thread runs it.
func (wf *openWorkflow) openWorker(reader fyne.URIReadCloser, format seqio.Format, localPath string) {
	name := reader.URI().Name()
	data, rerr := io.ReadAll(reader)
	reader.Close()
	if rerr != nil {
		// The same classified read error the -file startup gets from
		// seqio.Open: the message names the file's base name and hides
		// the raw I/O cause (which may carry paths); the cause stays
		// reachable through errors.Unwrap for logs.
		fyne.Do(func() {
			wf.showErrorAndRelease(&seqio.OpenError{Category: seqio.CategoryRead, Name: name, Cause: rerr})
		})
		return
	}
	res, perr := seqio.Parse(data, format)
	if perr != nil {
		// Parse classifies content failures as malformed; WithFile
		// attaches the file name the message shows.
		fyne.Do(func() { wf.showErrorAndRelease(seqio.WithFile(perr, name)) })
		return
	}
	fyne.Do(func() { wf.finishOpen(res, localPath) })
}

// showErrorAndRelease finalizes a failed open on the UI thread: it
// presents the diagnostic and only then releases busy, so the flag is
// held until the user has actually seen the failure, and the release
// happens exactly once per open.
func (wf *openWorkflow) showErrorAndRelease(err error) {
	wf.showError(err)
	wf.busy.Store(false)
}

// finishOpen runs on the UI thread with a successful parse result: a
// single record commits directly, a multi-entry file goes through the
// record chooser and commits only on an explicit choice. A result
// without records shows an error — the chooser needs at least one option.
// path is the committed file's local path for the recent list, empty for
// non-local sources. finishOpen owns busy from here on: every branch —
// error, direct commit or chooser answer — releases the flag exactly
// once, so an open stays in flight until its result is finalized on the
// UI thread and no second open can slip in and reorder the commits.
func (wf *openWorkflow) finishOpen(res *seqio.Result, path string) {
	switch len(res.Records) {
	case 0:
		// The chooser needs at least one option: the framing is the
		// interface language, the detail ("no records") is the only
		// content this diagnostic has.
		wf.showErrorAndRelease(errors.New(wf.ctrl.Language().Text(TextOpenNoRecords)))
		return
	case 1:
		wf.commit(res, 0, path)
		wf.busy.Store(false)
		return
	}
	// The chooser answer finalizes the open and releases busy here, on
	// the UI thread: busy stays held while the chooser is pending. Under
	// the pinned fyne dialog implementation the chooser is a modal
	// overlay whose confirm callback fires on every close path
	// («Открыть», «Отмена», Hide/Dismiss), so any dismissal finalizes
	// the open; the answered guard keeps the release exactly once even
	// if a chooser implementation were to report an answer twice — a
	// double release must never clear a busy flag a newer open has
	// claimed.
	answered := false
	wf.chooseRecord(res.Records, 0, func(idx int, ok bool) {
		if answered {
			return
		}
		answered = true
		if ok {
			wf.commit(res, idx, path)
		}
		wf.busy.Store(false)
	})
}

// commit is the terminal step of a fresh open: it commits the chosen
// record through the shared commit step, installs the parse result as the
// new loaded source and records the file in the recent list. It runs on
// the UI thread — directly from the chooser callback or from finishOpen
// inside fyne.Do. Parse warnings are shown by the commit step.
func (wf *openWorkflow) commit(res *seqio.Result, idx int, path string) {
	canSelectBefore := wf.canSelectRecord()
	wf.commitRecord(res, idx)
	wf.src = &loadedSource{res: res, idx: idx}
	// The «Выбрать запись…» availability follows the new source, and the
	// recent list grew with the commit: the menu rebuilds once when either
	// happened, together with the commit.
	refresh := wf.canSelectRecord() != canSelectBefore
	if wf.recordRecent(path) {
		refresh = true
	}
	if refresh && wf.menuChanged != nil {
		wf.menuChanged()
	}
}

// commitRecord is the single record-commit step shared by a fresh open
// and a record switch: it replaces the controller's record — together
// with the parse provenance of the committed record (format, its own
// warnings and the file-level warnings) — and refreshes the window title.
// It runs on the UI thread. The title is set before the commit so the
// controller's change notification — the last write of the commit — acts
// as a completion barrier for every state update. Parse warnings are
// shown after the new record is in place, so the user sees the loaded map
// behind them; only the warnings that apply to the committed record and
// the file-level ones are shown, never the warnings of the records the
// user did not choose.
func (wf *openWorkflow) commitRecord(res *seqio.Result, idx int) {
	// The window title follows the committed record: a file record's
	// caption is its name (input data, verbatim); only the built-in demo
	// record's caption is localized (WindowTitle).
	info := NewRecordInfo(res, idx)
	wf.w.SetTitle(WindowTitle(wf.ctrl.Language(), &res.Records[idx], info))
	wf.ctrl.SetRecordWithInfo(&res.Records[idx], info)
	if warnings := commitWarnings(wf.ctrl.Language(), res, idx); len(warnings) > 0 {
		// The notice frames the diagnostics; the warning bodies are the
		// app-authored typed diagnostics rendered in the interface
		// language (phase 4a), with any third-party cause text verbatim.
		wf.showInfo(wf.ctrl.Language().Text(TextWarningsTitle), strings.Join(warnings, "\n"))
	}
}

// selectRecord is the «Файл → Выбрать запись…» action: it lists the
// records of the committed loaded source in the same modal chooser the
// open path uses, preselected at the currently committed record. It is
// guarded like every open: while another open, reopen or chooser is in
// flight it opens nothing and asks the user to wait, and it claims the
// in-flight flag for its own chooser so no second open can commit
// underneath the pending answer. A cancel, a dismiss or a confirm on the
// current record is a no-op — no reset, no recent-list reorder, no
// re-warning; a confirm on a different record commits it through the
// shared commit step and moves the source index. The switch never
// touches the disk: the records come from the already-parsed result.
func (wf *openWorkflow) selectRecord() {
	if !wf.canSelectRecord() {
		return // the menu item is disabled; keep the action safe anyway
	}
	if !wf.busy.CompareAndSwap(false, true) {
		l := wf.ctrl.Language()
		wf.showInfo(l.Text(TextOpenBusyTitle), l.Text(TextOpenBusyMessage))
		return
	}
	src := wf.src
	// The chooser answer finalizes the switch and releases busy here, on
	// the UI thread, exactly like the open path's chooser: busy stays held
	// while the chooser is pending, and the answered guard keeps the
	// release exactly once if a chooser implementation were to report an
	// answer twice. While busy is held no other workflow commit can run,
	// so src stays the committed source until the answer lands.
	answered := false
	wf.chooseRecord(src.res.Records, src.idx, func(idx int, ok bool) {
		if answered {
			return
		}
		answered = true
		if ok && idx != src.idx {
			wf.commitSwitch(src, idx)
		}
		wf.busy.Store(false)
	})
}

// commitSwitch commits a different record of the already-loaded source:
// the same record+provenance commit step as a fresh open (title,
// SetRecordWithInfo, attributed warnings), followed by the source's index
// update. It never records the recent list and never re-installs the
// source — only a fresh open replaces it — so a switch stays a pure
// in-memory commit.
func (wf *openWorkflow) commitSwitch(src *loadedSource, idx int) {
	wf.commitRecord(src.res, idx)
	src.idx = idx
}

// canSelectRecord reports whether the «Файл → Выбрать запись…» item is
// available: the committed record comes from a loaded source holding more
// than one record. A source is installed only by a successful open
// commit and by the startup seeding, so the demo record and any record
// committed outside the open workflow never infer one.
func (wf *openWorkflow) canSelectRecord() bool {
	return wf.src != nil && len(wf.src.res.Records) > 1
}

// recordRecent persists the successfully committed file in the recent
// list. It runs only after the actual commit — never for a failure or a
// cancellation — and skips the empty path of a non-local source, which
// is never stored. It reports whether the list changed; the caller
// rebuilds the «Файл» menu when it did.
func (wf *openWorkflow) recordRecent(path string) bool {
	if path == "" || wf.recents == nil {
		return false
	}
	// A successful commit pushes the file to the front of the list.
	return wf.recents.Add(path)
}

// commitWarnings returns the parse warnings that apply to the record at
// idx for display in the interface language l: the warnings attributed to
// that record followed by the file-level warnings. Warnings of the other
// records of a multi-entry file are not the committed record's and stay out
// of the notice. The typed bilingual warnings render in l (phase 4a);
// results built without typed data fall back to the verbatim legacy
// strings, and data facts inside a warning (names, lines, locations) stay
// verbatim in every language.
func commitWarnings(l Language, res *seqio.Result, idx int) []string {
	var out []string
	switch {
	case idx >= 0 && idx < len(res.RecordWarningsTyped):
		out = append(out, warningTexts(l, res.RecordWarningsTyped[idx], nil)...)
	case idx >= 0 && idx < len(res.RecordWarnings):
		out = append(out, res.RecordWarnings[idx]...)
	}
	return append(out, warningTexts(l, res.FileWarningsTyped, res.FileWarnings)...)
}

// openErrorText renders an open-workflow failure as the text the user
// sees, in the interface language l: a classified seqio.OpenError — or any
// error wrapping one, such as WithFile's — renders its full diagnostic in
// l through OpenError.Text, where the app-authored framing, the read
// reasons and the app-authored cause chain follow l while a raw
// third-party cause stays verbatim. Any other error — a dialog failure, an
// already-localized framing, an arbitrary third-party message — is shown
// verbatim, so its technical detail survives untouched. Localization is
// display-only: the typed error itself is never rewritten and errors.Is /
// errors.As keep working on it everywhere else.
func openErrorText(l Language, err error) string {
	if err == nil {
		return ""
	}
	var openErr *seqio.OpenError
	if errors.As(err, &openErr) {
		return openErr.Text(seqioLang(l))
	}
	return err.Error()
}

// chooserMaxSize caps the record chooser's option area so a file with many
// records — or long record names — keeps the dialog window-sized; the
// option list scrolls instead of growing the dialog.
var chooserMaxSize = fyne.NewSize(480, 320)

// showRecordChooser is the default chooseRecord: a dialog with one radio
// option per record inside a bounded scroll area. The one-based ordinal
// keeps duplicate record names distinguishable, preselect is the option
// the dialog opens with selected (the first record for a fresh open, the
// committed record for a switch), and nothing is committed until the
// confirm button (TextChooserOpen) is pressed; the dismiss button
// (TextChooserCancel) cancels.
func (wf *openWorkflow) showRecordChooser(records []dnadata.Record, preselect int, onChoice func(idx int, ok bool)) {
	wf.recordChooserDialog(records, preselect, onChoice).Show()
}

// recordChooserDialog builds the record chooser dialog without showing it,
// so tests can inspect its size before showing. The dialog is built over
// the workflow's window and framed in the controller's language.
func (wf *openWorkflow) recordChooserDialog(records []dnadata.Record, preselect int, onChoice func(idx int, ok bool)) dialog.Dialog {
	l := wf.ctrl.Language()
	content, radio := recordChooserContent(recordChooserLabels(l, records), preselect)
	return dialog.NewCustomConfirm(l.Text(TextChooserTitle), l.Text(TextChooserOpen), l.Text(TextChooserCancel),
		content, func(ok bool) {
			if !ok {
				onChoice(0, false)
				return
			}
			for i, option := range radio.Options {
				if radio.Selected == option {
					onChoice(i, true)
					return
				}
			}
			onChoice(0, false)
		}, wf.w)
}

// recordChooserContent builds the chooser's content: the radio group with
// one option per label, inside a bounded scroll area. Small files keep a
// compact dialog; large ones scroll instead of overflowing the window.
// preselect is the option the group opens with selected, clamped into the
// option range.
func recordChooserContent(labels []string, preselect int) (fyne.CanvasObject, *widget.RadioGroup) {
	radio := widget.NewRadioGroup(labels, nil)
	radio.Horizontal = false
	radio.Selected = labels[preselectOption(preselect, len(labels))]
	scroll := container.NewScroll(radio)
	w, h := radio.MinSize().Width, radio.MinSize().Height
	if w > chooserMaxSize.Width {
		w = chooserMaxSize.Width
	}
	if h > chooserMaxSize.Height {
		h = chooserMaxSize.Height
	}
	scroll.SetMinSize(fyne.NewSize(w, h))
	return scroll, radio
}

// preselectOption clamps a preselect hint into the option range: the
// chooser never fails on an out-of-range hint, it opens with the nearest
// option. labels is never empty where this runs — a result without
// records fails before the chooser opens.
func preselectOption(preselect, n int) int {
	if preselect < 0 {
		return 0
	}
	if preselect >= n {
		return n - 1
	}
	return preselect
}

// recordChooserLabels builds one label per record for the chooser: a
// one-based ordinal, the record name, its length in bases and its
// topology. The ordinal makes the labels unique even when several records
// share a name. The record name and length are input data and stay
// verbatim; only the topology word is localized.
func recordChooserLabels(l Language, records []dnadata.Record) []string {
	labels := make([]string, len(records))
	for i := range records {
		r := &records[i]
		labels[i] = fmt.Sprintf("%d. %s — %d bp, %s", i+1, r.Name, r.Length(), topologyLabel(l, r.Topology))
	}
	return labels
}

// topologyLabel is the topology word shown in the record chooser, in the
// language l.
func topologyLabel(l Language, t dnadata.Topology) string {
	if t == dnadata.TopologyCircular {
		return l.Text(TextTopologyCircular)
	}
	return l.Text(TextTopologyLinear)
}
