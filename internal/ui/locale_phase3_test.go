package ui

// locale_phase3_test.go pins the phase-3 localized surfaces: the file
// menu and its recent-files state after a live language switch (labels
// rebuilt in place on the same menu object — no duplicated menu, entries
// and state untouched), the record-info card and its translation block,
// the record chooser and the open workflow's dialog framing, and the
// window title. The Russian side stays pinned to the legacy wording byte
// for byte, and the input data — record names, feature names, paths and
// the imported /translation text — stays verbatim in both languages.

import (
	"errors"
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

// overlayTexts collects the visible text of every label, button and radio
// option in the dialog shown over w. fyne wraps overlays in its internal
// OverlayContainer, which is not nameable outside the fyne module, but
// its public Content field carries the PopUp (or the dialog content
// directly); the reflection below reaches it (fyne pinned to v2.8.4).
// It returns nil when no dialog is over the window.
func overlayTexts(w fyne.Window) []string {
	top := w.Canvas().Overlays().Top()
	if top == nil {
		return nil
	}
	rv := reflect.ValueOf(top)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	field := rv.FieldByName("Content")
	if !field.IsValid() {
		return nil
	}
	obj, _ := field.Interface().(fyne.CanvasObject)
	if obj == nil {
		return nil
	}
	root := obj
	if popup, ok := obj.(*widget.PopUp); ok {
		root = popup.Content
	}

	var out []string
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Label:
			out = append(out, v.Text)
		case *widget.Button:
			out = append(out, v.Text)
		case *widget.RadioGroup:
			out = append(out, v.Options...)
		case *fyne.Container:
			for _, child := range v.Objects {
				walk(child)
			}
		case *container.Scroll:
			walk(v.Content)
		}
	}
	walk(root)
	return out
}

// overlayHasText reports whether the top overlay of w carries the given
// text as a whole label or button text.
func overlayHasText(w fyne.Window, want string) bool {
	for _, s := range overlayTexts(w) {
		if s == want {
			return true
		}
	}
	return false
}

// TestFileMenuLiveLanguageSwitch drives the menu itself through a live
// language switch: the Russian menu (the scenario pins Russian
// explicitly — the final phase made English the startup default) keeps
// the legacy labels, a switch to English relabels the very same menu in
// place — the menu bar keeps exactly one menu with the same object, the
// recent entry (a path, input data) stays verbatim, the recent list and
// the displayed record are untouched — and switching back restores the
// Russian labels.
func TestFileMenuLiveLanguageSwitch(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("menu-lang-test")
	content, _ := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Show()

	recents, _ := newRecentListWithStore(t)
	wf, fm := newFileMenu(ctrl, w, recents)
	// The production spawner starts a goroutine; tests run the worker
	// inline so handleDialogResult stays synchronous (fyne.Do is a direct
	// call under the test driver).
	wf.spawn = func(fn func()) { fn() }
	mainMenu := fyne.NewMainMenu(fm.menu)
	w.SetMainMenu(mainMenu)

	// Commit one open so the menu carries a real recent entry.
	wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/single.fasta"), nil)

	// The scenario pins Russian explicitly: the legacy labels.
	if fm.menu.Label != "Файл" {
		t.Fatalf("menu label = %q, want the legacy Russian one", fm.menu.Label)
	}
	for _, want := range []string{"Открыть…", "Очистить список", "О записи…", "single.fasta"} {
		if findMenuItem(fm.menu, want) == nil {
			t.Fatalf("menu lacks %q: %v", want, menuLabels(fm.menu))
		}
	}
	beforeEntries := recents.Entries()
	beforeRecord := ctrl.Record()

	// A live switch relabels the same menu in place.
	ctrl.SetLanguage(LanguageEnglish)
	if fm.menu.Label != "File" {
		t.Errorf("menu label after the switch = %q, want %q", fm.menu.Label, "File")
	}
	for _, want := range []string{"Open…", "Clear list", "Record info…", "single.fasta"} {
		if findMenuItem(fm.menu, want) == nil {
			t.Errorf("menu lacks %q after the switch: %v", want, menuLabels(fm.menu))
		}
	}
	for _, gone := range []string{"Открыть…", "Очистить список", "О записи…"} {
		if findMenuItem(fm.menu, gone) != nil {
			t.Errorf("the legacy label %q must be gone after the switch", gone)
		}
	}

	// No duplicated menu: the window keeps exactly the same menu bar and
	// the same menu object.
	if w.MainMenu() != mainMenu {
		t.Fatal("the language switch must not install a second menu bar")
	}
	if len(mainMenu.Items) != 1 || mainMenu.Items[0] != fm.menu {
		t.Fatal("the window must keep the very same menu object")
	}
	// The recent list and the displayed record are untouched.
	if got := recents.Entries(); len(got) != len(beforeEntries) {
		t.Errorf("recent entries = %v, want the committed list %v", got, beforeEntries)
	} else {
		for i := range got {
			if got[i] != beforeEntries[i] {
				t.Errorf("recent entry %d = %q, want the verbatim path %q", i, got[i], beforeEntries[i])
			}
		}
	}
	if ctrl.Record() != beforeRecord {
		t.Error("the language switch must not touch the displayed record")
	}

	// Switching back restores the Russian labels in place, same object.
	ctrl.SetLanguage(LanguageRussian)
	if fm.menu.Label != "Файл" {
		t.Errorf("menu label after switching back = %q, want the legacy Russian one", fm.menu.Label)
	}
	for _, want := range []string{"Открыть…", "Очистить список", "О записи…"} {
		if findMenuItem(fm.menu, want) == nil {
			t.Errorf("menu lacks %q after switching back: %v", want, menuLabels(fm.menu))
		}
	}
	if w.MainMenu() != mainMenu || mainMenu.Items[0] != fm.menu {
		t.Fatal("switching back must keep the same menu bar and menu object")
	}
}

// TestRecordCardLiveLanguageSwitch checks the record-info card through a
// live switch: the Russian card keeps the legacy wording with the record
// and feature names verbatim, the English card relabels every heading and
// status while keeping the same names verbatim, and switching back
// restores the Russian text byte for byte.
func TestRecordCardLiveLanguageSwitch(t *testing.T) {
	ctrl := demoController(t)

	ruText := recordInfoText(ctrl)
	for _, want := range []string{
		"Имя: Демо-запись PV-1",
		"Длина: 5000 bp",
		"Исходная топология: кольцевая",
		"Формат: встроенная демо-запись",
		"Аннотаций: 7",
		"Выбранный участок: нет",
	} {
		if !strings.Contains(ruText, want) {
			t.Errorf("Russian card lacks %q:\n%s", want, ruText)
		}
	}
	ctrl.Select("E") // forward join {4600,5000}+{0,300} across the ring origin
	ruSelected := recordInfoText(ctrl)
	for _, want := range []string{
		"Выбранный участок: Участок E",
		"Тип: не указан в источнике",
		"Направление: прямая цепь",
		"Интервалы (составной, 2 части в порядке файла): 4601–5000, 1–300",
	} {
		if !strings.Contains(ruSelected, want) {
			t.Errorf("Russian selected card lacks %q:\n%s", want, ruSelected)
		}
	}

	// The English card relabels the headings; the names stay verbatim.
	ctrl.SetLanguage(LanguageEnglish)
	enText := recordInfoText(ctrl)
	for _, want := range []string{
		"Name: Демо-запись PV-1", // the record name is input data
		"Length: 5000 bp",
		"Original topology: circular",
		"Format: built-in demo record",
		"Annotations: 7",
		"Selected feature: Участок E",
		"Type: not specified in the source",
		"Direction: forward strand",
		"Intervals (compound, 2 parts in file order): 4601–5000, 1–300",
	} {
		if !strings.Contains(enText, want) {
			t.Errorf("English card lacks %q:\n%s", want, enText)
		}
	}
	for _, gone := range []string{"Имя:", "Длина:", "Направление:", "Интервалы"} {
		if strings.Contains(enText, gone) {
			t.Errorf("the English card must not carry the legacy line %q:\n%s", gone, enText)
		}
	}

	// A single-part feature and the unknown strand, in English.
	ctrl.Select("G")
	enSingle := recordInfoText(ctrl)
	if !strings.Contains(enSingle, "Intervals: 3951–4500") ||
		!strings.Contains(enSingle, "Direction: direction not specified") {
		t.Errorf("English single-interval card wrong:\n%s", enSingle)
	}

	// Switching back restores the Russian text byte for byte.
	ctrl.Select("E")
	ctrl.SetLanguage(LanguageRussian)
	if got := recordInfoText(ctrl); got != ruSelected {
		t.Errorf("the Russian card changed after switching back:\n%s\nwant:\n%s", got, ruSelected)
	}
}

// TestRecordCardPartialBoundsEnglish checks the partial-boundary line in
// English on the real fixtures: the GenBank markers «5′ <» and «3′ >» are
// notation and stay verbatim; only the heading and the conjunction are
// translated.
func TestRecordCardPartialBoundsEnglish(t *testing.T) {
	res, err := seqio.Open("../seqio/testdata/partial_single.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	// P1 is <42 (5′ partial only), P2 is 150> (3′ partial only); the
	// source feature comes first, so their IDs are 2 and 3.
	rec0 := &res.Records[0]
	ctrl := NewController(rec0)
	ctrl.SetRecordWithInfo(rec0, NewRecordInfo(res, 0))
	ctrl.SetLanguage(LanguageEnglish)

	ctrl.Select("2") // Участок P1
	if text := recordInfoText(ctrl); !strings.Contains(text, "Partial bounds: 5′ <\n") ||
		strings.Contains(text, "3′ >") {
		t.Errorf("P1 English partial line wrong:\n%s", text)
	}
	ctrl.Select("3") // Участок P2
	if text := recordInfoText(ctrl); !strings.Contains(text, "Partial bounds: 3′ >\n") {
		t.Errorf("P2 English partial line wrong:\n%s", text)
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
	mctrl := NewController(mrec)
	mctrl.SetRecordWithInfo(mrec, NewRecordInfo(mres, 0))
	mctrl.SetLanguage(LanguageEnglish)
	mctrl.Select(both)
	if text := recordInfoText(mctrl); !strings.Contains(text, "Partial bounds: 5′ < and 3′ >") {
		t.Errorf("both-partial English line wrong:\n%s", text)
	}
}

// TestRecordInfoDialogChromeEnglish checks the dialog chrome in both
// languages and that the dialog fits the 800×600 acceptance window: the
// title and the dismiss button follow the interface language, while the
// card content keeps the record data verbatim.
func TestRecordInfoDialogChromeEnglish(t *testing.T) {
	ctrl := demoController(t)
	w := test.NewApp().NewWindow("dialog-chrome-test")
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	dlg := NewRecordInfoDialog(ctrl, w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("Russian dialog min size %v overflows the 800×600 window", size)
	}
	dlg.Show()
	if !overlayHasText(w, "О записи") || !overlayHasText(w, "Закрыть") {
		t.Errorf("Russian dialog lacks the legacy title/dismiss: %v", overlayTexts(w))
	}
	dlg.Hide()

	ctrl.SetLanguage(LanguageEnglish)
	dlg = NewRecordInfoDialog(ctrl, w)
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("English dialog min size %v overflows the 800×600 window", size)
	}
	dlg.Show()
	texts := overlayTexts(w)
	if !overlayHasText(w, "Record info") || !overlayHasText(w, "Close") {
		t.Errorf("English dialog lacks the title/dismiss: %v", texts)
	}
	found := false
	for _, s := range texts {
		if strings.Contains(s, "Name: Демо-запись PV-1") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("the English dialog must keep the record name verbatim: %v", texts)
	}
	dlg.Hide()
}

// TestTranslationCardEnglish checks the translation block of the
// «О записи» card in English: the file-origin caption and the copy button
// are translated, the mapper's fallback reason follows the language, and
// the imported qualifier text stays verbatim. The absent-qualifier status
// is localized too and carries no copy action.
func TestTranslationCardEnglish(t *testing.T) {
	ctrl := mockTranslationController(t)
	ctrl.SetLanguage(LanguageEnglish)

	// Feature «1»: a forward CDS whose text cannot be tied to the
	// coordinates, so the block carries the mapper's fallback reason.
	ctrl.Select("1")
	card, clip := newTestCard(ctrl)
	trans, ok := cardTranslationLabel(card)
	if !ok {
		t.Fatalf("card lacks the translation label:\n%s", cardContentText(card))
	}
	f, _ := ctrl.FeatureByID("1")
	track := mapgeom.ProteinTrackLayout(f)
	wantFallback := proteinFallbackText(LanguageEnglish, track.Fallback, track.TextLen, track.Slots)
	want := "Translation (imported from file, qualifier /translation):\n" +
		wantFallback + "\n" +
		"pv-mock-text"
	if trans.Text != want {
		t.Errorf("English translation block = %q, want %q", trans.Text, want)
	}
	button, ok := cardCopyButton(card)
	if !ok {
		t.Fatal("the card must carry the copy button for imported text")
	}
	if button.Text != "Copy translation" {
		t.Errorf("copy button = %q, want %q", button.Text, "Copy translation")
	}
	// The copied text is the qualifier verbatim — no caption, no reason.
	button.OnTapped()
	if got := clip.Content(); got != "pv-mock-text" {
		t.Errorf("clipboard = %q, want the verbatim qualifier", got)
	}

	// A CDS without the qualifier and one with whitespace-only text show
	// the localized not-specified status and no copy action.
	for _, id := range []string{"3", "4"} {
		ctrl.Select(id)
		card, _ := newTestCard(ctrl)
		trans, ok := cardTranslationLabel(card)
		if !ok {
			t.Fatalf("selection %q: card lacks the not-specified status", id)
		}
		if trans.Text != "Translation not specified in the file" {
			t.Errorf("selection %q: status = %q", id, trans.Text)
		}
		if trans.TextStyle.Monospace {
			t.Errorf("selection %q: the status must not render as imported text", id)
		}
		if _, ok := cardCopyButton(card); ok {
			t.Errorf("selection %q: the card must not offer a copy action without text", id)
		}
	}
}

// TestRecordChooserEnglish checks the record chooser in English: the
// labels keep the record names verbatim and translate only the topology
// word, the dialog title and buttons are localized, and the dialog fits
// the 800×600 acceptance window.
func TestRecordChooserEnglish(t *testing.T) {
	res, err := seqio.Open("../seqio/testdata/multi.gb")
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	tw := newTestWorkflow(t, demo.Record())
	tw.w.Resize(fyne.NewSize(800, 600))
	tw.w.Show()
	tw.w.Canvas().Capture()
	tw.ctrl.SetLanguage(LanguageEnglish)

	// Duplicate names stay unique via the one-based ordinal; only the
	// topology word is translated.
	dup := []dnadata.Record{
		{Name: "pv-x", Topology: dnadata.TopologyCircular, Sequence: strings.Repeat("A", 100)},
		{Name: "pv-x", Topology: dnadata.TopologyLinear, Sequence: strings.Repeat("C", 50)},
	}
	labels := recordChooserLabels(LanguageEnglish, dup)
	if labels[0] != "1. pv-x — 100 bp, circular" || labels[1] != "2. pv-x — 50 bp, linear" {
		t.Errorf("English chooser labels = %v", labels)
	}

	// The real multi-record fixture through the real chooser dialog.
	// Dismissing the chooser fires its confirm callback with ok=false —
	// every close path finalizes the pending open — so the test records
	// the answer instead of failing on it.
	answered := false
	dlg := tw.wf.recordChooserDialog(res.Records, 0, func(idx int, ok bool) {
		answered = true
	})
	if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
		t.Fatalf("chooser min size %v overflows the 800×600 window", size)
	}
	dlg.Show()
	texts := overlayTexts(tw.w)
	if !overlayHasText(tw.w, "The file contains several records") {
		t.Errorf("chooser lacks the English title: %v", texts)
	}
	if !overlayHasText(tw.w, "Open") || !overlayHasText(tw.w, "Cancel") {
		t.Errorf("chooser lacks the English buttons: %v", texts)
	}
	// The record names are input data and stay verbatim in the options.
	for _, r := range res.Records {
		found := false
		for _, s := range texts {
			if strings.Contains(s, r.Name) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("chooser lacks the verbatim record name %q: %v", r.Name, texts)
		}
	}
	dlg.Hide()
	if !answered {
		t.Error("dismissing the chooser must finalize the pending open")
	}
	// The Russian chooser keeps the legacy wording.
	tw.ctrl.SetLanguage(LanguageRussian)
	ruLabels := recordChooserLabels(LanguageRussian, dup)
	if ruLabels[0] != "1. pv-x — 100 bp, кольцевая" || ruLabels[1] != "2. pv-x — 50 bp, линейная" {
		t.Errorf("Russian chooser labels = %v", ruLabels)
	}
}

// TestOpenFramingEnglish checks the open workflow's dialog framing in
// English: the busy wait, the zero-record error and the parse-warning
// notice are localized. Since phase 4a the warning bodies are the
// app-authored typed diagnostics, so they follow the interface language
// too while the feature names stay verbatim; a failed open still keeps
// its typed classification — the framing never turns it into a
// message-text match.
func TestOpenFramingEnglish(t *testing.T) {
	tw := demoWorkflow(t)
	tw.ctrl.SetLanguage(LanguageEnglish)

	// Busy guard: no second dialog while an open is in flight.
	tw.wf.busy.Store(true)
	tw.wf.runOpen()
	tw.wf.reopen("../seqio/testdata/single.fasta")
	if len(tw.infos) != 2 {
		t.Fatalf("busy info dialogs = %v, want two", tw.infos)
	}
	for _, info := range tw.infos {
		if info[0] != "Opening file" || info[1] != "Wait for the current file load to finish." {
			t.Errorf("busy info = %v, want the English wait notice", info)
		}
	}
	tw.wf.busy.Store(false)
	tw.infos = nil

	// A result without records: the localized framing, busy released.
	tw.wf.finishOpen(&seqio.Result{}, "")
	if len(tw.errs) != 1 || tw.errs[0].Error() != "the file contains no records" {
		t.Fatalf("zero-record error = %v, want the localized framing", tw.errs)
	}
	if tw.wf.busy.Load() {
		t.Error("a finished open must release the in-flight flag")
	}
	tw.errs = nil

	// Parse warnings: the notice title is localized, and so are the
	// app-authored warning bodies (phase 4a); the feature names and the
	// dependency name inside them stay verbatim.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/warnloc.gb"), nil)
	if len(tw.infos) != 1 {
		t.Fatalf("warning dialogs = %v, want one", tw.infos)
	}
	if tw.infos[0][0] != "Parse warnings" {
		t.Errorf("warning title = %q, want the English framing", tw.infos[0][0])
	}
	if !strings.Contains(tw.infos[0][1], "Участок W1") ||
		!strings.Contains(tw.infos[0][1], "skipped — syntax not supported by parser poly v0.31.2") {
		t.Errorf("the warning must carry the English wording around the verbatim feature name: %q", tw.infos[0][1])
	}
	if strings.Contains(tw.infos[0][1], "не поддерживается") {
		t.Errorf("the Russian warning wording must not leak into the English notice: %q", tw.infos[0][1])
	}
	if want := "PlasmidViewer — pv-warn"; tw.w.Title() != want {
		t.Errorf("window title = %q, want %q (the record name verbatim)", tw.w.Title(), want)
	}

	// A failed open keeps its typed classification in any language.
	tw.wf.handleDialogResult(openLocalFile(t, "../seqio/testdata/bad_oob.gb"), nil)
	if len(tw.errs) != 1 {
		t.Fatalf("errors = %v, want exactly one", tw.errs)
	}
	var openErr *seqio.OpenError
	if !errors.As(tw.errs[0], &openErr) {
		t.Fatalf("error = %v (%T), want a classified seqio.OpenError", tw.errs[0], tw.errs[0])
	}
	if openErr.Category != seqio.CategoryMalformed || openErr.Name != "bad_oob.gb" {
		t.Errorf("classified error = %+v, want malformed bad_oob.gb", openErr)
	}
}

// TestWindowTitleLocalization checks the window title: the demo caption
// follows the language, a file record's caption is the record name itself
// — input data, verbatim in both languages.
func TestWindowTitleLocalization(t *testing.T) {
	demoRec := demo.Record()
	demoInfo := RecordInfo{Format: FormatDemo}
	if got := WindowTitle(LanguageRussian, demoRec, demoInfo); got != "PlasmidViewer — демо-запись PV-1" {
		t.Errorf("Russian demo title = %q", got)
	}
	if got := WindowTitle(LanguageEnglish, demoRec, demoInfo); got != "PlasmidViewer — demo record PV-1" {
		t.Errorf("English demo title = %q", got)
	}
	rec := &dnadata.Record{Name: "pv-one"}
	fileInfo := RecordInfo{Format: FormatGenBank}
	for _, l := range []Language{LanguageRussian, LanguageEnglish} {
		if got := WindowTitle(l, rec, fileInfo); got != "PlasmidViewer — pv-one" {
			t.Errorf("file record title = %q, want the record name verbatim", got)
		}
	}
}
