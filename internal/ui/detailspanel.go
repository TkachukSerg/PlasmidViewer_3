package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
)

// Panel metrics in logical pixels. The right edge reserves the same marker
// width as the left edge so the 3′/5′ strand markers are never clipped.
const (
	panelPad     = 8.0
	panelPairGap = 10.0
	panelCoordW  = 44.0
	panelMarkerW = 20.0
)

// Details-band metrics (spec §4): overlapping annotations stack on
// non-overlapping lanes instead of one shared band. panelBandLaneH is the
// logical height of one lane — the band itself is drawn one pixel shorter,
// so stacked lanes keep a visible gap — and panelBandGap is the gap below
// the last lane. panelBandLabelPx is the logical size of the band label
// font; labels are drawn only when the measured text fits inside the band,
// otherwise the hover tooltip carries the name.
const (
	panelBandLaneH   = 10.0
	panelBandGap     = 2.0
	panelBandLabelPx = 8.0
)

// Sequence-scale rendering constants. compactColW is the logical column
// width below which base letters are too small to read: the panel then
// hides the letters but keeps the ruler, the annotation bands, the
// selection tint and the scrolling (compact mode). rulerLabelMinPx is the
// smallest logical spacing between ruler labels; the tick step is the
// first 1, 2, 5 × 10ⁿ value reaching it (mapgeom.TickStep).
const (
	compactColW     = 5.0
	rulerLabelMinPx = 36.0
	rulerTickH      = 3.0
	rulerFontPx     = 9.0
	// panelHeaderPx is the logical size of the selected-feature header;
	// panelHeaderGap is the empty gap between the header text and the first
	// row block. The header area reserves the header face metrics plus this
	// gap at any detail scale, so the annotation bands never paint over it.
	panelHeaderPx  = 11.0
	panelHeaderGap = 8.0
)

// Protein track metrics (spec §9): the imported /translation letters of
// the selected CDS form one strip under the ruler of every row block,
// placed on the column grid of their codon anchor bases. The letter font
// shares the sequence scale: panelProtPx is the logical letter size at
// the default 100% and layoutFor sizes the strip face with the same
// percent as the sequence glyphs, so the letters grow with the columns
// they anchor to. panelProtAbove is the gap between the ruler and the
// strip and panelProtBelow the gap between the strip and the next block;
// the strip reuses the block's trailing gap, so the block only grows by
// the strip height when a strip is drawn. Compact mode hides the strip
// entirely, like the letters.
//
// The strip reserves a second text line (the edge subline) on top of the
// letter line: a terminal label whose cell lies outside the row window —
// at the record origin, at the record end or at a panel scroll edge —
// falls back to that subline on its own glyph's column instead of
// disappearing (drawTermLabel). The subline is reserved for every
// drawable strip so the row grid stays stable while scrolling; it stays
// empty otherwise. The standalone terminal markers are a preference
// (SetProtTerminals, both shown by default): «N» sits one column outside
// the first codon and «C» one column outside the last, mirroring each
// other across the protein; a one-codon protein at a row edge can put
// both markers on the same subline column, where the C marker keeps the
// column and the N marker is skipped so the two never collide. The N
// glyphs of the imported text itself are never affected.
//
// The visible letters of a row segment are framed and separated by small
// curved arcs pointing at the reading direction (drawProteinFrame); the
// frame keeps clear of the subline ink so a subline label stays visibly
// outside it. The letters display as one-letter or three-letter codes
// (proteinDisplayLetter, SetProtThreeLetter, one-letter by default) —
// presentation-only formatting of the already positioned glyphs, never a
// mutation of the imported text.
//
// The strip box (subline top and reserved height) is derived from the
// logical letter size by protStripBox instead of being fixed, so the
// reservation always matches the drawn font; the constants below are the
// default-scale (panelProtPx) values of that derivation and keep the
// panel's original appearance at 100%.
const (
	panelProtPx     = 8.0
	panelProtAbove  = 1.0
	panelProtBelow  = 1.0
	proteinLabelTop = 1.0 // letter top inside the strip
	// proteinTermTop is the edge-subline top at the default letter size:
	// one logical pixel below the letter line, so the subline ink never
	// touches the letters' descenders (measured at the panel's monospace
	// face); protStripBox generalises it to any letter size.
	proteinTermTop = proteinLabelTop + panelProtPx + 1.0
	// panelProtH covers the letter line plus the reserved edge subline at
	// the default letter size.
	panelProtH = proteinTermTop + panelProtPx + 1.0

	// Protein strip frame presentation (spec §9). protFramePad is the
	// logical padding between the frame line and the letter ink on all
	// four sides — the frame hugs the measured ink of the framed run, so
	// the line never crosses glyph ink and keeps a clearance at the row
	// edges too; protArcBulge is the logical bulge of the separator arc
	// between two neighbouring letters — the arc bulges right on the
	// forward strand and left on the reverse, mirroring the reading
	// direction; protRunGapBases is the codon-anchor gap above which the
	// visible letters of a row split into separate framed runs, so a frame
	// never boxes in the unrelated coordinates of a join gap or a scrolled
	// record edge.
	protFramePad    = 2.0
	protArcBulge    = 1.5
	protRunGapBases = 6
)

// protStripBox derives the protein strip's logical geometry for a letter
// size of protPx logical pixels: the edge-subline top inside the strip
// and the reserved strip height. The letter line and the subline each
// reserve one letter box with a one-pixel gap between them (and above the
// letter line), the same construction the default proteinTermTop and
// panelProtH constants use — at protPx == panelProtPx the result is
// exactly that pair, so the default scale keeps the original geometry.
func protStripBox(protPx float64) (termTop, h float64) {
	termTop = proteinLabelTop + protPx + 1.0
	h = termTop + protPx + 1.0
	return termTop, h
}

var (
	panelText   = color.RGBA{R: 40, G: 40, B: 40, A: 255}
	panelCoord  = color.RGBA{R: 120, G: 120, B: 120, A: 255}
	panelTint   = color.RGBA{R: 70, G: 70, B: 70, A: 70}
	panelSelect = color.RGBA{R: 25, G: 25, B: 25, A: 255}
	panelMarker = color.RGBA{R: 90, G: 90, B: 90, A: 255}
	panelHeader = color.RGBA{R: 70, G: 70, B: 70, A: 255}
	// panelCont colours the continuation notches at band ends that
	// continue past the visible row: dark and small, never mistaken for
	// the feature-coloured arrow head.
	panelCont = color.RGBA{R: 60, G: 60, B: 60, A: 255}
	// Search-match colours (spec §7): amber tints and outlines distinct
	// from the selection's dark one; the current match is the darker set.
	panelSearchTint      = color.RGBA{R: 255, G: 190, B: 0, A: 70}
	panelSearchStroke    = color.RGBA{R: 200, G: 140, B: 0, A: 255}
	panelSearchCurTint   = color.RGBA{R: 235, G: 95, B: 20, A: 90}
	panelSearchCurStroke = color.RGBA{R: 190, G: 70, B: 10, A: 255}
)

// DetailsPanel renders the record as wrapped two-strand pairs: an
// annotation band area with one non-overlapping lane per visible part of
// every annotation (spec §4), the forward sequence and its complement
// underneath, and a ruler below every wrapped row. Below the ruler of
// every row block the details panel draws the imported /translation track
// of the selected CDS (spec §9): the file's letters on the column grid of
// their codon anchors, framed per visible row segment with separator arcs
// pointing at the reading direction and the C-terminal label outside the
// frame, or — when the metadata cannot be tied to coordinates — a short
// explanation followed by the raw text. The column width
// follows the controller's sequence scale; below compactColW the letters
// are hidden (compact mode) while the ruler, bands and selection stay
// visible. It scrolls by whole rows, highlights the map selection, selects
// the feature whose band was tapped (any visible part of a composite
// feature selects the whole feature) and shows the feature tooltip on band
// hover without changing the selection or scrolling.
type DetailsPanel struct {
	widget.BaseWidget
	ctrl   *Controller
	faces  *maprender.Faces
	raster *canvas.Raster

	// topBP is the first visible base. Scroll, selection, search and jump
	// syncs keep it on the current row grid; a layout-only change
	// (sequence scale, resize) keeps the exact value — the top base is
	// the viewport anchor, so repeated changes cannot drift the panel away
	// from the rows that were visible. Clamped to the record end after
	// every layout.
	topBP int
	// syncedSel is the selection the scroll position was last synced to;
	// generate applies a deferred sync when it differs, so a selection made
	// before the first paint still scrolls the panel.
	syncedSel string
	// syncedSelVer is the selection version the scroll position was last
	// synced to; a SelectReveal on an already-selected feature (an
	// annotation-search result tap) bumps the version and scrolls again.
	syncedSelVer int
	// syncedSearchVer is the search version the scroll position was last
	// synced to; a navigation to another match re-syncs even when the
	// selected feature stays the same.
	syncedSearchVer int
	// syncedNavVer is the navigation version the scroll position was last
	// synced to; a coordinate jump scrolls to the range start even when the
	// selection and the search stay untouched.
	syncedNavVer int
	// rec is the record the panel last rendered; a different pointer means
	// the record was replaced, which resets the scroll position.
	rec *dnadata.Record
	// Metrics from the last generate pass, used by Scrolled, the selection
	// sync and the visibility queries.
	charsPerLine int
	visibleRows  int
	// lastCompact mirrors the last generate pass: true when the columns
	// were too narrow for readable letters and the letters were hidden.
	lastCompact bool
	// lastPl/lastScale are the metrics of the last generate pass; pointer
	// events reuse them while the panel size holds, so a hover or tap does
	// not rebuild the faces on every event.
	lastPl    *panelLayout
	lastScale float64
	// lastPairH/lastStripH are the final row-block and protein-strip
	// heights the last generate pass placed the rows with (bandsFor widens
	// the provisional block height by the real band area and the strip);
	// PaintState hands them to the export workflow so the export mirrors
	// the exact geometry the screen shows.
	lastPairH  float64
	lastStripH float64
	// Annotation band geometry cache: the shared paint and hit bounds of
	// the bands (mapgeom.DetailBandRow), rebuilt when the row grid or the
	// record changes. bands covers every row the panel can paint;
	// bandsDrawn is the number of rows the last paint drew and bandsH the
	// final band-area height.
	bands      []mapgeom.DetailBandRow
	bandsKey   bandsKey
	bandsDrawn int
	bandsH     float64
	// tip is the hover tooltip over the bands: a small non-interactive
	// raster, refreshed only when the hovered feature or its wrapped text
	// changes. Hovering a band never selects and never scrolls.
	tip      *canvas.Raster
	tipID    string
	tipLines []string
	tipKey   tooltipKey
	// hoverIn/hoverPos track the pointer over the panel.
	hoverIn  bool
	hoverPos fyne.Position
	// cycle is the deterministic pick chain for overlapping site marks
	// (spec §6, sitecycle.go): repeated taps at one point cycle through
	// the site features whose marks overlap it.
	cycle siteCycle
	// prot is the imported /translation strip of the selected CDS for the
	// last generate pass: nil when the panel draws no strip. It reserves
	// the strip height in the band geometry, so the cache key carries the
	// flag (bandsKey.prot).
	prot *proteinStrip
}

// NewDetailsPanel builds the panel bound to ctrl.
func NewDetailsPanel(ctrl *Controller, faces *maprender.Faces) *DetailsPanel {
	p := &DetailsPanel{ctrl: ctrl, faces: faces, rec: ctrl.Record()}
	p.raster = canvas.NewRaster(p.generate)
	p.tip = canvas.NewRaster(p.generateTip)
	p.tip.Hide()
	p.ExtendBaseWidget(p)
	ctrl.OnChange(func() {
		if cur := p.ctrl.Record(); cur != p.rec {
			// The record was replaced: start over at the first base and
			// drop the stale selection, reveal and jump sync state.
			p.rec = cur
			p.topBP = 0
			p.syncedSel = ""
			p.syncedSelVer = p.ctrl.SelectVersion()
			p.syncedNavVer = p.ctrl.NavVersion()
		}
		// Scroll follows the selection only while it changes: view settings
		// (scale, complement, coordinates, mode) keep the scrolled position
		// and the top base re-snaps to the row grid instead. A reveal on an
		// already-selected feature bumps the selection version and scrolls
		// again.
		if p.ctrl.Selected() != p.syncedSel || p.ctrl.SelectVersion() != p.syncedSelVer {
			p.SyncToSelection()
		}
		// Search navigation scrolls to the current match independently of
		// the selection: the same feature staying selected must not keep
		// the panel away from the match.
		// Only consume the version once the scroll is actually applied: a
		// search submitted before the first layout would otherwise mark
		// itself synced while SyncToMatch is still a no-op, and the first
		// paint would leave the panel on the selection instead.
		if sv := p.ctrl.SearchVersion(); sv != p.syncedSearchVer && p.charsPerLine > 0 {
			p.syncedSearchVer = sv
			p.SyncToMatch()
		}
		// The coordinate-jump marker scrolls to the range start
		// independently of the selection and the search, like the search
		// navigation; the version is only consumed once the scroll is
		// applied.
		if nv := p.ctrl.NavVersion(); nv != p.syncedNavVer && p.charsPerLine > 0 {
			p.syncedNavVer = nv
			p.SyncToNav()
		}
		// The pointer may rest over a band whose geometry or feature set
		// just changed (record swap, scroll sync, zoom): re-resolve the
		// hover instead of leaving a stale tooltip.
		if p.hoverIn {
			p.updateHover(p.hoverPos)
		} else {
			p.clearHover()
		}
		p.Refresh()
	})
	return p
}

// CreateRenderer implements fyne.Widget.
func (p *DetailsPanel) CreateRenderer() fyne.WidgetRenderer {
	return &panelRenderer{owner: p}
}

type panelRenderer struct{ owner *DetailsPanel }

func (r *panelRenderer) Destroy() {}

func (r *panelRenderer) Layout(size fyne.Size) {
	r.owner.raster.Move(fyne.NewPos(0, 0))
	r.owner.raster.Resize(size)
	// A resize moves the bands relative to the pointer and shrinks the
	// room for the tooltip: re-evaluate instead of leaving a stale tooltip.
	if r.owner.hoverIn {
		r.owner.updateHover(r.owner.hoverPos)
	}
}

func (r *panelRenderer) MinSize() fyne.Size { return fyne.NewSize(320, 200) }

func (r *panelRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.owner.raster, r.owner.tip}
}

func (r *panelRenderer) Refresh() { r.owner.raster.Refresh() }

// panelLayout holds the metrics of the last generate pass in logical units.
// Faces are created at device-pixel sizes (logical size × scale) so the
// drawn glyph advance equals the logical column width at any HiDPI ratio;
// measurements taken from them are divided back by scale.
type panelLayout struct {
	glyph     *opentype.Face // base letters, sized with the sequence scale
	coord     *opentype.Face // row coordinate labels, default mono size
	ruler     *opentype.Face // ruler tick labels
	bandLabel *opentype.Face // band labels, fixed logical size
	lineH     float64
	pairH     float64
	chars     int
	colW      float64 // logical column width == glyph advance
	gutter    float64
	rowW      float64
	header    *opentype.Face // selected-feature header, fixed logical size
	headerH   float64
	prot      *opentype.Face // protein-track letters, sized with the sequence scale
	// Protein strip metrics of this layout, all logical pixels: protPx the
	// letter size the strip face carries, protTermTop the edge-subline top
	// inside the strip and protH the reserved strip height (the scale-1
	// value protStripH pads at HiDPI scales).
	protPx      float64
	protTermTop float64
	protH       float64
	compact     bool
	step        int // ruler tick step in bases
	rulerH      float64
	w, h        float64 // logical panel size the layout was computed for
}

func (p *DetailsPanel) layoutFor(w, h, scale float64) (*panelLayout, error) {
	pct := float64(p.ctrl.SeqScalePct())
	glyphFace, err := p.faces.MonoFace(p.faces.MonoSize() * scale * pct / 100)
	if err != nil {
		return nil, err
	}
	coordFace, err := p.faces.MonoFace(p.faces.MonoSize() * scale)
	if err != nil {
		return nil, err
	}
	rulerFace, err := p.faces.MonoFace(rulerFontPx * scale)
	if err != nil {
		return nil, err
	}
	// Columns align with the monospace glyph advance, so annotation bands
	// and selection tints land exactly on sequence columns at every scale
	// and device pixel ratio.
	colW := float64(font.MeasureString(glyphFace, "A")) / 64 / scale
	met := glyphFace.Metrics()
	lineH := float64(met.Ascent+met.Descent) / 64 / scale
	rulerMet := rulerFace.Metrics()
	rulerH := rulerTickH + float64(rulerMet.Ascent+rulerMet.Descent)/64/scale
	compact := colW < compactColW

	// The coordinate gutter holds the right-aligned row labels only while
	// «Координаты» is on.
	gutter := panelPad + panelMarkerW + 4
	if p.ctrl.ShowCoords() {
		gutter += panelCoordW
	}
	rightReserve := panelMarkerW + panelPad
	rowW := w - gutter - rightReserve
	if rowW < 40 {
		return nil, fmt.Errorf("panel too narrow")
	}
	chars := int(rowW / colW)
	if chars < 10 {
		chars = 10
	}
	// Row-block height: band (provisionally one lane — the real lane count
	// comes from the band geometry and widens the block), letter rows
	// (unless compact or the complement row is off), ruler underneath and
	// the gap to the next block.
	showComp := p.ctrl.ShowComplement() && !compact
	pairH := panelBandLaneH + panelBandGap + 2 + rulerH + panelPairGap
	if !compact {
		pairH += lineH + 2
		if showComp {
			pairH += lineH + 2
		}
	}
	headerFace, err := p.faces.LabelFace(panelHeaderPx * scale)
	if err != nil {
		return nil, err
	}
	bandLabelFace, err := p.faces.LabelFace(panelBandLabelPx * scale)
	if err != nil {
		return nil, err
	}
	// The strip letters share the sequence scale: at 100% the strip keeps
	// the default panelProtPx face, wider columns grow the letters with
	// the sequence glyphs they anchor to. The reserved strip box is derived
	// from that logical size so the height and the edge subline always
	// match the drawn font (protStripBox).
	protPx := panelProtPx * float64(pct) / 100
	protFace, err := p.faces.MonoFace(protPx * scale)
	if err != nil {
		return nil, err
	}
	protTermTop, protH := protStripBox(protPx)
	headerMet := headerFace.Metrics()
	headerH := float64(headerMet.Ascent+headerMet.Descent)/64/scale + panelHeaderGap
	return &panelLayout{
		glyph: glyphFace, coord: coordFace, ruler: rulerFace, header: headerFace,
		bandLabel: bandLabelFace, prot: protFace,
		lineH: lineH, pairH: pairH, chars: chars,
		colW: colW, gutter: gutter, rowW: rowW, headerH: headerH,
		protPx: protPx, protTermTop: protTermTop, protH: protH,
		compact: compact, rulerH: rulerH,
		step: mapgeom.TickStep(rulerLabelMinPx / colW),
		w:    w, h: h,
	}, nil
}

// generate renders the two-strand view at device size.
func (p *DetailsPanel) generate(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 246, G: 246, B: 246, A: 255}), image.Point{}, draw.Src)
	logical := p.Size()
	if logical.Width <= 0 || logical.Height <= 0 {
		// Nothing is painted: deactivate the overview↔details marker so a
		// hidden panel never leaves a stale range on the linear map.
		p.ctrl.SetDetailsRange(0, 0)
		return img
	}
	scale := float64(w) / float64(logical.Width)
	pl, err := p.layoutFor(float64(logical.Width), float64(logical.Height), scale)
	if err != nil {
		// No rows fit either: same deactivation as the hidden panel.
		p.ctrl.SetDetailsRange(0, 0)
		return img
	}
	p.charsPerLine = pl.chars
	p.lastCompact = pl.compact
	if p.syncedSel != p.ctrl.Selected() || p.ctrl.SelectVersion() != p.syncedSelVer {
		p.syncedSel = p.ctrl.Selected()
		p.syncedSelVer = p.ctrl.SelectVersion()
		p.syncTopBP(pl.chars)
	}
	// A layout-only change (sequence-scale zoom or resize) leaves topBP
	// untouched: the top base itself is the viewport anchor, so repeated
	// changes cannot drift the panel away from the visible rows. The clamp
	// below still pulls it back at the record end.
	if sv := p.ctrl.SearchVersion(); sv != p.syncedSearchVer {
		// Deferred search sync for a navigation made before the first paint.
		p.syncedSearchVer = sv
		p.syncMatchTop(pl.chars)
	}
	if nv := p.ctrl.NavVersion(); nv != p.syncedNavVer {
		// Deferred navigation sync for a jump made before the first paint,
		// applied last: the marker is the most explicit navigation gesture.
		p.syncedNavVer = nv
		p.syncNavTop(pl.chars)
	}

	rec := p.ctrl.Record()
	L := rec.Length()
	maxTop := L - pl.chars
	if maxTop < 0 {
		maxTop = 0
	}
	if p.topBP > maxTop {
		p.topBP = maxTop
	}
	p.lastPl = pl
	p.lastScale = scale
	seq := rec.Sequence
	// Cached once per record: the panel repaints on every state change.
	comp := p.ctrl.Complement()
	showComp := p.ctrl.ShowComplement() && !pl.compact

	p.drawHeader(img, pl, scale)

	// The imported /translation strip of the selected CDS (spec §9): it
	// reserves its height in the row geometry, so it is resolved before
	// the band layout.
	p.prot = p.protStrip(pl)
	// Band geometry first: it fixes the final band and pair heights the
	// rows below are placed with. The cached rows cover every row the
	// panel can paint; bandsDrawn counts the ones that fit.
	pairH := p.bandsFor(pl, scale, float64(logical.Height), p.prot != nil)
	p.lastPairH = pairH
	p.lastStripH = protStripH(scale, pl.protPx, pl.protH)
	// A dense search (one base on a 100k record) yields one match per
	// position: narrow the highlights to the rows that are actually drawn
	// once per repaint instead of re-filtering every match per row. The
	// cached band rows span at least the drawn ones.
	visEnd := p.topBP + len(p.bands)*pl.chars
	if visEnd > L {
		visEnd = L
	}
	hls := p.ctrl.SearchHighlights()
	vis := make([]mapgeom.HighlightReq, 0, len(hls))
	for _, h := range hls {
		for _, iv := range h.Parts {
			if iv.End > p.topBP && iv.Start < visEnd {
				vis = append(vis, h)
				break
			}
		}
	}

	// Rows of pair blocks until the panel runs out of height.
	// A drawable strip paints its glyphs in every block (the row windows
	// are disjoint, so each letter lands exactly once); the fallback
	// explanation paints once, under the first block whose window still
	// intersects the feature — repeating it under every ruler would
	// suggest each row carries a translation.
	fallbackBlock := proteinFallbackBlock(p.prot, p.bands, p.bandsDrawn)
	y := panelPad + pl.headerH
	for i := 0; i < p.bandsDrawn; i++ {
		row := p.bands[i]
		p.drawPair(img, pl, scale, seq, comp, row.Start, row.End, y, i == 0, row.End >= L, showComp, vis, p.bandsH, row)
		if p.prot != nil && (p.prot.track.Fallback == mapgeom.ProteinFallbackNone || i == fallbackBlock) {
			// The strip sits below the ruler of the block; it is drawn
			// only when it fits fully inside the panel — the rows never
			// yield to it, the strip does (a half-clipped letter row
			// would be misleading).
			stripH := protStripH(scale, pl.protPx, pl.protH)
			stripY := y + pairH - stripH - panelProtBelow
			if stripY+stripH <= float64(logical.Height) {
				p.drawProteinStrip(img, pl, scale, row.Start, row.End, stripY, p.prot,
					p.ctrl.ProtThreeLetter(), p.ctrl.ProtTerminals())
			}
		}
		y += pairH
	}
	p.visibleRows = p.bandsDrawn
	// Overview↔details link (marker-only slice): publish the half-open range
	// of bases the rows just painted — the very rendered row bounds, never a
	// second approximation — so the linear map can mark the overlap with its
	// window. Every scroll and layout cause (wheel, selection/search/jump
	// sync, resize, compact/zoom/settings) re-renders here first, and the
	// controller notifies only on a change, so the repaint converges instead
	// of feeding back into a redraw loop.
	p.publishVisibleRange()
	return img
}

// publishVisibleRange publishes the half-open range of bases the last
// generate pass actually painted to the controller, so the linear map can
// mark the overlap with its window (the overview↔details link, first
// slice). The range comes from VisibleRange — the rendered top base and
// row count — and an empty range deactivates the marker.
func (p *DetailsPanel) publishVisibleRange() {
	lo, hi := p.VisibleRange()
	p.ctrl.SetDetailsRange(lo, hi)
}

// bandsKey is the invalidation key of the cached band geometry: the row
// grid, the panel metrics that place the rows and the annotation-layer
// version. The selection and the search state are deliberately absent —
// they only tint the bands at paint time — so a selection change reuses
// the geometry; hiding a layer does change the geometry, so the version
// belongs to the key.
type bandsKey struct {
	rec      *dnadata.Record
	topBP    int
	chars    int
	colW     float64
	gutter   float64
	rowW     float64
	compact  bool
	showComp bool
	scale    float64
	ann      int
	colr     int
	restr    int
	h        float64
	// prot marks the paint that reserves the imported /translation strip
	// height (spec §9); the strip itself depends on the selection and is
	// drawn at paint time, but the row grid it needs belongs to the key.
	prot bool
}

// bandsFor rebuilds the cached band geometry when the current row grid
// differs from the cached one, and returns the final pair-block height.
// The geometry covers every row the panel can paint: the provisional row
// count uses the minimum one-lane band height, and any real band height
// only removes rows. bandsDrawn and bandsH describe the rows that actually
// fit; the renderer and the pointer hit tests use the very same rows, so
// what is painted is what is hit.
func (p *DetailsPanel) bandsFor(pl *panelLayout, scale, logicalH float64, prot bool) float64 {
	key := bandsKey{
		rec: p.ctrl.Record(), topBP: p.topBP, chars: pl.chars,
		colW: pl.colW, gutter: pl.gutter, rowW: pl.rowW,
		compact: pl.compact, showComp: p.ctrl.ShowComplement() && !pl.compact,
		scale: scale, ann: p.ctrl.AnnVersion(), colr: p.ctrl.AnnColorVersion(),
		restr: p.ctrl.RestrictionVersion(), h: logicalH, prot: prot,
	}
	// The strip reuses the block's trailing gap and adds its reserved
	// height plus the two strip gaps; without a strip the block keeps its
	// usual height. The reserved height carries the sequence scale (and
	// the HiDPI headroom pad), so the block geometry always matches the
	// strip that is drawn in it.
	extra := 0.0
	if prot {
		extra = panelProtAbove + panelProtBelow - panelPairGap + protStripH(scale, pl.protPx, pl.protH)
	}
	if p.bandsKey == key && p.bands != nil {
		return pl.pairH - (panelBandLaneH + panelBandGap) + p.bandsH + extra
	}
	rec := p.ctrl.Record()
	L := rec.Length()
	band0 := panelBandLaneH + panelBandGap
	rowCap := int((logicalH-panelPad-pl.headerH-band0)/(pl.pairH+extra)) + 1
	rows := make([]mapgeom.DetailBandRow, 0, maxI(rowCap, 0))
	for i := 0; i < rowCap; i++ {
		rowBP := p.topBP + i*pl.chars
		if rowBP >= L {
			break
		}
		ve := rowBP + pl.chars
		if ve > L {
			ve = L
		}
		rows = append(rows, mapgeom.DetailBandRow{Start: rowBP, End: ve})
	}
	opts := mapgeom.DetailBandsOptions{
		Gutter: pl.gutter, ColW: pl.colW, BandLaneH: panelBandLaneH,
		Hidden:     p.ctrl.HiddenFeatureIDs(),
		LayerColor: p.ctrl.AnnLayerColor,
		// Restriction (spec §8): the visible occurrences of the enzyme
		// catalog on the lane below the site lane; nil disables the lane.
		Restriction: p.ctrl.RestrictionSites(rec),
	}
	// First pass with placeholder Y: the lanes depend only on the record
	// and the row windows, so this counts the lanes the rows actually use.
	nLanes := mapgeom.LayoutDetailBands(rec, rows, opts)
	bandH := float64(nLanes)*panelBandLaneH + panelBandGap
	pairH := pl.pairH - band0 + bandH + extra
	// Second pass: place the rows at their final positions, emit the band
	// geometry and attach the labels to the rows that are drawn.
	y := panelPad + pl.headerH
	for i := range rows {
		rows[i].Y = y
		y += pairH
	}
	mapgeom.LayoutDetailBands(rec, rows, opts)
	drawn := 0
	y = panelPad + pl.headerH
	for drawn < len(rows) && y+bandH < logicalH {
		drawn++
		y += pairH
	}
	mapgeom.AssignDetailBandLabels(rows[:drawn], rec, panelBandLaneH, scaledFaceMeasurer{face: pl.bandLabel, scale: scale})
	p.bands = rows
	p.bandsKey = key
	p.bandsH = bandH
	p.bandsDrawn = drawn
	return pairH
}

// bandsForCurrent rebuilds the cached band geometry when the panel state
// changed since the last paint, so a tap or hover arriving before the next
// repaint still hits the geometry of the current state. It reports whether
// usable band geometry is available.
func (p *DetailsPanel) bandsForCurrent() bool {
	sz := p.Size()
	if sz.Width <= 0 || sz.Height <= 0 || p.lastScale <= 0 {
		return false
	}
	pl := p.lastPl
	if pl == nil || pl.w != float64(sz.Width) || pl.h != float64(sz.Height) {
		var err error
		pl, err = p.layoutFor(float64(sz.Width), float64(sz.Height), p.lastScale)
		if err != nil {
			return false
		}
	}
	p.bandsFor(pl, p.lastScale, float64(sz.Height), p.prot != nil)
	return p.bandsDrawn > 0
}

// drawHeader shows the selected feature name, one-based coordinates and
// strand direction, a hint when nothing is selected, or — when the
// selection's annotation layer is hidden (spec §6) — the summary with the
// explicit «выбор сохранён, но скрыт» note.
func (p *DetailsPanel) drawHeader(img *image.RGBA, pl *panelLayout, scale float64) {
	text := selectionHeaderText(p.ctrl)
	p.drawString(img, pl.header, scale, text, panelPad, panelPad, panelHeader)
}

// selectionHeaderText builds the details-panel header line: the hint when
// nothing is selected, the selected feature's summary, or — when the
// selection's annotation group is hidden by a layer toggle (spec §6) —
// the summary with the explicit hidden-selection note («выбор сохранён,
// но скрыт» / "selection kept, but hidden"). The note and the hint come
// from the locale tables in the controller's language; the selection ID
// itself is never changed by hiding a layer; re-enabling the group
// restores the highlight without any user action.
func selectionHeaderText(ctrl *Controller) string {
	l := ctrl.Language()
	if sel := ctrl.Selected(); sel != "" {
		if f, ok := ctrl.FeatureByID(sel); ok {
			text := annotationSummary(l, f)
			if ctrl.SelectedHidden() {
				text += " · " + l.Text(TextSelectionHidden)
			}
			return text
		}
	}
	return l.Text(TextSelectionNone)
}

// annotationSummary is the one-line «name · one-based inclusive
// coordinates · strand» description of a feature, shared by the
// details-panel header and the annotation-search results so both places
// speak the same coordinate language. The name and the coordinates are
// record data; the strand label is interface text and comes from the
// locale l. Every part of a compound feature is shown, in interval order.
func annotationSummary(l Language, f dnadata.Feature) string {
	parts := make([]string, 0, len(f.Intervals))
	for _, iv := range f.Intervals {
		parts = append(parts, fmt.Sprintf("%d–%d", iv.Start+1, iv.End))
	}
	return fmt.Sprintf("%s · %s · %s", f.Name, strings.Join(parts, ", "), directionName(l, f.Direction))
}

// directionName is the strand label shown in the panel header and the
// tooltips, in the language l.
func directionName(l Language, d dnadata.Direction) string {
	switch d {
	case dnadata.DirectionForward:
		return l.Text(TextDirectionForward)
	case dnadata.DirectionReverse:
		return l.Text(TextDirectionReverse)
	}
	return l.Text(TextDirectionUnknown)
}

// drawPair renders one row block: the annotation bands, the sequence rows
// (hidden in compact mode or with «Комплемент» off) and the ruler, for the
// bases [vs, ve) starting at logical y. bandH is the final band-area
// height and row the band geometry painted from (spec §4).
func (p *DetailsPanel) drawPair(img *image.RGBA, pl *panelLayout, scale float64,
	seq, comp string, vs, ve int, y float64, first, last, showComp bool,
	hls []mapgeom.HighlightReq, bandH float64, row mapgeom.DetailBandRow) {
	colW := pl.colW
	xOf := func(bp float64) float64 { return pl.gutter + (bp-float64(vs))*colW }
	panelW := float64(img.Bounds().Dx()) / scale

	// Row-block geometry: band, optional letter rows, ruler underneath.
	fwdY := y + bandH + 2
	compY := fwdY + pl.lineH + 2
	rulerY := y + bandH + 2
	if !pl.compact {
		rulerY = fwdY + pl.lineH + 2
		if showComp {
			rulerY = compY + pl.lineH + 2
		}
	}

	// Coordinate label: one-based start of the row, right-aligned in its
	// gutter column.
	if p.ctrl.ShowCoords() {
		p.drawText(img, pl.coord, scale, fmt.Sprintf("%d", vs+1), pl.gutter-4, y+bandH/2-pl.lineH/2, panelCoord, true)
	}

	// Annotation bands (spec §4): the shared band geometry — one clipped
	// band per visible part on deterministic non-overlapping lanes, an
	// arrow head at a visible biological end and a continuation notch at
	// every end that continues past the row. Paint and hit bounds are the
	// same rectangles (mapgeom.DetailBand), so what is drawn is what
	// selects.
	sel := p.ctrl.Selected()
	for bi := range row.Bands {
		b := &row.Bands[bi]
		body := image.Rect(int(b.BodyX0*scale), int(b.Y0*scale), int(math.Ceil(b.BodyX1*scale)), int(math.Ceil(b.Y1*scale)))
		draw.Draw(img, body, image.NewUniform(b.Color), image.Point{}, draw.Src)
		midY := (b.Y0 + b.Y1) / 2
		if len(b.Head) == 3 {
			fillTriangle(img, scale, b.Head, b.Color)
		}
		if b.ContLeft {
			fillTriangle(img, scale, []mapgeom.Point{
				{X: b.X0 + mapgeom.DetailBandContLen, Y: midY},
				{X: b.X0, Y: midY - 2.5}, {X: b.X0, Y: midY + 2.5},
			}, panelCont)
		}
		if b.ContRight {
			fillTriangle(img, scale, []mapgeom.Point{
				{X: b.X1 - mapgeom.DetailBandContLen, Y: midY},
				{X: b.X1, Y: midY - 2.5}, {X: b.X1, Y: midY + 2.5},
			}, panelCont)
		}
		if sel == b.FeatureID {
			r := image.Rect(int(b.X0*scale), int(b.Y0*scale), int(math.Ceil(b.X1*scale)), int(math.Ceil(b.Y1*scale)))
			p.strokeRect(img, scale, r, panelSelect)
		}
	}

	// Site marks (spec §6): the diamonds of the already-annotated site
	// layer on the dedicated site lane below the generic bands. The halo of
	// a selected mark is resolved here at paint time, like the band
	// outlines, so the cached band geometry never depends on the selection.
	// Selected marks paint last so their halo and fill are never covered by
	// a coincident unselected mark.
	for si := range row.Sites {
		m := &row.Sites[si]
		if sel != m.FeatureID {
			fillDiamond(img, scale, *m, m.Color)
		}
	}
	for si := range row.Sites {
		m := &row.Sites[si]
		if sel == m.FeatureID {
			halo := *m
			halo.R = m.R + 1.6
			fillDiamond(img, scale, halo, panelSelect)
			fillDiamond(img, scale, *m, m.Color)
		}
	}

	// Restriction bands (spec §8): the matched spans of the enzyme catalog
	// on the dedicated lane below the site lane, filled with the enzyme's
	// display colour and carrying the enzyme name inside when it fits.
	// Hover-only: they never enter the band hit test and never select.
	for bi := range row.Restrictions {
		b := &row.Restrictions[bi]
		body := image.Rect(int(b.X0*scale), int(b.Y0*scale), int(math.Ceil(b.X1*scale)), int(math.Ceil(b.Y1*scale)))
		draw.Draw(img, body, image.NewUniform(b.Color), image.Point{}, draw.Src)
	}
	for bi := range row.Restrictions {
		if lab := row.Restrictions[bi].Label; lab != nil {
			p.drawBandLabel(img, pl.bandLabel, scale, lab.Text, lab.X, lab.Y,
				maprender.TextOnColor(row.Restrictions[bi].Color),
				row.Restrictions[bi].X0, row.Restrictions[bi].X1, row.Restrictions[bi].Y0, row.Restrictions[bi].Y1)
		}
	}

	// Selection tint across band and letter rows, under the glyphs. A
	// selection whose annotation layer is hidden is not tinted: a hidden
	// layer paints nothing, and the header carries the «выбор сохранён,
	// но скрыт» note instead (spec §6).
	if sel := p.ctrl.Selected(); sel != "" && !p.ctrl.SelectedHidden() {
		if f, ok := p.ctrl.FeatureByID(sel); ok {
			tintBottom := y + bandH
			if !pl.compact {
				tintBottom = compY + pl.lineH
				if !showComp {
					tintBottom = fwdY + pl.lineH
				}
			}
			for _, iv := range f.Intervals {
				if iv.End <= vs || iv.Start >= ve {
					continue
				}
				x0 := xOf(max64(float64(iv.Start), float64(vs)))
				x1 := xOf(min64(float64(iv.End), float64(ve)))
				r := image.Rect(int(x0*scale), int(y*scale), int(math.Ceil(x1*scale)), int(tintBottom*scale))
				draw.Draw(img, r, image.NewUniform(panelTint), image.Point{}, draw.Over)
				p.strokeRect(img, scale, r, panelSelect)
			}
		}
	}

	// Search-match highlights (spec §7): a tint and an outline in the
	// search colours, distinct from the selection, clipped to the row.
	// They are painted under the glyphs so the letters stay readable.
	for _, h := range hls {
		hTint, hStroke := panelSearchTint, panelSearchStroke
		if h.Current {
			hTint, hStroke = panelSearchCurTint, panelSearchCurStroke
		}
		tintBottom := y + bandH
		if !pl.compact {
			tintBottom = compY + pl.lineH
			if !showComp {
				tintBottom = fwdY + pl.lineH
			}
		}
		for _, iv := range h.Parts {
			if iv.End <= vs || iv.Start >= ve {
				continue
			}
			x0 := xOf(max64(float64(iv.Start), float64(vs)))
			x1 := xOf(min64(float64(iv.End), float64(ve)))
			if x1-x0 < 0.5 {
				continue
			}
			r := image.Rect(int(x0*scale), int(y*scale), int(math.Ceil(x1*scale)), int(tintBottom*scale))
			draw.Draw(img, r, image.NewUniform(hTint), image.Point{}, draw.Over)
			p.strokeRect(img, scale, r, hStroke)
		}
	}

	// Band labels (spec §4): the feature name inside the band when the
	// measured text fits (mapgeom.AssignDetailBandLabels); otherwise the
	// hover tooltip carries the name. Drawn over the tints so the name
	// stays readable, under the sequence glyphs.
	for bi := range row.Bands {
		if lab := row.Bands[bi].Label; lab != nil {
			p.drawBandLabel(img, pl.bandLabel, scale, lab.Text, lab.X, lab.Y,
				maprender.TextOnColor(row.Bands[bi].Color),
				row.Bands[bi].X0, row.Bands[bi].X1, row.Bands[bi].Y0, row.Bands[bi].Y1)
		}
	}

	// Sequences: monospace, so a single string draw aligns with columns.
	// Compact mode hides the letters but keeps the ruler below.
	if !pl.compact {
		p.drawString(img, pl.glyph, scale, seq[vs:ve], pl.gutter, fwdY, panelText)
		if showComp {
			p.drawString(img, pl.glyph, scale, comp[vs:ve], pl.gutter, compY, panelText)
		}
	}

	// Strand direction markers on the edge rows, inside the reserved edge
	// columns. Compact mode hides them: with the letters hidden they would
	// float unrelated from anything and crowd the band and the ruler.
	if (first || last) && !pl.compact {
		rightX := panelW - panelPad - panelMarkerW + 2
		leftX := panelPad + 2
		p.drawText(img, pl.coord, scale, "5′", leftX, fwdY, panelMarker, false)
		p.drawText(img, pl.coord, scale, "3′", rightX, fwdY, panelMarker, false)
		if showComp {
			p.drawText(img, pl.coord, scale, "3′", leftX, compY, panelMarker, false)
			p.drawText(img, pl.coord, scale, "5′", rightX, compY, panelMarker, false)
		}
	}

	p.drawRuler(img, pl, scale, vs, ve, rulerY)
}

// drawRuler draws the scale under one row block: a baseline across the row
// width, a tick at every step (1, 2, 5 × 10ⁿ bases, wide enough for its
// label) and, while «Координаты» is on, the one-based coordinate of every
// tick. Ticks and labels sit on the same column grid as the letters.
func (p *DetailsPanel) drawRuler(img *image.RGBA, pl *panelLayout, scale float64, vs, ve int, rulerY float64) {
	xOf := func(bp float64) float64 { return pl.gutter + (bp-float64(vs))*pl.colW }
	// Baseline.
	base := image.Rect(int(pl.gutter*scale), int(rulerY*scale),
		int((pl.gutter+pl.rowW)*scale), int((rulerY+1)*scale))
	draw.Draw(img, base, image.NewUniform(panelCoord), image.Point{}, draw.Over)

	first := vs
	if mod := first % pl.step; mod != 0 {
		first += pl.step - mod
	}
	for bp := first; bp < ve; bp += pl.step {
		x := xOf(float64(bp))
		tick := image.Rect(int(x*scale), int(rulerY*scale),
			int(math.Ceil((x+1)*scale)), int((rulerY+rulerTickH)*scale))
		draw.Draw(img, tick, image.NewUniform(panelCoord), image.Point{}, draw.Over)
		if !p.ctrl.ShowCoords() {
			continue
		}
		label := fmt.Sprintf("%d", bp+1)
		lx := x + 2
		lw := float64(font.MeasureString(pl.ruler, label)) / 64 / scale
		if lx+lw > pl.gutter+pl.rowW {
			continue // keep the label inside the row
		}
		p.drawString(img, pl.ruler, scale, label, lx, rulerY+rulerTickH, panelCoord)
	}
}

// proteinStrip is the details-panel state of the imported /translation
// track (spec §9) for one generate pass: the selected CDS's text mapped
// onto record coordinates, with the raw text and the feature kept for the
// fallback line and the terminal labels. nil means the panel draws no
// strip in that pass.
type proteinStrip struct {
	feat  dnadata.Feature
	track mapgeom.ProteinTrack
}

// protStrip resolves the protein strip of the current selection. The
// strip exists only for the selected feature, only when it is a CDS with
// non-empty /translation text, only while its annotation layer is visible
// and never in compact mode — the letters hide there like the sequence
// letters. Whether the text can be aligned is decided by
// mapgeom.ProteinTrackLayout; a fallback is still a strip (the panel
// keeps the text with a short explanation instead of dropping it).
func (p *DetailsPanel) protStrip(pl *panelLayout) *proteinStrip {
	if pl.compact {
		return nil
	}
	sel := p.ctrl.Selected()
	if sel == "" || p.ctrl.SelectedHidden() {
		return nil
	}
	f, ok := p.ctrl.FeatureByID(sel)
	if !ok || f.Type != "CDS" {
		return nil
	}
	if strings.TrimSpace(f.Translation) == "" {
		return nil
	}
	return &proteinStrip{feat: f, track: mapgeom.ProteinTrackLayout(f)}
}

// drawProteinStrip renders the imported /translation strip of one row
// block at stripY for the bases [vs, ve): the aligned letters of a
// drawable track on the column grid of their codon anchors, framed per
// visible row segment with separator arcs pointing at the reading
// direction and the terminal markers one column outside the end codons
// (each falling back to the reserved edge subline on its own glyph's
// column when its cell lies outside the row — see drawTermLabel), or —
// when the metadata cannot be tied to coordinates — the short explanation
// followed by the raw text in its original order. The letters display in
// the one-letter or three-letter code selected by `three`
// (proteinDisplayLetter); `terms` shows or hides both terminal markers
// with the single toggle. Only the selected feature's text is drawn; a
// letter outside the row window belongs to another row (the windows are
// disjoint, so every glyph is drawn exactly once even when the codon
// span crosses a visual row break).
func (p *DetailsPanel) drawProteinStrip(img *image.RGBA, pl *panelLayout, scale float64,
	vs, ve int, stripY float64, strip *proteinStrip, three, terms bool) {
	face := pl.prot
	top := stripY + proteinLabelTop
	termTop := stripY + pl.protTermTop
	if strip.track.Fallback != mapgeom.ProteinFallbackNone {
		// No aligned track: keep the text with a brief explanation.
		reason := proteinFallbackText(p.ctrl.Language(), strip.track.Fallback, strip.track.TextLen, strip.track.Slots)
		p.drawString(img, face, scale, reason, pl.gutter, top, panelCoord)
		reasonW := float64(font.MeasureString(face, reason)) / 64 / scale
		p.drawString(img, face, scale, strip.feat.Translation, pl.gutter+reasonW+4, top, panelText)
		return
	}
	track := strip.track
	reverse := strip.feat.Direction == dnadata.DirectionReverse
	// Terminal markers: one column outside the end codons, away from the
	// protein (forward strand reads columns ascending, reverse strand
	// descending), visibly outside the frame of the letters. A marker
	// whose cell lies outside the row window falls back to the edge
	// subline on its own glyph's column when that glyph is visible here
	// (drawTermLabel). A one-codon protein at a row edge can put both
	// markers on the same subline column: the C marker keeps the column
	// and the N marker is skipped, so the two never collide.
	cCell := proteinTermCell(track, reverse)
	nCell := proteinNCell(track, reverse)
	sublineN := terms && !(nCell >= vs && nCell < ve) && track.NBase >= vs && track.NBase < ve
	sublineC := terms && !(cCell >= vs && cCell < ve) && track.CBase >= vs && track.CBase < ve
	nCollide := sublineN && sublineC && track.NBase == track.CBase
	// The frame paints after the letters so antialiased glyph edges cannot
	// erode its one-device-pixel boundary (the first letter's origin sits
	// on the frame column at small scales), and before the markers so they
	// stay outside it. The letters and the markers paint over a clean
	// background: only the frame's boundary lines touch the glyph edges.
	// The frame bottom is clamped above the subline ink when either marker
	// falls back to it.
	subline := sublineN || sublineC
	for _, g := range track.Glyphs {
		if g.Base < vs || g.Base >= ve {
			continue
		}
		x := pl.gutter + float64(g.Base-vs)*pl.colW
		p.drawString(img, face, scale, proteinDisplayLetter(g.Letter, three), x, top, panelText)
	}
	for _, run := range proteinFrameRuns(track, vs, ve) {
		p.drawProteinFrame(img, pl, scale, vs, stripY, top, termTop, run, reverse, subline, three)
	}
	if terms {
		if !nCollide {
			p.drawTermLabel(img, pl, scale, "N", nCell, track.NBase, vs, ve, top, termTop)
		}
		p.drawTermLabel(img, pl, scale, "C", cCell, track.CBase, vs, ve, top, termTop)
	}
}

// drawTermLabel paints the C-terminal label of the protein strip. The
// normal cell sits one column outside the terminal codon, away from the
// protein; when that cell lies outside the row window [vs, ve) — at the
// record origin, at the record end or at a panel scroll edge — while the
// terminal glyph itself is visible in the row, the label falls back to
// the reserved edge subline (termTop) on the glyph's own column. Both
// placements stay inside the row window and the strip, and the disjoint
// row windows keep the label drawn exactly once. When the glyph itself
// is outside the row, the label belongs to another row's grid and is
// not drawn here. The label paints after the frame and stays outside
// it: the normal cell is one column past the framed run, and the frame
// bottom is clamped above the subline ink (drawProteinFrame).
func (p *DetailsPanel) drawTermLabel(img *image.RGBA, pl *panelLayout, scale float64,
	label string, cell, anchor, vs, ve int, top, termTop float64) {
	switch {
	case cell >= vs && cell < ve:
		p.drawString(img, pl.prot, scale, label, pl.gutter+float64(cell-vs)*pl.colW, top, panelMarker)
	case anchor >= vs && anchor < ve:
		p.drawString(img, pl.prot, scale, label, pl.gutter+float64(anchor-vs)*pl.colW, termTop, panelMarker)
	}
}

// protStripH returns the strip height the row geometry reserves at the
// given device scale for a strip of protH logical pixels and protPx
// logical letters: the logical strip plus a HiDPI headroom pad
// ((scale-1)*protPx) that keeps the panel's previous reserved-height
// budget — the headroom that upper-bounded the downward text shift the
// earlier double-scaled drawString convention added. The letters and the
// edge subline sit inside the logical strip box at every scale. At scale
// 1 it is the logical strip height protH.
func protStripH(scale, protPx, protH float64) float64 {
	h := protH
	if scale > 1 {
		h += (scale - 1) * protPx
	}
	return h
}

// proteinFallbackBlock returns the index of the first drawn row block
// whose window intersects the strip's feature span, or -1 when no drawn
// block does (the feature is scrolled out of view). The fallback
// explanation paints once in that block.
func proteinFallbackBlock(strip *proteinStrip, rows []mapgeom.DetailBandRow, drawn int) int {
	if strip == nil || strip.track.Fallback == mapgeom.ProteinFallbackNone {
		return -1
	}
	for i := 0; i < drawn && i < len(rows); i++ {
		for _, iv := range strip.feat.Intervals {
			if iv.Start < rows[i].End && rows[i].Start < iv.End {
				return i
			}
		}
	}
	return -1
}

// proteinTermCell returns the record coordinate of the cell the
// C-terminal marker is drawn in: one column outside the terminal codon,
// away from the protein. The codon anchor is the first base of the
// terminal codon in the reading direction, so forward strand places the
// C cell after the last codon base (CBase+3) and reverse strand mirrors
// it (CBase-3). proteinNCell mirrors the construction for the N marker.
func proteinTermCell(track mapgeom.ProteinTrack, reverse bool) int {
	if reverse {
		return track.CBase - 3
	}
	return track.CBase + 3
}

// proteinNCell returns the record coordinate of the cell the N-terminal
// marker is drawn in: one column outside the first codon, away from the
// protein — forward strand places it before the first codon anchor
// (NBase-3) and reverse strand mirrors it (NBase+3), the mirror of
// proteinTermCell for the C marker.
func proteinNCell(track mapgeom.ProteinTrack, reverse bool) int {
	if reverse {
		return track.NBase + 3
	}
	return track.NBase - 3
}

// proteinThreeLetterCodes maps the standard one-letter amino-acid codes
// to their conventional three-letter display forms, title case — first
// capital, the rest lowercase (Ala, Gly, Asn). The lookup is
// presentation-only: the imported /translation text is never mutated.
// Characters without a standard code — the stop '*', X, B, Z, U, O and
// any other unrecognized character — are not in the table and keep their
// imported form in both display modes, so the strip never substitutes or
// drops a glyph the file carried.
var proteinThreeLetterCodes = map[rune]string{
	'A': "Ala", 'R': "Arg", 'N': "Asn", 'D': "Asp", 'C': "Cys",
	'Q': "Gln", 'E': "Glu", 'G': "Gly", 'H': "His", 'I': "Ile",
	'L': "Leu", 'K': "Lys", 'M': "Met", 'F': "Phe", 'P': "Pro",
	'S': "Ser", 'T': "Thr", 'W': "Trp", 'Y': "Tyr", 'V': "Val",
}

// proteinDisplayLetter returns the display token of one imported glyph
// of the protein strip: the three-letter code when `three` is set, the
// conventional one-letter code otherwise. Standard amino-acid letters
// are looked up by their canonical uppercase form — a lowercase 'a'
// displays as «A»/«Ala» — and characters without a standard code,
// including the stop '*', keep their imported form exactly in both
// modes (proteinThreeLetterCodes). Multi-character tokens pass through
// unchanged. This is formatting of the already positioned glyphs only:
// no raw value is mutated and no letter is ever dropped.
func proteinDisplayLetter(raw string, three bool) string {
	rs := []rune(raw)
	if len(rs) != 1 {
		return raw
	}
	up := unicode.ToUpper(rs[0])
	code, ok := proteinThreeLetterCodes[up]
	if !ok {
		return raw
	}
	if three {
		return code
	}
	return string(up)
}

// proteinFrameRuns splits the visible glyphs of a row window into the
// runs the strip frames: consecutive letters whose codon anchors are at
// most protRunGapBases apart share one run; a larger gap means the
// letters straddle unrelated coordinates (a join between distant parts,
// the edges of a scrolled record), and one frame across the gap would
// box in empty coordinates. Empty rows produce no run and therefore no
// frame. Glyphs keep the track's ascending Base order and their mapped
// columns — the layout is the source of truth for x placement.
func proteinFrameRuns(track mapgeom.ProteinTrack, vs, ve int) [][]mapgeom.ProteinGlyph {
	var runs [][]mapgeom.ProteinGlyph
	var run []mapgeom.ProteinGlyph
	prev := -1
	for _, g := range track.Glyphs {
		if g.Base < vs || g.Base >= ve {
			continue
		}
		if prev >= 0 && g.Base-prev > protRunGapBases {
			runs = append(runs, run)
			run = nil
		}
		run = append(run, g)
		prev = g.Base
	}
	if len(run) > 0 {
		runs = append(runs, run)
	}
	return runs
}

// drawProteinFrame frames one run of a row's visible letters and
// separates the neighbouring letters of the run with small curved arcs
// that bulge toward the reading direction — right on the forward strand,
// left on the reverse; the geometry mirrors between the strands.
//
// The frame is a one-device-pixel rectangle around the measured letter
// ink of the run with the padding protFramePad on all four sides, so the
// line never crosses glyph ink and keeps its clearance at the row edges
// too. Horizontally it spans the full column cells of the run's anchors
// unioned with the display tokens' advance boxes — a three-letter token
// is wider than its anchor cell — so it stays aligned with the coordinate
// grid while covering every token; the marker cells (one column past the
// end codons) stay outside it. It paints after the letters so
// antialiased glyph edges cannot erode its boundary, and the frame
// bottom is clamped above the subline ink when an edge-subline terminal
// marker is about to paint, so the marker stays visibly outside the
// frame. The separator arcs connect exactly to the frame's top and
// bottom border rows — no gap between arc ends and borders.
func (p *DetailsPanel) drawProteinFrame(img *image.RGBA, pl *panelLayout, scale float64,
	vs int, stripY, top, termTop float64, run []mapgeom.ProteinGlyph, reverse, subline, three bool) {
	face := pl.prot
	met := face.Metrics()
	ascent := float64(met.Ascent) / 64
	// baseline is the device-pixel baseline of the letter line — the very
	// convention drawString uses (the logical top scaled plus the device
	// ascent), so the frame tracks the ink at HiDPI scales.
	baseline := top*scale + ascent
	// The measured ink box of every display token of the run, device
	// pixels: the tight bounds of the token's first and last character
	// (the face is monospace, so every character shares the advance the
	// string measurement reports).
	type protInk struct{ l, r, t, b float64 }
	token := make([]string, len(run))
	ink := make([]protInk, len(run))
	var inkTop, inkBottom float64 = math.Inf(1), math.Inf(-1)
	for i, g := range run {
		x := (pl.gutter + float64(g.Base-vs)*pl.colW) * scale
		tok := proteinDisplayLetter(g.Letter, three)
		token[i] = tok
		if rs := []rune(tok); len(rs) > 0 {
			if bdF, _, okF := face.GlyphBounds(rs[0]); okF {
				if bdL, _, okL := face.GlyphBounds(rs[len(rs)-1]); okL {
					w := float64(font.MeasureString(face, tok)) / 64
					lastAdv := float64(font.MeasureString(face, string(rs[len(rs)-1]))) / 64
					ink[i] = protInk{x + float64(bdF.Min.X)/64, x + w - lastAdv + float64(bdL.Max.X)/64,
						baseline + float64(bdF.Min.Y)/64, baseline + float64(bdL.Max.Y)/64}
					continue
				}
			}
		}
		// A glyph without an outline draws no ink; frame its cell with the
		// em box so the slot stays framed.
		ink[i] = protInk{x, x + pl.colW*scale, baseline - ascent, baseline + float64(met.Descent)/64}
	}
	for _, in := range ink {
		inkTop = math.Min(inkTop, in.t)
		inkBottom = math.Max(inkBottom, in.b)
	}
	// The frame: the full column cells of the run's anchors unioned with
	// the display tokens' advance boxes, snapped outward by the padding on
	// every side so the border never touches the ink — at the row edges
	// too.
	pad := protFramePad * scale
	cellL := (pl.gutter + float64(run[0].Base-vs)*pl.colW) * scale
	cellR := (pl.gutter + float64(run[len(run)-1].Base-vs+1)*pl.colW) * scale
	tokenR := cellR
	for i := range run {
		x := (pl.gutter + float64(run[i].Base-vs)*pl.colW) * scale
		if tw := float64(font.MeasureString(face, token[i])) / 64; x+tw > tokenR {
			tokenR = x + tw
		}
	}
	x0 := int(math.Floor(cellL - pad))
	x1 := int(math.Ceil(tokenR + pad))
	y0 := int(math.Ceil(inkTop-pad)) - 1
	y1 := int(math.Floor(inkBottom+pad)) + 1
	// Keep the frame inside the strip: below the ruler side (the strip
	// top) and above the strip bottom.
	if lo := int(math.Ceil(stripY * scale)); y0 < lo {
		y0 = lo
	}
	hi := int(math.Ceil((stripY + protStripH(scale, pl.protPx, pl.protH)) * scale))
	// An edge-subline terminal marker paints below the letters when its
	// normal cell lies outside the row: clamp the frame bottom above the
	// subline ink so the marker stays visibly outside the frame.
	if subline {
		if cTop := protSublineInkTop(face, scale, termTop); float64(hi) > cTop {
			hi = int(math.Floor(cTop))
		}
	}
	if y1 > hi {
		y1 = hi
	}
	framed := y0 < y1 && x0 < x1
	if framed {
		p.strokeRect(img, scale, image.Rect(x0, y0, x1, y1), panelMarker)
	}
	// Separator arcs between the neighbouring letters of the run, inside
	// the frame: a small parabola spanning the frame's top and bottom
	// border rows — the endpoints land exactly on the borders, no gap —
	// bulging toward the reading direction and staying inside the ink gap
	// between the letters.
	dir := 1.0
	if reverse {
		dir = -1.0
	}
	if framed {
		for i := 0; i+1 < len(run); i++ {
			gap := ink[i+1].l - ink[i].r
			bulge := protArcBulge * scale
			if maxB := gap/2 - 1; bulge > maxB {
				bulge = maxB
			}
			if bulge <= 0 {
				continue // the letters touch: no room for an arc
			}
			xm := (ink[i].r + ink[i+1].l) / 2
			drawProtArc(img, xm, y0, y1-1, bulge, dir, panelMarker)
		}
	}
}

// protSublineInkTop returns the device-pixel row where the edge-subline
// «C» label's ink starts: the C glyph's measured ink top at the subline
// top under the same drawString convention as the letters.
func protSublineInkTop(face *opentype.Face, scale, termTop float64) float64 {
	top := termTop*scale + float64(face.Metrics().Ascent)/64
	if bd, _, ok := face.GlyphBounds('C'); ok {
		top += float64(bd.Min.Y) / 64
	}
	return top
}

// drawProtArc paints one separator arc of the protein strip: a parabolic
// arc from (xm, yTopRow) to (xm, yBotRow) whose apex bulges dir*bulge
// device pixels away from xm at mid height — right on the forward strand
// (dir +1), left on the reverse (dir -1). The two endpoint rows are the
// frame's top and bottom border rows, so the arc connects exactly to the
// borders with no gap; the curve itself stays inside the span
// [xm, xm+dir*bulge], so callers keep it between two letters' ink and
// clear of the frame sides.
func drawProtArc(img *image.RGBA, xm float64, yTopRow, yBotRow int, bulge, dir float64, col color.RGBA) {
	if yBotRow <= yTopRow || bulge <= 0 {
		return
	}
	b := img.Bounds()
	for yy := yTopRow; yy <= yBotRow; yy++ {
		t := float64(yy-yTopRow) / float64(yBotRow-yTopRow)
		// x(t) = xm + dir*4*bulge*t*(1-t): the parabola through the two
		// endpoints with its apex dir*bulge away from xm at t = 1/2.
		x := int(math.Round(xm + dir*4*bulge*t*(1-t)))
		if x >= b.Min.X && x < b.Max.X && yy >= b.Min.Y && yy < b.Max.Y {
			img.Set(x, yy, col)
		}
	}
}

// proteinFallbackText renders the explanation of a fallback reason
// (mapgeom.ProteinFallback) in the language l; the too-long case embeds
// the measured lengths. The wording belongs to the panel, the geometry
// package holds only the reason codes.
func proteinFallbackText(l Language, reason mapgeom.ProteinFallback, textLen, slots int) string {
	switch reason {
	case mapgeom.ProteinFallbackNoText:
		return l.Text(TextProtNoText)
	case mapgeom.ProteinFallbackUnknownDirection:
		return l.Text(TextProtUnknownDirection)
	case mapgeom.ProteinFallbackMixedStrand:
		return l.Text(TextProtMixedStrand)
	case mapgeom.ProteinFallbackBadCodonStart:
		return l.Text(TextProtBadCodonStart)
	case mapgeom.ProteinFallbackTooLong:
		return fmt.Sprintf(l.Text(TextProtTooLong), textLen, slots)
	}
	return l.Text(TextProtUnbound)
}

// drawString paints s with its top-left at the logical point (x, top).
// The face carries device-pixel sizes, so its ascent is already in device
// pixels: the baseline sits at top*scale plus the device ascent, exactly
// the convention maprender's drawText and the panel tooltip use. Scaling
// the ascent together with top would push the text down by a whole ascent
// at every device scale above 1 — a band label would spill onto the
// neighbouring lane.
func (p *DetailsPanel) drawString(img *image.RGBA, face *opentype.Face, scale float64,
	s string, x, top float64, col color.RGBA) {
	if s == "" {
		return
	}
	met := face.Metrics()
	d := font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * scale * 64), Y: fixed.Int26_6((top*scale + float64(met.Ascent)/64) * 64)},
	}
	d.DrawString(s)
}

// drawText paints s at the logical top-left (x, top); with rightAlign the
// text is right-aligned to x. The measured width comes from the
// device-sized face, so it is divided back by the scale before the
// subtraction: x is logical, the width is device pixels.
func (p *DetailsPanel) drawText(img *image.RGBA, face *opentype.Face, scale float64,
	s string, x, top float64, col color.RGBA, rightAlign bool) {
	if rightAlign {
		w := float64(font.MeasureString(face, s)) / 64 / scale
		x -= w
	}
	p.drawString(img, face, scale, s, x, top, col)
}

// drawBandLabel paints a band label — a feature name on a generic band or
// an enzyme name on a restriction band — under the drawString baseline
// convention, clipped to the band's own rectangle x0..x1 × y0..y1 in
// logical pixels. The label fit test (mapgeom.AssignDetailBandLabels)
// carries a 2px height tolerance, so a tolerated label can overhang its
// lane; the clip keeps that ink — and any HiDPI spill — out of the
// neighbouring lane's rectangle. The clip is the band's own bounds, not
// the measured text box: side bearings and antialiased edges that reach
// past the nominal advance stay visible inside the band, while the ink
// can never cross the band's edge onto a neighbouring band or lane.
func (p *DetailsPanel) drawBandLabel(img *image.RGBA, face *opentype.Face, scale float64,
	s string, x, top float64, col color.RGBA, x0, x1, y0, y1 float64) {
	if s == "" {
		return
	}
	// The band rectangle in device pixels, floor start / ceil end like the
	// band body paint, so the clip covers the whole band: a fitting label
	// is never shaved, and at scale ≥ 1 the ceil ends stay inside the band
	// gaps instead of reaching a neighbouring band or lane.
	clip := image.Rect(int(math.Floor(x0*scale)), int(math.Floor(y0*scale)),
		int(math.Ceil(x1*scale)), int(math.Ceil(y1*scale)))
	if clip.Empty() {
		return
	}
	// The sub-image shares the panel's pixels and keeps the absolute
	// coordinates, so drawString places the glyphs exactly where they
	// belong; the drawer's blits are clipped to the sub-image's bounds.
	p.drawString(img.SubImage(clip).(*image.RGBA), face, scale, s, x, top, col)
}

// strokeRect outlines a device-space rectangle with a 1px dark line.
func (p *DetailsPanel) strokeRect(img *image.RGBA, scale float64, r image.Rectangle, col color.RGBA) {
	u := image.NewUniform(col)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), u, image.Point{}, draw.Over)
}

// Tapped selects the feature whose annotation band is under the pointer:
// every visible part of a composite feature selects the whole feature,
// like the map hit tests. A tap elsewhere in the panel — sequence, ruler,
// empty band space — keeps the selection unchanged: the panel never
// clears what the user did not point at. When several site marks overlap
// at the pick point (spec §6), repeated taps at the same position cycle
// through them in record order (siteCycle).
func (p *DetailsPanel) Tapped(e *fyne.PointEvent) {
	if !p.bandsForCurrent() {
		return
	}
	pt := mapgeom.Point{X: float64(e.Position.X), Y: float64(e.Position.Y)}
	id, ok := mapgeom.HitDetailBands(p.bands[:p.bandsDrawn], pt)
	if !ok {
		p.cycle.reset()
		return
	}
	if cands := mapgeom.DetailSiteCandidates(p.bands[:p.bandsDrawn], pt); len(cands) > 1 {
		sz := p.Size()
		key := siteCycleKey{rec: p.ctrl.Record(), mode: p.ctrl.Mode(), w: float64(sz.Width), h: float64(sz.Height)}
		id = p.cycle.advance(key, e.Position, cands, p.ctrl.Selected())
	} else {
		p.cycle.reset()
	}
	p.ctrl.Select(id)
}

// MouseIn, MouseMoved and MouseOut implement desktop.Hoverable for the
// band area: hovering a band shows the feature tooltip (name,
// one-based coordinates, strand) under the pointer, including bands
// whose name does not fit inside the band. Hovering never selects, never
// scrolls and never changes the mode; leaving the panel clears it.
func (p *DetailsPanel) MouseIn(e *desktop.MouseEvent) {
	p.hoverIn = true
	p.updateHover(e.Position)
}

func (p *DetailsPanel) MouseMoved(e *desktop.MouseEvent) {
	p.hoverIn = true
	p.updateHover(e.Position)
}

func (p *DetailsPanel) MouseOut() {
	p.hoverIn = false
	p.cycle.reset()
	p.clearHover()
}

// updateHover re-resolves the band hit target at pos and shows or clears
// the tooltip accordingly.
func (p *DetailsPanel) updateHover(pos fyne.Position) {
	p.hoverPos = pos
	sz := p.Size()
	if sz.Width <= 0 || sz.Height <= 0 || pos.X < 0 || pos.Y < 0 ||
		float64(pos.X) >= float64(sz.Width) || float64(pos.Y) >= float64(sz.Height) {
		p.clearHover()
		return
	}
	if !p.bandsForCurrent() {
		p.clearHover()
		return
	}
	pt := mapgeom.Point{X: float64(pos.X), Y: float64(pos.Y)}
	// Restriction bands (spec §8) win the hover over the feature bands:
	// they sit on their own lane and their tooltip carries the enzyme
	// name and the one-based match coordinates instead of a feature.
	if rb := mapgeom.DetailRestrictionAt(p.bands[:p.bandsDrawn], pt); rb != nil {
		p.showRestrictionTooltip(pos, rb)
		return
	}
	id, ok := mapgeom.HitDetailBands(p.bands[:p.bandsDrawn], pt)
	if !ok {
		p.clearHover()
		return
	}
	p.showTooltip(pos, id, len(mapgeom.DetailSiteCandidates(p.bands[:p.bandsDrawn], pt)))
}

// showRestrictionTooltip renders the enzyme name, the one-based match
// coordinates of every part of the occurrence and the orientation of the
// hovered band (spec §8: an origin wrap is one result with two visible
// parts, so both parts are shown from either row's band), keeping the box
// inside the panel exactly like the feature tooltip.
func (p *DetailsPanel) showRestrictionTooltip(pos fyne.Position, rb *mapgeom.RestrictionBand) {
	sz := p.Size()
	lang := p.ctrl.Language()
	key := tooltipKey{rec: p.ctrl.Record(), id: restrictionTipID(rb.Enzyme, rb.Parts), n: 0, lang: lang, w: float64(sz.Width), h: float64(sz.Height)}
	if p.tipID == key.id && p.tipKey == key {
		p.positionTooltip(pos)
		return
	}
	meas := p.faces.Measurer()
	maxW := float64(sz.Width) - 2*(tipMargin+tipPadX)
	maxH := float64(sz.Height) - 2*tipMargin
	lines := restrictionTooltipLines(lang, rb.Enzyme, rb.Parts, rb.Reverse)
	fitted := fitTooltipLines(meas, lines, maxW, maxH)
	if len(fitted) == 0 {
		p.clearHover()
		return
	}
	p.tipID = key.id
	p.tipLines = fitted
	p.tipKey = key
	p.tip.Resize(tooltipSize(meas, fitted))
	p.tip.Refresh()
	if !p.tip.Visible() {
		p.tip.Show()
	}
	p.positionTooltip(pos)
}

// showTooltip renders the tooltip of the hovered band feature at pos and
// keeps it inside the panel: it flips to the other side of the pointer
// when it would overflow and clamps to the panel bounds. The raster is
// only resized and refreshed when the feature or its wrapped lines
// changed; on a plain move within the same feature it is just
// repositioned. overlap is the number of site features sharing the pick
// point: when it is more than one the tooltip carries the multiplicity
// hint (spec §6).
func (p *DetailsPanel) showTooltip(pos fyne.Position, id string, overlap int) {
	f, ok := p.ctrl.FeatureByID(id)
	if !ok {
		p.clearHover()
		return
	}
	sz := p.Size()
	lang := p.ctrl.Language()
	key := tooltipKey{rec: p.ctrl.Record(), id: id, n: overlap, lang: lang, w: float64(sz.Width), h: float64(sz.Height)}
	if id == p.tipID && p.tipKey == key {
		p.positionTooltip(pos)
		return
	}
	meas := p.faces.Measurer()
	maxW := float64(sz.Width) - 2*(tipMargin+tipPadX)
	maxH := float64(sz.Height) - 2*tipMargin
	lines := featureTooltipLines(lang, f)
	if overlap > 1 {
		lines = append(lines, siteOverlapHint(lang, overlap))
	}
	fitted := fitTooltipLines(meas, lines, maxW, maxH)
	if len(fitted) == 0 {
		p.clearHover()
		return
	}
	p.tipID = id
	p.tipLines = fitted
	p.tipKey = key
	p.tip.Resize(tooltipSize(meas, fitted))
	p.tip.Refresh()
	if !p.tip.Visible() {
		p.tip.Show()
	}
	p.positionTooltip(pos)
}

// positionTooltip places the visible tooltip next to pos, flipping to the
// other side of the pointer and clamping to the panel bounds so the box
// never leaves the panel.
func (p *DetailsPanel) positionTooltip(pos fyne.Position) {
	sz := p.Size()
	size := p.tip.Size()
	x := float64(pos.X) + tipDX
	y := float64(pos.Y) + tipDY
	if x+float64(size.Width) > float64(sz.Width)-tipMargin {
		x = float64(pos.X) - float64(size.Width) - tipDX
	}
	if y+float64(size.Height) > float64(sz.Height)-tipMargin {
		y = float64(pos.Y) - float64(size.Height) - tipDY
	}
	x = math.Max(tipMargin, x)
	y = math.Max(tipMargin, y)
	p.tip.Move(fyne.NewPos(float32(x), float32(y)))
}

// clearHover hides the tooltip and forgets its feature and wrap key.
func (p *DetailsPanel) clearHover() {
	p.tipID = ""
	p.tipLines = nil
	p.tipKey = tooltipKey{}
	if p.tip.Visible() {
		p.tip.Hide()
	}
}

// generateTip renders the tooltip box at device size (w, h) with the same
// logical-to-device mapping as the panel raster.
func (p *DetailsPanel) generateTip(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sz := p.tip.Size()
	if w <= 0 || h <= 0 || len(p.tipLines) == 0 || sz.Width <= 0 || sz.Height <= 0 {
		return img
	}
	scale := float64(w) / float64(sz.Width)
	drawTooltip(img, w, h, scale, p.tipLines, p.faces)
	return img
}

// scaledFaceMeasurer measures text with a face created at device-pixel
// size and reports the extents in logical pixels — the same mapping the
// renderer uses when drawing, so the band-label fit test agrees with the
// painted text.
type scaledFaceMeasurer struct {
	face  *opentype.Face
	scale float64
}

func (m scaledFaceMeasurer) Measure(s string) (float64, float64) {
	met := m.face.Metrics()
	return float64(font.MeasureString(m.face, s)) / 64 / m.scale,
		float64(met.Ascent+met.Descent) / 64 / m.scale
}

// fillTriangle rasterises a logical-pixel triangle into img with an exact
// span fill. The band arrow heads and continuation notches are small, so
// a scanline fill is enough and keeps the panel free of a rasteriser.
func fillTriangle(img *image.RGBA, scale float64, tri []mapgeom.Point, col color.RGBA) {
	if len(tri) != 3 {
		return
	}
	minX := math.Min(tri[0].X, math.Min(tri[1].X, tri[2].X))
	maxX := math.Max(tri[0].X, math.Max(tri[1].X, tri[2].X))
	minY := math.Min(tri[0].Y, math.Min(tri[1].Y, tri[2].Y))
	maxY := math.Max(tri[0].Y, math.Max(tri[1].Y, tri[2].Y))
	if minX >= maxX || minY >= maxY {
		return
	}
	bounds := img.Bounds()
	y0 := maxI(int(math.Floor(minY*scale)), bounds.Min.Y)
	y1 := minI(int(math.Ceil(maxY*scale)), bounds.Max.Y)
	u := image.NewUniform(col)
	xs := make([]float64, 0, 3)
	for py := y0; py < y1; py++ {
		yc := (float64(py) + 0.5) / scale
		xs = xs[:0]
		for e := 0; e < 3; e++ {
			a, b := tri[e], tri[(e+1)%3]
			if (a.Y <= yc && yc < b.Y) || (b.Y <= yc && yc < a.Y) {
				xs = append(xs, a.X+(yc-a.Y)*(b.X-a.X)/(b.Y-a.Y))
			}
		}
		if len(xs) < 2 {
			continue
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			sx0 := maxI(int(math.Floor(xs[i]*scale)), bounds.Min.X)
			sx1 := minI(int(math.Ceil(xs[i+1]*scale)), bounds.Max.X)
			if sx1 > sx0 {
				draw.Draw(img, image.Rect(sx0, py, sx1, py+1), u, image.Point{}, draw.Over)
			}
		}
	}
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// fillDiamond rasterises a site-mark diamond (spec §6) into img with an
// exact scanline fill of the |dx|+|dy| <= R shape — the very shape the hit
// test uses (mapgeom.SiteMark.Hit), so what is drawn is what selects. The
// marks are small, like the band heads, so a scanline fill is enough.
func fillDiamond(img *image.RGBA, scale float64, m mapgeom.SiteMark, col color.RGBA) {
	bounds := img.Bounds()
	y0 := maxI(int(math.Floor((m.Y-m.R)*scale)), bounds.Min.Y)
	y1 := minI(int(math.Ceil((m.Y+m.R)*scale)), bounds.Max.Y)
	u := image.NewUniform(col)
	for py := y0; py < y1; py++ {
		half := m.R - math.Abs((float64(py)+0.5)/scale-m.Y)
		if half < 0 {
			continue
		}
		sx0 := maxI(int(math.Floor((m.X-half)*scale)), bounds.Min.X)
		sx1 := minI(int(math.Ceil((m.X+half)*scale)), bounds.Max.X)
		if sx1 > sx0 {
			draw.Draw(img, image.Rect(sx0, py, sx1, py+1), u, image.Point{}, draw.Over)
		}
	}
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Scrolled scrolls the panel by whole pairs.
func (p *DetailsPanel) Scrolled(e *fyne.ScrollEvent) {
	if e.Scrolled.DY == 0 {
		return
	}
	if p.charsPerLine <= 0 {
		return
	}
	step := 3 * p.charsPerLine
	if e.Scrolled.DY > 0 {
		p.topBP -= step
	} else {
		p.topBP += step
	}
	L := p.ctrl.Record().Length()
	maxTop := L - p.charsPerLine
	if maxTop < 0 {
		maxTop = 0
	}
	if p.topBP < 0 {
		p.topBP = 0
	}
	if p.topBP > maxTop {
		p.topBP = maxTop
	}
	p.Refresh()
	// Scrolling moves the bands under a resting pointer: re-resolve the
	// hover so the tooltip follows the band now under the pointer.
	if p.hoverIn {
		p.updateHover(p.hoverPos)
	}
}

// MarkerScrollTo scrolls the panel to the absolute top base the linear
// map's marker drag asks for (the overview↔details link, second slice):
// the requested top snaps to the nearest row boundary of the current
// column grid and clamps to the record, so the first visible wrapped row
// moves by exactly the dragged coordinate delta, in whole rows. Moves
// inside one row leave the panel untouched — no repaint, no range change —
// while the map accumulates them, so nothing drifts sub-row. The published
// visible range follows on the next paint like every other scroll cause.
func (p *DetailsPanel) MarkerScrollTo(top int) {
	chars := p.charsPerLine
	if chars <= 0 {
		return
	}
	snapped := int(math.Round(float64(top)/float64(chars))) * chars
	L := p.ctrl.Record().Length()
	maxTop := L - chars
	if maxTop < 0 {
		maxTop = 0
	}
	if snapped < 0 {
		snapped = 0
	}
	if snapped > maxTop {
		snapped = maxTop
	}
	if snapped == p.topBP {
		return
	}
	p.topBP = snapped
	p.Refresh()
	// Scrolling moves the bands under a resting pointer: re-resolve the
	// hover so the tooltip follows the band now under the pointer.
	if p.hoverIn {
		p.updateHover(p.hoverPos)
	}
}

// SyncToSelection scrolls so the start of the selected feature is visible.
// When the panel has no metrics yet (selection before first paint) the
// deferred sync in generate takes over.
func (p *DetailsPanel) SyncToSelection() {
	if p.charsPerLine <= 0 {
		return
	}
	p.syncedSel = p.ctrl.Selected()
	p.syncedSelVer = p.ctrl.SelectVersion()
	p.syncTopBP(p.charsPerLine)
}

// SyncToMatch scrolls so the current search match is visible, whatever
// feature stays selected. Like SyncToSelection it defers to generate when
// the panel has no metrics yet.
func (p *DetailsPanel) SyncToMatch() {
	if p.charsPerLine <= 0 {
		return
	}
	p.syncMatchTop(p.charsPerLine)
}

// SyncToNav scrolls so the start of the jumped range is visible, whatever
// feature stays selected and whatever the current search match is. Like
// SyncToSelection it defers to generate when the panel has no metrics yet.
func (p *DetailsPanel) SyncToNav() {
	if p.charsPerLine <= 0 {
		return
	}
	p.syncNavTop(p.charsPerLine)
}

// syncTopBP moves topBP so the first interval of the selection is visible.
func (p *DetailsPanel) syncTopBP(chars int) {
	sel := p.ctrl.Selected()
	if sel == "" || chars <= 0 {
		return
	}
	f, ok := p.ctrl.FeatureByID(sel)
	if !ok || len(f.Intervals) == 0 {
		return
	}
	p.topBP = clampStartTop(p, f.Intervals[0].Start, chars)
}

// syncMatchTop moves topBP so the first part of the current search match
// is visible; without a current match it does nothing.
func (p *DetailsPanel) syncMatchTop(chars int) {
	m, ok := p.ctrl.SearchCurrent()
	if !ok || chars <= 0 || len(m.Parts) == 0 {
		return
	}
	p.topBP = clampStartTop(p, m.Parts[0].Start, chars)
}

// syncNavTop moves topBP so the start of the jumped range is visible;
// without an active navigation marker it does nothing.
func (p *DetailsPanel) syncNavTop(chars int) {
	iv, ok := p.ctrl.NavRange()
	if !ok || chars <= 0 {
		return
	}
	p.topBP = clampStartTop(p, iv.Start, chars)
}

// clampStartTop returns a topBP showing start: the context rows above it,
// clamped to the record's row grid. The context is the usual two rows, but
// never more than the rows the last paint fitted minus one (minimum zero),
// so a reveal keeps the target inside VisibleRange even on a short panel —
// two rows at 800×600 with the settings area open, one row on a very short
// window — instead of leaving it below the fold.
func clampStartTop(p *DetailsPanel, start, chars int) int {
	context := p.visibleRows - 1
	if context > 2 {
		context = 2
	}
	if context < 0 {
		context = 0
	}
	target := (start/chars - context) * chars
	L := p.ctrl.Record().Length()
	maxTop := L - chars
	if maxTop < 0 {
		maxTop = 0
	}
	if target < 0 {
		target = 0
	}
	if target > maxTop {
		target = maxTop
	}
	return target
}

// TopBP returns the zero-based first visible base of the panel.
func (p *DetailsPanel) TopBP() int { return p.topBP }

// Compact reports whether the last paint hid the base letters because the
// columns were narrower than compactColW; the ruler, bands and selection
// stay visible in that mode.
func (p *DetailsPanel) Compact() bool { return p.lastCompact }

// VisibleRange returns the half-open window [lo, hi) of bases covered by
// the rows painted in the last generate pass.
func (p *DetailsPanel) VisibleRange() (lo, hi int) {
	lo = p.topBP
	hi = lo + p.charsPerLine*p.visibleRows
	if L := p.ctrl.Record().Length(); hi > L {
		hi = L
	}
	return lo, hi
}

// PaintState is a snapshot of the details panel's current paint state for
// the export workflow (export.go): the drawn rows with their cached band
// geometry, the layout metrics that place them, the protein-strip state
// and the selection/search state of the last generate pass. The
// «Фрагмент панели» export draws exactly these rows with the panel's own
// metrics at scale 1, so the export shows the fragment the screen shows.
// A panel that has never painted a usable layout returns the zero state
// (no rows), which the export reports as an unavailable fragment.
type PaintState struct {
	// Width and Height are the logical panel size; Header is the localized
	// selection header line of the last paint.
	Width, Height float64
	Header        string
	// Rows are the drawn rows with their band geometry (the cached
	// bands of the last paint, narrowed to bandsDrawn).
	Rows []mapgeom.DetailBandRow
	// PairH and BandH are the final row-block and band-area heights the
	// rows were placed with; ColW, Gutter, RowW and LineH are the column
	// grid and letter metrics; HeaderH is the header block height;
	// RulerStep the ruler tick step in bases.
	PairH, BandH                       float64
	ColW, Gutter, RowW, LineH, HeaderH float64
	RulerStep                          int
	// StripH, StripTermTop and ProtPx are the strip metrics of the last
	// pass (StripH already carries the pass's device scale).
	StripH, StripTermTop, ProtPx float64
	// Compact, ShowCoords and ShowComp mirror the panel switches of the
	// last paint; Length is the record length.
	Compact, ShowCoords, ShowComp bool
	Length                        int
	// Selected and SelectedHidden are the selection state; SelectedFeature
	// is the selected feature when it exists (its intervals drive the
	// selection tint).
	Selected        string
	SelectedHidden  bool
	SelectedFeature *dnadata.Feature
	// Highlights are the search matches narrowed to the drawn window,
	// exactly as generate narrows them before painting.
	Highlights []mapgeom.HighlightReq
	// Strip is the protein strip of the last paint (nil when none is
	// drawn); StripReason is the localized fallback explanation and
	// StripFallbackBlock the row index that paints it (-1 when the track
	// is drawable or no drawn row intersects the feature).
	Strip              *proteinStrip
	StripReason        string
	StripFallbackBlock int
}

// PaintState returns the current paint state of the panel (see PaintState).
// It only reads the cached geometry of the last generate pass; it never
// repaints and never changes the scroll, the selection or the view.
func (p *DetailsPanel) PaintState() PaintState {
	if p.lastPl == nil || p.lastPl.w <= 0 || p.lastPl.h <= 0 {
		return PaintState{}
	}
	pl := p.lastPl
	rec := p.ctrl.Record()
	L := rec.Length()
	// The highlights narrowed to the drawn window, exactly the narrowing
	// generate applies before painting (rows span at least the drawn ones).
	visEnd := p.topBP + len(p.bands)*pl.chars
	if visEnd > L {
		visEnd = L
	}
	hls := p.ctrl.SearchHighlights()
	vis := make([]mapgeom.HighlightReq, 0, len(hls))
	for _, h := range hls {
		for _, iv := range h.Parts {
			if iv.End > p.topBP && iv.Start < visEnd {
				vis = append(vis, h)
				break
			}
		}
	}
	var reason string
	if p.prot != nil && p.prot.track.Fallback != mapgeom.ProteinFallbackNone {
		reason = proteinFallbackText(p.ctrl.Language(), p.prot.track.Fallback, p.prot.track.TextLen, p.prot.track.Slots)
	}
	var selFeature *dnadata.Feature
	if f, ok := p.ctrl.FeatureByID(p.ctrl.Selected()); ok {
		selFeature = &f
	}
	return PaintState{
		Width: pl.w, Height: pl.h,
		Header: selectionHeaderText(p.ctrl),
		Rows:   p.bands[:p.bandsDrawn],
		PairH:  p.lastPairH, BandH: p.bandsH,
		ColW: pl.colW, Gutter: pl.gutter, RowW: pl.rowW, LineH: pl.lineH,
		HeaderH: pl.headerH, RulerStep: pl.step,
		StripH: p.lastStripH, StripTermTop: pl.protTermTop, ProtPx: pl.protPx,
		Compact: pl.compact, ShowCoords: p.ctrl.ShowCoords(),
		ShowComp: p.ctrl.ShowComplement() && !pl.compact,
		Length:   L,
		Selected: p.ctrl.Selected(), SelectedHidden: p.ctrl.SelectedHidden(),
		SelectedFeature: selFeature,
		Highlights:      vis,
		Strip:           p.prot, StripReason: reason,
		StripFallbackBlock: proteinFallbackBlock(p.prot, p.bands, p.bandsDrawn),
	}
}

func max64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func min64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
