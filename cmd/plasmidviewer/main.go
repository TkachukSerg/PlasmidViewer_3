// Command plasmidviewer opens the viewer window: a read-only
// plasmid/linear DNA map viewer built on Fyne with custom raster geometry.
// It starts with the deterministic demo record; the «Файл → Открыть…»
// menu replaces it with a GenBank/FASTA file read through internal/seqio.
//
// The -mode, -select and -file flags start the window in a given state;
// they exist so automated captures (cmd/smokeshot) and
// acceptance runs can reach both modes and a real file without driving the
// native file dialog. -file uses the same loading path as the menu —
// seqio.Open (format detection, read, parse) followed by
// Controller.SetRecordWithInfo, the single commit point of the open
// workflow that attaches the record's format and load warnings to the
// committed record — the only difference being the multi-record chooser: a
// modal dialog cannot run before the window exists, so a multi-entry file
// starts with its first record. The file menu is installed with that same
// parse result (ui.NewOpenMenuWithSource), so the other records stay
// switchable through «Файл → Выбрать запись…» without reading or parsing
// the file again. A successful -file open also records the
// file in «Файл → Недавние файлы», like every successful menu open.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/recent"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/rencat"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/seqio"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/ui"
)

// prefsStore adapts fyne.Preferences — per-app storage under the stable
// app ID — to the recent package's minimal KeyValue interface.
type prefsStore struct{ prefs fyne.Preferences }

func (s prefsStore) Get(key, fallback string) string {
	return s.prefs.StringWithFallback(key, fallback)
}
func (s prefsStore) Set(key, value string) { s.prefs.SetString(key, value) }

func main() {
	// The flag help is English — the final-phase startup default — and
	// the flag names, defaults and exit codes are unchanged: -help exits
	// 0 through the flag package, an unknown -mode/-select exits 2.
	modeFlag := flag.String("mode", "ring", "initial map mode: ring or line")
	selectFlag := flag.String("select", "", "ID of the feature selected at startup (for example A..G)")
	fileFlag := flag.String("file", "", "local GenBank/FASTA file loaded at startup")
	flag.Parse()

	a := app.NewWithID("io.github.tkachukserg.plasmidviewer2")
	recents := recent.NewList(recent.NewStore(prefsStore{a.Preferences()}, "recentFiles"))

	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		fmt.Fprintln(os.Stderr, "font error:", err)
		os.Exit(1)
	}
	demoRec := demo.Record()
	ctrl := ui.NewController(demoRec)
	// The restriction-enzyme catalog (spec §8) is external data delivered
	// beside the binary: load it once at startup from the documented
	// search order. A missing or invalid file disables only that layer —
	// the «Рестриктазы» tab shows the localized diagnostic — and the rest
	// of the viewer starts exactly as before.
	cat, cerr := rencat.LoadFrom(rencat.SearchPaths())
	var lerr *rencat.LoadError
	if cerr != nil {
		if !errors.As(cerr, &lerr) {
			lerr = &rencat.LoadError{Kind: rencat.KindInvalid, Reason: cerr.Error()}
		}
		fmt.Fprintln(os.Stderr, "restriction catalog:", cerr)
	}
	ctrl.SetRestrictionCatalog(cat, lerr)
	// The demo record has no file origin; label it explicitly so the
	// «О записи» card never claims an unknown source for it.
	ctrl.SetRecordWithInfo(demoRec, ui.RecordInfo{Format: ui.FormatDemo})
	// The window title is composed by ui.WindowTitle: the app name plus
	// the record's caption — the record name for a file record, the
	// locale's demo caption for the built-in demo record.
	title := ui.WindowTitle(ctrl.Language(), demoRec, ctrl.RecordInfo())
	// startupRes carries the -file parse result to the menu construction:
	// «Файл → Выбрать запись…» switches between the records of the
	// already-parsed result, so the startup file is never read a second
	// time.
	var startupRes *seqio.Result
	if *fileFlag != "" {
		res, oerr := seqio.Open(*fileFlag)
		if oerr != nil {
			// The startup diagnostics render the app-authored wording in
			// the default English; a classified open error carries the
			// localized rendering, third-party cause text stays verbatim.
			// seqio.Open always fails with an *OpenError; the fallback
			// keeps an unexpected error printable as-is.
			var openErr *seqio.OpenError
			if errors.As(oerr, &openErr) {
				fmt.Fprintln(os.Stderr, "file open error:", openErr.Text(seqio.LangEnglish))
			} else {
				fmt.Fprintln(os.Stderr, "file open error:", oerr)
			}
			os.Exit(1)
		}
		// The warnings render in the default English too: the typed
		// bilingual warnings carry the origin data (record warnings in
		// record order, then the file-level ones — the same order as the
		// legacy Warnings list); results without typed data fall back to
		// the verbatim legacy strings, mirroring the UI's warningTexts.
		startupWarnings := make([]string, 0, len(res.Warnings))
		for _, recordWarnings := range res.RecordWarningsTyped {
			for _, warning := range recordWarnings {
				startupWarnings = append(startupWarnings, warning.Text(seqio.LangEnglish))
			}
		}
		for _, warning := range res.FileWarningsTyped {
			startupWarnings = append(startupWarnings, warning.Text(seqio.LangEnglish))
		}
		if len(startupWarnings) == 0 {
			startupWarnings = res.Warnings
		}
		for _, warning := range startupWarnings {
			fmt.Fprintln(os.Stderr, "warning:", warning)
		}
		if len(res.Records) > 1 {
			fmt.Fprintf(os.Stderr,
				"the file contains %d records; the first one is loaded at startup (the other records are available through the File → Select record… menu)\n",
				len(res.Records))
		}
		ctrl.SetRecordWithInfo(&res.Records[0], ui.NewRecordInfo(res, 0))
		title = ui.WindowTitle(ctrl.Language(), &res.Records[0], ctrl.RecordInfo())
		// A successful -file open is a committed open: record it in the
		// recent list like the menu path does.
		recents.Add(*fileFlag)
		startupRes = res
	}
	if *modeFlag == "line" {
		ctrl.SetMode(ui.ModeLine)
	} else if *modeFlag != "ring" {
		fmt.Fprintln(os.Stderr, "unknown -mode:", *modeFlag)
		os.Exit(2)
	}
	if *selectFlag != "" {
		if _, ok := ctrl.FeatureByID(*selectFlag); !ok {
			fmt.Fprintln(os.Stderr, "unknown -select:", *selectFlag)
			os.Exit(2)
		}
		ctrl.Select(*selectFlag)
	}
	w := a.NewWindow(title)
	// The content parents its modal dialogs to this window — the «О
	// программе» credit dialog (ui/about.go) opens over it when the
	// final settings tab activates.
	ctrl.SetWindow(w)
	w.SetContent(ui.NewContent(ctrl, faces))
	// With a successful -file open the menu is installed with the same
	// parse result, so «Файл → Выбрать запись…» switches between the
	// records of the startup file without reading or parsing it again.
	menu := ui.NewOpenMenu(ctrl, w, recents)
	if startupRes != nil {
		menu = ui.NewOpenMenuWithSource(ctrl, w, recents, startupRes, 0)
	}
	w.SetMainMenu(fyne.NewMainMenu(menu))
	// The window title follows the interface language: the open workflow
	// retitles the window on every commit, so this listener only
	// re-composes the title when the language changes without a commit.
	// The record itself is untouched.
	appliedLang := ctrl.Language()
	ctrl.OnChange(func() {
		if l := ctrl.Language(); l != appliedLang {
			appliedLang = l
			w.SetTitle(ui.WindowTitle(l, ctrl.Record(), ctrl.RecordInfo()))
		}
	})
	w.Resize(fyne.NewSize(1280, 800))
	w.ShowAndRun()
}
