// The protein strip frame tests (spec §9): the presentation revision of
// the protein strip — the displayed sequence framed per visible row
// segment, the letters of a frame separated by small arcs that bulge
// toward the reading direction, and the C-terminal label kept visibly
// outside the frame (the standalone N-terminal label is gone; the N glyph
// of the protein text itself stays drawn). The tests paint strips and
// panels on rasters and assert the ink structure at the device-pixel
// level; the smoke shots double as visual artifacts in the test's
// temporary directory. The mock record is neutral: placeholder bases,
// sentinel letters, no sequence is read and no translation is computed.

package ui

import (
	"image"
	"image/color"
	"math"
	"testing"

	"golang.org/x/image/font/opentype"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// eqColor reports whether a raster pixel is exactly the given colour.
func eqColor(c color.RGBA, want color.RGBA) bool {
	return c.R == want.R && c.G == want.G && c.B == want.B && c.A == want.A
}

// bandHasColor reports whether the raster painted the given colour inside
// the raw pixel band [x0, x1) × [y0, y1).
func bandHasColor(img *image.RGBA, x0, x1, y0, y1 int, col color.RGBA) bool {
	for y := y0; y < y1 && y < img.Bounds().Max.Y; y++ {
		for x := x0; x < x1 && x < img.Bounds().Max.X; x++ {
			if eqColor(img.RGBAAt(x, y), col) {
				return true
			}
		}
	}
	return false
}

// bandHasInk reports whether any pixel inside the raw pixel band
// [x0, x1) × [y0, y1) carries ink — antialiasing-safe, for checks on
// glyph ink and on bands where only one element can paint.
func bandHasInk(img *image.RGBA, x0, x1, y0, y1 int) bool {
	for y := y0; y < y1 && y < img.Bounds().Max.Y; y++ {
		for x := x0; x < x1 && x < img.Bounds().Max.X; x++ {
			if img.RGBAAt(x, y).A > 0 {
				return true
			}
		}
	}
	return false
}

// cellHasGlyphInk reports whether the cell of the given base carries
// glyph ink away from its boundary columns, where the frame stands.
func cellHasGlyphInk(img *image.RGBA, scale, gutter, colW float64, vs, base int) bool {
	x0 := int((gutter + float64(base-vs)*colW) * scale)
	x1 := int((gutter + float64(base-vs+1)*colW) * scale)
	return bandHasInk(img, x0+2, x1-2, 0, img.Bounds().Max.Y)
}

// cellHasColor reports whether the strip painted the given colour inside
// the column cell of the given record base within a row window starting
// at vs, restricted to the device pixel band [y0, y1).
func cellHasColor(img *image.RGBA, scale, gutter, colW float64, vs, base, y0, y1 int, col color.RGBA) bool {
	x0 := int((gutter + float64(base-vs)*colW) * scale)
	x1 := int((gutter + float64(base-vs+1)*colW) * scale)
	return bandHasColor(img, x0, x1, y0, y1, col)
}

// assertFrameEdges checks that the strip framed the visible run of a row
// window: the frame colour stands on the two expected edge columns — x0
// (the left edge) and x1-1 (the right edge) — across the frame's height.
func assertFrameEdges(t *testing.T, img *image.RGBA, scale float64, vs, x0, x1 int) {
	t.Helper()
	markerRows := func(x int) int {
		n := 0
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if eqColor(img.RGBAAt(x, y), panelMarker) {
				n++
			}
		}
		return n
	}
	if got := markerRows(x0); got < 5 {
		t.Errorf("row window from %d: frame left edge at column %d carries %d marker rows, want a frame side", vs, x0, got)
	}
	if got := markerRows(x1 - 1); got < 5 {
		t.Errorf("row window from %d: frame right edge at column %d carries %d marker rows, want a frame side", vs, x1-1, got)
	}
}

// sublineTop returns the first device pixel row of the edge-subline ink
// for a strip painted at stripY with the layout and the paint scale.
func sublineTop(pl *panelLayout, scale, stripY float64) int {
	return int(math.Floor(protSublineInkTop(pl.prot, scale, stripY+pl.protTermTop)))
}

// sublineOnly checks the edge subline band [y0, image bottom): the only
// marker ink inside it is the C label on the cell `want` — the frame
// bottom stays above the subline, so the C label is visibly outside the
// frame.
func sublineOnly(t *testing.T, img *image.RGBA, scale, gutter, colW float64, vs, ve, want, y0 int) {
	t.Helper()
	for base := vs; base < ve; base++ {
		got := cellHasColor(img, scale, gutter, colW, vs, base, y0, img.Bounds().Max.Y, panelMarker)
		if got != (base == want) {
			t.Errorf("subline ink at cell %d (want %v): got %v", base, base == want, got)
		}
	}
}

// letterInkRows returns the device-pixel row band [y0, y1) strictly
// inside the ink of the given letters painted on the strip's letter line
// (the strip painted at stripY with the layout and the paint scale) —
// the rows where the separator arcs' ink can be told apart from the
// frame's top and bottom edges, which stand a padding away from any
// letter ink.
func letterInkRows(face *opentype.Face, scale, stripY float64, letters string) (y0, y1 int) {
	baseline := (stripY+proteinLabelTop)*scale + float64(face.Metrics().Ascent)/64
	top, bot := math.Inf(1), math.Inf(-1)
	for _, ch := range letters {
		bd, _, ok := face.GlyphBounds(ch)
		if !ok {
			continue
		}
		top = math.Min(top, baseline+float64(bd.Min.Y)/64)
		bot = math.Max(bot, baseline+float64(bd.Max.Y)/64)
	}
	if math.IsInf(top, 1) {
		return 0, 0
	}
	return int(math.Ceil(top)) + 2, int(math.Floor(bot)) - 1
}

// TestProteinFrameSplitsRunsAcrossGaps checks the run split: a joined
// feature whose parts sit far apart within one row frames each part's
// letters as its own run — the gap between the parts stays unframed and
// unarched, so the frame never boxes in unrelated coordinates.
func TestProteinFrameSplitsRunsAcrossGaps(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0 // device pixel ratio of the paint path
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}

	// Forward join [0,10)+[30,40): six letters fill the six codon slots —
	// the anchors 0,3,6,9 in the first part and 32,35 in the second, a
	// 23-base gap splitting the row into two framed runs.
	f := dnadata.Feature{
		ID: "join", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 0, End: 10}, {Start: 30, End: 40}},
		Translation: "pv-mok",
	}
	strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
	if strip.track.Fallback != mapgeom.ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", strip.track.Fallback)
	}
	if want := []int{0, 3, 6, 9, 32, 35}; !eqInts(stripAnchors(strip.track), want) {
		t.Fatalf("anchors = %v, want %v", stripAnchors(strip.track), want)
	}
	img := image.NewRGBA(image.Rect(0, 0, 520, 80))
	p := &DetailsPanel{}
	p.drawProteinStrip(img, pl, scale, 0, 40, 4.0, strip, false, true)

	// Run 1 frames the anchors 0..9 (cell edges 24/144, the frame stands
	// protFramePad*scale outward at 20/148), run 2 the anchors 32..35
	// (cell edges 408/456, frame 404/460).
	assertFrameEdges(t, img, scale, 0, 20, 148)
	assertFrameEdges(t, img, scale, 0, 404, 460)
	// The gap between the runs carries no frame and no arc: the letters
	// straddle unrelated coordinates there.
	for x := 148; x < 404; x++ {
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if img.RGBAAt(x, y).A != 0 {
				t.Fatalf("ink in the gap between the framed runs at (%d,%d)", x, y)
			}
		}
	}
	// The C label stays on its normal cell (38), outside both frames.
	if !cellHasColor(img, scale, gutter, colW, 0, 38, 0, img.Bounds().Max.Y, panelMarker) {
		t.Error("join: missing C label on its normal cell")
	}
}

// TestProteinFrameSingleGlyph checks the degenerate framed run: a row
// window holding a single visible glyph frames that one letter's cell —
// no arcs (no neighbouring letter inside the run), the frame inside the
// strip and the cells next to the framed one clean.
func TestProteinFrameSingleGlyph(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0 // device pixel ratio of the paint path
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}

	// Window [0,4) holds the single glyph on the anchor 3.
	f := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 3, End: 23}},
		Translation: "pvNmok",
	}
	strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
	img := image.NewRGBA(image.Rect(0, 0, 200, 60))
	p := &DetailsPanel{}
	// Terminals off: the single-glyph framing is checked without the
	// marker labels, which would ink the cells beside the run.
	p.drawProteinStrip(img, pl, scale, 0, 4, 4.0, strip, false, false)

	// The frame hugs the single cell: its edges stand protFramePad*scale
	// outside the cell edges — columns 56 and 75 at scale 2 — and the
	// letter's ink sits inside.
	assertFrameEdges(t, img, scale, 0, 56, 76)
	if !cellHasColor(img, scale, gutter, colW, 0, 3, 0, img.Bounds().Max.Y, panelText) {
		t.Error("single glyph: missing the letter's ink")
	}
	// No arcs: the cells next to the framed one carry no marker ink — the
	// frame edges stand at columns 56 and 75 only.
	for x := 44; x < 56; x++ {
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if eqColor(img.RGBAAt(x, y), panelMarker) {
				t.Fatalf("marker ink left of the single-glyph frame at (%d,%d)", x, y)
			}
		}
	}
	for x := 78; x < 84; x++ {
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if eqColor(img.RGBAAt(x, y), panelMarker) {
				t.Fatalf("marker ink right of the single-glyph frame at (%d,%d)", x, y)
			}
		}
	}
	// The cells further away stay completely clean.
	for _, base := range []int{0, 1} {
		if cellHasInk(img, scale, gutter, colW, 0, base) {
			t.Errorf("single glyph: unexpected ink at the cell of base %d", base)
		}
	}
}

// TestProteinFrameArcsMirrorStrands checks the separator-arc geometry:
// between two neighbouring letters of a framed run the arc bulges toward
// the reading direction — right on the forward strand, left on the
// reverse — and stays inside the ink gap between the two letters. The
// middle letter pair of the sorted anchors is compared: (6,9) forward,
// (10,13) reverse, the same six letters read in opposite directions.
func TestProteinFrameArcsMirrorStrands(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0 // device pixel ratio of the paint path
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	const stripY = 4.0
	const vs = 5 // the window start: the arc gaps are measured from here
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}

	// arcGap returns the midpoint of the ink gap between the letters on
	// the anchors baseA < baseB (in reading order), the raw column band
	// of that gap and the row band strictly inside the two letters' ink
	// (where the arcs' ink can be told apart from the frame's top and
	// bottom edges), computed with the same face metrics the frame uses.
	arcGap := func(strip *proteinStrip, baseA, baseB int) (xm float64, x0, x1, y0, y1 int) {
		glyphs := map[int]string{}
		for _, g := range strip.track.Glyphs {
			glyphs[g.Base] = g.Letter
		}
		baseline := (stripY+proteinLabelTop)*scale + float64(protFace.Metrics().Ascent)/64
		inkOf := func(base int) (lft, rgt, inkT, inkB float64) {
			x := (gutter + float64(base-vs)*colW) * scale
			bd, _, ok := protFace.GlyphBounds([]rune(glyphs[base])[0])
			if !ok {
				t.Fatalf("no glyph bounds for %q", glyphs[base])
			}
			return x + float64(bd.Min.X)/64, x + float64(bd.Max.X)/64,
				baseline + float64(bd.Min.Y)/64, baseline + float64(bd.Max.Y)/64
		}
		_, rA, topA, botA := inkOf(baseA)
		lB, _, topB, botB := inkOf(baseB)
		y0 = int(math.Ceil(math.Min(topA, topB))) + 2
		y1 = int(math.Floor(math.Max(botA, botB))) - 1
		return (rA + lB) / 2, int(rA) + 1, int(lB), y0, y1
	}
	// scanArc returns the extreme marker columns inside the gap band
	// [x0, x1) × [y0, y1) — the arc's ink — and fails the test when the
	// band is empty (no separator arc drawn).
	scanArc := func(img *image.RGBA, x0, x1, y0, y1 int) (minC, maxC int) {
		minC, maxC = -1, -1
		for x := x0; x < x1; x++ {
			for y := y0; y < y1 && y < img.Bounds().Max.Y; y++ {
				if eqColor(img.RGBAAt(x, y), panelMarker) {
					if minC < 0 || x < minC {
						minC = x
					}
					if x > maxC {
						maxC = x
					}
				}
			}
		}
		if minC < 0 {
			t.Fatalf("missing separator arc in the gap band [%d,%d) × [%d,%d)", x0, x1, y0, y1)
		}
		return minC, maxC
	}
	build := func(id string, dir dnadata.Direction) *proteinStrip {
		f := dnadata.Feature{
			ID: id, Type: "CDS", Direction: dir,
			Intervals:   []dnadata.Interval{{Start: 3, End: 23}},
			Translation: "pvNmok",
		}
		strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
		if strip.track.Fallback != mapgeom.ProteinFallbackNone {
			t.Fatalf("feature %s: fallback = %v, want none", id, strip.track.Fallback)
		}
		return strip
	}
	p := &DetailsPanel{}

	// Forward strand: the arc between the letters on the anchors 6 and 9
	// bulges right — its ink reaches at least one pixel right of the gap
	// midpoint and stays right of it.
	fwd := build("1", dnadata.DirectionForward)
	imgFwd := image.NewRGBA(image.Rect(0, 0, 400, 80))
	p.drawProteinStrip(imgFwd, pl, scale, vs, 25, stripY, fwd, false, true)
	xmF, x0F, x1F, yF0, yF1 := arcGap(fwd, 6, 9)
	minF, maxF := scanArc(imgFwd, x0F, x1F, yF0, yF1)
	if float64(maxF)-xmF < 1.0 {
		t.Errorf("forward arc: apex at column %d does not bulge right of the gap midpoint %.2f", maxF, xmF)
	}
	if float64(minF) < xmF-1.0 {
		t.Errorf("forward arc: ink at column %d reaches left of the gap midpoint %.2f", minF, xmF)
	}

	// Reverse strand: the mirrored pair (the letters on the anchors 10 and
	// 13) bulges left — its ink reaches at least one pixel left of the gap
	// midpoint and stays right of it.
	rev := build("2", dnadata.DirectionReverse)
	imgRev := image.NewRGBA(image.Rect(0, 0, 400, 80))
	p.drawProteinStrip(imgRev, pl, scale, vs, 25, stripY, rev, false, true)
	xmR, x0R, x1R, yR0, yR1 := arcGap(rev, 10, 13)
	minR, maxR := scanArc(imgRev, x0R, x1R, yR0, yR1)
	if xmR-float64(minR) < 1.0 {
		t.Errorf("reverse arc: apex at column %d does not bulge left of the gap midpoint %.2f", minR, xmR)
	}
	if float64(maxR) > xmR+1.0 {
		t.Errorf("reverse arc: ink at column %d reaches right of the gap midpoint %.2f", maxR, xmR)
	}
}

// TestDrawProtArcBulgeDirection checks the arc primitive itself: the
// parabola between two rows bulges toward the reading direction — right
// for dir +1 (forward), left for dir -1 (reverse) — and stays inside the
// bulge span and the row span it is given.
func TestDrawProtArcBulgeDirection(t *testing.T) {
	markerBounds := func(img *image.RGBA) (minC, maxC, minR, maxR int) {
		minC, maxC, minR, maxR = -1, -1, -1, -1
		for y := 0; y < img.Bounds().Max.Y; y++ {
			for x := 0; x < img.Bounds().Max.X; x++ {
				if eqColor(img.RGBAAt(x, y), panelMarker) {
					if minC < 0 || x < minC {
						minC = x
					}
					if x > maxC {
						maxC = x
					}
					if minR < 0 || y < minR {
						minR = y
					}
					if y > maxR {
						maxR = y
					}
				}
			}
		}
		return minC, maxC, minR, maxR
	}

	// Forward arc: xm = 20, bulge 3 → the ink spans columns [20,23] and
	// the apex reaches column 22 or 23; nothing paints left of the
	// midpoint or outside the row span.
	imgF := image.NewRGBA(image.Rect(0, 0, 40, 40))
	drawProtArc(imgF, 20, 5, 25, 3, 1, panelMarker)
	minCF, maxCF, minRF, maxRF := markerBounds(imgF)
	if minCF < 20 || maxCF > 23 || maxCF < 22 {
		t.Errorf("forward arc: columns [%d,%d], want the bulge right of 20 inside [20,23] with the apex reached", minCF, maxCF)
	}
	if minRF < 5 || maxRF > 25 {
		t.Errorf("forward arc: rows [%d,%d], want the ink inside the row span [5,25]", minRF, maxRF)
	}

	// Reverse arc: the same span bulges left — the ink spans columns
	// [17,20], the apex reaches column 18 or 17 and nothing paints right
	// of the midpoint.
	imgR := image.NewRGBA(image.Rect(0, 0, 40, 40))
	drawProtArc(imgR, 20, 5, 25, 3, -1, panelMarker)
	minCR, maxCR, minRR, maxRR := markerBounds(imgR)
	if maxCR > 20 || minCR < 17 || minCR > 18 {
		t.Errorf("reverse arc: columns [%d,%d], want the bulge left of 20 inside [17,20] with the apex reached", minCR, maxCR)
	}
	if minRR < 5 || maxRR > 25 {
		t.Errorf("reverse arc: rows [%d,%d], want the ink inside the row span [5,25]", minRR, maxRR)
	}
}

// TestProteinStripFramedRowsAtScales renders one framed row per strand
// straight into a synthetic row image at 1x and 2x and checks the frame
// structure at both device scales: the frame stands protFramePad*scale
// outside the run's anchor cell edges, the separator arc sits between the
// first two letters in the letter rows, the C label paints on its normal
// cell outside the frame and the restored N-terminal marker falls back to
// the edge subline on its own glyph's column — the marker ink stands
// there and nowhere left of the frame, while the letters' own N glyph
// stays drawn in text colour. The mock features carry the same six-letter text on
// both strands so the mirrored geometry is compared across the strands.
func TestProteinStripFramedRowsAtScales(t *testing.T) {
	faces := testFaces(t)
	const gutter, colW = 12.0, 10.0 // wide enough for the arc to resolve at both scales
	const stripY = 4.0
	protTermTop, _ := protStripBox(panelProtPx)
	for _, scale := range []float64{1.0, 2.0} {
		protFace, err := faces.MonoFace(panelProtPx * scale)
		if err != nil {
			t.Fatalf("mono face: %v", err)
		}
		pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
			protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}
		for _, c := range []struct {
			id     string
			dir    dnadata.Direction
			lo, hi int
		}{
			{"fwd", dnadata.DirectionForward, 3, 23},
			{"rev", dnadata.DirectionReverse, 30, 50},
		} {
			f := dnadata.Feature{
				ID: c.id, Type: "CDS", Direction: c.dir,
				Intervals:   []dnadata.Interval{{Start: c.lo, End: c.hi}},
				Translation: "pvNmok",
			}
			strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
			if strip.track.Fallback != mapgeom.ProteinFallbackNone {
				t.Fatalf("%s scale %.0fx: fallback = %v, want none", c.id, scale, strip.track.Fallback)
			}
			anchors := stripAnchors(strip.track)
			reverse := c.dir == dnadata.DirectionReverse
			cCell := proteinTermCell(strip.track, reverse)
			img := image.NewRGBA(image.Rect(0, 0, 600, 80))
			p := &DetailsPanel{}
			p.drawProteinStrip(img, pl, scale, c.lo, c.hi, stripY, strip, false, true)

			// The frame stands protFramePad*scale outside the run's anchor
			// cell edges.
			padDev := protFramePad * scale
			x0 := int(math.Floor((gutter+float64(anchors[0]-c.lo)*colW)*scale - padDev))
			x1 := int(math.Ceil((gutter+float64(anchors[len(anchors)-1]-c.lo+1)*colW)*scale + padDev))
			assertFrameEdges(t, img, scale, c.lo, x0, x1)

			// The separator arc between the first two sorted letters sits
			// inside the frame, in the letter rows, left of the second
			// arc's position.
			y0, y1 := letterInkRows(protFace, scale, stripY,
				strip.track.Glyphs[0].Letter+strip.track.Glyphs[1].Letter)
			if !bandHasInk(img, x0+4, x0+int(2.5*colW*scale), y0, y1) {
				t.Errorf("%s scale %.0fx: missing separator arc between the first two letters", c.id, scale)
			}

			// The N-terminal marker is restored: its cell lies outside the
			// row window here (the window starts at the first codon), so
			// it falls back to the edge subline on its own glyph's column
			// — the marker ink stands on the subline band at the NBase
			// cell and nowhere else there.
			nMarkerBase := strip.track.NBase
			subY := sublineTop(pl, scale, stripY)
			for base := c.lo; base < c.hi; base++ {
				got := cellHasInkBand(img, scale, gutter, colW, c.lo, base, subY, img.Bounds().Max.Y)
				if got != (base == nMarkerBase) {
					t.Errorf("%s scale %.0fx: subline ink at cell %d (want %v): got %v", c.id, scale, base, base == nMarkerBase, got)
				}
			}
			// Nothing paints left of the frame in any row above the subline.
			for x := x0 - 6; x < x0; x++ {
				for y := 0; y < subY; y++ {
					if img.RGBAAt(x, y).A > 0 {
						t.Fatalf("%s scale %.0fx: ink left of the frame at (%d,%d)", c.id, scale, x, y)
					}
				}
			}

			// The C label paints on its normal cell, outside the frame, and
			// the letters — including the literal N glyph of the text —
			// stay drawn (antialiasing-safe ink checks).
			if !cellHasGlyphInk(img, scale, gutter, colW, c.lo, cCell) {
				t.Errorf("%s scale %.0fx: missing C label on its normal cell", c.id, scale)
			}
			if !cellHasGlyphInk(img, scale, gutter, colW, c.lo, anchors[0]) {
				t.Errorf("%s scale %.0fx: missing the first letter's ink", c.id, scale)
			}
			var nBase = -1
			for _, g := range strip.track.Glyphs {
				if g.Letter == "N" {
					nBase = g.Base
				}
			}
			if nBase < 0 {
				t.Fatalf("%s scale %.0fx: no N glyph in the track", c.id, scale)
			}
			if !cellHasGlyphInk(img, scale, gutter, colW, c.lo, nBase) {
				t.Errorf("%s scale %.0fx: the N glyph of the protein text is missing", c.id, scale)
			}
		}
	}
}

// TestProteinDisplayLetterCodes checks the display alias table of the
// protein strip: standard letters map to the conventional one-letter and
// title-case three-letter codes regardless of the imported case, and
// characters without a standard code — the stop '*', X, B, Z, U, O —
// together with multi-character tokens pass through unchanged in both
// modes, so no glyph the file carried is ever substituted or dropped.
func TestProteinDisplayLetterCodes(t *testing.T) {
	cases := []struct{ raw, one, three string }{
		{"A", "A", "Ala"}, {"a", "A", "Ala"},
		{"G", "G", "Gly"}, {"g", "G", "Gly"},
		{"N", "N", "Asn"}, {"n", "N", "Asn"},
		{"*", "*", "*"}, {"X", "X", "X"}, {"B", "B", "B"},
		{"Z", "Z", "Z"}, {"U", "U", "U"}, {"O", "O", "O"},
		{"sec", "sec", "sec"},
	}
	for _, c := range cases {
		if got := proteinDisplayLetter(c.raw, false); got != c.one {
			t.Errorf("proteinDisplayLetter(%q, false) = %q, want %q", c.raw, got, c.one)
		}
		if got := proteinDisplayLetter(c.raw, true); got != c.three {
			t.Errorf("proteinDisplayLetter(%q, true) = %q, want %q", c.raw, got, c.three)
		}
	}
}

// TestProteinFrameArcsMeetBorders checks the separator arcs connect
// exactly to the frame borders on both strands: in the column band of
// the first arc, every row between the frame's top and bottom border
// rows carries marker ink — there is no gap between an arc end and the
// border row it must touch.
func TestProteinFrameArcsMeetBorders(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}
	const stripY = 4.0
	for _, c := range []struct {
		id  string
		dir dnadata.Direction
	}{{"fwd", dnadata.DirectionForward}, {"rev", dnadata.DirectionReverse}} {
		f := dnadata.Feature{
			ID: c.id, Type: "CDS", Direction: c.dir,
			Intervals:   []dnadata.Interval{{Start: 3, End: 23}},
			Translation: "pvNmok",
		}
		strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
		if strip.track.Fallback != mapgeom.ProteinFallbackNone {
			t.Fatalf("%s: fallback = %v, want none", c.id, strip.track.Fallback)
		}
		img := image.NewRGBA(image.Rect(0, 0, 400, 80))
		p := &DetailsPanel{}
		p.drawProteinStrip(img, pl, scale, 3, 23, stripY, strip, false, true)

		// The frame's border rows: the marker rows of the left border
		// column. The window starts at the first codon, so both terminal
		// markers stay away from this band (the N marker falls back to
		// the subline below the frame, the C marker paints far right).
		padDev := protFramePad * scale
		first := strip.track.Glyphs[0].Base
		x0 := int(math.Floor((gutter+float64(first-3)*colW)*scale - padDev))
		topRow, botRow := -1, -1
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if eqColor(img.RGBAAt(x0, y), panelMarker) {
				if topRow < 0 {
					topRow = y
				}
				botRow = y
			}
		}
		if topRow < 0 || botRow <= topRow {
			t.Fatalf("%s: no frame border rows at column %d", c.id, x0)
		}
		// The arc band: the first two anchor cells plus the codon-slot
		// gap between them (the arc bulges into the middle of the gap),
		// clear of the frame's one-pixel left border column.
		bx0, bx1 := x0+2, x0+2+int(3*colW*scale)
		for y := topRow; y <= botRow; y++ {
			if !bandHasColor(img, bx0, bx1, y, y+1, panelMarker) {
				t.Errorf("%s: gap between an arc end and the border at row %d", c.id, y)
			}
		}
	}
}

// TestProteinTerminalMarkersToggle checks the single terminal toggle on
// both strands with the markers' two placements: with the toggle on the
// N marker falls back to the edge subline on its glyph's column (its
// cell lies outside the window) and the C marker paints on its normal
// cell inside the window; with the toggle off neither marker paints
// anywhere — the subline stays empty and the C cell stays clean.
func TestProteinTerminalMarkersToggle(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}
	const stripY = 4.0
	subY := sublineTop(pl, scale, stripY)
	for _, c := range []struct {
		id    string
		dir   dnadata.Direction
		nCell int // the N marker's subline column
		cCell int // the C marker's normal cell
	}{
		{"fwd", dnadata.DirectionForward, 3, 21},
		{"rev", dnadata.DirectionReverse, 22, 4},
	} {
		f := dnadata.Feature{
			ID: c.id, Type: "CDS", Direction: c.dir,
			Intervals:   []dnadata.Interval{{Start: 3, End: 23}},
			Translation: "pvNmok",
		}
		strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
		if strip.track.Fallback != mapgeom.ProteinFallbackNone {
			t.Fatalf("%s: fallback = %v, want none", c.id, strip.track.Fallback)
		}

		// Toggle on: the N marker on the subline, the C marker on its
		// normal cell.
		img := image.NewRGBA(image.Rect(0, 0, 400, 80))
		p := &DetailsPanel{}
		p.drawProteinStrip(img, pl, scale, 3, 23, stripY, strip, false, true)
		for base := 3; base < 23; base++ {
			got := cellHasInkBand(img, scale, gutter, colW, 3, base, subY, img.Bounds().Max.Y)
			if got != (base == c.nCell) {
				t.Errorf("%s: subline ink at cell %d (want %v): got %v", c.id, base, base == c.nCell, got)
			}
		}
		if !cellHasInkBand(img, scale, gutter, colW, 3, c.cCell, 0, subY) {
			t.Errorf("%s: missing the C marker on its normal cell %d", c.id, c.cCell)
		}

		// Toggle off: no marker anywhere — the subline band is empty and
		// the C cell on the letter line stays clean.
		imgOff := image.NewRGBA(image.Rect(0, 0, 400, 80))
		p.drawProteinStrip(imgOff, pl, scale, 3, 23, stripY, strip, false, false)
		for y := subY; y < imgOff.Bounds().Max.Y; y++ {
			for x := 0; x < imgOff.Bounds().Max.X; x++ {
				if imgOff.RGBAAt(x, y).A != 0 {
					t.Fatalf("%s: subline ink at (%d,%d) with the markers hidden", c.id, x, y)
				}
			}
		}
		if cellHasInkBand(imgOff, scale, gutter, colW, 3, c.cCell, 0, subY) {
			t.Errorf("%s: marker ink at the C cell %d with the markers hidden", c.id, c.cCell)
		}
	}
}

// TestProteinTerminalCollisionKeepsOneMarker checks the collision rule
// at a row edge: a one-codon protein whose row window holds its single
// glyph puts both marker cells outside the window — both markers fall
// back to the same subline column, the C marker keeps the column and
// the N marker is skipped, so the subline carries exactly one marker
// and the N marker's own cell stays unpainted.
func TestProteinTerminalCollisionKeepsOneMarker(t *testing.T) {
	faces := testFaces(t)
	scale := 2.0
	protFace, err := faces.MonoFace(panelProtPx * scale)
	if err != nil {
		t.Fatalf("mono face: %v", err)
	}
	const gutter, colW = 12.0, 6.0
	protTermTop, _ := protStripBox(panelProtPx)
	pl := &panelLayout{prot: protFace, gutter: gutter, colW: colW,
		protPx: panelProtPx, protTermTop: protTermTop, protH: panelProtH}
	const stripY = 4.0
	f := dnadata.Feature{
		ID: "one", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 3, End: 6}},
		Translation: "M",
	}
	strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
	if strip.track.Fallback != mapgeom.ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", strip.track.Fallback)
	}
	if strip.track.NBase != strip.track.CBase {
		t.Fatalf("NBase %d != CBase %d: the test needs a one-codon protein", strip.track.NBase, strip.track.CBase)
	}
	img := image.NewRGBA(image.Rect(0, 0, 200, 80))
	p := &DetailsPanel{}
	// The window holds the glyph (base 3) but neither marker cell
	// (0 and 6): both markers would fall back to the subline column 3.
	p.drawProteinStrip(img, pl, scale, 2, 4, stripY, strip, false, true)

	// The frame still frames the single glyph: the anchor cell sits at
	// columns 36..48 and the frame stands protFramePad*scale outside it
	// at columns 32 and 52.
	assertFrameEdges(t, img, scale, 2, 32, 52)
	// The subline carries exactly one marker — on the shared column 3.
	subY := sublineTop(pl, scale, stripY)
	for base := 2; base < 4; base++ {
		got := cellHasInkBand(img, scale, gutter, colW, 2, base, subY, img.Bounds().Max.Y)
		if got != (base == 3) {
			t.Errorf("subline ink at cell %d (want %v): got %v", base, base == 3, got)
		}
	}
	// The N marker's own cell (0) stays unpainted: the skipped marker
	// leaves no trace outside the shared column.
	if cellHasInk(img, scale, gutter, colW, 2, 0) {
		t.Error("ink at the N marker's own cell 0: the skipped marker painted anyway")
	}
}
