package vexport

// export_test.go pins the vector export scenes: every scene serializes in
// both formats, the documents carry only vector primitives and glyph
// outlines (no rasters, no fonts, no XObjects), the record report flows
// across PDF pages, and Cyrillic content survives the round trip.

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/vdraw"
)

func testFaces(t *testing.T) *maprender.Faces {
	t.Helper()
	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		t.Fatalf("NewFaces: %v", err)
	}
	return faces
}

func testCircular(t *testing.T) *mapgeom.CircularLayout {
	t.Helper()
	faces := testFaces(t)
	rec := demo.Record()
	return mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: 800, Height: 800, Measure: faces.Measurer(),
	})
}

func testLinear(t *testing.T) *mapgeom.LinearLayout {
	t.Helper()
	faces := testFaces(t)
	rec := demo.Record()
	return mapgeom.LayoutLinear(rec, "", mapgeom.FullView(rec.Length()), mapgeom.Options{
		Width: 1000, Height: 400, Measure: faces.Measurer(),
	})
}

// assertVectorOnly checks the document carries no raster or external
// resource: SVG never embeds images or data URIs, PDF never references
// fonts, images or XObjects — every glyph is path data.
func assertVectorOnly(t *testing.T, f Format, doc []byte) {
	t.Helper()
	if len(doc) == 0 {
		t.Fatalf("%v: empty document", f)
	}
	switch f {
	case FormatSVG:
		if !bytes.HasPrefix(doc, []byte("<?xml")) {
			t.Errorf("SVG document does not start with the XML declaration: %.60q", doc)
		}
		if !bytes.HasSuffix(doc, []byte("</svg>\n")) {
			t.Errorf("SVG document does not end with </svg>")
		}
		for _, bad := range []string{"<image", "data:", "base64", "<script"} {
			if bytes.Contains(doc, []byte(bad)) {
				t.Errorf("SVG document contains %q", bad)
			}
		}
		if !bytes.Contains(doc, []byte("<path")) {
			t.Errorf("SVG document contains no path data")
		}
	case FormatPDF:
		if !bytes.HasPrefix(doc, []byte("%PDF-1.4")) {
			t.Errorf("PDF document does not start with the version header: %.20q", doc)
		}
		if !bytes.Contains(doc, []byte("%%EOF")) {
			t.Errorf("PDF document has no EOF marker")
		}
		for _, bad := range []string{"/Image", "/XObject", "/Font", "base64"} {
			if bytes.Contains(doc, []byte(bad)) {
				t.Errorf("PDF document contains %q", bad)
			}
		}
	}
}

func TestDrawCircularSVG(t *testing.T) {
	lay := testCircular(t)
	cv := vdraw.NewSVG(lay.Width, lay.Height)
	DrawCircular(cv, lay, 12)
	doc := cv.Bytes()
	assertVectorOnly(t, FormatSVG, doc)
	if !bytes.Contains(doc, []byte("<path")) {
		t.Fatal("circular SVG has no paths")
	}
}

func TestDrawCircularPDF(t *testing.T) {
	lay := testCircular(t)
	cv := vdraw.NewPDF(lay.Width, lay.Height)
	DrawCircular(cv, lay, 12)
	doc := cv.Bytes()
	assertVectorOnly(t, FormatPDF, doc)
	// One page only: the map scene never flows.
	if n := bytes.Count(doc, []byte("/Type /Page /Parent")); n != 1 {
		t.Fatalf("circular PDF has %d pages, want 1", n)
	}
}

func TestDrawLinearBothFormats(t *testing.T) {
	lay := testLinear(t)
	svg := vdraw.NewSVG(lay.Width, lay.Height)
	DrawLinear(svg, lay, 12)
	assertVectorOnly(t, FormatSVG, svg.Bytes())

	pdf := vdraw.NewPDF(lay.Width, lay.Height)
	DrawLinear(pdf, lay, 12)
	assertVectorOnly(t, FormatPDF, pdf.Bytes())
}

func TestDrawPanelBothFormats(t *testing.T) {
	faces := testFaces(t)
	rec := demo.Record()
	rows := []mapgeom.DetailBandRow{{Start: 0, End: 60, Y: 20}}
	mapgeom.LayoutDetailBands(rec, rows, mapgeom.DetailBandsOptions{
		Gutter: 60, ColW: 6, BandLaneH: 10,
	})
	rows[0].Y = 20
	mapgeom.LayoutDetailBands(rec, rows, mapgeom.DetailBandsOptions{
		Gutter: 60, ColW: 6, BandLaneH: 10,
	})
	scene := PanelScene{
		Width: 600, Height: 120,
		Header:   "Участок demo",
		Rows:     rows,
		HeaderPx: 11, BandLabelPx: 8,
		CoordPx: float64(faces.MonoSize()), RulerPx: 9,
		GlyphPx: float64(faces.MonoSize()), ProtPx: 8,
		PairH: 60, BandH: 12,
		ColW: 6, Gutter: 60, RowW: 500, LineH: 10,
		HeaderH: 20, RulerStep: 10,
		StripH: 12, StripTermTop: 6,
		ShowCoords: true, ShowComp: true,
		Length: rec.Length(),
		Seq:    rec.Sequence,
		Comp:   dnadata.Complement(rec.Sequence),
		Pad:    8, MarkerW: 20, RulerTickH: 3,
		Palette: PanelPalette{
			Background: color.RGBA{R: 246, G: 246, B: 246, A: 255},
			Text:       color.RGBA{R: 40, G: 40, B: 40, A: 255},
		},
	}
	svg := vdraw.NewSVG(scene.Width, scene.Height)
	DrawPanel(svg, scene)
	assertVectorOnly(t, FormatSVG, svg.Bytes())

	pdf := vdraw.NewPDF(scene.Width, scene.Height)
	DrawPanel(pdf, scene)
	assertVectorOnly(t, FormatPDF, pdf.Bytes())
}

func TestDrawRecordInfoFlowsAcrossPages(t *testing.T) {
	report := Report{
		Title:  "О записи",
		FontPx: 10, TitlePx: 15,
	}
	// Enough lines to overflow several A4 pages at 10 pt.
	for i := 0; i < 400; i++ {
		report.Lines = append(report.Lines, ReportLine{
			Text: "Строка отчёта номер " + strings.Repeat("длинное-слово ", 6) + string(rune('a'+i%26)),
		})
	}
	pdf := vdraw.NewPDF(ReportPageWidth, ReportPageHeight)
	DrawRecordInfo(pdf, report)
	doc := pdf.Bytes()
	assertVectorOnly(t, FormatPDF, doc)
	pages := bytes.Count(doc, []byte("/Type /Page /Parent"))
	if pages < 2 {
		t.Fatalf("record report flowed onto %d pages, want several", pages)
	}

	// The SVG report is one page sized to the flowed height, and the
	// height it needs is consistent with the drawing.
	h := ReportHeight(report, vdraw.NewSVG(0, 0))
	if h <= ReportPageHeight {
		t.Fatalf("report height %v does not exceed one page", h)
	}
	svg := vdraw.NewSVG(ReportPageWidth, h)
	DrawRecordInfo(svg, report)
	assertVectorOnly(t, FormatSVG, svg.Bytes())
}

func TestDrawRecordInfoCyrillicAndMono(t *testing.T) {
	report := Report{
		Title:  "О записи",
		FontPx: 10, TitlePx: 15,
		Lines: []ReportLine{
			{Text: "Имя: Демо-запись"},
			{Text: "Перевод:", Mono: true},
			{Text: "MKVLIAVAGLLSLVLLAALLAFA", Mono: true},
			{Text: ""},
		},
	}
	svg := vdraw.NewSVG(ReportPageWidth, ReportHeight(report, vdraw.NewSVG(0, 0)))
	DrawRecordInfo(svg, report)
	doc := svg.Bytes()
	assertVectorOnly(t, FormatSVG, doc)
	if !bytes.Contains(doc, []byte("<path")) {
		t.Fatal("Cyrillic report emitted no glyph paths")
	}
}

func TestFormatExtension(t *testing.T) {
	if FormatPDF.Extension() != ".pdf" || FormatSVG.Extension() != ".svg" {
		t.Fatalf("unexpected extensions: %s %s", FormatPDF.Extension(), FormatSVG.Extension())
	}
	if got := Formats(); len(got) != 2 {
		t.Fatalf("Formats returned %d entries", len(got))
	}
}
