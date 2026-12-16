package maprender

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/font"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// Centre text metrics: the block is drawn at up to centerTextMaxPx logical
// pixels and shrunk (down to centerTextMinPx, dropping the name line only
// as a last resort) so it stays clear of the inward ticks: centerClear is
// the clearance from the axis to the tick marks, and while tick labels are
// drawn another centerLabelClear is reserved for them.
const (
	centerTextMaxPx  = 15.0
	centerTextMinPx  = 8.0
	centerClear      = 12.0
	centerLabelClear = 12.0
	// searchStripH is the height of the linear search-match band drawn
	// directly below the axis.
	searchStripH = 4.0
	// detailsBandH and DetailsTickH size the linear details-range marker:
	// a band with end ticks giving it a span shape, drawn in the gap
	// between the last track and the axis — a lane of its own above the
	// search and jump strip below the axis. DetailsTickH is exported:
	// the map widget grabs the marker's full drawn strip (from the tick
	// top down to one pixel above the axis) as the start surface of the
	// marker drag, so the hit strip can never drift from the painted one.
	detailsBandH = 3.0
	DetailsTickH = 5.0
)

// RenderCircular rasterises a circular layout at the given device-pixel
// scale. Selected features get a dark outline around band and arrow head so
// the selection stays visible without colour discrimination.
func RenderCircular(l *mapgeom.CircularLayout, scale float64, f *Faces) image.Image {
	w := int(math.Ceil(l.Width * scale))
	h := int(math.Ceil(l.Height * scale))
	s := newSurface(w, h)
	labelFace, err := f.LabelFace(f.LabelSize() * scale)
	if err != nil {
		return s.img
	}
	tickFace, terr := f.LabelFace(9 * scale)
	if terr != nil {
		tickFace = labelFace
	}

	// Axis circle and ticks: thin gray ring, ticks pointing inwards,
	// rare one-based numbers just inside it.
	s.fillRing(l.Center.X, l.Center.Y, l.AxisRadius-0.75, l.AxisRadius+0.75, colAxis, scale)
	for _, t := range l.Ticks {
		length := 4.0
		if t.Major {
			length = 9.0
		}
		p0 := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius)
		p1 := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius-length)
		s.strokeSegment(p0, p1, 1, scale, colAxis)
		if t.Major && t.Label != "" {
			lp := mapgeom.PointAt(l.Center, t.Angle, l.AxisRadius-length-8)
			s.drawTextCentered(lp.X, lp.Y-5, t.Label, tickFace, colTickText, scale)
		}
	}

	// Feature bands with selection outlines and arrow heads. Band and head
	// form one arrow silhouette: the band stops at the head base, the head
	// (wider than the band) tapers to the tip. Selected bands paint the
	// dark selection contour under their colour fill (see selection.go).
	jun := arcJunctionsFor(l.Arcs)
	for i, a := range l.Arcs {
		if a.Selected {
			s.fillCircularSelection(l.Center.X, l.Center.Y, a, jun[i], scale)
		}
		s.fillCircularArcColour(l.Center.X, l.Center.Y, a, jun[i], a.Selected, scale)
	}

	// Site marks (spec §6): fixed-size diamonds on the dedicated site track
	// outside the generic lanes. A selected mark gets the same dark halo as
	// the bands; the diamond shape itself is what tells the site layer
	// apart from the generic arcs. Selected marks paint last so their halo
	// and fill are never covered by a coincident unselected mark.
	for _, m := range l.Sites {
		if !m.Selected {
			s.fillPolygon(m.Diamond(), m.Color, scale)
		}
	}
	for _, m := range l.Sites {
		if m.Selected {
			sel := m
			sel.R = m.R + 1.6
			s.fillPolygon(sel.Diamond(), colSelect, scale)
			s.fillPolygon(m.Diamond(), m.Color, scale)
		}
	}

	// Restriction marks (spec §8): fixed-size diamonds on the dedicated
	// track outside the site track. Hover-only — they carry no selection
	// state and the feature hit tests ignore them.
	for _, m := range l.Restrictions {
		s.fillPolygon(m.Diamond(), m.Color, scale)
	}

	// Coordinate-jump marker bands (spec §3) outside the outermost track,
	// under the search bands.
	for _, h := range l.Nav {
		s.fillRingBand(l.Center.X, l.Center.Y, h.R0, h.R1, h.StartAngle, h.EndAngle, colNav, scale)
	}

	// Search-match bands outside the outermost track, under the labels.
	for _, h := range l.Highlight {
		col := colSearch
		if h.Current {
			col = colSearchCurrent
		}
		s.fillRingBand(l.Center.X, l.Center.Y, h.R0, h.R1, h.StartAngle, h.EndAngle, col, scale)
	}

	// Labels: arc-following (rotated) and callouts with leader lines.
	for _, lab := range l.Labels {
		if lab.OnArc {
			s.drawRotatedText(lab.Center, lab.Text, lab.Angle, labelFace, colLabel, scale)
			continue
		}
		if len(lab.Leader) == 2 {
			s.strokeSegment(lab.Leader[0], lab.Leader[1], 1, scale, colLeader)
		}
		s.drawTextCentered(lab.Center.X, lab.Center.Y-f.LabelSize()*0.7, lab.Text, labelFace, colLabel, scale)
	}

	// Restriction labels (spec §8): drawn last so the enzyme names stay
	// readable over the highlight bands.
	for _, lab := range l.RestrictionLabels {
		s.drawTextCentered(lab.Center.X, lab.Center.Y-f.LabelSize()*0.7, lab.Text, labelFace, colLabel, scale)
	}

	// Centre text: record name and length. The block shrinks with the ring
	// so it never crosses the inward ticks or the tick labels.
	if nameFace, err := f.LabelFace(centerTextMaxPx * scale); err == nil {
		width := func(line string) float64 {
			return float64(font.MeasureString(nameFace, line)) / 64 / scale
		}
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
			return math.Min(math.Max(centerTextMaxPx*2*clear/widest(lines), centerTextMinPx), centerTextMaxPx)
		}
		lines := l.CenterText
		size := fit(lines)
		if len(lines) > 1 && width(lines[0])*size/centerTextMaxPx > 2*clear {
			lines = lines[1:]
			size = fit(lines)
		}
		face, err := f.LabelFace(size * scale)
		if err != nil {
			face = nameFace
		}
		step := size + 1
		for i, line := range lines {
			s.drawTextCentered(l.Center.X, l.Center.Y-float64(len(lines)-1-i)*step, line, face, colLabel, scale)
		}
	}
	return s.img
}

// expandTri pushes every vertex of a triangle away from its centroid by d,
// giving the selection outline a halo around the whole arrow silhouette.
func expandTri(tri []mapgeom.Point, d float64) []mapgeom.Point {
	if len(tri) != 3 {
		return tri
	}
	var cx, cy float64
	for _, p := range tri {
		cx += p.X
		cy += p.Y
	}
	cx, cy = cx/3, cy/3
	out := make([]mapgeom.Point, 3)
	for i, p := range tri {
		dx, dy := p.X-cx, p.Y-cy
		n := math.Hypot(dx, dy)
		if n == 0 {
			out[i] = p
			continue
		}
		out[i] = mapgeom.Point{X: p.X + dx/n*d, Y: p.Y + dy/n*d}
	}
	return out
}

// RenderLinear rasterises a linear layout: axis with 1-2-5 ticks,
// proportional arrows on tracks and labels inside or above the arrows.
func RenderLinear(l *mapgeom.LinearLayout, scale float64, f *Faces) image.Image {
	w := int(math.Ceil(l.Width * scale))
	h := int(math.Ceil(l.Height * scale))
	s := newSurface(w, h)
	labelFace, err := f.LabelFace(f.LabelSize() * scale)
	if err != nil {
		return s.img
	}
	tickFace, err := f.LabelFace(10 * scale)
	if err != nil {
		tickFace = labelFace
	}

	// Details-panel visible-range marker (the overview↔details link, first
	// slice): a dark teal band with end ticks in the gap between the last
	// track and the axis — above the search/jump strip below the axis and
	// never covering features, bands or labels.
	for _, d := range l.Details {
		s.fillRect(d.X0, l.AxisY-detailsBandH, d.X1, l.AxisY-1, colDetails, scale)
		// End caps inside the band edges: the whole marker footprint, caps
		// included, then stays within the plot even where the band was
		// pulled back from an axis edge (mapgeom buildDetails).
		s.fillRect(d.X0, l.AxisY-DetailsTickH, d.X0+1, l.AxisY-1, colDetails, scale)
		s.fillRect(d.X1-1, l.AxisY-DetailsTickH, d.X1, l.AxisY-1, colDetails, scale)
	}

	// Coordinate-jump marker bands (spec §3) below the axis, under the
	// search bands and drawn before the ticks so the graduations stay
	// readable on top of them.
	for _, h := range l.Nav {
		s.fillRect(h.X0, l.AxisY+1, h.X1, l.AxisY+1+searchStripH, colNav, scale)
	}

	// Search-match bands below the axis, drawn before the ticks so the
	// graduations stay readable on top of them.
	for _, h := range l.Highlight {
		col := colSearch
		if h.Current {
			col = colSearchCurrent
		}
		s.fillRect(h.X0, l.AxisY+1, h.X1, l.AxisY+1+searchStripH, col, scale)
	}

	// Axis and ticks.
	s.strokeSegment(mapgeom.Point{X: l.Plot.X0, Y: l.AxisY}, mapgeom.Point{X: l.Plot.X1, Y: l.AxisY}, 1, scale, colAxis)
	for _, t := range l.Ticks {
		length := 3.0
		if t.Major {
			length = 7.0
		}
		s.strokeSegment(mapgeom.Point{X: t.X, Y: l.AxisY}, mapgeom.Point{X: t.X, Y: l.AxisY + length}, 1, scale, colAxis)
		if t.Major && t.Label != "" {
			s.drawTextCentered(t.X, l.AxisY+length+2, t.Label, tickFace, colTickText, scale)
		}
	}

	// Feature arrows on their tracks: body rect plus head triangle form one
	// silhouette; the selection halo follows both.
	for _, a := range l.Arrows {
		if a.Selected {
			s.fillRect(a.BodyX0-1.5, a.Y0-1.5, a.BodyX1+1.5, a.Y1+1.5, colSelect, scale)
			if len(a.Head) == 3 {
				s.fillPolygon(expandTri(a.Head, 1.5), colSelect, scale)
			}
		}
		s.fillRect(a.BodyX0, a.Y0, a.BodyX1, a.Y1, a.Color, scale)
		if len(a.Head) == 3 {
			s.fillPolygon(a.Head, a.Color, scale)
		}
	}

	// Site marks (spec §6): fixed-size diamonds on the dedicated site row
	// between the generic tracks and the axis, sharing the diamond shape
	// (and its hit test) with the ring marks; a selected mark gets the same
	// dark halo as the arrows. Selected marks paint last so their halo and
	// fill are never covered by a coincident unselected mark.
	for _, m := range l.Sites {
		if !m.Selected {
			s.fillPolygon(m.Diamond(), m.Color, scale)
		}
	}
	for _, m := range l.Sites {
		if m.Selected {
			sel := m
			sel.R = m.R + 1.6
			s.fillPolygon(sel.Diamond(), colSelect, scale)
			s.fillPolygon(m.Diamond(), m.Color, scale)
		}
	}

	// Restriction marks (spec §8): fixed-size diamonds on the dedicated
	// row between the site row and the axis. Hover-only, like the ring
	// marks.
	for _, m := range l.Restrictions {
		s.fillPolygon(m.Diamond(), m.Color, scale)
	}

	// Labels: inside the arrow when they fit, otherwise above it.
	for _, lab := range l.Labels {
		col := colLabel
		if lab.Inside {
			col = TextOnColor(arrowColor(l, lab.FeatureID))
		}
		s.drawTextCentered(lab.Center.X, lab.Center.Y-f.LabelSize()*0.7, lab.Text, labelFace, col, scale)
	}
	// Restriction labels (spec §8): drawn last so the enzyme names stay
	// readable over the highlight bands of the row.
	for _, lab := range l.RestrictionLabels {
		s.drawTextCentered(lab.Center.X, lab.Center.Y-f.LabelSize()*0.7, lab.Text, labelFace, colLabel, scale)
	}
	return s.img
}

// arrowColor returns the colour of the widest visible arrow of a feature,
// used to choose a contrasting label colour inside the arrow.
func arrowColor(l *mapgeom.LinearLayout, id string) color.RGBA {
	var best color.RGBA
	width := -1.0
	for _, a := range l.Arrows {
		if a.FeatureID != id {
			continue
		}
		if w := a.X1 - a.X0; w > width {
			width = w
			best = a.Color
		}
	}
	return best
}
