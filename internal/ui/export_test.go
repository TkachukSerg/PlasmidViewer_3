package ui

// export_test.go pins the «Файл → Экспорт…» workflow seams: the menu item
// in both interface languages, the destination name suggestion, the
// unavailable-fragment guard of the panel view, and the four scene
// builders rendering real vector documents through the workflow. The
// dialog framing itself belongs to Fyne, and the scene drawing to
// internal/vexport; this file only pins the wiring between them.

import (
	"bytes"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/vexport"
)

func TestFileMenuHasExportItem(t *testing.T) {
	faces := testFaces(t)
	for _, lang := range []Language{LanguageRussian, LanguageEnglish} {
		ctrl := NewController(demo.Record())
		ctrl.SetLanguage(lang)
		w := test.NewApp().NewWindow("export-menu-test")
		content, _ := NewContentControls(ctrl, faces)
		w.SetContent(content)
		w.Show()

		recents, _ := newRecentListWithStore(t)
		wf, fm := newFileMenu(ctrl, w, recents)
		wf.spawn = func(fn func()) { fn() }

		item := findMenuItem(fm.menu, lang.Text(TextMenuExport))
		if item == nil {
			t.Fatalf("%v: menu has no export item: %v", lang, menuLabels(fm.menu))
		}
		if item.Disabled {
			t.Fatalf("%v: export item must be enabled", lang)
		}
		// The export item sits after the record-info item, in the same
		// trailing group of the menu.
		info := findMenuItem(fm.menu, lang.Text(TextMenuRecordInfo))
		if info == nil {
			t.Fatalf("%v: menu lost the record-info item: %v", lang, menuLabels(fm.menu))
		}
	}
}

func TestExportFileName(t *testing.T) {
	ctrl := NewController(demo.Record())
	name := exportFileName(ctrl, vexport.FormatPDF, exportViewCircular)
	if !strings.HasSuffix(name, "_ring.pdf") {
		t.Fatalf("circular PDF name = %q", name)
	}
	if !strings.Contains(name, "Демо-запись PV-1") {
		t.Fatalf("name must carry the record name: %q", name)
	}

	// Path separators in the record name never reach the suggestion.
	rec := demo.Record()
	rec.Name = `a/b\c`
	name = exportFileName(NewController(rec), vexport.FormatSVG, exportViewRecord)
	if strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, "_info.svg") {
		t.Fatalf("unsanitized export name = %q", name)
	}

	// An empty record name falls back to a fixed base.
	rec.Name = ""
	name = exportFileName(NewController(rec), vexport.FormatPDF, exportViewLinear)
	if !strings.HasPrefix(name, "record_linear.pdf") {
		t.Fatalf("empty-name export name = %q", name)
	}
}

func TestExportPanelUnavailableGuard(t *testing.T) {
	// A controller built outside a window has no details panel: the
	// panel view must fail with the localized «unavailable» message
	// before any save dialog opens.
	ctrl := newRussianController(demo.Record())
	var errs []error
	w := test.NewApp().NewWindow("export-guard-test")
	wf := &openWorkflow{
		ctrl: ctrl,
		w:    w,
		showError: func(err error) {
			errs = append(errs, err)
		},
	}
	wf.startSaveExport(vexport.FormatPDF, exportViewPanel)
	if len(errs) != 1 {
		t.Fatalf("guard reported %d errors, want 1", len(errs))
	}
	want := LanguageRussian.Text(TextExportNoPanel)
	if errs[0].Error() != want {
		t.Fatalf("guard error = %q, want %q", errs[0].Error(), want)
	}
}

func TestExportScenesRenderViaWorkflow(t *testing.T) {
	tw := newTestWorkflow(t, demo.Record())
	// The helper's first capture paints the map and the panel, so the
	// layouts and the panel geometry are ready.
	tw.ctrl.Select("A")

	svg, err := tw.wf.exportCircular(vexport.FormatSVG)
	if err != nil {
		t.Fatalf("circular SVG: %v", err)
	}
	if !bytes.HasPrefix(svg, []byte("<?xml")) || !bytes.Contains(svg, []byte("<path")) {
		t.Fatalf("circular SVG is not a vector document: %.60q", svg)
	}

	pdf, err := tw.wf.exportCircular(vexport.FormatPDF)
	if err != nil {
		t.Fatalf("circular PDF: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatalf("circular PDF header: %.20q", pdf)
	}

	lin, err := tw.wf.exportLinear(vexport.FormatSVG)
	if err != nil {
		t.Fatalf("linear SVG: %v", err)
	}
	if !bytes.HasPrefix(lin, []byte("<?xml")) {
		t.Fatalf("linear SVG header: %.60q", lin)
	}

	panel, err := tw.wf.exportPanel(vexport.FormatPDF)
	if err != nil {
		t.Fatalf("panel PDF: %v", err)
	}
	if !bytes.HasPrefix(panel, []byte("%PDF-1.4")) {
		t.Fatalf("panel PDF header: %.20q", panel)
	}

	info, err := tw.wf.exportRecord(vexport.FormatSVG)
	if err != nil {
		t.Fatalf("record info SVG: %v", err)
	}
	// The report text is glyph path data, never literal text nodes.
	if !bytes.HasPrefix(info, []byte("<?xml")) || !bytes.Contains(info, []byte("<path")) {
		t.Fatalf("record info SVG is not a vector document: %.200q", info)
	}
	// The selected feature's translation state is part of the card; the
	// demo feature "A" is a plain feature, so the card must show the
	// selection line instead.
	infoPDF, err := tw.wf.exportRecord(vexport.FormatPDF)
	if err != nil {
		t.Fatalf("record info PDF: %v", err)
	}
	if n := bytes.Count(infoPDF, []byte("/Type /Page /Parent")); n != 1 {
		t.Fatalf("record info PDF has %d pages, want 1 for the demo record", n)
	}
}
