package ui

import (
	"image"
	"math"
	"strconv"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"golang.org/x/image/font"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// mockLongProteinRecord is the neutral fixture of the sequence-scale
// regression tests: a 2000-base placeholder sequence with one forward CDS
// whose 6-letter sentinel text fills its codon space, placed mid-record so
// the panel must scroll to it and a drifted viewport can lose the track.
// The text is opaque imported content, never computed from the sequence.
func mockLongProteinRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "pv-prot-long",
		Topology: dnadata.TopologyLinear,
		Sequence: demo.PlaceholderSequence(2000),
		Features: []dnadata.Feature{
			{
				ID: "1", Name: "Участок мок-1", Type: "CDS",
				Direction:   dnadata.DirectionForward,
				Intervals:   []dnadata.Interval{{Start: 1000, End: 1030}},
				Translation: "pv-mok",
			},
		},
	}
}

// stripPaint reports what the last generate pass painted for the selected
// CDS strip.
type stripPaint struct {
	// prot is true when the layout resolved a strip face for the selection.
	prot bool
	// shouldPaint is true when a drawn row block intersects the CDS and
	// its strip fits the panel — the two conditions under which the panel
	// paints the letters at all.
	shouldPaint bool
	// painted is true when strip ink was found on the codon anchor cells.
	painted bool
	// ink is the count of letter pixels over the anchor cells.
	ink int
}

// paintedStrip repaints the panel at scale 1 (device pixels equal logical
// pixels) and checks the strip band of every drawn row block that
// intersects the selected CDS for letter ink on the cells of its codon
// anchors. It reads the panel's own cached geometry: the block row
// windows, the pair height between two cached row tops and the reserved
// strip height of the last layout.
func paintedStrip(t *testing.T, p *DetailsPanel) stripPaint {
	t.Helper()
	sz := p.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		t.Fatal("panel has no size")
	}
	w := int(sz.Width)
	img, ok := p.generate(w, int(sz.Height)).(*image.RGBA)
	if !ok {
		t.Fatalf("generate returned %T, want *image.RGBA", img)
	}
	scale := float64(w) / float64(sz.Width)
	pl := p.lastPl
	sp := stripPaint{prot: p.prot != nil}
	if !sp.prot || pl == nil || p.bandsDrawn < 1 {
		return sp
	}
	f, ok := p.ctrl.FeatureByID(p.ctrl.Selected())
	if !ok {
		t.Fatalf("selected feature %q not found", p.ctrl.Selected())
	}
	track := mapgeom.ProteinTrackLayout(f)
	if track.Fallback != mapgeom.ProteinFallbackNone {
		t.Fatalf("fixture CDS is not drawable: %v", track.Fallback)
	}
	cdsLo, cdsHi := f.Intervals[0].Start, f.Intervals[0].End
	for _, iv := range f.Intervals[1:] {
		cdsLo = min(cdsLo, iv.Start)
		cdsHi = max(cdsHi, iv.End)
	}
	// The strip band of one block: below its ruler, above the trailing
	// gap, as much tall as the layout reserves.
	stripH := protStripH(scale, pl.protPx, pl.protH)
	for i := 0; i < p.bandsDrawn; i++ {
		row := p.bands[i]
		if row.Start >= row.End || row.Start >= cdsHi || row.End <= cdsLo {
			continue // window does not intersect the CDS
		}
		sp.shouldPaint = true
		var pairH float64
		if i+1 < len(p.bands) {
			pairH = p.bands[i+1].Y - row.Y
		} else {
			// Last cached row: mirror the bandsFor reservation.
			extra := panelProtAbove + panelProtBelow - panelPairGap + stripH
			pairH = pl.pairH - (panelBandLaneH + panelBandGap) + p.bandsH + extra
		}
		stripY := row.Y + pairH - stripH - panelProtBelow
		if stripY+stripH > float64(sz.Height) {
			continue // the strip does not fit this block; the panel skips it
		}
		y0 := int(math.Floor(stripY * scale))
		y1 := int(math.Ceil((stripY+stripH)*scale)) + 1
		for _, g := range track.Glyphs {
			base := g.Base
			if base < row.Start || base >= row.End {
				continue
			}
			sp.ink += stripInk(img, scale, pl.gutter, pl.colW, row.Start, base, y0, y1)
		}
	}
	sp.painted = sp.ink > 0
	return sp
}

// stripInk counts the pixels of one codon cell inside the strip band that
// are darker than the panel background — the letters' ink (the sequence
// letters and the N/C subline never fall inside this band and cell range).
func stripInk(img *image.RGBA, scale, gutter, colW float64, vs, base, y0, y1 int) int {
	x0 := int((gutter + float64(base-vs)*colW) * scale)
	x1 := int((gutter + float64(base-vs+1)*colW) * scale)
	n := 0
	for y := y0; y < y1 && y < img.Bounds().Max.Y; y++ {
		for x := x0; x < x1 && x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 200 && c.G < 200 && c.B < 200 {
				n++
			}
		}
	}
	return n
}

// assertStripPainted fails unless the selected CDS strip is resolved, its
// block fits and the letter cells carry ink.
func assertStripPainted(t *testing.T, p *DetailsPanel, what string) {
	t.Helper()
	sp := paintedStrip(t, p)
	if !sp.prot {
		t.Fatalf("%s: no strip for the selected CDS", what)
	}
	if !sp.shouldPaint {
		lo, hi := p.VisibleRange()
		t.Fatalf("%s: the CDS is inside no drawn row block (top=%d visible=[%d,%d))",
			what, p.TopBP(), lo, hi)
	}
	if !sp.painted {
		t.Fatalf("%s: the strip band carries no letter ink (ink=%d)", what, sp.ink)
	}
}

// TestProteinStripGlyphsGrowWithSequenceScale checks that the imported
// /translation letters scale with the sequence scale: the strip face grows
// in proportion to the sequence glyph advance (the columns the letters
// anchor to), and the painted letters actually grow — the strip ink over
// the codon cells at 300% is heavier than at 100%.
func TestProteinStripGlyphsGrowWithSequenceScale(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(mockLongProteinRecord())
	w := test.NewApp().NewWindow("prot-scale")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	ctrl.Select("1")
	w.Canvas().Capture()
	// Park the CDS in the first row so it stays inside the (shrinking)
	// viewport at every scale of the sweep.
	p.MarkerScrollTo(1000)
	w.Canvas().Capture()
	assertStripPainted(t, p, "100%")

	advAt := func(pct int) float64 {
		ctrl.SetSeqScalePct(pct)
		w.Canvas().Capture()
		if p.prot == nil {
			t.Fatalf("%d%%: no strip face", pct)
		}
		return float64(font.MeasureString(p.lastPl.prot, "A")) / 64 / p.lastScale
	}
	base := advAt(SeqScaleDefault)
	inkAt := func(pct int) int {
		ctrl.SetSeqScalePct(pct)
		w.Canvas().Capture()
		assertStripPainted(t, p, strconv.Itoa(pct)+"%")
		return paintedStrip(t, p).ink
	}
	for _, tc := range []struct {
		pct  int
		want float64
	}{
		{150, 1.5}, {200, 2}, {300, 3},
	} {
		got := advAt(tc.pct)
		want := base * tc.want
		if math.Abs(got-want) > 0.005*want {
			t.Errorf("%d%%: strip letter advance %v, want %v (%g× the default)", tc.pct, got, want, tc.want)
		}
	}
	// The painted letters grow with the font.
	ink100 := inkAt(SeqScaleDefault)
	ink300 := inkAt(SeqScaleMax)
	if ink300 <= ink100 {
		t.Errorf("300%% strip ink %d does not exceed the 100%% ink %d", ink300, ink100)
	}
}

// TestProteinStripStaysAcrossRepeatedScaleChanges is the regression for
// the disappearing amino-acid track: repeatedly moving the sequence-scale
// slider (up and back in the widget's 5% steps) used to re-snap the top
// base to the new row grid on every change, drifting the viewport away
// from the selected CDS until its strip left the visible rows. The top
// base must stay the stable viewport anchor, the selection must survive
// and the strip must stay painted at every step.
func TestProteinStripStaysAcrossRepeatedScaleChanges(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(mockLongProteinRecord())
	w := test.NewApp().NewWindow("prot-drift")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	ctrl.Select("1")
	w.Canvas().Capture()
	p.MarkerScrollTo(1000) // CDS in the first row, top base away from zero
	w.Canvas().Capture()
	top0 := p.TopBP()
	if top0 == 0 {
		t.Fatal("setup: the panel did not scroll away from the record origin")
	}
	assertStripPainted(t, p, "before the sweep")

	sweep := func(step, from, to int, desc string) {
		for pct := from; (step > 0 && pct <= to) || (step < 0 && pct >= to); pct += step {
			ctrl.SetSeqScalePct(pct)
			w.Canvas().Capture()
			what := desc + strconv.Itoa(pct) + "%"
			if got := ctrl.Selected(); got != "1" {
				t.Fatalf("%s: selection changed to %q", what, got)
			}
			if got := p.TopBP(); got != top0 {
				t.Fatalf("%s: top base drifted to %d, want the anchor %d", what, got, top0)
			}
			assertStripPainted(t, p, what)
		}
	}
	// Two full up-and-back passes like a real slider drag.
	for pass := 0; pass < 2; pass++ {
		sweep(5, SeqScaleDefault, SeqScaleMax, "up ")
		sweep(-5, SeqScaleMax, SeqScaleDefault, "down ")
	}
	assertStripPainted(t, p, "after the sweep")
	if lo, hi := p.VisibleRange(); lo > 1000 || hi <= 1000 {
		t.Fatalf("after the sweep the CDS is not visible: [%d,%d)", lo, hi)
	}
}

// TestProteinStripCompactToReadableRestores checks the compact boundary:
// a tiny sequence scale hides the strip together with the letters
// (intentional compact behaviour) and returning to a readable scale
// brings it back, painted again.
func TestProteinStripCompactToReadableRestores(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(mockProteinRecord())
	w := test.NewApp().NewWindow("prot-compact")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	ctrl.Select("1")
	w.Canvas().Capture()
	assertStripPainted(t, p, "100%")

	ctrl.SetSeqScalePct(SeqScaleMin)
	w.Canvas().Capture()
	if !p.Compact() {
		t.Fatal("20%: the panel is not compact")
	}
	if p.prot != nil {
		t.Fatal("20%: the compact panel still resolved a strip")
	}
	if got := ctrl.Selected(); got != "1" {
		t.Fatalf("20%%: selection changed to %q", got)
	}

	ctrl.SetSeqScalePct(SeqScaleDefault)
	w.Canvas().Capture()
	if p.Compact() {
		t.Fatal("back to 100%: the panel is still compact")
	}
	assertStripPainted(t, p, "back to 100%")
}

// TestProteinStripAt800x600AcrossScaleChanges checks the small acceptance
// window: with the settings area open at 800×600 the panel is only a few
// rows tall, yet repeated slider changes keep the viewport anchor and the
// selection and the strip of the selected CDS stays painted.
func TestProteinStripAt800x600AcrossScaleChanges(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(mockLongProteinRecord())
	w := test.NewApp().NewWindow("prot-800x600-scale")
	content, ctl := NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	ctrl.Select("1")
	w.Canvas().Capture()
	p.MarkerScrollTo(1000) // CDS in the first row
	w.Canvas().Capture()
	top0 := p.TopBP()
	if top0 == 0 {
		t.Fatal("setup: the panel did not scroll away from the record origin")
	}
	assertStripPainted(t, p, "100%")

	// Repeated changes within the range where the first row still covers
	// the CDS (the top anchor keeps the window over the same bases).
	for pass := 0; pass < 3; pass++ {
		for _, pct := range []int{110, 120, 150, 120, 110, SeqScaleDefault} {
			ctrl.SetSeqScalePct(pct)
			w.Canvas().Capture()
			if got := p.TopBP(); got != top0 {
				t.Fatalf("800×600 %d%%: top base drifted to %d, want the anchor %d", pct, got, top0)
			}
			if got := ctrl.Selected(); got != "1" {
				t.Fatalf("800×600 %d%%: selection changed to %q", pct, got)
			}
			assertStripPainted(t, p, strconv.Itoa(pct)+"%")
		}
	}
}
