package ui

// recents.go builds the recent-files part of the file menu: the entries
// re-open recently committed local files through the same transactional
// open workflow as the file dialog, the clear-list item (TextRecentClear)
// empties the list, and an empty list shows a disabled placeholder
// (TextRecentEmpty). Only explicit local paths ever reach the list (see
// localPathFromURI and internal/recent); the menu items are rebuilt on
// the UI thread whenever the list changes or the language switches — the
// entry labels are paths, input data, and are never translated.

import (
	"os"
	"path/filepath"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// fileMenu owns the file menu and rebuilds its items whenever the recent
// list changes or the interface language switches. lang is the language
// the current items were built for; refresh runs on the UI thread — from
// a commit, from the clear-list action or from a language change — and
// instructs the native menu to update through fyne's Menu.Refresh.
type fileMenu struct {
	wf   *openWorkflow
	lang Language
	menu *fyne.Menu
}

// refresh rebuilds the menu — label included — and pushes the change to
// every window showing the menu.
func (fm *fileMenu) refresh() {
	fm.menu.Label = fm.lang.Text(TextMenuFile)
	fm.menu.Items = fm.items()
	fm.menu.Refresh()
}

// items builds the file menu: the open item, the record-select item,
// the recent entries (or the disabled empty-state placeholder), the
// clear-list item, the record-info item and the export item. Only the
// labels are translated; the entries and their actions are the
// workflow's own. The record-select item is available only while the
// committed record comes from a loaded source holding more than one
// record; the menu rebuilds (refresh) whenever that changes.
func (fm *fileMenu) items() []*fyne.MenuItem {
	t := fm.lang.Text
	var entries []string
	if fm.wf.recents != nil {
		entries = fm.wf.recents.Entries()
	}
	items := []*fyne.MenuItem{
		fyne.NewMenuItem(t(TextMenuOpen), fm.wf.runOpen),
		&fyne.MenuItem{
			Label:    t(TextMenuSelectRecord),
			Disabled: !fm.wf.canSelectRecord(),
			Action:   fm.wf.selectRecord,
		},
		fyne.NewMenuItemSeparator(),
	}
	if len(entries) == 0 {
		items = append(items, &fyne.MenuItem{
			Label:    t(TextRecentEmpty),
			Disabled: true,
			Action:   func() {},
		})
	} else {
		for i, label := range recentLabels(entries) {
			path := entries[i]
			items = append(items, fyne.NewMenuItem(label, func() { fm.wf.reopen(path) }))
		}
	}
	items = append(items, &fyne.MenuItem{
		Label:    t(TextRecentClear),
		Disabled: len(entries) == 0,
		Action:   fm.clearRecents,
	})
	items = append(items,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(t(TextMenuRecordInfo), func() { ShowRecordInfoDialog(fm.wf.ctrl, fm.wf.w) }),
		fyne.NewMenuItem(t(TextMenuExport), func() { fm.wf.runExport() }),
	)
	return items
}

// clearRecents empties the recent list and refreshes the menu. The
// currently displayed record is untouched: the list is a convenience, not
// record state.
func (fm *fileMenu) clearRecents() {
	if fm.wf.recents == nil {
		return
	}
	fm.wf.recents.Clear()
	fm.refresh()
}

// recentLabels builds one visible label per recent path: the file's base
// name, which stays short in the menu. When several entries share a base
// name, the colliding entries gain their parent directory names in
// parentheses — one level for the whole group per round, so the labels
// stay symmetric — adding further parent levels until the labels are
// unique; at the filesystem root, and as the final safety net, the full
// path is the fallback (stored paths are deduplicated, so it is always
// unique).
func recentLabels(paths []string) []string {
	bases := make([]string, len(paths))
	for i, p := range paths {
		bases[i] = filepath.Base(p)
	}
	labels := make([]string, len(paths))
	copy(labels, bases)
	// rest[i] is the path entry i takes the next parent directory from.
	rest := make([]string, len(paths))
	copy(rest, paths)
	// Each round moves every still-colliding entry one parent level up,
	// in batch, so a whole group disambiguates symmetrically. The bound
	// is len(paths)+1: after that the full-path fallback below settles
	// any remaining collision (paths are unique by construction).
	for round := 0; !recentLabelsUnique(labels) && round <= len(paths); round++ {
		next := make([]string, len(labels))
		copy(next, labels)
		for i := range paths {
			if recentLabelUnique(labels, i) {
				continue // only colliding entries get a candidate
			}
			dir := filepath.Dir(rest[i])
			if dir == rest[i] {
				next[i] = paths[i] // filesystem root: the full path is unique
				continue
			}
			rest[i] = dir
			next[i] = bases[i] + " (" + filepath.Base(dir) + ")"
		}
		copy(labels, next)
	}
	// Final safety net: any entry that still collides shows the full path.
	for i := range paths {
		if !recentLabelUnique(labels, i) {
			labels[i] = paths[i]
		}
	}
	return labels
}

// recentLabelsUnique reports whether every label in the list is unique.
func recentLabelsUnique(labels []string) bool {
	seen := make(map[string]bool, len(labels))
	for _, l := range labels {
		if seen[l] {
			return false
		}
		seen[l] = true
	}
	return true
}

// recentLabelUnique reports whether labels[i] differs from every other
// label in the list.
func recentLabelUnique(labels []string, i int) bool {
	for j, l := range labels {
		if j != i && l == labels[i] {
			return false
		}
	}
	return true
}

// localPathFromURI maps a file-dialog URI to a platform-local path.
// Only the file scheme is local, and within it only a local authority —
// no host at all, or the explicit localhost — may be translated: any
// other authority (a network share, user@host) names a remote resource
// and is rejected instead of being silently turned into a local path.
// The path itself must be a plain absolute filesystem path; an empty or
// relative path is an unsafe structure and is rejected as well. Note
// that fyne's own file-URI parsing folds "file://host/..." authorities
// into the path, so such a URI arrives here with a relative path and is
// rejected by the same gate.
func localPathFromURI(uri fyne.URI) (string, bool) {
	if uri == nil || uri.Scheme() != "file" {
		return "", false
	}
	switch uri.Authority() {
	case "", "localhost":
	default:
		return "", false
	}
	p := uri.Path()
	// On Windows the file URI path carries a leading separator in front of
	// the drive letter ("/C:/dir/file"); strip it so the result is a valid
	// platform path.
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	if p == "" || !filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

// osFileReader adapts an *os.File to the fyne.URIReadCloser the file
// dialog would hand to the open workflow, so a recent entry re-opens
// through the exact same read/parse/commit worker.
type osFileReader struct {
	*os.File
	uri fyne.URI
}

func (r *osFileReader) URI() fyne.URI { return r.uri }

// reopen re-opens a recent path through the same open workflow as the
// file dialog. Busy is acquired before any disk I/O starts and the file
// open itself runs on the spawned worker, so a slow disk or an
// unreachable mount can never freeze the window and a second open is
// rejected while the first is in flight. Busy stays held until the
// result is finalized on the UI thread — a direct commit, a presented
// failure, or a record-chooser answer — so no second open can slip in
// between the worker exit and the commit. The worker shares the
// transactional read/parse/commit path (openWorker → finishOpen →
// commit), the record chooser, the typed diagnostics and the recent-list
// move-on-success with the dialog — never a bypass. A missing or moved
// file produces the classified read diagnostic and leaves the displayed
// record untouched; the list entry stays until the clear-list action
// removes it or newer entries push it past the cap — the user may restore
// the file at the same path.
func (wf *openWorkflow) reopen(path string) {
	if !wf.busy.CompareAndSwap(false, true) {
		l := wf.ctrl.Language()
		wf.showInfo(l.Text(TextOpenBusyTitle), l.Text(TextOpenBusyMessage))
		return
	}
	// The worker does not release busy: the flag stays held until the
	// result is finalized on the UI thread (see finishOpen and
	// showErrorAndRelease).
	wf.spawn(func() {
		wf.reopenWorker(path)
	})
}

// reopenWorker is the worker body of a recent-file reopen: the format
// gate and the file open happen off the UI thread, and the opened reader
// goes through the shared openWorker — the exact transactional path the
// file dialog uses.
func (wf *openWorkflow) reopenWorker(path string) {
	format, ferr := seqio.FormatForPath(path)
	if ferr != nil {
		fyne.Do(func() { wf.showErrorAndRelease(ferr) })
		return
	}
	f, err := os.Open(path)
	if err != nil {
		// The same classified read error the -file startup gets for a
		// missing file; the current state stays untouched.
		fyne.Do(func() {
			wf.showErrorAndRelease(&seqio.OpenError{Category: seqio.CategoryRead, Name: filepath.Base(path), Cause: err})
		})
		return
	}
	wf.openWorker(&osFileReader{File: f, uri: storage.NewFileURI(path)}, format, path)
}
