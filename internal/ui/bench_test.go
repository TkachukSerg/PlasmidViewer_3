package ui

import (
	"fmt"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/bigfixture"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// bench100kRecord parses the acceptance fixture once for the benchmarks.
func bench100kRecord(b *testing.B) *dnadata.Record {
	b.Helper()
	res, err := seqio.Parse([]byte(bigfixture.GenBank()), seqio.FormatGenBank)
	if err != nil {
		b.Fatal(err)
	}
	return &res.Records[0]
}

// benchFaces builds the render faces for the benchmarks.
func benchFaces(b *testing.B) *maprender.Faces {
	b.Helper()
	faces, err := maprender.NewFaces(12, 13)
	if err != nil {
		b.Fatal(err)
	}
	return faces
}

// BenchmarkOpenRecord100kPaint measures the full-window cost of committing
// the 100 000 bp record and painting it once: the controller commit
// (including the whole-record complement walk) plus the first raster
// generation of map and details panel. The same cost is paid by every map
// repaint: selection, zoom, pan and resize all regenerate the whole map
// raster. It is the "open responsiveness" number to read next to the
// parse-only benchmark in internal/bigfixture; the software painter of the
// test driver is not the GPU path, so treat it as an upper bound of the
// render part.
func BenchmarkOpenRecord100kPaint(b *testing.B) {
	for _, size := range []fyne.Size{fyne.NewSize(1280, 800), fyne.NewSize(800, 600)} {
		b.Run(fmt.Sprintf("%dx%d", int(size.Width), int(size.Height)), func(b *testing.B) {
			faces := benchFaces(b)
			rec := bench100kRecord(b)
			ctrl := NewController(rec)
			w := test.NewApp().NewWindow("openbench")
			w.SetContent(NewContent(ctrl, faces))
			w.Resize(size)
			w.Show()
			w.Canvas().Capture()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ctrl.SetRecord(rec)
				w.Canvas().Capture()
			}
		})
	}
}

// BenchmarkOpenRecordDemoPaint is the same measurement on the 7-feature demo
// record: it shows that the repaint cost scales with the number of features
// (arcs), not with the record length.
func BenchmarkOpenRecordDemoPaint(b *testing.B) {
	faces := benchFaces(b)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("demobench")
	w.SetContent(NewContent(ctrl, faces))
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctrl.SetRecord(demo.Record())
		w.Canvas().Capture()
	}
}

// BenchmarkDetailsScrollStep100kPaint measures one details-panel scroll step
// on the 100 000 bp record. In the real window a panel scroll only marks the
// panel dirty: the panel regenerates its visible rows while the map keeps its
// cached raster, so the panel is measured in its own window here. The software
// painter of the test driver is not the GPU path, so treat the number as an
// upper bound of the render part. The scroll direction alternates to keep the
// position inside the record.
func BenchmarkDetailsScrollStep100kPaint(b *testing.B) {
	faces := benchFaces(b)
	rec := bench100kRecord(b)
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("scrollbench")
	panel := NewDetailsPanel(ctrl, faces)
	w.SetContent(panel)
	w.Resize(fyne.NewSize(360, 800))
	w.Show()
	w.Canvas().Capture() // first paint: panel metrics ready
	b.ReportAllocs()
	b.ResetTimer()
	dy := float32(120)
	for i := 0; i < b.N; i++ {
		panel.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DX: 0, DY: dy}})
		w.Canvas().Capture()
		dy = -dy
	}
}

// BenchmarkSearchDense100kPaint measures the dense case of spec §7: a
// single-base query on the 100 000 bp fixture returns one match per
// position, so every repaint must filter the highlight list down to the
// visible rows once instead of walking all matches per row. The number is
// the upper bound of the search repaint (match scan plus one full window
// raster) under the software painter.
func BenchmarkSearchDense100kPaint(b *testing.B) {
	faces := benchFaces(b)
	rec := bench100kRecord(b)
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("searchdensebench")
	w.SetContent(NewContent(ctrl, faces))
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ctrl.RunSearch("A"); err != nil {
			b.Fatal(err)
		}
		w.Canvas().Capture()
	}
}
