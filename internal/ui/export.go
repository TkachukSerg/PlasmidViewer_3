package ui

// export.go — the «Файл → Экспорт…» workflow: the PDF and SVG vector
// exports of the four user-selectable views (the full circular map, the
// full linear map, the current details-panel fragment and the localized
// record-info report without a map). The scenes live in internal/vexport
// and draw the very mapgeom layouts, panel geometry and record-info
// content the on-screen surfaces paint, through the shared vdraw vector
// canvases: valid vector primitives and glyph outlines only, no rasters,
// no external font or image resources. The workflow never changes the
// controller's view state — it reads the current state and writes a file.

import (
	"errors"
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/vdraw"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/vexport"
)

// exportView selects what the export draws, in dialog order.
type exportView int

const (
	// exportViewCircular is the full circular map of the record.
	exportViewCircular exportView = iota
	// exportViewLinear is the full linear map of the whole record.
	exportViewLinear
	// exportViewPanel is the details-panel fragment currently on screen.
	exportViewPanel
	// exportViewRecord is the detailed localized record info, without a map.
	exportViewRecord
)

// exportViews are the four selectable views in dialog order; the labels
// are localized in exportViewOptions.
var exportViews = [4]exportView{exportViewCircular, exportViewLinear, exportViewPanel, exportViewRecord}

// exportViewTags are the filename tags of the four views.
var exportViewTags = [4]string{"ring", "linear", "panel", "info"}

// exportViewOptions returns the localized view labels in dialog order.
func exportViewOptions(l Language) []string {
	t := l.Text
	return []string{
		t(TextExportViewCircular),
		t(TextExportViewLinear),
		t(TextExportViewPanel),
		t(TextExportViewRecord),
	}
}

// runExport is the «Файл → Экспорт…» action: it asks for the format and
// the view, then for the destination file, and writes the vector document.
// The two dialogs are framed in the interface language; a dismiss or a
// failed write only reports — nothing of the viewer's state changes.
func (wf *openWorkflow) runExport() {
	l := wf.ctrl.Language()
	format := widget.NewRadioGroup([]string{"PDF", "SVG"}, nil)
	format.Horizontal = true
	format.Selected = "PDF"
	views := exportViewOptions(l)
	view := widget.NewRadioGroup(views, nil)
	view.Selected = views[exportViewCircular]
	content := container.NewVBox(
		widget.NewLabel(l.Text(TextExportFormat)), format,
		widget.NewLabel(l.Text(TextExportView)), view,
	)
	dlg := dialog.NewCustomConfirm(l.Text(TextExportTitle),
		l.Text(TextFileDialogSaveConfirm), l.Text(TextFileDialogCancel),
		content, func(ok bool) {
			if !ok {
				return
			}
			f := vexport.FormatPDF
			if format.Selected == "SVG" {
				f = vexport.FormatSVG
			}
			v := exportViewCircular
			for i, option := range view.Options {
				if view.Selected == option {
					v = exportViews[i]
					break
				}
			}
			wf.startSaveExport(f, v)
		}, wf.w)
	dlg.Show()
}

// startSaveExport opens the save-file dialog for the chosen format and
// view. The panel fragment is checked before the dialog opens: a panel
// that never painted a usable layout cannot be exported, and asking for a
// destination first would make the failure look like a write error.
func (wf *openWorkflow) startSaveExport(f vexport.Format, v exportView) {
	l := wf.ctrl.Language()
	if v == exportViewPanel {
		p := wf.ctrl.DetailsPanel()
		if p == nil || len(p.PaintState().Rows) == 0 {
			wf.showError(errors.New(l.Text(TextExportNoPanel)))
			return
		}
	}
	dlg := dialog.NewFileSave(func(uri fyne.URIWriteCloser, err error) {
		if uri == nil {
			// A nil URI with no error is the dismiss button: nothing to do.
			if err != nil {
				wf.showError(err)
			}
			return
		}
		wf.writeExport(uri, f, v)
	}, wf.w)
	dlg.SetFileName(exportFileName(wf.ctrl, f, v))
	dlg.SetFilter(storage.NewExtensionFileFilter([]string{strings.TrimPrefix(f.Extension(), ".")}))
	dlg.SetTitleText(l.Text(TextFileDialogSave))
	dlg.SetConfirmText(l.Text(TextFileDialogSaveConfirm))
	dlg.SetDismissText(l.Text(TextFileDialogCancel))
	dlg.Show()
}

// writeExport renders the scene and writes the document to uri. The
// drawing is synchronous: the vector scenes are pure geometry and glyph
// outlines over the already-cached layouts, far too fast for a worker,
// and the file dialog's callback already runs on the UI thread.
func (wf *openWorkflow) writeExport(uri fyne.URIWriteCloser, f vexport.Format, v exportView) {
	var data []byte
	var err error
	switch v {
	case exportViewCircular:
		data, err = wf.exportCircular(f)
	case exportViewLinear:
		data, err = wf.exportLinear(f)
	case exportViewPanel:
		data, err = wf.exportPanel(f)
	case exportViewRecord:
		data, err = wf.exportRecord(f)
	}
	if err != nil {
		uri.Close()
		wf.showError(err)
		return
	}
	if _, werr := uri.Write(data); werr != nil {
		uri.Close()
		wf.showError(werr)
		return
	}
	if cerr := uri.Close(); cerr != nil {
		wf.showError(cerr)
	}
}

// exportFileName suggests a destination name for the export: the record
// name with path separators replaced, the view tag and the format
// extension.
func exportFileName(ctrl *Controller, f vexport.Format, v exportView) string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, ctrl.Record().Name)
	if name == "" {
		name = "record"
	}
	return fmt.Sprintf("%s_%s%s", name, exportViewTags[v], f.Extension())
}

// exportCircular renders the full circular map: the very cached layout
// the screen shows (including the current display rotation), on a canvas
// of the map widget's logical size.
func (wf *openWorkflow) exportCircular(f vexport.Format) ([]byte, error) {
	mw := wf.ctrl.MapWidget()
	if mw == nil {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	sz := mw.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	labelSize, err := wf.exportLabelSize()
	if err != nil {
		return nil, err
	}
	cv := newExportCanvas(f, float64(sz.Width), float64(sz.Height))
	vexport.DrawCircular(cv.(vdraw.RingCanvas), mw.circLayout(), labelSize)
	return exportCanvasBytes(cv, f)
}

// exportLinear renders the full linear map: the whole record (the current
// linear window is deliberately not carried over — the view is «полная
// линейная карта»), on the map widget's size and with every other piece
// of the screen state (rotation-independent, selection, highlights,
// details marker, layers) as displayed.
func (wf *openWorkflow) exportLinear(f vexport.Format) ([]byte, error) {
	mw := wf.ctrl.MapWidget()
	if mw == nil {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	sz := mw.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	labelSize, err := wf.exportLabelSize()
	if err != nil {
		return nil, err
	}
	rec := wf.ctrl.Record()
	lay := mapgeom.LayoutLinear(rec, wf.ctrl.Selected(),
		mapgeom.FullView(rec.Length()), mw.options())
	cv := newExportCanvas(f, float64(sz.Width), float64(sz.Height))
	vexport.DrawLinear(cv.(vdraw.RingCanvas), lay, labelSize)
	return exportCanvasBytes(cv, f)
}

// exportPanel renders the details-panel fragment currently on screen: the
// panel's own painted rows and metrics at scale 1 (see DetailsPanel.
// PaintState), on a canvas of the panel's logical size.
func (wf *openWorkflow) exportPanel(f vexport.Format) ([]byte, error) {
	p := wf.ctrl.DetailsPanel()
	if p == nil {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportNoPanel))
	}
	st := p.PaintState()
	if len(st.Rows) == 0 {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportNoPanel))
	}
	faces := wf.ctrl.Faces()
	if faces == nil {
		return nil, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	mono := float64(faces.MonoSize())
	pct := float64(wf.ctrl.SeqScalePct())
	rec := wf.ctrl.Record()
	var intervals []dnadata.Interval
	if st.SelectedFeature != nil {
		intervals = st.SelectedFeature.Intervals
	}
	scene := vexport.PanelScene{
		Width: st.Width, Height: st.Height,
		Header:   st.Header,
		Rows:     st.Rows,
		HeaderPx: panelHeaderPx, BandLabelPx: panelBandLabelPx,
		CoordPx: mono, RulerPx: rulerFontPx,
		GlyphPx: mono * pct / 100, ProtPx: st.ProtPx,
		PairH: st.PairH, BandH: st.BandH,
		ColW: st.ColW, Gutter: st.Gutter, RowW: st.RowW, LineH: st.LineH,
		HeaderH: st.HeaderH, RulerStep: st.RulerStep,
		StripH: st.StripH, StripTermTop: st.StripTermTop,
		Compact: st.Compact, ShowCoords: st.ShowCoords, ShowComp: st.ShowComp,
		Length:            st.Length,
		Seq:               rec.Sequence,
		Comp:              wf.ctrl.Complement(),
		Selected:          st.Selected,
		SelectedHidden:    st.SelectedHidden,
		SelectedIntervals: intervals,
		Highlights:        st.Highlights,
		Pad:               panelPad,
		MarkerW:           panelMarkerW,
		RulerTickH:        rulerTickH,
		Palette:           panelExportPalette(),
	}
	if st.Strip != nil {
		scene.Strip = &vexport.PanelStrip{
			Track:       st.Strip.track,
			Direction:   st.Strip.feat.Direction,
			Translation: st.Strip.feat.Translation,
			Reason:      st.StripReason,
		}
		scene.StripFallbackBlock = st.StripFallbackBlock
	}
	cv := newExportCanvas(f, st.Width, st.Height)
	vexport.DrawPanel(cv.(vdraw.PanelCanvas), scene)
	return exportCanvasBytes(cv, f)
}

// exportRecord renders the detailed record-info report: the record-info
// card's own localized lines (recordInfoText) plus the selected CDS's
// imported translation block, wrapped and flowed over the report pages —
// without any map.
func (wf *openWorkflow) exportRecord(f vexport.Format) ([]byte, error) {
	ctrl := wf.ctrl
	report := vexport.Report{
		Title:  ctrl.Language().Text(TextRecordInfoTitle),
		FontPx: 10, TitlePx: 15,
	}
	text := strings.TrimRight(recordInfoText(ctrl), "\n")
	for _, s := range strings.Split(text, "\n") {
		report.Lines = append(report.Lines, vexport.ReportLine{Text: s})
	}
	// The imported-translation block follows the card's own order: the
	// whole block is monospaced on the card when the text is drawable,
	// and proportional when the qualifier is absent.
	if st := translationCard(ctrl); st.shown {
		for _, s := range strings.Split(st.block, "\n") {
			report.Lines = append(report.Lines, vexport.ReportLine{Text: s, Mono: !st.absent})
		}
	}
	switch {
	case f == vexport.FormatSVG:
		// One standalone page sized to the flowed report.
		h := vexport.ReportHeight(report, vdraw.NewSVG(0, 0))
		cv := vdraw.NewSVG(vexport.ReportPageWidth, h)
		vexport.DrawRecordInfo(cv, report)
		return cv.Bytes(), nil
	default:
		// The PDF canvas paginates: the report flows across A4 pages; the
		// first page is already open.
		cv := vdraw.NewPDF(vexport.ReportPageWidth, vexport.ReportPageHeight)
		vexport.DrawRecordInfo(cv, report)
		return cv.Bytes(), nil
	}
}

// exportLabelSize returns the logical label font size the layouts were
// measured with, so the exported labels keep the screen's metrics.
func (wf *openWorkflow) exportLabelSize() (float64, error) {
	faces := wf.ctrl.Faces()
	if faces == nil {
		return 0, errors.New(wf.ctrl.Language().Text(TextExportFailed))
	}
	return float64(faces.LabelSize()), nil
}

// newExportCanvas builds the vector canvas of the format: the SVG document
// is one page sized to the scene; the PDF starts with its first page
// already open (NewPDF adds it), and the report scene flows over more
// pages through vdraw.PageFlow.
func newExportCanvas(f vexport.Format, w, h float64) vdraw.Canvas {
	if f == vexport.FormatSVG {
		return vdraw.NewSVG(w, h)
	}
	return vdraw.NewPDF(w, h)
}

// exportCanvasBytes serializes the canvas in the format it was built for.
func exportCanvasBytes(cv vdraw.Canvas, f vexport.Format) ([]byte, error) {
	switch c := cv.(type) {
	case *vdraw.SVG:
		if f != vexport.FormatSVG {
			return nil, fmt.Errorf("vexport: SVG canvas for %v", f)
		}
		return c.Bytes(), nil
	case *vdraw.PDF:
		if f != vexport.FormatPDF {
			return nil, fmt.Errorf("vexport: PDF canvas for %v", f)
		}
		return c.Bytes(), nil
	}
	return nil, fmt.Errorf("vexport: unknown canvas %T", cv)
}

// panelExportPalette is the details panel's on-screen palette for the
// export scene: the panel renderer's own constants (detailspanel.go),
// including the 246-gray panel background generate fills with.
func panelExportPalette() vexport.PanelPalette {
	return vexport.PanelPalette{
		Background:      color.RGBA{R: 246, G: 246, B: 246, A: 255},
		Text:            panelText,
		Coord:           panelCoord,
		Tint:            panelTint,
		Select:          panelSelect,
		Marker:          panelMarker,
		Header:          panelHeader,
		Cont:            panelCont,
		SearchTint:      panelSearchTint,
		SearchStroke:    panelSearchStroke,
		SearchCurTint:   panelSearchCurTint,
		SearchCurStroke: panelSearchCurStroke,
	}
}
