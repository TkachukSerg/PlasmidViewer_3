package maprender

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// Selection contour regression tests: the dark border of a selected circular
// feature must follow the arrow-head barbs at full width, close with a
// radial cap at the non-arrow end and stay a single colour across the
// band/head and band/part junctions.

func selectedCircular(t *testing.T, rec *dnadata.Record, id string, dpr float64) (*image.RGBA, *mapgeom.CircularLayout) {
	t.Helper()
	faces, err := NewFaces(12, 13)
	if err != nil {
		t.Fatal(err)
	}
	l := mapgeom.LayoutCircular(rec, id, mapgeom.Options{Width: 400, Height: 400, Measure: faces.Measurer()})
	img, ok := RenderCircular(l, dpr, faces).(*image.RGBA)
	if !ok {
		t.Fatal("expected RGBA image")
	}
	return img, l
}

func selPixel(img *image.RGBA, dpr float64, p mapgeom.Point) color.RGBA {
	return img.RGBAAt(int(p.X*dpr), int(p.Y*dpr))
}

func isDark(c color.RGBA) bool { return c.R <= 60 && c.G <= 60 && c.B <= 60 }

func isNotBackground(c color.RGBA) bool { return c.R <= 200 && c.G <= 200 && c.B <= 200 }

// wantBorder asserts the border is painted at the sample: at device scale 2
// the 1.6px border covers whole pixels and must read dark; at scale 1 the
// sample pixel can straddle the border edge, so only "not background" is
// pixel-quantisation safe.
func wantBorder(t *testing.T, dpr float64, tag any, c color.RGBA, what string) {
	t.Helper()
	if dpr == 2 {
		if !isDark(c) {
			t.Errorf("%v: %s = %v, want dark border", tag, what, c)
		}
		return
	}
	if !isNotBackground(c) {
		t.Errorf("%v: %s = %v, want border", tag, what, c)
	}
}

// arcByPart returns the arc of feat drawing the part starting at startBP.
func arcByPart(l *mapgeom.CircularLayout, feat string, startBP int) mapgeom.Arc {
	for _, a := range l.Arcs {
		if a.FeatureID == feat && a.Part.Start == startBP {
			return a
		}
	}
	panic("arc not found: " + feat)
}

// barbEdge returns a point at fraction f (base to tip) of one barb edge of
// the head and the outward unit normal of that edge.
func barbEdge(a mapgeom.Arc, edge int, f float64) (mapgeom.Point, mapgeom.Point) {
	tip, base, third := a.Head[0], a.Head[edge], a.Head[3-edge]
	p := mapgeom.Point{X: base.X + f*(tip.X-base.X), Y: base.Y + f*(tip.Y-base.Y)}
	dx, dy := tip.X-base.X, tip.Y-base.Y
	n := math.Hypot(dx, dy)
	nx, ny := dy/n, -dx/n
	if nx*(third.X-p.X)+ny*(third.Y-p.Y) > 0 {
		nx, ny = -nx, -ny
	}
	return p, mapgeom.Point{X: nx, Y: ny}
}

func atOffset(l *mapgeom.CircularLayout, a mapgeom.Arc, angle, radius float64) mapgeom.Point {
	return mapgeom.PointAt(l.Center, angle, radius)
}

func TestCircularSelectionOutlineFollowsHeadBarbs(t *testing.T) {
	rec := demo.Record()
	for _, id := range []string{"A", "B"} {
		for _, dpr := range []float64{1, 2} {
			img, l := selectedCircular(t, rec, id, dpr)
			var a mapgeom.Arc
			for _, ar := range l.Arcs {
				if ar.FeatureID == id && len(ar.Head) == 3 {
					a = ar
				}
			}
			if len(a.Head) != 3 {
				t.Fatalf("%s: expected head", id)
			}
			for _, edge := range []int{1, 2} {
				for _, f := range []float64{0.35, 0.5, 0.65} {
					p, n := barbEdge(a, edge, f)
					tag := map[string]any{"feature": id, "dpr": dpr, "edge": edge, "f": f}
					// Just outside the barb must already be border: the old
					// vertex-pushed halo left the barb edges bare here.
					wantBorder(t, dpr, tag, selPixel(img, dpr, mapgeom.Point{X: p.X + 0.6*n.X, Y: p.Y + 0.6*n.Y}), "0.6px off barb")
					if c := selPixel(img, dpr, mapgeom.Point{X: p.X + 1.2*n.X, Y: p.Y + 1.2*n.Y}); !isNotBackground(c) {
						t.Errorf("%v: pixel 1.2px off barb = %v, want border", tag, c)
					}
					// Border is ~1.6px wide: beyond it the silhouette ends.
					if c := selPixel(img, dpr, mapgeom.Point{X: p.X + 2.8*n.X, Y: p.Y + 2.8*n.Y}); isDark(c) {
						t.Errorf("%v: pixel 2.8px off barb = %v, want no border", tag, c)
					}
				}
			}
			// Round join keeps the tip bordered too.
			ux, uy := a.Head[0].X-l.Center.X, a.Head[0].Y-l.Center.Y
			un := math.Hypot(ux, uy)
			ux, uy = ux/un, uy/un
			p := mapgeom.Point{X: a.Head[0].X + 0.6*ux, Y: a.Head[0].Y + 0.6*uy}
			wantBorder(t, dpr, tag0(id, dpr), selPixel(img, dpr, p), "0.6px past tip")
			q := mapgeom.Point{X: a.Head[0].X + 1.2*ux, Y: a.Head[0].Y + 1.2*uy}
			if c := selPixel(img, dpr, q); !isNotBackground(c) {
				t.Errorf("%v: pixel 1.2px past tip = %v, want border", tag0(id, dpr), c)
			}
			if dpr == 2 {
				// Across the band/head junction the silhouette stays one
				// colour: the old halo showed through as a hairline on the
				// base chord.
				junctionAngle := a.BodyEndAngle
				if a.Direction == dnadata.DirectionReverse {
					junctionAngle = a.BodyStartAngle
				}
				rmid := (a.R0 + a.R1) / 2
				if c := selPixel(img, dpr, atOffset(l, a, junctionAngle, rmid)); !closeColor(c, a.Color) {
					t.Errorf("%v: band/head junction pixel = %v, want single colour", tag0(id, dpr), c)
				}
			}
		}
	}
}

func tag0(id string, dpr float64) map[string]any {
	return map[string]any{"feature": id, "dpr": dpr}
}

func TestCircularSelectionClosesTailCap(t *testing.T) {
	rec := demo.Record()
	// cases: feature, the part start bp of the arc under test and which of
	// its body ends is the open tail (the non-arrow end).
	cases := []struct {
		feat    string
		part    int
		tailEnd int // 0 = body start, 1 = body end
	}{
		{"A", 100, 0},
		{"B", 950, 1},
		{"E", 4600, 0},
	}
	for _, cs := range cases {
		for _, dpr := range []float64{1, 2} {
			img, l := selectedCircular(t, rec, cs.feat, dpr)
			a := arcByPart(l, cs.feat, cs.part)
			rmid := (a.R0 + a.R1) / 2
			tail, behind := a.BodyStartAngle, -1.0
			if cs.tailEnd == 1 {
				tail, behind = a.BodyEndAngle, 1.0
			}
			tag := map[string]any{"feature": cs.feat, "dpr": dpr}
			// Closed radial cap: dark border just behind the end, across
			// the whole band radius. The old halo left this bare.
			for _, off := range []float64{0.004, 0.008} {
				p := atOffset(l, a, tail+behind*off, rmid)
				wantBorder(t, dpr, tag, selPixel(img, dpr, p), fmt.Sprintf("%.4f rad past tail", off))
			}
			for _, r := range []float64{a.R0 - 0.8, a.R1 + 0.8} {
				p := atOffset(l, a, tail+behind*0.005, r)
				wantBorder(t, dpr, tag, selPixel(img, dpr, p), fmt.Sprintf("r=%.1f past tail", r))
			}
			// Band colour continues inwards of the cap.
			if c := selPixel(img, dpr, atOffset(l, a, tail-behind*0.008, rmid)); !closeColor(c, a.Color) {
				t.Errorf("%v: pixel inside tail = %v, want band colour", tag, c)
			}
			// Cap border does not bleed further back.
			if c := selPixel(img, dpr, atOffset(l, a, tail+behind*0.03, rmid)); isDark(c) {
				t.Errorf("%v: pixel far past tail = %v, want no border", tag, c)
			}
		}
	}
}

func TestCircularSelectionJunctionsStaySingleColour(t *testing.T) {
	rec := demo.Record()
	for _, dpr := range []float64{1, 2} {
		img, l := selectedCircular(t, rec, "E", dpr)
		feat, _ := rec.FeatureByID("E")
		part0, part1 := arcByPart(l, "E", 4600), arcByPart(l, "E", 0)
		rmid := (part0.R0 + part0.R1) / 2
		// The parts meet at the ring origin: the silhouette continues into
		// the neighbour, so no dark line and no cap border may cross it.
		for _, off := range []float64{-0.002, 0, 0.002} {
			if c := selPixel(img, dpr, atOffset(l, part0, part1.BodyStartAngle+off, rmid)); !closeColor(c, feat.Color) {
				t.Errorf("dpr=%v: pixel at part junction (off %.3f) = %v, want single colour", dpr, off, c)
			}
		}
		// The junction end of the first part gets no cap behind it.
		if c := selPixel(img, dpr, atOffset(l, part0, part0.BodyEndAngle-0.005, rmid)); !closeColor(c, feat.Color) {
			t.Errorf("dpr=%v: pixel before junction = %v, want band colour, not a cap", dpr, c)
		}
		// The head part's open start meets part0: also no cap border.
		if c := selPixel(img, dpr, atOffset(l, part1, part1.BodyStartAngle-0.005, rmid)); !closeColor(c, feat.Color) {
			t.Errorf("dpr=%v: pixel before head part start = %v, want band colour, not a cap", dpr, c)
		}
	}
}

func TestCircularSelectionFullTurnHasNoCap(t *testing.T) {
	const length = 1000
	rec := &dnadata.Record{
		Name:     "full-turn",
		Topology: dnadata.TopologyCircular,
		Sequence: demo.PlaceholderSequence(length),
		Features: []dnadata.Feature{{
			ID: "W", Name: "W", Direction: dnadata.DirectionUnknown,
			Intervals: []dnadata.Interval{{Start: 0, End: length}},
			Color:     color.RGBA{90, 140, 190, 255},
		}},
	}
	for _, dpr := range []float64{1, 2} {
		img, l := selectedCircular(t, rec, "W", dpr)
		var a mapgeom.Arc
		for _, ar := range l.Arcs {
			if ar.FeatureID == "W" {
				a = ar
			}
		}
		rmid := (a.R0 + a.R1) / 2
		// The border ring stays closed all the way round, including across
		// the slit where the annulus closes.
		for i := 0; i < 12; i++ {
			ang := float64(i) / 12 * 2 * math.Pi
			for _, r := range []float64{a.R0 - 0.8, a.R1 + 0.8} {
				if c := selPixel(img, dpr, atOffset(l, a, ang, r)); !isDark(c) {
					t.Errorf("dpr=%v: border ring missing at angle %.2f r=%.1f: %v", dpr, ang, r, c)
				}
			}
			// No hole and no fake radial cap through the band.
			if c := selPixel(img, dpr, atOffset(l, a, ang, rmid)); !closeColor(c, a.Color) {
				t.Errorf("dpr=%v: band hole or fake cap at angle %.2f: %v", dpr, ang, c)
			}
		}
	}
}
