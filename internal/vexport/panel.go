package vexport

// panel.go draws the details-panel fragment scene: the two-strand
// sequence view of the rows the panel currently shows. The scene mirrors
// the on-screen panel renderer (internal/ui/detailspanel.go) primitive
// for primitive on the very same mapgeom band geometry and the same
// localized content, at scale 1, so an export shows exactly the fragment
// the screen shows; only the surface behind differs (vector paths instead
// of the panel's raster canvas).

import (
	"fmt"
	"image/color"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/vdraw"
)

// Panel palette: the details panel's on-screen colours. The values are
// the panel renderer's own constants (internal/ui/detailspanel.go); the
// export scene is handed the palette so the colours have a single source.
type PanelPalette struct {
	Background      color.RGBA
	Text            color.RGBA
	Coord           color.RGBA
	Tint            color.RGBA
	Select          color.RGBA
	Marker          color.RGBA
	Header          color.RGBA
	Cont            color.RGBA
	SearchTint      color.RGBA
	SearchStroke    color.RGBA
	SearchCurTint   color.RGBA
	SearchCurStroke color.RGBA
}

// PanelStrip is the imported /translation strip state of the selected
// CDS (spec §9): the mapped track, the raw qualifier text, the feature
// strand and the localized fallback explanation (empty when the track is
// drawable). nil in the scene means the panel draws no strip.
type PanelStrip struct {
	Track       mapgeom.ProteinTrack
	Direction   dnadata.Direction
	Translation string
	Reason      string
}

// PanelScene is one export paint of the details panel.
type PanelScene struct {
	Width, Height float64
	// Header is the localized selection header line.
	Header string
	// Rows carries the panel's cached band geometry for the drawn rows
	// (mapgeom.DetailBandRow with Y already placed), exactly as the
	// panel's own generate pass produces them.
	Rows []mapgeom.DetailBandRow
	// Font sizes (logical pixels) of the panel faces: header, band
	// labels, coordinate gutter, ruler, sequence glyphs, protein letters.
	HeaderPx, BandLabelPx, CoordPx, RulerPx, GlyphPx, ProtPx float64
	// Row geometry of the last panel layout: the block height (including
	// the protein-strip reservation), the band area height, the column
	// width, the gutter, the row width, the letter line height, the
	// header block height, the ruler tick step and the strip metrics.
	PairH, BandH, ColW, Gutter, RowW, LineH float64
	HeaderH                                 float64
	RulerStep                               int
	StripH, StripTermTop                    float64
	Compact, ShowCoords, ShowComp           bool
	// Length is the record length in bases; the last row is the one whose
	// window ends at it.
	Length int
	// Seq and Comp are the record sequence and its complement; the scene
	// slices the drawn row windows out of them.
	Seq, Comp string
	// Selection and search state of the controller.
	Selected          string
	SelectedHidden    bool
	SelectedIntervals []dnadata.Interval
	Highlights        []mapgeom.HighlightReq
	// Strip is the protein strip state (nil when none is drawn);
	// StripFallbackBlock is the row index that paints the fallback
	// explanation, -1 when the strip is drawable or no drawn row
	// intersects its feature.
	Strip              *PanelStrip
	StripFallbackBlock int
	// Pad, MarkerW and RulerTickH are the panel's pad, the reserved edge
	// column width and the ruler tick height (detailspanel.go constants).
	Pad, MarkerW, RulerTickH float64
	Palette                  PanelPalette
}

// Panel layout constants the scene needs beyond the spec. They mirror the
// panel renderer's private constants (detailspanel.go).
const (
	// panelPairGap is the gap between two letter rows.
	panelPairGap = 2.0
	// proteinLabelTop is the letter top inside the strip, and the gap
	// under the strip to the next block (panelProtBelow).
	proteinLabelTop = 1.0
	panelProtBelow  = 1.0
	// bandNotchHalf is the half-height of the continuation notches.
	bandNotchHalf = 2.5
	// highlightMinSpan skips sub-pixel highlight spans (drawPair).
	highlightMinSpan = 0.5
)

// DrawPanel draws the details-panel fragment scene s into cv.
func DrawPanel(cv vdraw.PanelCanvas, s PanelScene) {
	pal := s.Palette
	header := cv.Font(vdraw.FontLabel, s.HeaderPx)
	bandLabel := cv.Font(vdraw.FontLabel, s.BandLabelPx)
	coord := cv.Font(vdraw.FontMono, s.CoordPx)
	ruler := cv.Font(vdraw.FontMono, s.RulerPx)
	glyph := cv.Font(vdraw.FontMono, s.GlyphPx)
	prot := cv.Font(vdraw.FontMono, s.ProtPx)

	cv.FillRect(0, 0, s.Width, s.Height, pal.Background)
	if header != nil {
		cv.Text(s.Pad, s.Pad, s.Header, header, pal.Header)
	}

	y := s.Pad + s.HeaderH
	for i := range s.Rows {
		row := &s.Rows[i]
		drawPanelRow(cv, s, row, y, i == 0, row.End >= s.Length,
			header, bandLabel, coord, ruler, glyph)
		if s.Strip != nil && (s.Strip.Track.Fallback == mapgeom.ProteinFallbackNone || i == s.StripFallbackBlock) {
			// The strip sits below the ruler of the block and is drawn
			// only when it fits fully inside the panel (detailspanel.go).
			stripY := y + s.PairH - s.StripH - panelProtBelow
			if stripY+s.StripH <= s.Height && prot != nil {
				drawPanelStrip(cv, s, row, stripY, prot)
			}
		}
		y += s.PairH
	}
}

// drawPanelRow paints one row block: bands, marks, tints, labels, the
// letter rows and the ruler (detailspanel.go drawPair, at scale 1).
func drawPanelRow(cv vdraw.PanelCanvas, s PanelScene, row *mapgeom.DetailBandRow,
	y float64, first, last bool, header, bandLabel, coord, ruler, glyph vdraw.Font) {
	pal := s.Palette
	colW := s.ColW
	xOf := func(bp float64) float64 { return s.Gutter + (bp-float64(row.Start))*colW }
	vs, ve := row.Start, row.End
	bandH := s.BandH

	// Row-block geometry: band, optional letter rows, ruler underneath.
	fwdY := y + bandH + panelPairGap
	compY := fwdY + s.LineH + panelPairGap
	rulerY := y + bandH + panelPairGap
	if !s.Compact {
		rulerY = fwdY + s.LineH + panelPairGap
		if s.ShowComp {
			rulerY = compY + s.LineH + panelPairGap
		}
	}

	// Coordinate label: one-based start of the row, right-aligned in its
	// gutter column.
	if s.ShowCoords && coord != nil {
		cv.TextRight(s.Gutter-4, y+bandH/2-s.LineH/2, fmt.Sprintf("%d", vs+1), coord, pal.Coord)
	}

	// Annotation bands (spec §4): body, arrow head, continuation notches
	// and the selection outline.
	for bi := range row.Bands {
		b := &row.Bands[bi]
		cv.FillRect(b.BodyX0, b.Y0, b.BodyX1, b.Y1, b.Color)
		midY := (b.Y0 + b.Y1) / 2
		if len(b.Head) == 3 {
			cv.FillPolygon(b.Head, b.Color)
		}
		if b.ContLeft {
			cv.FillPolygon([]mapgeom.Point{
				{X: b.X0 + mapgeom.DetailBandContLen, Y: midY},
				{X: b.X0, Y: midY - bandNotchHalf}, {X: b.X0, Y: midY + bandNotchHalf},
			}, pal.Cont)
		}
		if b.ContRight {
			cv.FillPolygon([]mapgeom.Point{
				{X: b.X1 - mapgeom.DetailBandContLen, Y: midY},
				{X: b.X1, Y: midY - bandNotchHalf}, {X: b.X1, Y: midY + bandNotchHalf},
			}, pal.Cont)
		}
		if s.Selected == b.FeatureID {
			cv.StrokeRect(b.X0, b.Y0, b.X1, b.Y1, pal.Select)
		}
	}

	// Site marks (spec §6): diamonds on the site lane; selected marks
	// paint a halo first, then last.
	for si := range row.Sites {
		m := &row.Sites[si]
		if s.Selected != m.FeatureID {
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}
	for si := range row.Sites {
		m := &row.Sites[si]
		if s.Selected == m.FeatureID {
			halo := *m
			halo.R = m.R + siteHaloGrow
			cv.FillPolygon(halo.Diamond(), pal.Select)
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}

	// Restriction bands (spec §8): the matched spans with their enzyme
	// name inside when it fits.
	for bi := range row.Restrictions {
		b := &row.Restrictions[bi]
		cv.FillRect(b.X0, b.Y0, b.X1, b.Y1, b.Color)
	}
	for bi := range row.Restrictions {
		if lab := row.Restrictions[bi].Label; lab != nil && bandLabel != nil {
			cv.Text(lab.X, lab.Y, lab.Text, bandLabel, maprender.TextOnColor(row.Restrictions[bi].Color))
		}
	}

	// Tint bottoms: band plus the letter rows actually drawn.
	tintBottom := y + bandH
	if !s.Compact {
		tintBottom = compY + s.LineH
		if !s.ShowComp {
			tintBottom = fwdY + s.LineH
		}
	}

	// Selection tint across band and letter rows, under the glyphs.
	if s.Selected != "" && !s.SelectedHidden {
		for _, iv := range s.SelectedIntervals {
			if iv.End <= vs || iv.Start >= ve {
				continue
			}
			x0 := xOf(maxF(float64(iv.Start), float64(vs)))
			x1 := xOf(minF(float64(iv.End), float64(ve)))
			cv.FillRect(x0, y, x1, tintBottom, pal.Tint)
			cv.StrokeRect(x0, y, x1, tintBottom, pal.Select)
		}
	}

	// Search-match highlights (spec §7), clipped to the row.
	for _, h := range s.Highlights {
		hTint, hStroke := pal.SearchTint, pal.SearchStroke
		if h.Current {
			hTint, hStroke = pal.SearchCurTint, pal.SearchCurStroke
		}
		for _, iv := range h.Parts {
			if iv.End <= vs || iv.Start >= ve {
				continue
			}
			x0 := xOf(maxF(float64(iv.Start), float64(vs)))
			x1 := xOf(minF(float64(iv.End), float64(ve)))
			if x1-x0 < highlightMinSpan {
				continue
			}
			cv.FillRect(x0, y, x1, tintBottom, hTint)
			cv.StrokeRect(x0, y, x1, tintBottom, hStroke)
		}
	}

	// Band labels (spec §4): over the tints, under the sequence glyphs.
	for bi := range row.Bands {
		if lab := row.Bands[bi].Label; lab != nil && bandLabel != nil {
			cv.Text(lab.X, lab.Y, lab.Text, bandLabel, maprender.TextOnColor(row.Bands[bi].Color))
		}
	}

	// Sequences: monospace, one string draw per row. Compact mode hides
	// the letters but keeps the ruler below.
	if !s.Compact && glyph != nil {
		cv.Text(s.Gutter, fwdY, s.Seq[vs:ve], glyph, pal.Text)
		if s.ShowComp {
			cv.Text(s.Gutter, compY, s.Comp[vs:ve], glyph, pal.Text)
		}
	}

	// Strand direction markers on the edge rows, inside the reserved
	// edge columns.
	if (first || last) && !s.Compact && coord != nil {
		rightX := s.Width - s.Pad - s.MarkerW + 2
		leftX := s.Pad + 2
		cv.Text(leftX, fwdY, "5′", coord, pal.Marker)
		cv.Text(rightX, fwdY, "3′", coord, pal.Marker)
		if s.ShowComp {
			cv.Text(leftX, compY, "3′", coord, pal.Marker)
			cv.Text(rightX, compY, "5′", coord, pal.Marker)
		}
	}

	drawPanelRuler(cv, s, row, rulerY, ruler)
}

// drawPanelRuler draws the scale under one row block: baseline, ticks at
// every step and, while «Координаты» is on, the coordinate of every tick
// (detailspanel.go drawRuler, at scale 1).
func drawPanelRuler(cv vdraw.PanelCanvas, s PanelScene, row *mapgeom.DetailBandRow, rulerY float64, ruler vdraw.Font) {
	pal := s.Palette
	xOf := func(bp float64) float64 { return s.Gutter + (bp-float64(row.Start))*s.ColW }
	cv.FillRect(s.Gutter, rulerY, s.Gutter+s.RowW, rulerY+1, pal.Coord)
	first := row.Start
	if mod := first % s.RulerStep; mod != 0 {
		first += s.RulerStep - mod
	}
	for bp := first; bp < row.End; bp += s.RulerStep {
		x := xOf(float64(bp))
		cv.FillRect(x, rulerY, x+1, rulerY+s.RulerTickH, pal.Coord)
		if !s.ShowCoords || ruler == nil {
			continue
		}
		label := fmt.Sprintf("%d", bp+1)
		lx := x + 2
		if lw := ruler.Width(label); lx+lw > s.Gutter+s.RowW {
			continue // keep the label inside the row
		}
		cv.Text(lx, rulerY+s.RulerTickH, label, ruler, pal.Coord)
	}
}

// drawPanelStrip renders the imported /translation strip of one row block
// (detailspanel.go drawProteinStrip, at scale 1).
func drawPanelStrip(cv vdraw.PanelCanvas, s PanelScene, row *mapgeom.DetailBandRow, stripY float64, prot vdraw.Font) {
	pal := s.Palette
	strip := s.Strip
	top := stripY + proteinLabelTop
	if strip.Track.Fallback != mapgeom.ProteinFallbackNone {
		// No aligned track: keep the text with the brief explanation.
		cv.Text(s.Gutter, top, strip.Reason, prot, pal.Coord)
		cv.Text(s.Gutter+prot.Width(strip.Reason)+4, top, strip.Translation, prot, pal.Text)
		return
	}
	track := strip.Track
	for _, g := range track.Glyphs {
		if g.Base < row.Start || g.Base >= row.End {
			continue
		}
		x := s.Gutter + float64(g.Base-row.Start)*s.ColW
		cv.Text(x, top, g.Letter, prot, pal.Text)
	}
	// Terminal labels: N before the first codon, C after the last one,
	// away from the protein (detailspanel.go drawTermLabel).
	reverse := strip.Direction == dnadata.DirectionReverse
	nCell, cCell := proteinTermCells(track, reverse)
	termTop := stripY + s.StripTermTop
	drawTermLabel(cv, s, row, "N", nCell, track.NBase, top, termTop, prot)
	drawTermLabel(cv, s, row, "C", cCell, track.CBase, top, termTop, prot)
}

// drawTermLabel paints one N/C terminal label: the normal cell one column
// outside the terminal codon, falling back to the reserved edge subline
// on the glyph's own column when that cell lies outside the row.
func drawTermLabel(cv vdraw.PanelCanvas, s PanelScene, row *mapgeom.DetailBandRow,
	label string, cell, anchor int, top, termTop float64, prot vdraw.Font) {
	switch {
	case cell >= row.Start && cell < row.End:
		cv.Text(s.Gutter+float64(cell-row.Start)*s.ColW, top, label, prot, s.Palette.Marker)
	case anchor >= row.Start && anchor < row.End:
		cv.Text(s.Gutter+float64(anchor-row.Start)*s.ColW, termTop, label, prot, s.Palette.Marker)
	}
}

// proteinTermCells mirrors detailspanel.go: the record coordinates of the
// cells the N/C terminal labels are drawn in.
func proteinTermCells(track mapgeom.ProteinTrack, reverse bool) (nCell, cCell int) {
	if reverse {
		return track.NBase + 1, track.CBase - 3
	}
	return track.NBase - 1, track.CBase + 3
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
