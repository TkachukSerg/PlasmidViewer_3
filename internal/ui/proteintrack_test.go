package ui

import (
	"image"
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// The protein strip tests (spec §9): the imported /translation text of
// the selected CDS is drawn on the details-panel coordinate ruler — the
// letters on the columns of their codon anchors, framed per visible row
// segment with separator arcs pointing at the reading direction and the
// C-terminal label outside the frame (no standalone N label is drawn) —
// and every metadata case that cannot be tied to coordinates keeps the
// raw text with a short explanation instead of a misleading track. The
// mock record is neutral: placeholder bases, sentinel letters, no
// sequence is read and no translation is computed.

// mockProteinRecord builds the neutral mock record of the strip tests:
// feature 1 is a forward CDS whose 6-letter text fills exactly its codon
// space, feature 2 the same text on the reverse strand, feature 3 a CDS
// whose text claims one letter past its codon space and feature 4 a
// non-CDS annotation carrying no translation.
func mockProteinRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "pv-prot",
		Topology: dnadata.TopologyLinear,
		Sequence: demo.PlaceholderSequence(100),
		Features: []dnadata.Feature{
			{ID: "1", Name: "Участок мок-1", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 0, End: 20}}, Translation: "pv-mok"},
			{ID: "2", Name: "Участок мок-2", Type: "CDS", Direction: dnadata.DirectionReverse,
				Intervals: []dnadata.Interval{{Start: 30, End: 50}}, Translation: "pv-mok"},
			{ID: "3", Name: "Участок мок-3", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 60, End: 80}}, Translation: "pv-mok-1"},
			{ID: "4", Name: "Участок мок-4", Type: "gene", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 20, End: 30}}},
		},
	}
}

// proteinPanel builds the standard test window with the mock record and
// captures the first frame.
func proteinPanel(t *testing.T, w, h float32) (*Controller, fyne.Window, *Controls) {
	t.Helper()
	faces := testFaces(t)
	ctrl := NewController(mockProteinRecord())
	win := test.NewApp().NewWindow("protein")
	content, ctl := NewContentControls(ctrl, faces)
	win.SetContent(content)
	win.Resize(fyne.NewSize(w, h))
	win.Show()
	win.Canvas().Capture()
	return ctrl, win, ctl
}

func stripAnchors(track mapgeom.ProteinTrack) []int {
	out := make([]int, len(track.Glyphs))
	for i, g := range track.Glyphs {
		out[i] = g.Base
	}
	return out
}

// TestProteinStripFollowsSelection checks the strip state through the
// selection: the drawable track of the selected CDS with its codon-anchor
// coordinates on both strands, and no strip for a non-CDS annotation, for
// an empty selection or while the layer is hidden.
func TestProteinStripFollowsSelection(t *testing.T) {
	ctrl, win, ctl := proteinPanel(t, 1280, 800)
	p := ctl.Details

	// No selection: no strip, and the band geometry keeps the flag off.
	if p.prot != nil {
		t.Fatalf("no selection: strip = %+v, want none", p.prot)
	}
	if p.bandsKey.prot {
		t.Fatal("no selection: band geometry reserved the strip height")
	}

	// Forward CDS: six letters on the codon anchors 0,3,...,15; the N
	// anchor is the first codon base, the C anchor the last one.
	ctrl.Select("1")
	win.Canvas().Capture()
	if p.prot == nil {
		t.Fatal("selected CDS: no strip")
	}
	tr := p.prot.track
	if tr.Fallback != mapgeom.ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", tr.Fallback)
	}
	if want := []int{0, 3, 6, 9, 12, 15}; !eqInts(stripAnchors(tr), want) {
		t.Errorf("anchors = %v, want %v", stripAnchors(tr), want)
	}
	if tr.NBase != 0 || tr.CBase != 15 {
		t.Errorf("N/C anchors = %d/%d, want 0/15", tr.NBase, tr.CBase)
	}
	if !p.bandsKey.prot {
		t.Fatal("band geometry did not reserve the strip height")
	}

	// Reverse CDS: the same text reads from the high-coordinate end; the
	// anchors stay sorted ascending, the N/C anchors follow the strand.
	ctrl.Select("2")
	win.Canvas().Capture()
	tr = p.prot.track
	if want := []int{34, 37, 40, 43, 46, 49}; !eqInts(stripAnchors(tr), want) {
		t.Errorf("reverse anchors = %v, want %v", stripAnchors(tr), want)
	}
	if tr.NBase != 49 || tr.CBase != 34 {
		t.Errorf("reverse N/C anchors = %d/%d, want 49/34", tr.NBase, tr.CBase)
	}

	// Non-CDS annotation: no strip even though the layer is visible.
	ctrl.Select("4")
	win.Canvas().Capture()
	if p.prot != nil {
		t.Fatalf("gene feature: strip = %+v, want none", p.prot)
	}
	if p.bandsKey.prot {
		t.Fatal("gene feature: band geometry reserved the strip height")
	}

	// Empty selection: the strip goes away with the cache flag.
	ctrl.Select("")
	win.Canvas().Capture()
	if p.prot != nil || p.bandsKey.prot {
		t.Fatalf("empty selection: strip/flag = %v/%v, want none/false", p.prot, p.bandsKey.prot)
	}
}

// TestProteinStripFallbackKeepsText checks the inconsistent-metadata case:
// a text claiming more letters than the codon space provides keeps the raw
// text with the measured lengths and a brief Russian explanation instead
// of a misleading aligned track.
func TestProteinStripFallbackKeepsText(t *testing.T) {
	ctrl, win, ctl := proteinPanel(t, 1280, 800)
	ctrl.Select("3") // [60,80): 6 slots, 8-letter text
	win.Canvas().Capture()
	p := ctl.Details
	if p.prot == nil {
		t.Fatal("selected CDS with an inconsistent text: no strip")
	}
	tr := p.prot.track
	if tr.Fallback != mapgeom.ProteinFallbackTooLong {
		t.Fatalf("fallback = %v, want TooLong", tr.Fallback)
	}
	if tr.TextLen != 8 || tr.Slots != 6 {
		t.Errorf("TextLen/Slots = %d/%d, want 8/6", tr.TextLen, tr.Slots)
	}
	if len(tr.Glyphs) != 0 {
		t.Errorf("fallback strip carries %d glyphs, want none", len(tr.Glyphs))
	}
	if got := p.prot.feat.Translation; got != "pv-mok-1" {
		t.Errorf("kept text = %q, want the sentinel verbatim", got)
	}
	// The explanation carries the measured lengths and stays a Russian
	// panel-level wording (mapgeom holds only the reason code).
	reason := proteinFallbackText(LanguageRussian, tr.Fallback, tr.TextLen, tr.Slots)
	if !strings.Contains(reason, "8") || !strings.Contains(reason, "6") {
		t.Errorf("explanation = %q, want it to carry the measured lengths", reason)
	}
}

// TestProteinStripHiddenCases checks the cases where the strip must not
// draw: a hidden annotation layer keeps the selection but hides the strip,
// and compact mode hides it together with the sequence letters while the
// panel stays usable.
func TestProteinStripHiddenCases(t *testing.T) {
	ctrl, win, ctl := proteinPanel(t, 1280, 800)
	p := ctl.Details
	ctrl.Select("1")
	win.Canvas().Capture()
	if p.prot == nil {
		t.Fatal("selected CDS: no strip")
	}

	// Hidden layer: the selection stays (SelectedHidden) and the strip
	// goes away; showing the layer again brings it back.
	ctrl.SetAnnGroupVisible("CDS", false)
	win.Canvas().Capture()
	if !ctrl.SelectedHidden() {
		t.Fatal("hidden layer: selection is no longer reported hidden")
	}
	if p.prot != nil {
		t.Fatalf("hidden layer: strip = %+v, want none", p.prot)
	}
	ctrl.SetAnnGroupVisible("CDS", true)
	win.Canvas().Capture()
	if p.prot == nil {
		t.Fatal("shown layer: strip did not come back")
	}

	// Compact mode: letters hide like the sequence letters, the panel
	// keeps at least one full row.
	ctrl.SetSeqScalePct(SeqScaleMin)
	win.Canvas().Capture()
	if p.prot != nil {
		t.Fatalf("compact mode: strip = %+v, want none", p.prot)
	}
	if p.visibleRows < 1 {
		t.Fatalf("compact mode: panel shows %d rows, want at least 1", p.visibleRows)
	}
}

// TestProteinStripDrawsGlyphsOnColumns checks the coordinate placement at
// the drawing level: every letter lands on the column of its codon anchor
// — the N glyph of the text included, the standalone N-terminal label is
// gone — the framed run hugs its letters, the separator arcs stay between
// the letters inside the frame, the C label stays visibly outside the
// frame, and a letter whose anchor lies outside the row window belongs to
// another row — the windows are disjoint, so each glyph is drawn exactly
// once even when the codon span crosses a visual row break.
func TestProteinStripDrawsGlyphsOnColumns(t *testing.T) {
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

	// Feature at [3,23): anchors 3,6,...,18 — the text carries an N glyph
	// (anchor 6) so the test pins that the amino-acid N stays drawn while
	// the standalone N-terminal label is gone. The last codon crosses the
	// visual row break at base 20.
	f := dnadata.Feature{
		ID: "1", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 3, End: 23}},
		Translation: "pvNmok",
	}
	strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
	if strip.track.Fallback != mapgeom.ProteinFallbackNone {
		t.Fatalf("fallback = %v, want none", strip.track.Fallback)
	}
	if strip.track.CBase != 18 {
		t.Fatalf("CBase = %d, want 18", strip.track.CBase)
	}
	// The letters' ink lives exactly on the anchor cells and nothing else
	// paints in the letters' colour; the restored N-terminal marker paints
	// in marker colour on its own cell, left of the frame.
	anchors := map[int]bool{3: true, 6: true, 9: true, 12: true, 15: true, 18: true}

	// Row window [0,20): the letters of the anchors 3..18 in one framed
	// run; the C label's cell (21) lies past the window, so the C label
	// falls back to the edge subline on its own glyph's column (18).
	img := image.NewRGBA(image.Rect(0, 0, 400, 60))
	p := &DetailsPanel{}
	p.drawProteinStrip(img, pl, scale, 0, 20, 4.0, strip, false, true)
	for base := 0; base < 20; base++ {
		got := cellHasColor(img, scale, gutter, colW, 0, base, 0, img.Bounds().Max.Y, panelText)
		if got != anchors[base] {
			t.Errorf("row window [0,20): letter ink at cell %d = %v, want %v", base, got, anchors[base])
		}
	}
	// The frame spans the full column cells of the run's anchors, standing
	// protFramePad*scale outward: its edges stand at columns 56 and 255.
	// The N-terminal marker's cell (0) lies inside the window, so the
	// marker paints on its own cell — left of the frame — and the band
	// between the marker cell and the frame stays clean.
	assertFrameEdges(t, img, scale, 0, 56, 256)
	if !cellHasColor(img, scale, gutter, colW, 0, 0, 0, img.Bounds().Max.Y, panelMarker) {
		t.Error("row window [0,20): missing the N-terminal marker on cell 0")
	}
	for x := 36; x < 56; x++ {
		for y := 0; y < img.Bounds().Max.Y; y++ {
			if img.RGBAAt(x, y).A > 0 {
				t.Fatalf("unexpected ink between the N marker and the frame at (%d,%d)", x, y)
			}
		}
	}
	// The separator arcs stay inside the frame, between the letters: the
	// band between the frame's left edge and the third letter's cell
	// carries marker ink in the letter rows — the p→v separator arc (the
	// frame's edges lie outside the band, its top and bottom edges above
	// and below the letter rows).
	arcY0, arcY1 := letterInkRows(protFace, scale, 4.0, "pv")
	if !bandHasColor(img, 64, 92, arcY0, arcY1, panelMarker) {
		t.Error("row window [0,20): missing separator arc between the first two letters")
	}
	// The C label stays visibly outside the frame: the edge subline ink
	// lies only on the cell of its own glyph (18), below the frame.
	sublineOnly(t, img, scale, gutter, colW, 0, 20, 18, sublineTop(pl, scale, 4.0))
	if cellHasInk(img, scale, gutter, colW, 0, 21) {
		t.Error("row window [0,20): unexpected ink at the C cell outside the window")
	}

	// Row window [0,25): the C label's cell (21) lies inside the window,
	// so the C label paints on its normal cell — one column past the
	// frame's right edge, with a clean gap between them.
	imgWide := image.NewRGBA(image.Rect(0, 0, 400, 60))
	p.drawProteinStrip(imgWide, pl, scale, 0, 25, 4.0, strip, false, true)
	assertFrameEdges(t, imgWide, scale, 0, 56, 256)
	if !cellHasColor(imgWide, scale, gutter, colW, 0, 21, 0, imgWide.Bounds().Max.Y, panelMarker) {
		t.Error("row window [0,25): missing C label on its normal cell")
	}
	// The frame right edge stands at column 255 and the C cell starts at
	// column 276: the gap between them stays clean, so the C label is
	// visibly outside the frame.
	for x := 256; x < 276; x++ {
		for y := 0; y < imgWide.Bounds().Max.Y; y++ {
			if imgWide.RGBAAt(x, y).A != 0 {
				t.Fatalf("ink between the frame and the C label at (%d,%d)", x, y)
			}
		}
	}

	// Row window [20,40): no glyph anchor lies inside it — no run, no
	// frame, no arcs — only the C label's cell (21).
	img2 := image.NewRGBA(image.Rect(0, 0, 400, 60))
	p.drawProteinStrip(img2, pl, scale, 20, 40, 4.0, strip, false, true)
	ink2 := func(base int) bool { return cellHasInk(img2, scale, gutter, colW, 20, base) }
	if !ink2(21) {
		t.Error("row window [20,40): missing C label")
	}
	for _, base := range []int{2, 3, 18, 20, 22, 24} {
		if ink2(base) {
			t.Errorf("row window [20,40): unexpected ink at the cell of base %d", base)
		}
	}
	// With no letters in the row there is no frame either: nothing paints
	// below the letter line (the edge subline stays empty).
	for y := 44; y < img2.Bounds().Max.Y; y++ {
		for x := 0; x < img2.Bounds().Max.X; x++ {
			if img2.RGBAAt(x, y).A != 0 {
				t.Fatalf("row window [20,40): ink below the letter line at (%d,%d)", x, y)
			}
		}
	}
}

// TestProteinStripEdgeTerminalLabels checks the edge fallback of the
// edge terminal markers: when their normal cells lie outside the row
// window — at
// the record end or at a panel scroll edge — while the terminal glyph
// itself is visible in the row, the marker falls back to the reserved
// edge subline on the glyph's own column instead of disappearing. The
// frame keeps clear of the subline ink so the markers stay visibly
// outside it. Cases: a forward CDS at the record origin (C cell inside
// the window, N falls back to the subline), a forward CDS at the record
// end (C cell past the last base → subline, N marker on its own cell)
// and a reverse join crossing the origin (the low row falls back to the
// N subline, the high row keeps the C label on its normal cell).
func TestProteinStripEdgeTerminalLabels(t *testing.T) {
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
	const stripY = 4.0
	// Device pixel band of the edge subline at scale 2: the ink top from
	// the renderer's own subline metric plus the measured ink depth of the
	// subline (the C glyph's ink box, ~12 rows at this scale, with a slack
	// margin). The band isolates the subline ink from every letter and
	// frame ink: drawProteinFrame clamps the frame bottom above the
	// subline ink top.
	subY0 := int(math.Floor(protSublineInkTop(protFace, scale, stripY+protTermTop)))
	subY1 := subY0 + 14

	build := func(f dnadata.Feature) *proteinStrip {
		strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
		if strip.track.Fallback != mapgeom.ProteinFallbackNone {
			t.Fatalf("feature %s: fallback = %v, want none", f.ID, strip.track.Fallback)
		}
		return strip
	}
	render := func(strip *proteinStrip, vs, ve int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 400, 80))
		p := &DetailsPanel{}
		p.drawProteinStrip(img, pl, scale, vs, ve, stripY, strip, false, true)
		return img
	}
	// At scale 2 the strip geometry reserves protStripH(2) logical rows;
	// the letters and the edge subline sit inside the logical strip box —
	// nothing may be painted below the reserved strip.
	stripBottom := int((stripY + protStripH(scale, panelProtPx, panelProtH)) * scale)
	assertBounded := func(img *image.RGBA) {
		t.Helper()
		for y := stripBottom; y < img.Bounds().Max.Y; y++ {
			for x := 0; x < img.Bounds().Max.X; x++ {
				if img.RGBAAt(x, y).A != 0 {
					t.Fatalf("ink painted below the reserved strip at (%d,%d)", x, y)
				}
			}
		}
	}
	// bandEmpty checks that the subline band stays completely empty — the
	// rows with no terminal marker fallback and no frame bottom edge.
	bandEmpty := func(img *image.RGBA) {
		t.Helper()
		for y := subY0; y < subY1 && y < img.Bounds().Max.Y; y++ {
			for x := 0; x < img.Bounds().Max.X; x++ {
				if img.RGBAAt(x, y).A != 0 {
					t.Fatalf("ink in the subline band at (%d,%d): the edge subline must stay empty here", x, y)
				}
			}
		}
	}
	sublineOnly := func(img *image.RGBA, vs, ve int, want int) {
		t.Helper()
		for base := vs; base < ve; base++ {
			got := cellHasColor(img, scale, gutter, colW, vs, base, subY0, subY1, panelMarker)
			if got != (base == want) {
				t.Errorf("subline ink at cell %d (want %v): got %v", base, base == want, got)
			}
		}
	}

	// Forward CDS at the record origin: the C cell lies inside the window,
	// so the C label stays on its normal cell; the N marker's cell (-3)
	// lies outside it, so the N marker falls back to the subline on its
	// own glyph's column (cell 0).
	origin := build(dnadata.Feature{
		ID: "origin", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 0, End: 20}},
		Translation: "pv-mok",
	})
	imgOrigin := render(origin, 0, 20)
	assertBounded(imgOrigin)
	sublineOnly(imgOrigin, 0, 20, 0)
	if !cellHasInk(imgOrigin, scale, gutter, colW, 0, 18) {
		t.Error("origin CDS: the normal C label must stay on its cell")
	}

	// Forward CDS at the record end: the C cell lies past the last base,
	// so the C label falls back to the subline on its own glyph's column.
	// The N marker's cell (31) lies inside the window, so the N marker
	// stands on its own cell and the frame bottom stays above the subline
	// ink.
	end := build(dnadata.Feature{
		ID: "end", Type: "CDS", Direction: dnadata.DirectionForward,
		Intervals:   []dnadata.Interval{{Start: 34, End: 40}},
		Translation: "pv",
	})
	imgEnd := render(end, 20, 40)
	assertBounded(imgEnd)
	sublineOnly(imgEnd, 20, 40, 37)
	if !cellHasColor(imgEnd, scale, gutter, colW, 20, 31, 0, subY0, panelMarker) {
		t.Error("end CDS: missing the N-terminal marker on its own cell 31")
	}
	if cellHasInkBand(imgEnd, scale, gutter, colW, 20, 32, 0, subY0) {
		t.Error("end CDS: unexpected ink at cell 32 between the N marker and the frame")
	}
	// The frame bottom edge stands above the subline ink inside the run's
	// column span 192..239 — the C label sits visibly outside the frame.
	// (sublineOnly above checks the subline band carries only the C
	// label's ink, so a frame crossing it would fail there too.)
	frameBot := -1
	for y := 0; y < subY0 && y < imgEnd.Bounds().Max.Y; y++ {
		for x := 192; x < 240; x++ {
			if eqColor(imgEnd.RGBAAt(x, y), panelMarker) {
				frameBot = y
			}
		}
	}
	if frameBot < 0 {
		t.Error("end CDS: missing the frame bottom edge above the subline in the run's column span")
	}

	// Reverse CDS at the record end: the C cell lies inside the window
	// (the reverse reading direction starts at the high end), so the C
	// label stays on its normal cell; the N marker's cell (102) lies
	// outside it, so the N marker falls back to the subline on its own
	// glyph's column (cell 99).
	revEnd := build(dnadata.Feature{
		ID: "rev-end", Type: "CDS", Direction: dnadata.DirectionReverse,
		Intervals:   []dnadata.Interval{{Start: 80, End: 100}},
		Translation: "pv-mok",
	})
	imgRev := render(revEnd, 80, 100)
	assertBounded(imgRev)
	sublineOnly(imgRev, 80, 100, 99)
	if !cellHasInk(imgRev, scale, gutter, colW, 80, 81) {
		t.Error("reverse-end CDS: the normal C label must stay on its cell")
	}

	// Reverse join crossing the origin: the reading order runs over the
	// two parts reversed (anchors 9,6,3,0 in the low row, 97,94 in the
	// high row). The C cell (91) lies inside the high row, so the C label
	// stays on its normal cell there; the N marker's cell (12) lies
	// outside the low row, so the N marker falls back to the subline on
	// its own glyph's column (cell 9).
	join := build(dnadata.Feature{
		ID: "join", Type: "CDS", Direction: dnadata.DirectionReverse,
		Intervals:   []dnadata.Interval{{Start: 90, End: 100}, {Start: 0, End: 10}},
		Translation: "pv-mok",
	})
	imgJoinLo := render(join, 0, 10)
	assertBounded(imgJoinLo)
	sublineOnly(imgJoinLo, 0, 10, 9)
	assertFrameEdges(t, imgJoinLo, scale, 0, 20, 148)
	imgJoinHi := render(join, 90, 100)
	assertBounded(imgJoinHi)
	bandEmpty(imgJoinHi)
	assertFrameEdges(t, imgJoinHi, scale, 90, 68, 124)
	if !cellHasInk(imgJoinHi, scale, gutter, colW, 90, 91) {
		t.Error("join high row: the normal C label must stay on its cell")
	}
	for _, base := range []int{94, 97} {
		if !cellHasColor(imgJoinHi, scale, gutter, colW, 90, base, 0, subY0, panelText) {
			t.Errorf("join high row: missing the letter ink at the cell of base %d", base)
		}
	}
}

// TestProteinStripHeightScales checks the reserved strip height: the
// logical strip at scale 1 and the logical strip plus the text-shift pad
// at HiDPI scales, so the letters and the edge subline stay inside it.
// The reservation follows the sequence scale: protStripBox generalises
// the default proteinTermTop/panelProtH pair to any letter size, and the
// HiDPI pad scales with the letter size too.
func TestProteinStripHeightScales(t *testing.T) {
	// The default letter size reproduces the panel's original constants.
	if termTop, h := protStripBox(panelProtPx); termTop != proteinTermTop || h != panelProtH {
		t.Errorf("protStripBox(%v) = %v/%v, want %v/%v", panelProtPx, termTop, h, proteinTermTop, panelProtH)
	}
	if got := protStripH(1, panelProtPx, panelProtH); got != panelProtH {
		t.Errorf("scale 1: strip height = %v, want %v", got, panelProtH)
	}
	if got := protStripH(2, panelProtPx, panelProtH); got != panelProtH+panelProtPx {
		t.Errorf("scale 2: strip height = %v, want %v", got, panelProtH+panelProtPx)
	}
	// Measured on the panel's monospace face at scale 1: the edge subline
	// top proteinTermTop paints its ink up to proteinTermTop+7; at scale 2
	// the drawString shift adds less than panelProtPx per unit of scale,
	// so the reservation must cover ink bottom plus one pad unit.
	const inkBottom = proteinTermTop + 7.0
	if got := protStripH(2, panelProtPx, panelProtH); got < inkBottom+panelProtPx {
		t.Errorf("scale 2 reservation %v does not cover the subline ink %v", got, inkBottom)
	}
	// A scaled letter size grows the box with the font: at 200% the letter
	// size doubles, the subline and the reservation follow, and the HiDPI
	// pad doubles with the letter size.
	termTop2, h2 := protStripBox(2 * panelProtPx)
	if want := proteinLabelTop + 2*panelProtPx + 1.0; termTop2 != want {
		t.Errorf("200%% subline top = %v, want %v", termTop2, want)
	}
	if want := 4*panelProtPx + 3.0; h2 != want {
		t.Errorf("200%% strip height = %v, want %v", h2, want)
	}
	if got := protStripH(2, 2*panelProtPx, h2); got != h2+2*panelProtPx {
		t.Errorf("200%% scale 2 reservation = %v, want %v", got, h2+2*panelProtPx)
	}
}

// cellHasInkBand reports whether the strip painted anything inside the
// column cell of the given record base within a row window starting at
// vs, restricted to the device pixel band [y0, y1) — the edge subline
// check isolates the subline ink from the letter line this way.
func cellHasInkBand(img *image.RGBA, scale float64, gutter, colW float64, vs, base, y0, y1 int) bool {
	x0 := int((gutter + float64(base-vs)*colW) * scale)
	x1 := int((gutter + float64(base-vs+1)*colW) * scale)
	for y := y0; y < y1 && y < img.Bounds().Max.Y; y++ {
		for x := x0; x < x1 && x < img.Bounds().Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				return true
			}
		}
	}
	return false
}

// cellHasInk reports whether the strip row painted anything inside the
// column cell of the given record base within a row window starting at vs.
func cellHasInk(img *image.RGBA, scale float64, gutter, colW float64, vs, base int) bool {
	x0 := int((gutter + float64(base-vs)*colW) * scale)
	x1 := int((gutter + float64(base-vs+1)*colW) * scale)
	for y := 0; y < img.Bounds().Max.Y; y++ {
		for x := x0; x < x1 && x < img.Bounds().Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				return true
			}
		}
	}
	return false
}

func eqInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestProteinStripAt800x600 checks the small-window layout: with the
// settings area open the panel keeps at least one full row, the strip of
// the selected CDS stays drawn and the band geometry reserves its height,
// and taps and hover keep working with the reserved geometry.
func TestProteinStripAt800x600(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(mockProteinRecord())
	w := test.NewApp().NewWindow("protein-800x600")
	content, ctl := NewContentControls(ctrl, faces)
	ctl.Settings.Open(0)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	ctrl.Select("1")
	w.Canvas().Capture()
	p := ctl.Details
	if p.prot == nil {
		t.Fatal("800×600: no strip for the selected CDS")
	}
	if p.visibleRows < 1 {
		t.Fatalf("800×600: panel shows %d rows, want at least 1", p.visibleRows)
	}
	if !p.bandsKey.prot {
		t.Fatal("800×600: band geometry did not reserve the strip height")
	}
	// The first row is fully visible, so its strip fits and paints.
	tapBand(t, p, findDetailBand(t, p, "2", -1))
	if got := ctrl.Selected(); got != "2" {
		t.Fatalf("800×600: tapping feature 2's band selected %q", got)
	}
	w.Canvas().Capture()
	if p.prot == nil || p.prot.feat.ID != "2" {
		t.Fatalf("800×600: strip did not follow the new selection: %+v", p.prot)
	}
	hoverBand(t, p, findDetailBand(t, p, "2", -1))
	assertHoverConsistent(t, p)
	p.MouseOut()
}

// TestProteinFallbackBlock checks that the fallback explanation is placed
// in exactly one row block: the first drawn block whose window still
// intersects the feature, and nowhere when the track is drawable or the
// feature is scrolled out of view.
func TestProteinFallbackBlock(t *testing.T) {
	rows := []mapgeom.DetailBandRow{
		{Start: 0, End: 50}, {Start: 50, End: 100}, {Start: 100, End: 150},
	}
	f := dnadata.Feature{Intervals: []dnadata.Interval{{Start: 60, End: 80}}}
	strip := &proteinStrip{feat: f, track: mapgeom.ProteinTrack{Fallback: mapgeom.ProteinFallbackTooLong}}
	if got := proteinFallbackBlock(strip, rows, 3); got != 1 {
		t.Errorf("fallback block = %d, want 1", got)
	}
	// A drawable track has no single explanation block.
	strip.track.Fallback = mapgeom.ProteinFallbackNone
	if got := proteinFallbackBlock(strip, rows, 3); got != -1 {
		t.Errorf("drawable track: fallback block = %d, want -1", got)
	}
	// The feature scrolled out of every drawn block.
	strip.feat = dnadata.Feature{Intervals: []dnadata.Interval{{Start: 200, End: 210}}}
	strip.track.Fallback = mapgeom.ProteinFallbackTooLong
	if got := proteinFallbackBlock(strip, rows, 3); got != -1 {
		t.Errorf("scrolled-out feature: fallback block = %d, want -1", got)
	}
	if got := proteinFallbackBlock(nil, rows, 3); got != -1 {
		t.Errorf("nil strip: fallback block = %d, want -1", got)
	}
}
