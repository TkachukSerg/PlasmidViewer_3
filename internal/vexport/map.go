package vexport

// map.go draws the two overview map scenes — the circular ring and the
// proportional linear map — into a vdraw.RingCanvas. The scenes mirror the
// on-screen raster renderers (internal/maprender/render.go) primitive for
// primitive on the very same mapgeom layouts, colors and geometry
// helpers, so an export shows exactly what the screen shows; only the
// surface behind differs (vector paths instead of scanline rasters).

import (
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/vdraw"
)

// Geometry constants of the map scenes. They mirror the private render
// constants of internal/maprender/render.go (and maprender.DetailsTickH,
// which is exported): the export must place every mark at the same logical
// position as the screen.
const (
	// Ring tick graduations.
	ringTickMinor = 4.0
	ringTickMajor = 9.0
	// Ring tick label size and offset from the tick end.
	ringTickFontPx  = 9.0
	ringTickLabelDy = 5.0
	// Linear tick graduations and label offset below the axis.
	linTickMinor   = 3.0
	linTickMajor   = 7.0
	linTickFontPx  = 10.0
	linTickLabelDy = 2.0
	// The axis ring is a 1.5-wide band (0.75 each side of the radius).
	axisHalfWidth = 0.75
	// Label boxes sit labelOffsetFrac of the label font size above their
	// anchor (the renderer's drawTextCentered top convention at scale 1).
	labelOffsetFrac = 0.7
	// Selected linear arrows paint a halo 1.5 logical pixels around body
	// and head (render.go).
	linearSelectHalo = 1.5
	// Selected site marks paint a halo at R+1.6 (render.go).
	siteHaloGrow = 1.6
	// The search/jump strip below the linear axis and the details-range
	// band above it (render.go).
	searchStripH = 4.0
	detailsBandH = 3.0
	// Centre text: drawn at up to centerTextMaxPx and shrunk down to
	// centerTextMinPx, keeping centerClear from the axis and reserving
	// centerLabelClear while tick labels are drawn (render.go).
	centerTextMaxPx  = 15.0
	centerTextMinPx  = 8.0
	centerClear      = 12.0
	centerLabelClear = 12.0
)

// DrawCircular draws the circular layout l into cv. labelSize is the
// logical label font size the layout was measured with (the window's
// maprender.Faces.LabelSize), so labels keep the screen's metrics.
func DrawCircular(cv vdraw.RingCanvas, l *mapgeom.CircularLayout, labelSize float64) {
	pal := maprender.PaletteColors()
	label := cv.Font(vdraw.FontLabel, labelSize)
	tick := cv.Font(vdraw.FontLabel, ringTickFontPx)

	// Background.
	cv.FillRect(0, 0, l.Width, l.Height, pal.Background)

	// Axis circle and ticks: thin gray ring, ticks pointing inwards,
	// rare one-based numbers just inside it.
	cv.FillRingBand(l.Center.X, l.Center.Y, l.AxisRadius-axisHalfWidth, l.AxisRadius+axisHalfWidth, 0, 2*math.Pi, pal.Axis)
	for _, t := range l.Ticks {
		length := ringTickMinor
		if t.Major {
			length = ringTickMajor
		}
		p0 := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius)
		p1 := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius-length)
		cv.StrokeSegment(p0, p1, 1, pal.Axis)
		if t.Major && t.Label != "" {
			lp := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius-length-ringTickLabelDy-3)
			cv.TextCentered(lp.X, lp.Y-ringTickLabelDy, t.Label, tick, pal.TickText)
		}
	}

	// Feature bands with selection outlines and arrow heads.
	jun := maprender.ExportArcJunctions(l.Arcs)
	for i, a := range l.Arcs {
		if a.Selected {
			drawCircularSelection(cv, l.Center, a, jun[i], pal.Select)
		}
		drawCircularArcColour(cv, l.Center, a, jun[i], a.Selected, a.Color)
	}

	// Site marks (spec §6): diamonds on the dedicated site track; selected
	// marks paint a halo first, then last so neither is covered.
	for _, m := range l.Sites {
		if !m.Selected {
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}
	for _, m := range l.Sites {
		if m.Selected {
			sel := m
			sel.R = m.R + siteHaloGrow
			cv.FillPolygon(sel.Diamond(), pal.Select)
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}

	// Restriction marks (spec §8): diamonds on the dedicated track.
	for _, m := range l.Restrictions {
		cv.FillPolygon(m.Diamond(), m.Color)
	}

	// Coordinate-jump marker bands (spec §3) outside the outermost track,
	// under the search bands.
	for _, h := range l.Nav {
		cv.FillRingBand(l.Center.X, l.Center.Y, h.R0, h.R1, h.StartAngle, h.EndAngle, pal.Nav)
	}
	// Search-match bands outside the outermost track, under the labels.
	for _, h := range l.Highlight {
		col := pal.Search
		if h.Current {
			col = pal.SearchCurrent
		}
		cv.FillRingBand(l.Center.X, l.Center.Y, h.R0, h.R1, h.StartAngle, h.EndAngle, col)
	}

	// Labels: arc-following (rotated) and callouts with leader lines.
	for _, lab := range l.Labels {
		if lab.OnArc {
			cv.RotatedText(lab.Center, lab.Text, lab.Angle, label, pal.Label)
			continue
		}
		if len(lab.Leader) == 2 {
			cv.StrokeSegment(lab.Leader[0], lab.Leader[1], 1, pal.Leader)
		}
		cv.TextCentered(lab.Center.X, lab.Center.Y-labelSize*labelOffsetFrac, lab.Text, label, pal.Label)
	}
	// Restriction labels (spec §8): drawn last so the enzyme names stay
	// readable over the highlight bands.
	for _, lab := range l.RestrictionLabels {
		cv.TextCentered(lab.Center.X, lab.Center.Y-labelSize*labelOffsetFrac, lab.Text, label, pal.Label)
	}

	// Centre text: record name and length, shrunk with the ring so it
	// never crosses the inward ticks or the tick labels.
	drawCenterText(cv, l)
}

// drawCircularSelection paints the dark selection silhouette of one arc:
// the angular slab offset from the band by the halo width and past the
// open ends, plus the dilated arrow head (maprender selection.go).
func drawCircularSelection(cv vdraw.RingCanvas, center mapgeom.Point, a mapgeom.Arc, jun [2]bool, col color.RGBA) {
	head := len(a.Head) == 3
	a0, a1 := a.BodyStartAngle, a.BodyEndAngle
	halo := maprender.SelectHaloWidth
	e0, e1 := halo/a.R0, halo/a.R0
	if head {
		reach := halo / ((a.R0 + a.R1) / 2)
		if a.Direction == dnadata.DirectionForward {
			e0, e1 = halo/a.R0, reach
		} else {
			e0, e1 = reach, halo/a.R0
		}
	}
	if jun[0] {
		e0 = 0
	}
	if jun[1] {
		e1 = 0
	}
	// Keep the slab sweep under a full turn (selection.go).
	if budget := 2*math.Pi - 1e-4 - (a1 - a0); budget <= 0 {
		e0, e1 = 0, 0
	} else if (a1-a0)+e0+e1 > 2*math.Pi-1e-4 {
		f := budget / (e0 + e1)
		e0, e1 = e0*f, e1*f
	}
	cv.FillRingBand(center.X, center.Y, a.R0-halo, a.R1+halo, a0-e0, a1+e1, col)
	if head {
		cv.FillPolygon(maprender.ExportOffsetHead(a.Head, halo), col)
	}
}

// drawCircularArcColour paints the coloured band and head of one arc,
// overlapping a selected band's ends by the junction overlap so the
// silhouette junctions stay a single colour (maprender selection.go).
func drawCircularArcColour(cv vdraw.RingCanvas, center mapgeom.Point, a mapgeom.Arc, jun [2]bool, selected bool, col color.RGBA) {
	a0, a1 := a.BodyStartAngle, a.BodyEndAngle
	overlap := maprender.SelectHeadOverlap / ((a.R0 + a.R1) / 2)
	if selected && (jun[0] || (len(a.Head) == 3 && a.Direction != dnadata.DirectionForward)) {
		a0 -= overlap
	}
	if selected && (jun[1] || (len(a.Head) == 3 && a.Direction == dnadata.DirectionForward)) {
		a1 += overlap
	}
	cv.FillRingBand(center.X, center.Y, a.R0, a.R1, a0, a1, col)
	if len(a.Head) == 3 {
		cv.FillPolygon(a.Head, col)
	}
}

// drawCenterText draws the ring's centre block: the same shrink-to-fit
// rule as the renderer (maprender render.go), measured with the canvas's
// own vector font.
func drawCenterText(cv vdraw.RingCanvas, l *mapgeom.CircularLayout) {
	pal := maprender.PaletteColors()
	name := cv.Font(vdraw.FontLabel, centerTextMaxPx)
	if name == nil {
		return
	}
	width := func(line string) float64 { return name.Width(line) }
	clear := l.AxisRadius - centerClear
	for _, t := range l.Ticks {
		if t.Label != "" {
			clear -= centerLabelClear
			break
		}
	}
	widest := func(lines []string) float64 {
		w := 0.0
		for _, line := range lines {
			if v := width(line); v > w {
				w = v
			}
		}
		return w
	}
	fit := func(lines []string) float64 {
		w := widest(lines)
		if w <= 0 {
			return centerTextMinPx
		}
		return math.Min(math.Max(centerTextMaxPx*2*clear/w, centerTextMinPx), centerTextMaxPx)
	}
	lines := l.CenterText
	size := fit(lines)
	if len(lines) > 1 && width(lines[0])*size/centerTextMaxPx > 2*clear {
		lines = lines[1:]
		size = fit(lines)
	}
	face := cv.Font(vdraw.FontLabel, size)
	if face == nil {
		face = name
	}
	step := size + 1
	for i, line := range lines {
		cv.TextCentered(l.Center.X, l.Center.Y-float64(len(lines)-1-i)*step, line, face, pal.Label)
	}
}

// DrawLinear draws the linear layout l into cv. labelSize is the logical
// label font size the layout was measured with.
func DrawLinear(cv vdraw.RingCanvas, l *mapgeom.LinearLayout, labelSize float64) {
	pal := maprender.PaletteColors()
	label := cv.Font(vdraw.FontLabel, labelSize)
	tick := cv.Font(vdraw.FontLabel, linTickFontPx)

	// Background.
	cv.FillRect(0, 0, l.Width, l.Height, pal.Background)

	// Details-panel visible-range marker (the overview↔details link): a
	// dark teal band with end ticks in the gap between the last track and
	// the axis.
	for _, d := range l.Details {
		cv.FillRect(d.X0, l.AxisY-detailsBandH, d.X1, l.AxisY-1, pal.Details)
		cv.FillRect(d.X0, l.AxisY-maprender.DetailsTickH, d.X0+1, l.AxisY-1, pal.Details)
		cv.FillRect(d.X1-1, l.AxisY-maprender.DetailsTickH, d.X1, l.AxisY-1, pal.Details)
	}

	// Coordinate-jump marker bands (spec §3) below the axis, under the
	// search bands.
	for _, h := range l.Nav {
		cv.FillRect(h.X0, l.AxisY+1, h.X1, l.AxisY+1+searchStripH, pal.Nav)
	}
	// Search-match bands below the axis.
	for _, h := range l.Highlight {
		col := pal.Search
		if h.Current {
			col = pal.SearchCurrent
		}
		cv.FillRect(h.X0, l.AxisY+1, h.X1, l.AxisY+1+searchStripH, col)
	}

	// Axis and ticks.
	cv.StrokeSegment(mapgeom.Point{X: l.Plot.X0, Y: l.AxisY}, mapgeom.Point{X: l.Plot.X1, Y: l.AxisY}, 1, pal.Axis)
	for _, t := range l.Ticks {
		length := linTickMinor
		if t.Major {
			length = linTickMajor
		}
		cv.StrokeSegment(mapgeom.Point{X: t.X, Y: l.AxisY}, mapgeom.Point{X: t.X, Y: l.AxisY + length}, 1, pal.Axis)
		if t.Major && t.Label != "" {
			cv.TextCentered(t.X, l.AxisY+length+linTickLabelDy, t.Label, tick, pal.TickText)
		}
	}

	// Feature arrows on their tracks: body rect plus head triangle form
	// one silhouette; the selection halo follows both.
	for _, a := range l.Arrows {
		if a.Selected {
			cv.FillRect(a.BodyX0-linearSelectHalo, a.Y0-linearSelectHalo, a.BodyX1+linearSelectHalo, a.Y1+linearSelectHalo, pal.Select)
			if len(a.Head) == 3 {
				cv.FillPolygon(maprender.ExportExpandTri(a.Head, linearSelectHalo), pal.Select)
			}
		}
		cv.FillRect(a.BodyX0, a.Y0, a.BodyX1, a.Y1, a.Color)
		if len(a.Head) == 3 {
			cv.FillPolygon(a.Head, a.Color)
		}
	}

	// Site marks (spec §6): diamonds on the dedicated site row.
	for _, m := range l.Sites {
		if !m.Selected {
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}
	for _, m := range l.Sites {
		if m.Selected {
			sel := m
			sel.R = m.R + siteHaloGrow
			cv.FillPolygon(sel.Diamond(), pal.Select)
			cv.FillPolygon(m.Diamond(), m.Color)
		}
	}

	// Restriction marks (spec §8): diamonds on the dedicated row.
	for _, m := range l.Restrictions {
		cv.FillPolygon(m.Diamond(), m.Color)
	}

	// Labels: inside the arrow when they fit, otherwise above it.
	for _, lab := range l.Labels {
		col := pal.Label
		if lab.Inside {
			col = maprender.TextOnColor(maprender.ExportArrowColor(l, lab.FeatureID))
		}
		cv.TextCentered(lab.Center.X, lab.Center.Y-labelSize*labelOffsetFrac, lab.Text, label, col)
	}
	// Restriction labels (spec §8): drawn last.
	for _, lab := range l.RestrictionLabels {
		cv.TextCentered(lab.Center.X, lab.Center.Y-labelSize*labelOffsetFrac, lab.Text, label, pal.Label)
	}
}
