package maprender

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

func closeColor(c color.RGBA, want color.RGBA) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a) - int(b)
		}
		return int(b) - int(a)
	}
	return d(c.R, want.R) <= 8 && d(c.G, want.G) <= 8 && d(c.B, want.B) <= 8
}

func TestRenderCircularMapsLogicalToPixels(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	rec := demo.Record()
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	l := mapgeom.LayoutCircular(rec, "", opts)
	const dpr = 2
	img, ok := RenderCircular(l, dpr, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	if img.Bounds().Dx() != 800 || img.Bounds().Dy() != 800 {
		t.Fatalf("device size wrong: %v", img.Bounds())
	}
	if !closeColor(img.RGBAAt(2, 2), colBackground) {
		t.Fatal("corner must be background")
	}
	// Middle of feature A's band must paint the feature color at the
	// device pixel that ScalePoint says corresponds to the logical point.
	feat, _ := rec.FeatureByID("A")
	var arc mapgeom.Arc
	for _, a := range l.Arcs {
		if a.FeatureID == "A" {
			arc = a
		}
	}
	mid := (arc.StartAngle + arc.EndAngle) / 2
	p := mapgeom.PointAt(l.Center, mid, (arc.R0+arc.R1)/2)
	dev := mapgeom.ScalePoint(p, dpr)
	if c := img.RGBAAt(int(dev.X), int(dev.Y)); !closeColor(c, feat.Color) {
		t.Fatalf("band pixel %v = %v, want %v", dev, c, feat.Color)
	}
}

func TestRenderSelectionOutlineVisible(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	rec := demo.Record()
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	l := mapgeom.LayoutCircular(rec, "A", opts)
	img := RenderCircular(l, 1, faces).(*image.RGBA)
	var arc mapgeom.Arc
	for _, a := range l.Arcs {
		if a.FeatureID == "A" {
			arc = a
		}
	}
	mid := (arc.StartAngle + arc.EndAngle) / 2
	// Just outside the band the dark selection outline must show.
	out := mapgeom.PointAt(l.Center, mid, arc.R0-0.8)
	if c := img.RGBAAt(int(out.X), int(out.Y)); !closeColor(c, colSelect) {
		t.Fatalf("outline pixel %v = %v, want %v", out, c, colSelect)
	}
}

// TestRenderCircularArrowSilhouette checks that band and head form one
// arrow: background shows beside the tapering tip and the tip is painted.
func TestRenderCircularArrowSilhouette(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	rec := demo.Record()
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	l := mapgeom.LayoutCircular(rec, "", opts)
	img := RenderCircular(l, 1, faces).(*image.RGBA)
	var arc mapgeom.Arc
	feat, _ := rec.FeatureByID("A")
	for _, a := range l.Arcs {
		if a.FeatureID == "A" {
			arc = a
		}
	}
	if len(arc.Head) != 3 {
		t.Fatal("A must carry a head")
	}
	tipAngle, _ := mapgeom.PolarOf(l.Center, arc.Head[0])
	baseAngle, _ := mapgeom.PolarOf(l.Center, arc.Head[1])
	mid := baseAngle + (tipAngle-baseAngle)/2
	// Beside the tapering head the background shows through: the old
	// square-ended band covered this pixel.
	gap := mapgeom.PointAt(l.Center, mid, arc.R0+0.5)
	if c := img.RGBAAt(int(gap.X), int(gap.Y)); !closeColor(c, colBackground) {
		t.Fatalf("head gap pixel %v = %v, want background", gap, c)
	}
	// The tip itself is painted with the feature color (sampled slightly
	// inside the taper so antialiasing at the exact vertex does not blur it).
	baseMid := mapgeom.Point{
		X: (arc.Head[1].X + arc.Head[2].X) / 2,
		Y: (arc.Head[1].Y + arc.Head[2].Y) / 2,
	}
	tip := mapgeom.Point{
		X: baseMid.X + 0.7*(arc.Head[0].X-baseMid.X),
		Y: baseMid.Y + 0.7*(arc.Head[0].Y-baseMid.Y),
	}
	if c := img.RGBAAt(int(tip.X), int(tip.Y)); !closeColor(c, feat.Color) {
		t.Fatalf("tip pixel %v = %v, want %v", tip, c, feat.Color)
	}
}

func TestRenderLinearProportionalTicks(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	rec := demo.Record()
	l := mapgeom.LayoutLinear(rec, "", mapgeom.FullView(rec.Length()),
		mapgeom.Options{Width: 800, Height: 300, Measure: faces.Measurer()})
	img := RenderLinear(l, 1, faces).(*image.RGBA)
	if img.Bounds().Dx() != 800 {
		t.Fatalf("width %d", img.Bounds().Dx())
	}
	// Arrow body pixel matches the feature color.
	var ar mapgeom.Arrow
	for _, a := range l.Arrows {
		if a.FeatureID == "B" {
			ar = a
		}
	}
	feat, _ := rec.FeatureByID("B")
	mx := (ar.X0 + ar.X1) / 2
	my := (ar.Y0 + ar.Y1) / 2
	if c := img.RGBAAt(int(mx), int(my)); !closeColor(c, feat.Color) {
		t.Fatalf("arrow pixel = %v, want %v", c, feat.Color)
	}
	// The head tip of the forward arrow is painted with the feature color.
	if len(ar.Head) == 3 {
		baseMid := mapgeom.Point{
			X: (ar.Head[1].X + ar.Head[2].X) / 2,
			Y: (ar.Head[1].Y + ar.Head[2].Y) / 2,
		}
		tip := mapgeom.Point{
			X: baseMid.X + 0.7*(ar.Head[0].X-baseMid.X),
			Y: baseMid.Y + 0.7*(ar.Head[0].Y-baseMid.Y),
		}
		if c := img.RGBAAt(int(tip.X), int(tip.Y)); !closeColor(c, feat.Color) {
			t.Fatalf("tip pixel = %v, want %v", c, feat.Color)
		}
	}
}

func TestCyrillicGlyphsRasterize(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := faces.Measurer().Measure("Участок A"); w <= 0 {
		t.Fatalf("Cyrillic label measured %v", w)
	}
	s := newSurface(80, 32)
	face, err := faces.LabelFace(16)
	if err != nil {
		t.Fatal(err)
	}
	s.drawText(4, 4, "Участок", face, color.RGBA{R: 0, G: 0, B: 0, A: 255}, 1)
	var dark int
	for y := 0; y < 32; y++ {
		for x := 0; x < 80; x++ {
			c := s.img.RGBAAt(x, y)
			if int(c.R) < 200 || int(c.G) < 200 || int(c.B) < 200 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Fatal("Cyrillic glyphs did not rasterize (missing font coverage?)")
	}
	// Sanity: the demo record really is circular with the expected length.
	rec := demo.Record()
	if rec.Topology != dnadata.TopologyCircular || rec.Length() != 5000 {
		t.Fatalf("demo record changed: %v %d", rec.Topology, rec.Length())
	}
}

// TestRenderCircularCentreTextFitsTinyRing checks the image-level rule for
// small rings: at the minimum radius no centre-text pixel reaches the inward
// tick marks, while a roomy ring still draws the centre text well inside the
// axis.
func TestRenderCircularCentreTextFitsTinyRing(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	// labelPixels reports centre-text pixels at radius >= min inside the axis.
	labelPixels := func(img image.Image, l *mapgeom.CircularLayout, min float64) int {
		rgba, ok := img.(*image.RGBA)
		if !ok {
			t.Fatalf("render returned %T, want *image.RGBA", img)
		}
		n := 0
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := rgba.RGBAAt(x, y)
				if c.R != colLabel.R || c.G != colLabel.G || c.B != colLabel.B {
					continue
				}
				dx := float64(x) - l.Center.X
				dy := float64(y) - l.Center.Y
				r := dx*dx + dy*dy
				if r < l.AxisRadius*l.AxisRadius && r >= min*min {
					n++
				}
			}
		}
		return n
	}
	tiny := mapgeom.LayoutCircular(demo.Record(), "", mapgeom.Options{Width: 800, Height: 150, Measure: faces.Measurer()})
	if n := labelPixels(RenderCircular(tiny, 1, faces), tiny, tiny.AxisRadius-9); n != 0 {
		t.Fatalf("tiny ring centre text reaches the ticks: %d label pixels", n)
	}
	roomy := mapgeom.LayoutCircular(demo.Record(), "", mapgeom.Options{Width: 900, Height: 700, Measure: faces.Measurer()})
	img := RenderCircular(roomy, 1, faces)
	if n := labelPixels(img, roomy, 0); n == 0 {
		t.Fatal("roomy ring must draw the centre text inside the axis")
	}
	if n := labelPixels(img, roomy, roomy.AxisRadius-9); n != 0 {
		t.Fatalf("roomy ring centre text reaches the ticks: %d label pixels", n)
	}
}

// TestRenderLinearDetailsMarkerStaysInsidePlot checks the marker footprint
// at both axis edges: a details range whose in-window overlap is sub-pixel
// at the first or the last edge must not paint marker pixels — band or end
// caps — outside the plot rectangle.
func TestRenderLinearDetailsMarkerStaysInsidePlot(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	rec := demo.Record()
	view := mapgeom.View{Start: 1000, End: rec.Length()}
	for _, tc := range []struct {
		name  string
		rng   dnadata.Interval
		first bool // overlap at the plot's first edge instead of the last
	}{
		{name: "first edge", rng: dnadata.Interval{Start: 999, End: 1001}, first: true},
		{name: "last edge", rng: dnadata.Interval{Start: rec.Length() - 1, End: rec.Length() + 1}},
	} {
		opts := mapgeom.Options{Width: 900, Height: 700, Measure: faces.Measurer(), Details: &tc.rng}
		l := mapgeom.LayoutLinear(rec, "", view, opts)
		if len(l.Details) != 1 {
			t.Fatalf("%s: marker bands %d, want 1", tc.name, len(l.Details))
		}
		const dpr = 2
		rgba, ok := RenderLinear(l, dpr, faces).(*image.RGBA)
		if !ok {
			t.Fatalf("%s: expected RGBA image", tc.name)
		}
		x0 := int(math.Floor(l.Plot.X0 * dpr))
		x1 := int(math.Ceil(l.Plot.X1 * dpr))
		for y := 0; y < rgba.Bounds().Dy(); y++ {
			for x := 0; x < rgba.Bounds().Dx(); x++ {
				if x >= x0 && x < x1 {
					continue
				}
				if closeColor(rgba.RGBAAt(x, y), colDetails) {
					t.Fatalf("%s: marker pixel at device (%d,%d) outside the plot %v..%v",
						tc.name, x, y, l.Plot.X0, l.Plot.X1)
				}
			}
		}
	}
}

// TestRenderCircularMergedFullTurnRingNoSlit checks the paint side of the
// ring highlight merge: touching parts merged into a full-turn band paint
// the whole annulus in the search colour — the angle where the band closes
// included, where a slit would show — and the current band drawn on top
// keeps its own colour over the merged ring. A features-free record keeps
// feature arcs out of the sampled ring.
func TestRenderCircularMergedFullTurnRingNoSlit(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	const L = 5000
	rec := &dnadata.Record{
		Name:     "ring",
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(L),
	}
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	opts.Highlight = []mapgeom.HighlightReq{
		{Parts: []dnadata.Interval{{Start: 0, End: L / 2}}},
		{Parts: []dnadata.Interval{{Start: L / 2, End: L}}}, // touches the first
		{Parts: []dnadata.Interval{{Start: 10, End: 11}}, Current: true},
	}
	l := mapgeom.LayoutCircular(rec, "", opts)
	if len(l.Highlight) != 2 {
		t.Fatalf("highlight bands: %d, want 2 (one merged full turn plus the current band)", len(l.Highlight))
	}
	var full, cur mapgeom.RingHighlight
	foundFull := false
	for _, h := range l.Highlight {
		if h.Current {
			cur = h
		} else if h.EndAngle-h.StartAngle >= 2*math.Pi-1e-9 {
			full, foundFull = h, true
		}
	}
	if !foundFull {
		t.Fatal("no full-turn merged band in the layout")
	}
	img, ok := RenderCircular(l, 1, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	rmid := (full.R0 + full.R1) / 2
	// Walk the whole ring in 5° steps: every sample at the band mid-radius
	// must be the search colour, or — inside the current band — the current
	// colour painted on top of the merged ring. The seam angle BPAngle(0),
	// where the annulus polygon closes, is one of the samples.
	for i := 0; i < 72; i++ {
		bp := i * L / 72
		theta := mapgeom.BPAngle(bp, L)
		p := mapgeom.PointAt(l.Center, theta, rmid)
		c := img.RGBAAt(int(p.X), int(p.Y))
		if mapgeom.AngleInside(theta, cur.StartAngle, cur.EndAngle) {
			if !closeColor(c, colSearchCurrent) {
				t.Fatalf("angle %v (base %d): current band pixel %v, want %v painted on top",
					theta, bp, c, colSearchCurrent)
			}
			continue
		}
		if !closeColor(c, colSearch) {
			t.Fatalf("angle %v (base %d): merged band pixel %v, want %v — a slit or gap",
				theta, bp, c, colSearch)
		}
	}
}

// TestRenderCircularSparseBandsKeepGap checks that sparse matches — drawn
// bands far enough apart never to touch — still paint as separate dots
// with background between them: the ring merge never fills a base gap. A
// features-free record keeps feature arcs out of the sampled ring.
func TestRenderCircularSparseBandsKeepGap(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	const L = 5000
	rec := &dnadata.Record{
		Name:     "ring",
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(L),
	}
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	opts.Highlight = []mapgeom.HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 101}}},
		{Parts: []dnadata.Interval{{Start: L / 2, End: L/2 + 1}}},
	}
	l := mapgeom.LayoutCircular(rec, "", opts)
	if len(l.Highlight) != 2 {
		t.Fatalf("highlight bands: %d, want 2 (sparse parts never merge)", len(l.Highlight))
	}
	img, ok := RenderCircular(l, 1, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	rmid := (l.Highlight[0].R0 + l.Highlight[0].R1) / 2
	at := func(theta float64) color.RGBA {
		p := mapgeom.PointAt(l.Center, theta, rmid)
		return img.RGBAAt(int(p.X), int(p.Y))
	}
	// Sample the middle of each dot's angular range, away from the
	// anti-aliased leading and trailing edges.
	for i := range l.Highlight {
		mid := (l.Highlight[i].StartAngle + l.Highlight[i].EndAngle) / 2
		if c := at(mid); !closeColor(c, colSearch) {
			t.Fatalf("dot %d middle pixel %v, want %v", i, c, colSearch)
		}
	}
	// Halfway between the dots the gap must still be background.
	if c := at(mapgeom.BPAngle(L/4, L)); !closeColor(c, colBackground) {
		t.Fatalf("gap pixel %v, want %v — the merge filled a base gap", c, colBackground)
	}
}

// TestRenderCircularCurrentOnTopOverPlainBand checks the paint side of
// the no-merge band order: a current match that came first in genomic
// request order, with a plain band overlapping it, still paints the
// current colour on top — the plain band must not paint over the wider
// current mark. A sparse current+plain pair that does not overlap keeps
// its colours and the gap between them: moving the current band to the
// end changes no pixel where nothing overlaps.
func TestRenderCircularCurrentOnTopOverPlainBand(t *testing.T) {
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	const L = 5000
	rec := &dnadata.Record{
		Name:     "ring",
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(L),
	}
	// Overlapping case: current first (genomic order, searchCur = 0), the
	// plain match twenty bases later — inside the current band's minimum
	// width, so the drawn bands overlap.
	opts := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	opts.Highlight = []mapgeom.HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 101}}, Current: true},
		{Parts: []dnadata.Interval{{Start: 120, End: 121}}},
	}
	l := mapgeom.LayoutCircular(rec, "", opts)
	if len(l.Highlight) != 2 {
		t.Fatalf("highlight bands: %d, want 2 (sparse parts never merge)", len(l.Highlight))
	}
	plain, cur := l.Highlight[0], l.Highlight[1]
	if plain.Current || !cur.Current {
		t.Fatalf("current band is not last: plain=%v current=%v", plain.Current, cur.Current)
	}
	if cur.EndAngle <= plain.StartAngle {
		t.Fatalf("no overlap to regress: current ends at %v, plain starts at %v", cur.EndAngle, plain.StartAngle)
	}
	img, ok := RenderCircular(l, 1, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	rmid := (plain.R0 + plain.R1) / 2
	at := func(theta float64) color.RGBA {
		p := mapgeom.PointAt(l.Center, theta, rmid)
		return img.RGBAAt(int(p.X), int(p.Y))
	}
	// The overlap region paints the current colour on top; the plain band
	// must not show through it.
	if c := at((plain.StartAngle + cur.EndAngle) / 2); !closeColor(c, colSearchCurrent) {
		t.Fatalf("overlap pixel %v, want %v — the plain band painted over the current match", c, colSearchCurrent)
	}
	// The current-only part of its band keeps the current colour.
	if c := at((cur.StartAngle + plain.StartAngle) / 2); !closeColor(c, colSearchCurrent) {
		t.Fatalf("current-only pixel %v, want %v", c, colSearchCurrent)
	}
	// Sparse baseline: a current and a plain band that do not overlap keep
	// their colours and the gap between them, whatever the band order.
	opts2 := mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()}
	opts2.Highlight = []mapgeom.HighlightReq{
		{Parts: []dnadata.Interval{{Start: 100, End: 101}}, Current: true},
		{Parts: []dnadata.Interval{{Start: L / 2, End: L/2 + 1}}},
	}
	l2 := mapgeom.LayoutCircular(rec, "", opts2)
	if len(l2.Highlight) != 2 {
		t.Fatalf("sparse highlight bands: %d, want 2", len(l2.Highlight))
	}
	plain2, cur2 := l2.Highlight[0], l2.Highlight[1]
	if plain2.Current || !cur2.Current {
		t.Fatalf("sparse order: current=%v plain=%v", cur2.Current, plain2.Current)
	}
	if plain2.StartAngle <= cur2.EndAngle {
		t.Fatalf("sparse bands overlap: %v..%v and %v..%v", cur2.StartAngle, cur2.EndAngle, plain2.StartAngle, plain2.EndAngle)
	}
	img2, ok := RenderCircular(l2, 1, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	rmid2 := (plain2.R0 + plain2.R1) / 2
	at2 := func(theta float64) color.RGBA {
		p := mapgeom.PointAt(l2.Center, theta, rmid2)
		return img2.RGBAAt(int(p.X), int(p.Y))
	}
	if c := at2((cur2.StartAngle + cur2.EndAngle) / 2); !closeColor(c, colSearchCurrent) {
		t.Fatalf("sparse current pixel %v, want %v", c, colSearchCurrent)
	}
	if c := at2((plain2.StartAngle + plain2.EndAngle) / 2); !closeColor(c, colSearch) {
		t.Fatalf("sparse plain pixel %v, want %v", c, colSearch)
	}
	if c := at2((cur2.EndAngle + plain2.StartAngle) / 2); !closeColor(c, colBackground) {
		t.Fatalf("sparse gap pixel %v, want %v", c, colBackground)
	}
}
