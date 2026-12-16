package mapgeom

import (
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// Layout constants for the details-panel bands (logical pixels).
const (
	// detailBandHeadFrac and detailBandHeadMax limit the arrow-head length
	// by the band width, like the linear map's heads.
	detailBandHeadFrac = 0.35
	detailBandHeadMax  = 6.0
	// DetailBandContLen is the length of the continuation notch the
	// renderer draws at a band end that continues past the visible window.
	DetailBandContLen = 3.0
	// detailBandLabelPad keeps the band label away from the band edge and
	// from the head/notch decorations.
	detailBandLabelPad = 4.0
	// detailBandMinW drops sub-pixel bands. Bands map bases one-to-one onto
	// the sequence columns, so unlike the map views a narrow feature is
	// never widened: widening would break the alignment with the columns.
	detailBandMinW = 0.5
)

// DetailBandRow is the band geometry of one details-panel row: the
// annotation bands of the bases [Start, End), stacked on lanes that never
// overlap inside the row.
type DetailBandRow struct {
	// Start and End bound the row window in zero-based bases; End is the
	// last visible base plus one, clipped at the record end.
	Start, End int
	// Y is the top of the band area in panel logical pixels.
	Y float64
	// Bands holds one clipped band per visible feature interval;
	// LayoutDetailBands fills it.
	Bands []DetailBand
	// Sites holds the diamond marks of the already-annotated site layer
	// (spec §6) on the dedicated site lane directly below the generic
	// lanes; LayoutDetailBands fills it, empty for records without
	// explicit site features.
	Sites []SiteMark
	// Restrictions holds the occurrence bands of the restriction layer
	// (spec §8) on the dedicated lane below the site lane; LayoutDetailBands
	// fills it, empty when the layer is unavailable (DetailBandsOptions.
	// Restriction nil) or has no occurrence inside the row window.
	Restrictions []RestrictionBand
}

// DetailBand is one drawn band segment of the details panel: a feature
// interval clipped to its row, placed on a lane. X0..X1 and Y0..Y1 are
// panel logical pixels and are the exact paint and hit bounds of the
// segment; Head, the continuation notches and the Label are decorations
// inside those bounds.
type DetailBand struct {
	FeatureID string
	Lane      int
	// Part is the clipped feature interval drawn on this row.
	Part           dnadata.Interval
	X0, X1, Y0, Y1 float64
	Color          color.RGBA
	Direction      dnadata.Direction
	// BodyX0 and BodyX1 bound the rectangular band part; the remaining span
	// is covered by the Head triangle. They equal X0/X1 when the band
	// carries no head.
	BodyX0, BodyX1 float64
	// Head is the arrow-head triangle at the visible biological end of the
	// part: nil when the direction is unknown, when the part is not the
	// biological terminal one, or when that end is clipped by the row edge.
	Head []Point
	// ContLeft and ContRight mark ends that continue past the visible
	// window: a row-edge clip or a join with another part of the feature.
	// The renderer draws them as small notches at the band edge, never as
	// arrow heads, and the gap at a clipped edge stays empty.
	ContLeft, ContRight bool
	// Label is set by AssignDetailBandLabels when the feature name fits
	// inside the band; otherwise the hover tooltip carries the name.
	Label *DetailBandLabel
}

// DetailBandLabel is a feature name drawn inside a details band. X and Y
// are the top-left of the text in panel logical pixels; W and H are the
// measured extents of Text in the band label font.
type DetailBandLabel struct {
	Text       string
	X, Y, W, H float64
}

// DetailBandsOptions configures a details-panel band layout pass.
type DetailBandsOptions struct {
	// Gutter is the panel x of the first sequence column: bands map bases
	// onto the same columns as the sequence letters, so the bands stay
	// aligned with the letters and the ruler.
	Gutter float64
	// ColW is the logical column width in pixels per base.
	ColW float64
	// BandLaneH is the logical height of one lane; the band itself is drawn
	// one pixel shorter, so stacked lanes keep a visible gap.
	BandLaneH float64
	// Hidden marks feature IDs hidden by the annotation-layer toggles
	// (spec §6, first slice): those features emit no band, so they are
	// never painted and never hit-tested. The lane assignment stays
	// shared with the map views and stable across toggles.
	Hidden map[string]bool
	// LayerColor is the display-only colour projection of the annotation
	// layers (Settings → «Слои»), like mapgeom.Options.LayerColor: bands
	// and site marks use it instead of the feature's own record colour.
	LayerColor func(f dnadata.Feature) (color.RGBA, bool)
	// Restriction carries the occurrences of the restriction layer
	// (spec §8) for placement on the dedicated lane below the site lane:
	// one entry per visible enzyme match, clipped to each row window like
	// the generic bands. A nil slice means the layer is unavailable and the
	// rows do not reserve the lane; a non-nil slice reserves it even when
	// empty, so toggling enzymes never moves the other lanes.
	Restriction []RestrictionSite
}

// LayoutDetailBands fills the band geometry of every row: for each row
// window it emits one clipped band per visible generic feature interval,
// placed on deterministic non-overlapping lanes shared with the map views
// (assignLanes). All parts of a composite feature stay on one lane, and
// the lanes depend only on the record and the row windows — never on the
// selection, the scroll position or the zoom — so a feature keeps its lane
// across repaints and overlapping annotations never merge or overwrite.
// Bands wider than the row are clipped to it; the returned count is the
// number of lanes the rows actually use, at least one, so a caller never
// inflates the band area to the whole-record lane maximum. When the record
// carries site features (spec §6), one extra site lane below the generic
// lanes holds the diamond marks of the site layer; the lane is reserved for
// the record, so hiding the site layer never moves the generic bands.
func LayoutDetailBands(rec *dnadata.Record, rows []DetailBandRow, o DetailBandsOptions) int {
	laneOf := assignLanes(rec)
	used := 0
	hasSites := rec.HasSiteFeatures()
	drawnH := o.BandLaneH - 1
	for ri := range rows {
		row := &rows[ri]
		row.Bands = row.Bands[:0]
		row.Sites = row.Sites[:0]
		row.Restrictions = row.Restrictions[:0]
		for _, f := range rec.Features {
			if o.Hidden[f.ID] || dnadata.IsSiteType(f.Type) {
				continue // layer hidden or site feature: no generic band (spec §6)
			}
			termIdx := terminalPartIndex(f)
			nParts := len(f.Intervals)
			for i, iv := range f.Intervals {
				vs, ve := maxInt(iv.Start, row.Start), minInt(iv.End, row.End)
				if vs >= ve {
					continue // interval outside the row window
				}
				x0 := o.Gutter + float64(vs-row.Start)*o.ColW
				x1 := o.Gutter + float64(ve-row.Start)*o.ColW
				if x1-x0 < detailBandMinW {
					continue
				}
				lane := laneOf[f.ID]
				if lane+1 > used {
					used = lane + 1
				}
				y0 := row.Y + float64(lane)*o.BandLaneH
				b := DetailBand{
					FeatureID: f.ID, Lane: lane,
					Part: dnadata.Interval{Start: vs, End: ve},
					X0:   x0, X1: x1,
					Y0: y0, Y1: y0 + drawnH,
					Color:     layerColor(f, o.LayerColor),
					Direction: f.Direction,
					BodyX0:    x0, BodyX1: x1,
				}
				// The arrow head goes on the biological terminal end of the
				// part (from the feature's TerminalPart metadata and strand)
				// and only while that end lies inside the row: a clipped end
				// gets a continuation notch instead, never a head.
				headEnd := false
				if i == termIdx {
					if f.Direction == dnadata.DirectionForward {
						headEnd = ve >= iv.End
					} else {
						headEnd = vs <= iv.Start
					}
				}
				if headEnd {
					if tri := detailBandHead(b); len(tri) == 3 {
						b.Head = tri
						if f.Direction == dnadata.DirectionForward {
							b.BodyX1 = tri[1].X
						} else {
							b.BodyX0 = tri[1].X
						}
					} else {
						headEnd = false
					}
				}
				// Continuation marks: an end clipped by the row edge or
				// joined to another part of the feature (join parts are
				// consecutive in file order). The head wins over the notch
				// at the biological end.
				b.ContLeft = vs > iv.Start || i > 0
				b.ContRight = ve < iv.End || i < nParts-1
				if headEnd {
					if f.Direction == dnadata.DirectionForward {
						b.ContRight = false
					} else {
						b.ContLeft = false
					}
				}
				row.Bands = append(row.Bands, b)
			}
		}
	}
	if hasSites {
		// The site lane sits directly below the generic lanes (spec §6): the
		// generic pass above fixes the lane count, so the marks are placed
		// in a second pass over the rows. The marks are fixed-size diamonds
		// centred on the visible parts, so unlike the proportional bands
		// they are never dropped for a narrow interval: a site keeps its
		// position mark on every row. Selection is resolved at paint time
		// by the panel, like the band selection outlines, so the cached
		// geometry never depends on the selection.
		siteLane := used
		for ri := range rows {
			row := &rows[ri]
			laneY := row.Y + float64(siteLane)*o.BandLaneH + float64(drawnH)/2
			row.Sites = buildSiteMarks(rec, "", o.Hidden, o.LayerColor, func(iv dnadata.Interval) (dnadata.Interval, float64, float64, bool) {
				vs, ve := maxInt(iv.Start, row.Start), minInt(iv.End, row.End)
				if vs >= ve {
					return iv, 0, 0, false // interval outside the row window
				}
				x0 := o.Gutter + float64(vs-row.Start)*o.ColW
				x1 := o.Gutter + float64(ve-row.Start)*o.ColW
				return dnadata.Interval{Start: vs, End: ve}, (x0 + x1) / 2, laneY, true
			})
		}
		used = siteLane + 1
	}
	if o.Restriction != nil {
		// The restriction lane (spec §8) sits directly below the site lane:
		// one proportional band per matched part clipped to the row, on the
		// lane reserved by the layer availability. Narrow matches keep the
		// same minimum band width as the generic bands.
		restrLane := used
		for ri := range rows {
			row := &rows[ri]
			row.Restrictions = row.Restrictions[:0]
			y0 := row.Y + float64(restrLane)*o.BandLaneH
			y1 := y0 + drawnH
			for _, s := range o.Restriction {
				for _, iv := range s.Parts {
					vs, ve := maxInt(iv.Start, row.Start), minInt(iv.End, row.End)
					if vs >= ve {
						continue // part outside the row window
					}
					x0 := o.Gutter + float64(vs-row.Start)*o.ColW
					x1 := o.Gutter + float64(ve-row.Start)*o.ColW
					if x1-x0 < detailBandMinW {
						continue // too narrow to draw, like the generic bands
					}
					row.Restrictions = append(row.Restrictions, RestrictionBand{
						Enzyme: s.Enzyme, Part: dnadata.Interval{Start: vs, End: ve}, Parts: s.Parts,
						X0: x0, X1: x1, Y0: y0, Y1: y1,
						Color: s.Color, Reverse: s.Reverse,
					})
				}
			}
		}
		used = restrLane + 1
	}
	if used < 1 {
		used = 1
	}
	return used
}

// detailBandHead builds the band arrow-head triangle: at the right end for
// forward strand, at the left end for reverse; unknown direction yields no
// head. The head length is bounded by the band width and the head stays
// inside the band height, so stacked lanes never collide.
func detailBandHead(b DetailBand) []Point {
	if b.Direction == dnadata.DirectionUnknown {
		return nil
	}
	w := b.X1 - b.X0
	head := math.Min(detailBandHeadMax, w*detailBandHeadFrac)
	if head < 2 {
		return nil
	}
	midY := (b.Y0 + b.Y1) / 2
	half := (b.Y1 - b.Y0) * 0.38
	if b.Direction == dnadata.DirectionForward {
		return []Point{{X: b.X1, Y: midY}, {X: b.X1 - head, Y: midY - half}, {X: b.X1 - head, Y: midY + half}}
	}
	return []Point{{X: b.X0, Y: midY}, {X: b.X0 + head, Y: midY - half}, {X: b.X0 + head, Y: midY + half}}
}

// bandHeadLen returns the arrow-head length of a band, 0 when it carries
// no head.
func bandHeadLen(b DetailBand) float64 {
	if len(b.Head) != 3 {
		return 0
	}
	if b.Direction == dnadata.DirectionForward {
		return b.X1 - b.Head[1].X
	}
	return b.Head[1].X - b.X0
}

// AssignDetailBandLabels attaches the feature name to the widest drawn
// band of every feature whose name fits inside that band: the width must
// leave room for the label padding and the head/notch decorations, and the
// measured text height must fit the band height with the same 2px
// tolerance the map labels use. A feature without a fitting band gets no
// label; the hover tooltip carries its name instead. Labels are paint-only
// and never take part in hit testing.
func AssignDetailBandLabels(rows []DetailBandRow, rec *dnadata.Record, bandLaneH float64, meas TextMeasurer) {
	drawnH := bandLaneH - 1
	for _, f := range rec.Features {
		var best *DetailBand
		for ri := range rows {
			for bi := range rows[ri].Bands {
				b := &rows[ri].Bands[bi]
				if b.FeatureID != f.ID {
					continue
				}
				if best == nil || b.X1-b.X0 > best.X1-best.X0 {
					best = b
				}
			}
		}
		if best == nil {
			continue
		}
		tw, th := meas.Measure(f.Name)
		room := (best.X1 - best.X0) - bandHeadLen(*best) - 2*detailBandLabelPad
		if best.ContLeft {
			room -= DetailBandContLen
		}
		if best.ContRight {
			room -= DetailBandContLen
		}
		if room < tw || th > drawnH+2 {
			continue // name does not fit: the tooltip carries it on hover
		}
		x := (best.X0+best.X1)/2 - tw/2
		y := best.Y0 + (drawnH-th)/2
		if y < best.Y0 {
			y = best.Y0
		}
		best.Label = &DetailBandLabel{Text: f.Name, X: x, Y: y, W: tw, H: th}
	}
	// Restriction bands (spec §8): the enzyme name goes inside the band
	// when it fits, exactly like a feature name; otherwise the hover
	// tooltip carries it.
	for ri := range rows {
		for bi := range rows[ri].Restrictions {
			b := &rows[ri].Restrictions[bi]
			tw, th := meas.Measure(b.Enzyme)
			if room := (b.X1 - b.X0) - 2*detailBandLabelPad; room < tw || th > drawnH+2 {
				continue
			}
			x := (b.X0+b.X1)/2 - tw/2
			y := b.Y0 + (drawnH-th)/2
			if y < b.Y0 {
				y = b.Y0
			}
			b.Label = &DetailBandLabel{Text: b.Enzyme, X: x, Y: y, W: tw, H: th}
		}
	}
}
