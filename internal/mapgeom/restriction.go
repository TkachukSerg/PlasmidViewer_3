package mapgeom

// Restriction-site recognition layer (spec §8): the occurrences of the
// external enzyme catalog's motifs found in the record sequence, placed on
// dedicated tracks/rows/lanes of their own — ring track outside the site
// track, linear row between the site row and the axis, details lane below
// the site lane. The layer is display-only: the marks and bands are never
// feature selections, they never mutate the record or the annotation
// layers, and ordinary hit testing (HitCircular, HitLinear,
// HitDetailBands) does not know about them; hovering resolves them through
// the dedicated RestrictionMarkAt / DetailRestrictionAt queries.
//
// The geometry carries no cut positions: a motif match is a span, drawn as
// a fixed-size diamond (ring, linear) or a proportional band (details).
// A match wrapping the circular origin is one result with two parts, and
// each part gets its own mark on the map; overlapping matches at distinct
// starts are all placed.

import (
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// RestrictionSite is one enzyme occurrence prepared for placement: the
// enzyme name, its display colour, whether the motif matched in the
// reverse-complement orientation, and the matched span's parts (one for a
// plain match, two for a circular wrap). The controller produces these
// from the catalog search; mapgeom only places them.
type RestrictionSite struct {
	Enzyme  string
	Color   color.RGBA
	Reverse bool
	Parts   []dnadata.Interval
}

// RestrictionMark is one diamond mark of a restriction occurrence on the
// ring or the linear overview: fixed size, own track/row, hover-only.
type RestrictionMark struct {
	// Enzyme is the catalog name of the occurrence; the hover tooltip
	// carries it with the one-based coordinates.
	Enzyme string
	// Part is the record interval this mark draws (clipped to the visible
	// window in the linear view).
	Part dnadata.Interval
	// Parts are every record interval of the whole occurrence — one for a
	// plain match, two for a circular wrap — exactly as the site carries
	// them, unclipped. The hover tooltip shows all of them, so a match
	// wrapping the origin reads both parts from either of its marks;
	// overlapping occurrences of the same enzyme each keep their own parts.
	Parts []dnadata.Interval
	// X and Y are the mark centre in logical pixels; R its half-diagonal.
	X, Y, R float64
	// Color is the enzyme's display colour (see the UI palette).
	Color color.RGBA
	// Reverse marks the reverse-complement orientation of the match.
	Reverse bool
}

// Diamond returns the mark diamond as a closed polygon of four vertices —
// the exact paint shape, shared with the hit test like SiteMark.
func (m RestrictionMark) Diamond() []Point {
	return []Point{
		{X: m.X + m.R, Y: m.Y},
		{X: m.X, Y: m.Y - m.R},
		{X: m.X - m.R, Y: m.Y},
		{X: m.X, Y: m.Y + m.R},
	}
}

// Hit reports whether p lies inside the mark diamond, with the same
// one-pixel tolerance as the other thin hit targets.
func (m RestrictionMark) Hit(p Point) bool {
	return math.Abs(p.X-m.X)+math.Abs(p.Y-m.Y) <= m.R+siteHitTol
}

// RestrictionMarkAt returns the first mark containing p, in mark order, or
// nil. Restriction marks are hover-only: this is the tooltip query, never
// a selection.
func RestrictionMarkAt(marks []RestrictionMark, p Point) *RestrictionMark {
	for i := range marks {
		if marks[i].Hit(p) {
			return &marks[i]
		}
	}
	return nil
}

// RestrictionBand is one occurrence in the details panel: a proportional
// band over the matched span on the dedicated restriction lane, with the
// enzyme name drawn inside when it fits. Like the mark it is hover-only.
type RestrictionBand struct {
	Enzyme string
	// Part is the row-window-clipped span this band draws.
	Part dnadata.Interval
	// Parts are every record interval of the whole occurrence, unclipped
	// and exactly as the site carries them: the hover tooltip shows all of
	// them, so a wrap reads both parts from either row's band.
	Parts   []dnadata.Interval
	X0, X1  float64
	Y0, Y1  float64
	Color   color.RGBA
	Reverse bool
	// Label is set by AssignDetailBandLabels when the enzyme name fits
	// inside the band; otherwise the hover tooltip carries it.
	Label *DetailBandLabel
}

// Hit reports whether p lies inside the band rectangle.
func (b RestrictionBand) Hit(p Point) bool {
	return p.X >= b.X0 && p.X <= b.X1 && p.Y >= b.Y0 && p.Y <= b.Y1
}

// DetailRestrictionAt returns the first restriction band containing p
// across the rows, in row order, or nil. The details-panel hover query;
// it never selects.
func DetailRestrictionAt(rows []DetailBandRow, p Point) *RestrictionBand {
	for ri := range rows {
		for bi := range rows[ri].Restrictions {
			if rows[ri].Restrictions[bi].Hit(p) {
				return &rows[ri].Restrictions[bi]
			}
		}
	}
	return nil
}
