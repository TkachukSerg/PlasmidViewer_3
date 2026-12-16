package ui

// Headless raster regression for the band labels at device scales: two
// overlapping annotations stack on neighbouring lanes and both carry a
// name label. At every device scale the visible label ink must stay
// inside its own band rectangle — a label must not disappear (the fit
// policy keeps fitting names) and must not bleed onto the neighbouring
// lane, which the double-scaled baseline used to do at HiDPI ratios.

import (
	"image"
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// bandLabelOverlapRecord is the fixture of the band-label scale tests:
// two features overlapping in coordinates — so the lane assignment stacks
// them on neighbouring lanes — wide enough for their names to fit the
// band, in two annotation groups.
func bandLabelOverlapRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "bandlabel-overlap",
		Topology: dnadata.TopologyLinear,
		Sequence: demo.PlaceholderSequence(1000),
		Features: []dnadata.Feature{
			{ID: "A", Name: "Участок A", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 5, End: 25}},
				Color:     color.RGBA{R: 255, G: 215, B: 0, A: 255}},
			{ID: "B", Name: "Ген B", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 15, End: 35}},
				Color:     color.RGBA{R: 20, G: 40, B: 120, A: 255}},
		},
	}
}

// panelBackground is the panel raster's base colour (generate paints it
// before anything else).
var panelBackground = color.RGBA{R: 246, G: 246, B: 246, A: 255}

// countInk counts the pixels inside the device pixel rectangle
// [x0, x1) × [y0, y1) that carry decoration ink: the band paints its
// fill exactly (Src), and the arrow-head scanline fill can leave the
// panel background visible at the triangle's corner holes, so ink is
// every pixel that is neither the band's fill nor the background — the
// antialiased label glyphs and nothing else inside a plain band
// rectangle.
func countInk(img *image.RGBA, x0, x1, y0, y1 int, fill color.RGBA) int {
	n := 0
	b := img.Bounds()
	for y := maxI(y0, b.Min.Y); y < minI(y1, b.Max.Y); y++ {
		for x := maxI(x0, b.Min.X); x < minI(x1, b.Max.X); x++ {
			if c := img.RGBAAt(x, y); c != fill && c != panelBackground {
				n++
			}
		}
	}
	return n
}

// TestBandLabelInkStaysInItsLaneAtDeviceScales renders the details panel
// at 1x, 1.5x and 2x and checks, for the two overlapping annotations on
// neighbouring lanes: each label is painted (decoration ink stands inside
// its own band rectangle — the label did not disappear) and no decoration
// ink stands inside the neighbouring band's rectangle over the label's
// column span (the label did not bleed onto the other lane).
func TestBandLabelInkStaysInItsLaneAtDeviceScales(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(bandLabelOverlapRecord())
	w := test.NewApp().NewWindow("bandlabel-scale")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	p := ctl.Details
	sz := p.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		t.Fatal("panel has no size")
	}
	for _, dpr := range []float64{1, 1.5, 2} {
		devW := int(float64(sz.Width) * dpr)
		devH := int(float64(sz.Height) * dpr)
		img, ok := p.generate(devW, devH).(*image.RGBA)
		if !ok {
			t.Fatalf("%g%%: generate returned %T, want *image.RGBA", dpr*100, img)
		}
		scale := float64(devW) / float64(sz.Width)
		if p.bandsDrawn < 1 {
			t.Fatalf("%g%%: no drawn rows", dpr*100)
		}
		var bandA, bandB mapgeom.DetailBand
		for _, b := range p.bands[0].Bands {
			switch b.FeatureID {
			case "A":
				bandA = b
			case "B":
				bandB = b
			}
		}
		if bandA.Label == nil || bandB.Label == nil {
			t.Fatalf("%g%%: both overlapping bands must carry a fitting label (A=%v B=%v)",
				dpr*100, bandA.Label != nil, bandB.Label != nil)
		}
		if bandA.Lane == bandB.Lane {
			t.Fatalf("%g%%: the fixture's features share lane %d", dpr*100, bandA.Lane)
		}
		// The device column span of each label.
		span := func(lab mapgeom.DetailBandLabel) (int, int) {
			return int(math.Floor(lab.X * scale)), int(math.Ceil((lab.X + lab.W) * scale))
		}
		aX0, aX1 := span(*bandA.Label)
		bX0, bX1 := span(*bandB.Label)
		if aX0 < bX1 && bX0 < aX1 {
			t.Fatalf("%g%%: the fixture's label column spans overlap (A [%d,%d), B [%d,%d))",
				dpr*100, aX0, aX1, bX0, bX1)
		}

		// labelCheck: the label's own ink stands inside its band's rows
		// over its column span, and no ink of it stands over the same
		// column span inside the neighbouring band's rows.
		labelCheck := func(b mapgeom.DetailBand, x0, x1 int, other mapgeom.DetailBand) {
			own0 := int(math.Floor(b.Y0 * scale))
			own1 := int(math.Ceil(b.Y1 * scale))
			if n := countInk(img, x0, x1, own0, own1, b.Color); n == 0 {
				t.Errorf("%g%%: feature %s carries no visible label ink inside its own band (rows [%d,%d), cols [%d,%d))",
					dpr*100, b.FeatureID, own0, own1, x0, x1)
			}
			// The neighbouring band's own column span: the bleed check only
			// covers the columns where the neighbouring band paints, so
			// the panel background outside it is never counted as ink.
			other0 := int(math.Floor(other.Y0 * scale))
			other1 := int(math.Ceil(other.Y1 * scale))
			oX0 := maxI(x0, int(math.Floor(other.X0*scale)))
			oX1 := minI(x1, int(math.Ceil(other.X1*scale)))
			if oX0 >= oX1 {
				return // the label's span misses the neighbouring band
			}
			if n := countInk(img, oX0, oX1, other0, other1, other.Color); n > 0 {
				t.Errorf("%g%%: feature %s's label bleeds %d px onto the neighbouring lane of %s (rows [%d,%d))",
					dpr*100, b.FeatureID, n, other.FeatureID, other0, other1)
			}
		}
		labelCheck(bandA, aX0, aX1, bandB)
		labelCheck(bandB, bX0, bX1, bandA)
	}
}
