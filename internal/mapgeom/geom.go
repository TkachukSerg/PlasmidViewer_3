// Package mapgeom computes the map geometry for the circular and linear
// views and answers hit-test questions against that geometry. It is pure
// (no GUI, no rasterisation): the renderer and the selection handler consume
// the very same primitives produced here.
//
// All coordinates are logical pixels of the widget. The renderer multiplies
// them by the device-pixel ratio when rasterising (see ScalePoint), and mouse
// events arrive in the same logical units, so hit testing needs no scaling.
package mapgeom

import (
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// Point is a logical-pixel coordinate.
type Point struct{ X, Y float64 }

// Rect is an axis-aligned box in logical pixels.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Contains reports whether p lies inside the rect (inclusive edges).
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X0 && p.X <= r.X1 && p.Y >= r.Y0 && p.Y <= r.Y1
}

// TextMeasurer reports the drawn size of a label. The renderer passes the
// measurer built from the same font face it draws with, so layout and
// rendering agree on text extents.
type TextMeasurer interface {
	Measure(text string) (w, h float64)
}

// Options configures a layout pass.
type Options struct {
	// Width and Height are the logical widget size.
	Width, Height float64
	// Measure provides label extents from the renderer font.
	Measure TextMeasurer
	// Angle rotates the circular layout about its centre as a display-only
	// view angle, in radians, clockwise-positive like the screen-space
	// angles of BPAngle and CircleTick.Angle (the y axis points down). It
	// turns the whole ring geometry — arcs, arrow heads, ticks and their
	// coordinate labels, site and restriction marks, feature labels and
	// leader lines, and the search/jump highlight bands — as one rigid
	// picture: the drawn position of every element, its hit target and the
	// base its coordinate label names all turn together, while the centre
	// text stays put. The angle changes no record, selection, search or
	// matching state; LayoutLinear ignores it. The zero value keeps the
	// canonical layout exactly, and angles equal modulo 2π are the same
	// view.
	Angle float64
	// Highlight carries the search-match bands (spec §7) drawn on top of
	// the map. They are display-only and never take part in hit testing:
	// the selection model stays untouched.
	Highlight []HighlightReq
	// Nav carries the coordinate-jump marker (spec §3): at most one
	// request with the jumped record-space range. Like Highlight it is
	// display-only and never takes part in hit testing.
	Nav []HighlightReq
	// Details carries the details-panel visible-range marker (the
	// overview↔details link, first slice): the half-open record-space
	// window [Start, End) of the bases the details panel actually paints.
	// Like Highlight and Nav it is display-only — clipped to the visible
	// linear window and never hit-tested — and the ring ignores it: the
	// marker is a linear-map-only surface. A nil interval, or one with
	// End <= Start, omits the marker.
	Details *dnadata.Interval
	// Hidden marks feature IDs hidden by the annotation-layer toggles
	// (spec §6, first slice): the layout skips those features everywhere
	// — arcs, arrows and labels — so painting, hit testing and tooltips
	// filter in lockstep. It is display-only filtering: the record and
	// the selection stay untouched, and a hidden feature keeps its lane,
	// so the visible geometry does not shift when layers toggle.
	Hidden map[string]bool
	// LayerColor is the display-only colour projection of the annotation
	// layers (Settings → «Слои»): when it reports a colour for a feature,
	// the layout uses that colour instead of the feature's own record
	// colour — for arcs, arrows and site marks alike. The record is never
	// mutated; a nil projection keeps the record colours.
	LayerColor func(f dnadata.Feature) (color.RGBA, bool)
	// Restriction carries the occurrences of the restriction-site
	// recognition layer (spec §8) for placement: one entry per visible
	// enzyme match. A nil slice means the layer is unavailable (no catalog
	// or all enzymes hidden) and the views do not reserve its track/row/
	// lane at all; a non-nil slice — even an empty one — reserves the track
	// so toggling enzymes never shifts the other geometry. The occurrences
	// are display-only: they are never feature selections and HitCircular /
	// HitLinear ignore them (hovering uses RestrictionMarkAt).
	Restriction []RestrictionSite
	// RestrictionLabelOffset is the extra spacing, in logical pixels,
	// between a restriction mark and the enzyme-name label placed for it
	// (spec §8): on the ring it shifts the label's candidate base spot
	// radially away from the mark, and in the linear view it shifts the
	// label horizontally to the right of the mark. Negative values pull
	// the label towards the mark within the caller's bounded range, and
	// the clearance padding the label keeps from its own mark tracks the
	// value, so the smallest gap stays placeable instead of being
	// rejected by the default padding. Display-only: the marks, their
	// tracks and the hover targets never move with it. The zero value
	// keeps the canonical spacing exactly.
	RestrictionLabelOffset float64
	// RestrictionTrackOffset is the extra radial spacing, in logical
	// pixels, between the outer annotation tracks and the dedicated
	// restriction-mark track on the ring (spec §8): the marks move away
	// from the gene arcs by this amount while the ring axis, every other
	// track and the callout zone stay where they are, so the gap to the
	// arcs genuinely changes instead of the whole ring shrinking with
	// it. Ring-only: LayoutLinear ignores it. Negative values pull the
	// track towards the arcs within the caller's bounded range.
	// Display-only: nothing else moves with it, and the zero value keeps
	// the canonical track position exactly.
	RestrictionTrackOffset float64
}

// layerColor resolves the display colour of one feature: the annotation-
// layer projection when it has a colour for the feature, otherwise the
// feature's own record colour. Display-only: the feature is never mutated.
func layerColor(f dnadata.Feature, colorOf func(dnadata.Feature) (color.RGBA, bool)) color.RGBA {
	if colorOf != nil {
		if col, ok := colorOf(f); ok {
			return col
		}
	}
	return f.Color
}

// HighlightReq describes a display-only mark: its record-space parts (a
// single interval, or two when a circular match wraps across the origin)
// and whether the navigation currently points at it. The search matches
// (spec §7) and the coordinate-jump marker (spec §3) share the type.
type HighlightReq struct {
	Parts   []dnadata.Interval
	Current bool
}

// RingHighlight is one display band drawn on the ring outside the
// outermost feature track: a search match (spec §7) or the coordinate-jump
// marker (spec §3). StartAngle and EndAngle are screen radians with
// EndAngle > StartAngle.
type RingHighlight struct {
	StartAngle, EndAngle float64
	R0, R1               float64
	Current              bool
}

// LinearHighlight is one display band drawn below the linear axis, clipped
// to the visible window; X0 and X1 are logical plot coordinates.
type LinearHighlight struct {
	X0, X1  float64
	Current bool
}

// Label is a rendered text item. OnArc labels follow the ring curvature,
// callout labels are horizontal and connected to their arc by Leader.
type Label struct {
	FeatureID string
	Text      string
	// Center is the label anchor in logical pixels.
	Center Point
	// Angle is the text rotation in radians; 0 means horizontal.
	Angle float64
	// Box is the axis-aligned bounding box used for hit testing.
	Box Rect
	// Leader is the callout polyline from arc to label; nil for on-arc labels.
	Leader []Point
	// OnArc marks labels drawn along the ring.
	OnArc bool
	// Inside marks linear labels drawn inside their arrow body; the
	// renderer then picks a contrasting text colour.
	Inside bool
	// Selected mirrors the feature selection state.
	Selected bool
}

// CircleTick is one graduation of the circular axis.
type CircleTick struct {
	// Angle is the screen-space angle in radians: 0 points to +x and grows
	// clockwise because the y axis points down.
	Angle float64
	Major bool
	Label string
	BP    int
}

// Arc is a drawn feature band on the circular map.
type Arc struct {
	FeatureID string
	Lane      int
	// Part is the record interval this arc draws.
	Part dnadata.Interval
	// StartAngle and EndAngle are screen radians with EndAngle > StartAngle;
	// they bound the whole part including the arrow head.
	StartAngle float64
	EndAngle   float64
	// BodyStartAngle and BodyEndAngle bound the rectangular band part; the
	// remaining span is covered by the arrow-head triangle. They equal
	// StartAngle/EndAngle when the arc carries no head.
	BodyStartAngle float64
	BodyEndAngle   float64
	// R0 and R1 are the inner and outer band radii.
	R0, R1    float64
	Color     color.RGBA
	Direction dnadata.Direction
	Selected  bool
	// Head is the arrow-head triangle in logical pixels; empty when the
	// direction is unknown or the part is not the biological terminal one.
	Head []Point
}

// LinearTick is one graduation of the linear axis.
type LinearTick struct {
	BP    int
	X     float64
	Major bool
	Label string
}

// Arrow is a drawn feature band on the linear map. X0..X1 are already
// clipped to the visible window.
type Arrow struct {
	FeatureID string
	Part      dnadata.Interval
	X0, X1    float64
	Y0, Y1    float64
	Color     color.RGBA
	Direction dnadata.Direction
	Selected  bool
	// BodyX0 and BodyX1 bound the rectangular band part; the remaining span
	// is covered by the arrow-head triangle. They equal X0/X1 when the arrow
	// carries no head.
	BodyX0, BodyX1 float64
	// Head is the arrow-head triangle; empty when the direction is unknown
	// or the part is not the biological terminal one.
	Head []Point
}

// CircularLayout is the full render/hit model of the ring view.
type CircularLayout struct {
	Width, Height float64
	Center        Point
	AxisRadius    float64
	TrackWidth    float64
	TrackGap      float64
	Ticks         []CircleTick
	Arcs          []Arc
	// Sites holds the diamond marks of the already-annotated site layer
	// (spec §6) on the dedicated site track outside the generic lanes;
	// empty for records without explicit site features, whose ring does
	// not reserve the track at all.
	Sites []SiteMark
	// Restrictions holds the diamond marks of the restriction layer
	// (spec §8) on the dedicated track outside the site track; empty when
	// the layer is unavailable (Options.Restriction nil) or has no visible
	// occurrence. RestrictionLabels holds the short enzyme-name labels of
	// those marks: placed after the feature labels are final, each label
	// tries deterministic bounded nearby spots and is accepted only clear
	// of the rendered diamonds, the feature label boxes and the other
	// accepted labels — a label that fits nowhere is omitted, while its
	// mark and hover tooltip stay.
	Restrictions      []RestrictionMark
	RestrictionLabels []Label
	Labels            []Label
	// CenterText lines drawn in the ring centre (name, length, topology).
	CenterText []string
	// Highlight holds the search-match bands outside the outermost track.
	Highlight []RingHighlight
	// Nav holds the coordinate-jump marker bands outside the outermost
	// track, drawn under the search bands.
	Nav      []RingHighlight
	Selected string
}

// LinearLayout is the full render/hit model of the linear view.
type LinearLayout struct {
	Width, Height float64
	// ViewStart and ViewEnd bound the visible window in zero-based bases.
	ViewStart, ViewEnd int
	// TopY is the top of the reserved label zone above the first track;
	// labels stacked above arrows stay inside it.
	TopY float64
	// Plot is the horizontal plotting area (tracks start at Plot.Y0).
	Plot Rect
	// AxisY is the scale line, directly below the last track.
	AxisY  float64
	Ticks  []LinearTick
	Arrows []Arrow
	// Sites holds the diamond marks of the already-annotated site layer
	// (spec §6) on the dedicated site row between the generic tracks and
	// the axis; empty for records without explicit site features, whose
	// linear map does not reserve the row.
	Sites []SiteMark
	// Restrictions holds the diamond marks of the restriction layer
	// (spec §8) on the dedicated row between the site row and the axis;
	// empty when the layer is unavailable (Options.Restriction nil) or has
	// no visible occurrence. RestrictionLabels holds the short enzyme-name
	// labels of those marks.
	Restrictions      []RestrictionMark
	RestrictionLabels []Label
	Labels            []Label
	// Highlight holds the search-match bands below the axis, clipped to
	// the visible window.
	Highlight []LinearHighlight
	// Nav holds the coordinate-jump marker band below the axis, clipped
	// to the visible window and drawn under the search bands.
	Nav []LinearHighlight
	// Details holds the details-panel visible-range marker bands (the
	// overview↔details link, first slice), clipped to the visible window
	// like Highlight and Nav. Empty when the panel range is nil/empty or
	// outside the window; the ring has no counterpart.
	Details  []LinearHighlight
	Selected string
}

// ScalePoint maps a logical coordinate into raster (device pixel) space.
func ScalePoint(p Point, scale float64) Point {
	return Point{X: p.X * scale, Y: p.Y * scale}
}

// PointAt returns the position of a radius at a screen angle around a center.
func PointAt(center Point, angle, radius float64) Point {
	return Point{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
}

// PolarOf returns the screen angle and radius of p around center.
func PolarOf(center Point, p Point) (angle, radius float64) {
	dx, dy := p.X-center.X, p.Y-center.Y
	return math.Atan2(dy, dx), math.Hypot(dx, dy)
}

// BPAngle maps a zero-based base position to a screen angle: base 1 at the
// top, increasing clockwise, matching the displayed coordinate system.
func BPAngle(bp, length int) float64 {
	if length <= 0 {
		return 0
	}
	return -math.Pi/2 + 2*math.Pi*float64(bp)/float64(length)
}

// AngleInside reports whether angle lies within [start, end] on the circle.
// end-start is the arc span and may be up to a full turn.
func AngleInside(angle, start, end float64) bool {
	const twoPi = 2 * math.Pi
	d := math.Mod(angle-start, twoPi)
	if d < 0 {
		d += twoPi
	}
	return d <= end-start
}

// TickStep returns the smallest value of the series 1, 2, 5 × 10ⁿ that is
// >= x. It sets axis tick spacing on the maps and the ruler step under the
// details-panel rows.
func TickStep(x float64) int {
	if x <= 1 {
		return 1
	}
	pow := math.Floor(math.Log10(x))
	base := math.Pow10(int(pow))
	for _, m := range []float64{1, 2, 5, 10} {
		if m*base >= x {
			return int(m * base)
		}
	}
	return int(10 * base)
}

// MinViewSpan is the smallest linear window, in bases, that zooming allows.
const MinViewSpan = 50

// View is a half-open linear window [Start, End) in zero-based bases.
type View struct{ Start, End int }

// FullView returns the window covering the whole record.
func FullView(length int) View { return View{Start: 0, End: length} }

// Span returns the window width in bases.
func (v View) Span() int { return v.End - v.Start }

// Clamp pulls a window back inside [0, length) keeping its span.
func (v View) Clamp(length int) View {
	span := v.Span()
	if span >= length {
		return FullView(length)
	}
	if span < MinViewSpan {
		span = MinViewSpan
	}
	if v.Start < 0 {
		v.Start = 0
	}
	if v.End > length {
		v.End = length
	}
	if v.End-v.Start != span {
		v.End = v.Start + span
		if v.End > length {
			v.End = length
			v.Start = length - span
		}
	}
	return v
}

// ZoomAtBP scales the window around a cursor position given in bases,
// keeping the base under the cursor fixed. factor < 1 zooms in.
func ZoomAtBP(v View, cursorBP float64, factor float64, length int) View {
	span := float64(v.Span())
	newSpan := span * factor
	if newSpan < MinViewSpan {
		newSpan = MinViewSpan
	}
	if newSpan > float64(length) {
		newSpan = float64(length)
	}
	frac := 0.5
	if span > 0 {
		frac = (cursorBP - float64(v.Start)) / span
	}
	start := cursorBP - frac*newSpan
	end := start + newSpan
	return View{Start: clampInt(int(math.Round(start)), 0, length-int(newSpan)),
		End: clampInt(int(math.Round(end)), 0, length)}.Clamp(length)
}

// PanBP shifts the window by dBP bases, clamped to the record.
func PanBP(v View, dBP float64, length int) View {
	start := int(math.Round(float64(v.Start) + dBP))
	return View{Start: start, End: start + v.Span()}.Clamp(length)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// BPToX maps a zero-based base position to a linear-plot x coordinate.
func (l *LinearLayout) BPToX(bp float64) float64 {
	span := float64(l.ViewEnd - l.ViewStart)
	if span <= 0 {
		return l.Plot.X0
	}
	return l.Plot.X0 + (bp-float64(l.ViewStart))/span*(l.Plot.X1-l.Plot.X0)
}

// XToBP maps a linear-plot x coordinate back to a zero-based base position.
func (l *LinearLayout) XToBP(x float64) float64 {
	span := float64(l.ViewEnd - l.ViewStart)
	if span <= 0 {
		return float64(l.ViewStart)
	}
	frac := (x - l.Plot.X0) / (l.Plot.X1 - l.Plot.X0)
	return float64(l.ViewStart) + frac*span
}
