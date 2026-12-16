package mapgeom

import (
	"image/color"
	"math"
	"sort"
	"strconv"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// Layout constants for the circular view (logical pixels / radians).
const (
	circTrackWidth  = 14.0
	circTrackGap    = 6.0
	circBandOffset  = 6.0
	circPad         = 10.0
	circCalloutZone = 34.0
	circLeaderLen   = 16.0
	circLabelPad    = 3.0
	circLeaderPad   = 4.0
	// circHeadOverhang: the arrow-head base is wider than the band so the
	// barbs of the tip stay visible against the background.
	circHeadOverhang = 3.0
	// circSelHalo mirrors the renderer's selection halo width (maprender
	// selectHalo = 1.6): the stroke painted around a selected ring band or
	// head. mapgeom cannot import the renderer, so the width is mirrored
	// here; the restriction track floor counts it on headless bands.
	circSelHalo = 1.6
	// circMinBandPx keeps sub-pixel bands (e.g. one-base intervals) as a
	// visible, selectable sliver.
	circMinBandPx = 3.0
	// circCurrentMinBandPx keeps the current match identifiable on the
	// overview ring even for a short query: its band gets a wider minimum
	// than the other matches so the eye finds it among the small dots.
	circCurrentMinBandPx = 8.0
	// circHighlightGap and circHighlightW place the search-match band just
	// outside the outermost track, inside the reserved callout zone.
	circHighlightGap = 2.0
	circHighlightW   = 4.0
	// circArcMinAngle: label along the arc from this angular span.
	circArcMinAngle = 0.30
	// circBigAngle: callout label kept even when space is tight.
	circBigAngle = 0.45
	circMinRad   = 40.0
	// circTickLabelMinRad: below this axis radius the inner tick labels are
	// suppressed — the ring is so small that any centre text still fitting
	// inside the tick marks would collide with them. The tick marks
	// themselves stay.
	circTickLabelMinRad = 70.0
)

// assignLanes gives every generic feature a radial track. Overlapping
// features move to the next track in a stable order (first part start, then
// ID); all parts of one feature, including a join across the ring origin,
// share a track. Site features (spec §6) are excluded: they live on the
// dedicated site track, never in the generic lanes.
func assignLanes(rec *dnadata.Record) map[string]int {
	type unit struct {
		id    string
		parts []dnadata.Interval
		key   int
	}
	units := make([]unit, 0, len(rec.Features))
	for _, f := range rec.Features {
		if len(f.Intervals) == 0 || dnadata.IsSiteType(f.Type) {
			continue // empty or site-layer feature: not a generic lane
		}
		key := f.Intervals[0].Start
		for _, iv := range f.Intervals {
			if iv.Start < key {
				key = iv.Start
			}
		}
		units = append(units, unit{id: f.ID, parts: f.Intervals, key: key})
	}
	sort.Slice(units, func(i, j int) bool {
		if units[i].key != units[j].key {
			return units[i].key < units[j].key
		}
		return units[i].id < units[j].id
	})

	lanes := [][]dnadata.Interval{}
	laneOf := map[string]int{}
	for _, u := range units {
		placed := -1
		for li, lane := range lanes {
			if !laneConflicts(lane, u.parts) {
				placed = li
				break
			}
		}
		if placed < 0 {
			lanes = append(lanes, nil)
			placed = len(lanes) - 1
		}
		lanes[placed] = append(lanes[placed], u.parts...)
		laneOf[u.id] = placed
	}
	return laneOf
}

// laneConflicts reports whether any part of the unit overlaps an interval
// already on the lane. Parts never wrap, so plain interval overlap suffices.
func laneConflicts(lane []dnadata.Interval, parts []dnadata.Interval) bool {
	for _, a := range parts {
		for _, b := range lane {
			if a.Overlaps(b) {
				return true
			}
		}
	}
	return false
}

// LayoutCircular computes the ring view: axis, ticks, feature arcs with
// arrow heads, arc/callout labels with collision control and centre text.
// o.Angle turns the whole ring about its centre as a display-only view
// angle (see Options.Angle); the zero value keeps the canonical layout.
// The centre text stays put: it names the record, not a ring position.
func LayoutCircular(rec *dnadata.Record, selected string, o Options) *CircularLayout {
	l := &CircularLayout{Width: o.Width, Height: o.Height, Selected: selected}
	if o.Measure == nil {
		o.Measure = noopMeasurer{}
	}
	// Normalise the view angle once so every builder below works in the
	// same turned space; adding zero (the canonical case) is exact, and
	// angles equal modulo 2π describe the same view.
	ang := math.Mod(o.Angle, 2*math.Pi)
	laneOf := assignLanes(rec)
	nLanes := 1
	for _, li := range laneOf {
		if li+1 > nLanes {
			nLanes = li + 1
		}
	}
	lanesZone := float64(nLanes) * (circTrackWidth + circTrackGap)
	// The site track (spec §6) is reserved for the record, not for the
	// visibility state: toggling the site layer never shifts the generic
	// lanes or the callout zone.
	hasSite := rec.HasSiteFeatures()
	if hasSite {
		lanesZone += circTrackWidth + circTrackGap
	}
	// The restriction track (spec §8) is reserved whenever the layer is
	// available (Options.Restriction non-nil), not per visibility state,
	// so toggling enzymes never shifts the other tracks; without a catalog
	// the ring keeps its usual geometry.
	hasRestr := o.Restriction != nil
	if hasRestr {
		lanesZone += circTrackWidth + circTrackGap
	}
	l.AxisRadius = math.Min(o.Width, o.Height)/2 - circPad - lanesZone - circCalloutZone
	if l.AxisRadius < circMinRad {
		l.AxisRadius = circMinRad
	}
	l.TrackWidth = circTrackWidth
	l.TrackGap = circTrackGap
	l.Center = Point{X: o.Width / 2, Y: o.Height / 2}
	l.CenterText = []string{rec.Name, strconv.Itoa(rec.Length()) + " bp"}

	l.buildTicks(rec, ang)
	l.buildArcs(rec, selected, laneOf, o.Hidden, o.LayerColor, ang)
	var siteR float64
	if hasSite {
		// The site track sits directly outside the generic lanes; its marks
		// are fixed-size diamonds centred on every visible interval part,
		// including both parts of a join across the origin.
		siteR = l.AxisRadius + circBandOffset +
			float64(nLanes)*(l.TrackWidth+l.TrackGap) + l.TrackWidth/2
		l.Sites = buildSiteMarks(rec, selected, o.Hidden, o.LayerColor, func(iv dnadata.Interval) (dnadata.Interval, float64, float64, bool) {
			p := PointAt(l.Center, BPAngle((iv.Start+iv.End)/2, rec.Length())+ang, siteR)
			return iv, p.X, p.Y, true
		})
	}
	var restrR, appliedTrackOff float64
	if hasRestr {
		// The restriction track sits directly outside the site track (or the
		// generic lanes when the record carries no site features): one diamond
		// per matched part, at the part's midpoint angle (spec §8).
		// Options.RestrictionTrackOffset widens the radial gap to the outer
		// annotation tracks: the track (and its marks and labels) moves away
		// from the arcs while the axis radius stays untouched, so the spacing
		// itself changes instead of the ring shrinking with it.
		restrR = l.AxisRadius + circBandOffset +
			float64(nLanes)*(l.TrackWidth+l.TrackGap) + l.TrackWidth/2
		if hasSite {
			restrR += l.TrackWidth + l.TrackGap
		}
		// A negative request only pulls the track in as far as the painted
		// envelopes allow (clampTrackOffset); the marks, the labels and the
		// highlight bands all follow the applied value, never the request.
		appliedTrackOff = clampTrackOffset(o.RestrictionTrackOffset, l.Arcs, l.Sites, hasSite, siteR, restrR)
		restrR += appliedTrackOff
		l.buildRestrictionMarks(o.Restriction, restrR, rec.Length(), ang)
	}
	l.buildLabels(rec, selected, o)
	if hasRestr {
		// The enzyme-name labels are placed last: every restriction and site
		// mark is already known and the feature label layout is final, so the
		// restriction labels — the lower-priority layer around the feature
		// labels — can avoid all of them instead of being drawn first and
		// over whatever comes next.
		l.buildRestrictionLabels(restrR, o.Measure, rec.Length(), ang, o.RestrictionLabelOffset)
	}
	l.buildHighlights(rec, o, nLanes, hasSite, hasRestr, appliedTrackOff)
	if ang != 0 {
		// The highlight and jump bands are pure angular geometry with no
		// points, so turning them once the canonical merge pass is done is
		// exact: adding a constant commutes with every comparison the merge
		// makes. Their record-space meaning stays untouched.
		for i := range l.Highlight {
			l.Highlight[i].StartAngle += ang
			l.Highlight[i].EndAngle += ang
		}
		for i := range l.Nav {
			l.Nav[i].StartAngle += ang
			l.Nav[i].EndAngle += ang
		}
	}
	return l
}

// buildRestrictionMarks places the diamond marks of the restriction layer
// (spec §8) on the dedicated restriction track: one mark per matched part,
// in site order then part order. Marks are placed before any label work so
// the label pass below sees every mark; a mark never depends on a label —
// it is the hover target that carries the enzyme name and coordinates.
func (l *CircularLayout) buildRestrictionMarks(sites []RestrictionSite, trackR float64, L int, viewAngle float64) {
	if L <= 0 {
		return
	}
	for _, s := range sites {
		for _, iv := range s.Parts {
			mid := (iv.Start + iv.End) / 2
			ang := BPAngle(int(mid), L) + viewAngle
			p := PointAt(l.Center, ang, trackR)
			l.Restrictions = append(l.Restrictions, RestrictionMark{
				Enzyme: s.Enzyme, Part: iv, Parts: s.Parts, X: p.X, Y: p.Y, R: SiteMarkR,
				Color: s.Color, Reverse: s.Reverse,
			})
		}
	}
}

// restrictionLabelOffsets are the deterministic, bounded nearby candidate
// spots for one enzyme label, tried in order: the default just outside the
// mark, then outward radial steps (outward is preferred — the track has
// the least room sideways), each combined with tangential slides along the
// ring, then the pure tangential slides. A radial step clears one label
// height plus padding; a tangential step slides by half the label width
// plus the mark radius plus padding, so the displacement stays size-aware
// and nearby — a label never travels far from its mark. The count is fixed,
// so placement is deterministic and cheap.
var restrictionLabelOffsets = [][2]int{
	{0, 0},
	{1, 0},
	{2, 0},
	{1, 1},
	{1, -1},
	{2, 1},
	{2, -1},
	{0, 1},
	{0, -1},
}

// buildRestrictionLabels places the short enzyme-name labels of the
// restriction marks (spec §8) after the feature labels are final: the
// feature label layout is authoritative, and the restriction labels are
// the lower-priority layer around it. All marks are known by now, so a
// label is accepted only where it stays inside the widget and clears every
// nearby rendered diamond — the restriction marks themselves and the site
// marks of the record, both diamond families when both layers are drawn —
// every placed feature label box (rotated arc text and callouts alike,
// leaders included) and the labels already accepted here. Each mark tries
// the candidate spots of restrictionLabelOffsets in order; when none fits,
// only the label is omitted — the mark, its coordinates and the hover
// tooltip still carry the enzyme name.
func (l *CircularLayout) buildRestrictionLabels(trackR float64, meas TextMeasurer, L int, viewAngle float64, labelOffset float64) {
	if len(l.Restrictions) == 0 {
		return
	}
	// The clearance padding around the restriction diamonds tracks the
	// user's label gap (Options.RestrictionLabelOffset), floored at zero:
	// at the smallest gap the label may sit right against its own mark
	// instead of being rejected by the default padding as its own obstacle.
	// Site marks and feature labels keep the canonical padding. Negative
	// gaps additionally engage the flush floor below: the nominal spot is
	// pushed out to contact the mark's clearance box instead of being
	// rejected to a farther candidate spot because of its own mark.
	restrPad := circLabelPad + labelOffset
	if restrPad < 0 {
		restrPad = 0
	}
	// Spatial pruning: the obstacles are bucketed into grid cells, so a
	// dense ring tests a candidate against the obstacles of the cells it
	// covers instead of every placed mark and label.
	grid := newObstacleGrid(circObstacleCell)
	for _, m := range l.Restrictions {
		grid.add(inflateRect(markRect(m.X, m.Y, m.R), restrPad))
	}
	for _, m := range l.Sites {
		grid.add(inflateRect(markRect(m.X, m.Y, m.R), circLabelPad))
	}
	for _, lab := range l.Labels {
		grid.add(inflateRect(lab.Box, circLabelPad))
		if len(lab.Leader) == 2 {
			grid.add(inflateRect(segmentBounds(lab.Leader[0], lab.Leader[1]), circLabelPad))
		}
	}
	// Enzyme names repeat across occurrences; measure each once.
	sizes := make(map[string][2]float64, len(l.Restrictions))
	for _, m := range l.Restrictions {
		size, ok := sizes[m.Enzyme]
		if !ok {
			tw, th := meas.Measure(m.Enzyme)
			size = [2]float64{tw, th}
			sizes[m.Enzyme] = size
		}
		tw, th := size[0], size[1]
		ang := BPAngle((m.Part.Start+m.Part.End)/2, L) + viewAngle
		baseR := trackR + SiteMarkR + circLabelPad + labelOffset + th/2
		if labelOffset < 0 {
			baseR = clampLabelBaseToMark(baseR, trackR, ang, tw, th, m.R, restrPad)
		}
		radialStep := th + circLabelPad
		tangentStep := tw/2 + SiteMarkR + circLabelPad // logical pixels along the ring
		for _, off := range restrictionLabelOffsets {
			r := baseR + float64(off[0])*radialStep
			a := ang + float64(off[1])*tangentStep/baseR
			c := PointAt(l.Center, a, r)
			box := textBox(c, tw, th, 0)
			if box.X0 < circPad || box.X1 > l.Width-circPad || box.Y0 < circPad || box.Y1 > l.Height-circPad {
				continue // no room inside the widget here: the tooltip carries the name
			}
			if grid.intersects(box) {
				continue // colliding: try the next nearby spot
			}
			grid.add(box)
			l.RestrictionLabels = append(l.RestrictionLabels, Label{
				Text: m.Enzyme, Center: c, Angle: 0, Box: box,
			})
			break
		}
		// No candidate fit: the label is omitted; the mark, its coordinates
		// and the hover tooltip stay.
	}
}

// clampLabelBaseToMark raises the radial position baseR of a restriction
// label's default spot — the distance from the widget centre along ang —
// to the nearest radius at which the label box sits flush against, never
// inside, the conservative box of its own diamond mark (markRect with the
// same floored padding the obstacle grid gates on). Flush is the floor of
// the mark-to-label gap: a nominal spot that would overlap its own mark is
// moved outward to contact instead of being rejected to a farther
// candidate, and no negative offset can bury the label inside the mark it
// labels. The mark sits at trackR along the same angle ang, so the box
// centre is baseR-trackR from the mark along the ray; box and mark box are
// both axis-aligned, so overlap separates on an axis, and the closest
// flush radius is the smaller of the two axis thresholds (an axis parallel
// to the ray never separates; cos and sin are never both zero). The
// clamp only raises, so a nominal spot that already clears stays exactly
// where it was. Only negative offsets call it: the canonical layout
// (offset >= 0) keeps its exact behaviour.
func clampLabelBaseToMark(baseR, trackR, ang, tw, th, markR, pad float64) float64 {
	rho := baseR - trackR
	flush := math.Inf(1)
	if c := math.Abs(math.Cos(ang)); c > 0 {
		if t := (tw/2 + markR + pad) / c; t < flush {
			flush = t
		}
	}
	if s := math.Abs(math.Sin(ang)); s > 0 {
		if t := (th/2 + markR + pad) / s; t < flush {
			flush = t
		}
	}
	// A micron of slack keeps the flush contact on the accepted side of
	// the strict grid overlap test despite float rounding.
	flush += 1e-6
	if flush > rho {
		return trackR + flush
	}
	return baseR
}

// circObstacleCell is the grid cell size in logical pixels of the obstacle
// buckets of the restriction label pass. It only scales the pruning: every
// collision test remains the exact box overlap.
const circObstacleCell = 64.0

// markRect is the axis-aligned box of a diamond mark centred on (x, y) with
// half-diagonal r: conservative around the diamond it bounds.
func markRect(x, y, r float64) Rect {
	return Rect{X0: x - r, Y0: y - r, X1: x + r, Y1: y + r}
}

// inflateRect grows r by pad on every side.
func inflateRect(r Rect, pad float64) Rect {
	return Rect{X0: r.X0 - pad, Y0: r.Y0 - pad, X1: r.X1 + pad, Y1: r.Y1 + pad}
}

// segmentBounds returns the bounding box of the segment a-b: the callout
// leader as a conservative obstacle.
func segmentBounds(a, b Point) Rect {
	return Rect{
		X0: math.Min(a.X, b.X), Y0: math.Min(a.Y, b.Y),
		X1: math.Max(a.X, b.X), Y1: math.Max(a.Y, b.Y),
	}
}

// obstacleGrid buckets occupied rectangles into fixed square cells so a
// query box is tested only against the obstacles of the cells it covers.
// It is a pruning structure only: two overlapping rectangles always share
// at least one cell, so no true overlap is ever missed, and the result
// never depends on the map's iteration order — placement stays
// deterministic. A rectangle stored in several cells is tested once per
// covering query cell — a bounded redundancy that keeps the structure to a
// plain map of cell lists.
type obstacleGrid struct {
	cell  float64
	cells map[gridCell][]Rect
}

type gridCell struct{ x, y int }

func newObstacleGrid(cell float64) *obstacleGrid {
	return &obstacleGrid{cell: cell, cells: map[gridCell][]Rect{}}
}

func (g *obstacleGrid) add(r Rect) {
	for _, c := range g.cellRange(r) {
		g.cells[c] = append(g.cells[c], r)
	}
}

// intersects reports whether r overlaps any stored rectangle. The stored
// rectangles are the exact boxes, so this is the same overlap test the
// unpruned scan makes.
func (g *obstacleGrid) intersects(r Rect) bool {
	for _, c := range g.cellRange(r) {
		for _, b := range g.cells[c] {
			if r.X0 < b.X1 && b.X0 < r.X1 && r.Y0 < b.Y1 && b.Y0 < r.Y1 {
				return true
			}
		}
	}
	return false
}

// cellRange lists the grid cells r covers.
func (g *obstacleGrid) cellRange(r Rect) []gridCell {
	x0 := int(math.Floor(r.X0 / g.cell))
	x1 := int(math.Floor(r.X1 / g.cell))
	y0 := int(math.Floor(r.Y0 / g.cell))
	y1 := int(math.Floor(r.Y1 / g.cell))
	var out []gridCell
	for cx := x0; cx <= x1; cx++ {
		for cy := y0; cy <= y1; cy++ {
			out = append(out, gridCell{cx, cy})
		}
	}
	return out
}

// buildHighlights turns the display requests into ring bands just outside
// the outermost feature track, inside the reserved callout zone: the
// search matches (spec §7) and the coordinate-jump marker (spec §3). Each
// part becomes one band, so a wrapped match draws two arcs; sub-base-pixel
// bands keep a minimum angular width like feature arcs. The navigation
// marker keeps the wider current-match minimum so a jump to a single base
// stays findable on the overview ring.
func (l *CircularLayout) buildHighlights(rec *dnadata.Record, o Options, nLanes int, hasSite, hasRestr bool, trackOff float64) {
	L := rec.Length()
	if L <= 0 || (len(o.Highlight) == 0 && len(o.Nav) == 0) {
		return
	}
	// Just outside the outermost track: last track r0 plus its width.
	r0 := l.AxisRadius + circBandOffset +
		float64(nLanes-1)*(l.TrackWidth+l.TrackGap) + l.TrackWidth + circHighlightGap
	if hasSite {
		// Outside the site track, so the highlight never crosses it.
		r0 += circTrackWidth + circTrackGap
	}
	if hasRestr {
		// Outside the restriction track likewise (spec §8), tracking the
		// applied spacing offset so the bands stay just outside the track
		// even when the track moved away from the arcs or was clamped by the
		// painted-envelope floor.
		r0 += circTrackWidth + circTrackGap + trackOff
	}
	l.Highlight = append(l.Highlight, ringBands(L, r0, o.Highlight, func(h HighlightReq) float64 {
		if h.Current {
			return circCurrentMinBandPx
		}
		return circMinBandPx
	})...)
	l.Nav = append(l.Nav, ringBands(L, r0, o.Nav, func(HighlightReq) float64 {
		return circCurrentMinBandPx
	})...)
}

// clampTrackOffset clamps a negative restriction-track offset to the
// tightest approach the painted geometry allows and returns the applied
// value; zero and positive offsets pass through unchanged. The diamond tip
// sits at (base + offset - SiteMarkR) and must stay on the outer side of
// every envelope the track can reach: the outermost arc band, the
// arrow-head overhang on arcs that paint a head, the selection halo around
// a headless band, and the site-mark diamonds with their selection halo.
// Envelopes at or outside the default tip circle are skipped: they are the
// pre-existing coexistence zone of the default layout, not something a
// negative offset can make worse.
//
// The floor is track-wide — one value for the whole ring, from a single
// linear pass over the already-built arcs and site marks, never a per-mark
// or per-arc scan. Arcs with heads hold it at the -6 px head-envelope
// fallback (the diamond tip sits exactly flush on the head envelope there,
// 3 px clear of the band ink); headless-band and site-lane geometries
// paint their envelopes farther inside, so the same request applies
// further with clearance to spare. A selected head's own halo beyond the
// overhang stays the pre-existing tolerated overlap at the flush tip and
// does not raise the floor above the head envelope — counting it would
// push the applied offset worse than the fallback whenever the outermost
// headed arc is selected.
func clampTrackOffset(request float64, arcs []Arc, sites []SiteMark, hasSite bool, siteR, base float64) float64 {
	if request >= 0 {
		return request
	}
	floor := math.Inf(-1)
	for _, a := range arcs {
		// A head paints circHeadOverhang beyond the band; a headless band
		// paints the band plus the selection halo when it is selected.
		e := a.R1
		switch {
		case len(a.Head) > 0:
			e += circHeadOverhang
		case a.Selected:
			e += circSelHalo
		}
		if v := e - base + SiteMarkR; v < 0 && v > floor {
			floor = v
		}
	}
	if hasSite && len(sites) > 0 {
		e := siteR + SiteMarkR
		for _, s := range sites {
			if s.Selected {
				e += circSelHalo
				break
			}
		}
		if v := e - base + SiteMarkR; v < 0 && v > floor {
			floor = v
		}
	}
	if math.IsInf(floor, -1) {
		// Nothing painted around the track: the request stands.
		return request
	}
	// Offsets are whole pixels: round the floor up so the tip keeps at
	// least the flush contact, never less.
	if f := math.Ceil(floor); f > request {
		return f
	}
	return request
}

// ringPart is one part of a plain (non-current) highlight request during
// the ring merge pass. min carries the owning request's minimum band width
// in pixels: a part joins a neighbouring run only while the minimum width
// matches, so a merged band never mixes two band styles.
type ringPart struct {
	iv  dnadata.Interval
	min float64
}

// ringBands turns highlight requests into ring bands at radius r0, one per
// part; minPx returns the minimum band width in pixels of a request.
//
// Plain (non-current) parts whose drawn bands touch or overlap are merged
// into single bands before the polygon conversion: a dense search would
// otherwise rasterise tens of thousands of adjacent minimum-width bands
// whose union is one solid ring. The merge is decided on the drawn
// geometry — record-space coordinates plus the minimum-width floor — so a
// part separated from the run by a base gap the band floor does not cover
// stays a band of its own and the gap stays visible; the floor itself is
// what makes adjacent single-base matches overlap on screen and merge.
// Merging never crosses the origin (parts never wrap) and never touches
// the caller's slices. Current bands keep their own wider minimum, are
// never merged, and are always emitted last — even when no plain bands
// merge — so the current match stays on top: a later plain band would
// otherwise overlap and partly paint over the wider current band, and
// SearchHighlights orders requests genomically, current first when it is
// the first match. With no plain-vs-plain overlap the plain bands keep
// their request order, so a sparse, non-overlapping search renders
// exactly as before — moving the current band back changes no pixel
// where nothing overlaps.
func ringBands(L int, r0 float64, reqs []HighlightReq, minPx func(HighlightReq) float64) []RingHighlight {
	// Each request carries at least one part, so len(reqs) is a lower
	// bound on the part count: pre-sizing spares the dense case the
	// append-growth reallocations.
	plain := make([]ringPart, 0, len(reqs))
	for _, h := range reqs {
		if h.Current {
			continue
		}
		m := minPx(h)
		for _, iv := range h.Parts {
			plain = append(plain, ringPart{iv: iv, min: m})
		}
	}
	if len(plain) > 1 {
		// Scan order is already sorted by start and skips the sort; any
		// other input order is normalised before the sweep. Sorting by
		// start also sorts by angle: BPAngle grows monotonically over
		// [0, L).
		sorted := true
		for i := 1; i < len(plain); i++ {
			if plain[i].iv.Start < plain[i-1].iv.Start {
				sorted = false
				break
			}
		}
		if !sorted {
			sort.Slice(plain, func(i, j int) bool {
				if plain[i].iv.Start != plain[j].iv.Start {
					return plain[i].iv.Start < plain[j].iv.Start
				}
				return plain[i].iv.End < plain[j].iv.End
			})
		}
		// Sweep: a part joins the open run while its drawn band starts at
		// or before the run's drawn end (touching or overlapping) and
		// carries the same minimum width; the run end extends to the
		// furthest drawn end seen. A run covering a full turn is emitted
		// as exactly one turn so the annulus polygon has no slit.
		var out []RingHighlight
		runs := 1
		runStart := BPAngle(plain[0].iv.Start, L)
		runMin := plain[0].min
		runEnd := drawnEnd(plain[0], L, r0)
		for _, p := range plain[1:] {
			s := BPAngle(p.iv.Start, L)
			e := drawnEnd(p, L, r0)
			if s <= runEnd && p.min == runMin {
				if e > runEnd {
					runEnd = e
				}
				continue
			}
			out = append(out, ringBand(runStart, runEnd, r0, false))
			runStart, runMin, runEnd = s, p.min, e
			runs++
		}
		out = append(out, ringBand(runStart, runEnd, r0, false))
		if runs == len(plain) {
			// No drawn plain bands touch: keep the plain bands in the
			// request order a sparse search always got, current last.
			return ringBandsInOrder(L, r0, reqs, minPx)
		}
		// Current bands last, in request order, on top of the merged ring.
		return appendCurrentBands(out, L, r0, reqs, minPx)
	}
	return ringBandsInOrder(L, r0, reqs, minPx)
}

// ringBandsInOrder converts every part without merging: the plain bands
// keep request order — the per-part conversion a sparse search always got
// — and the current bands are appended last so the current match paints
// on top even when no plain bands touch each other.
func ringBandsInOrder(L int, r0 float64, reqs []HighlightReq, minPx func(HighlightReq) float64) []RingHighlight {
	var out []RingHighlight
	for _, h := range reqs {
		if h.Current {
			continue
		}
		m := minPx(h)
		for _, iv := range h.Parts {
			out = append(out, ringBand(BPAngle(iv.Start, L), drawnEnd(ringPart{iv: iv, min: m}, L, r0), r0, false))
		}
	}
	return appendCurrentBands(out, L, r0, reqs, minPx)
}

// appendCurrentBands appends one band per part of every current request,
// in request order. Current bands close the band list so the renderer,
// which paints bands in slice order, keeps the current match on top.
func appendCurrentBands(out []RingHighlight, L int, r0 float64, reqs []HighlightReq, minPx func(HighlightReq) float64) []RingHighlight {
	for _, h := range reqs {
		if !h.Current {
			continue
		}
		m := minPx(h)
		for _, iv := range h.Parts {
			out = append(out, ringBand(BPAngle(iv.Start, L), drawnEnd(ringPart{iv: iv, min: m}, L, r0), r0, true))
		}
	}
	return out
}

// drawnEnd returns the angle where a part's band ends: its own angular
// span, widened to the minimum band width floor. The floor radius matches
// the band midpoint the renderer fills (r0 + circHighlightW/2).
func drawnEnd(p ringPart, L int, r0 float64) float64 {
	span := 2 * math.Pi * float64(p.iv.Len()) / float64(L)
	if minSpan := p.min / (r0 + circHighlightW/2); span < minSpan {
		span = minSpan
	}
	return BPAngle(p.iv.Start, L) + span
}

// ringBand converts one drawn angular range into a ring band at radius
// r0. A range reaching a full turn is emitted as exactly one turn: the
// annulus polygon then closes cleanly instead of overlapping itself.
func ringBand(start, end, r0 float64, current bool) RingHighlight {
	if end-start >= 2*math.Pi {
		end = start + 2*math.Pi
	}
	return RingHighlight{
		StartAngle: start, EndAngle: end,
		R0: r0, R1: r0 + circHighlightW, Current: current,
	}
}

func (l *CircularLayout) buildTicks(rec *dnadata.Record, ang float64) {
	L := rec.Length()
	if L <= 0 {
		return
	}
	labelStep := TickStep(float64(L) / 10)
	if labelStep < 1 {
		labelStep = 1
	}
	minorStep := labelStep / 5
	if minorStep < 1 {
		minorStep = 1
	}
	for bp := 0; bp < L; bp += minorStep {
		major := bp%labelStep == 0
		t := CircleTick{Angle: BPAngle(bp, L) + ang, Major: major, BP: bp}
		if major && l.AxisRadius >= circTickLabelMinRad {
			t.Label = strconv.Itoa(bp + 1)
		}
		l.Ticks = append(l.Ticks, t)
	}
}

func (l *CircularLayout) buildArcs(rec *dnadata.Record, selected string, laneOf map[string]int, hidden map[string]bool, colorOf func(dnadata.Feature) (color.RGBA, bool), ang float64) {
	L := rec.Length()
	if L <= 0 {
		return
	}
	for _, f := range rec.Features {
		if hidden[f.ID] || dnadata.IsSiteType(f.Type) {
			continue // layer hidden or site feature: not a generic arc (spec §6)
		}
		lane := laneOf[f.ID]
		r0 := l.AxisRadius + circBandOffset + float64(lane)*(l.TrackWidth+l.TrackGap)
		r1 := r0 + l.TrackWidth
		sel := f.ID == selected
		termIdx := terminalPartIndex(f)
		for i, iv := range f.Intervals {
			span := 2 * math.Pi * float64(iv.Len()) / float64(L)
			if minSpan := circMinBandPx / ((r0 + r1) / 2); span < minSpan {
				span = minSpan
			}
			// Turn with the view angle: the part's angles and its arrow head
			// are built in the same turned space, so paint and hit agree and
			// the head keeps its shape.
			start := BPAngle(iv.Start, L) + ang
			a := Arc{
				FeatureID:  f.ID,
				Lane:       lane,
				Part:       iv,
				StartAngle: start,
				EndAngle:   start + span,
				R0:         r0,
				R1:         r1,
				Color:      layerColor(f, colorOf),
				Direction:  f.Direction,
				Selected:   sel,
			}
			headSpan := headSpanFor(span)
			if i == termIdx && headSpan > 0 {
				a.Head = circleHead(l.Center, a, headSpan)
				if f.Direction == dnadata.DirectionForward {
					a.BodyStartAngle, a.BodyEndAngle = a.StartAngle, a.EndAngle-headSpan
				} else {
					a.BodyStartAngle, a.BodyEndAngle = a.StartAngle+headSpan, a.EndAngle
				}
			} else {
				a.BodyStartAngle, a.BodyEndAngle = a.StartAngle, a.EndAngle
			}
			l.Arcs = append(l.Arcs, a)
		}
	}
}

// terminalPartIndex returns the index of the part that carries the arrow
// head: the biological terminal part of the feature, taken from the
// feature's explicit TerminalPart metadata — the order of the source
// location's parts, not a geometric guess. A single-part feature always
// carries the tip; unknown direction or missing/invalid metadata carries
// none.
func terminalPartIndex(f dnadata.Feature) int {
	if f.Direction == dnadata.DirectionUnknown || len(f.Intervals) == 0 {
		return -1
	}
	if len(f.Intervals) == 1 {
		return 0
	}
	if f.TerminalPart >= 0 && f.TerminalPart < len(f.Intervals) {
		return f.TerminalPart
	}
	return -1
}

// headSpanFor limits the arrow head by the arc length so tiny features stay
// usable bands; zero means no head.
func headSpanFor(span float64) float64 {
	h := math.Min(0.16, span*0.35)
	if h <= 0.004 {
		return 0
	}
	return h
}

// circleHead builds the arrow-head triangle at the biological end of the
// arc (the end for forward strand, the start for reverse). Its base is wider
// than the band so the tip reads as a real arrow silhouette.
func circleHead(center Point, a Arc, headSpan float64) []Point {
	rMid := (a.R0 + a.R1) / 2
	half := (a.R1-a.R0)/2 + circHeadOverhang
	var tipAngle, baseAngle float64
	if a.Direction == dnadata.DirectionForward {
		tipAngle, baseAngle = a.EndAngle, a.EndAngle-headSpan
	} else {
		tipAngle, baseAngle = a.StartAngle, a.StartAngle+headSpan
	}
	return []Point{
		PointAt(center, tipAngle, rMid),
		PointAt(center, baseAngle, rMid-half),
		PointAt(center, baseAngle, rMid+half),
	}
}

// buildLabels places arc-following labels on long arcs and horizontal
// callout labels outside the ring, dropping colliding ones unless the
// feature is selected or large. On top of the callout-vs-callout stacking,
// a label is omitted — selected or not — when its text (and, for a callout,
// its leader) would land on the drawn footprint of another visible arc: the
// label would then read as the neighbouring track's annotation. The hover
// tooltip and the hit geometry never depend on labels, so an omitted label
// changes nothing but the paint.
func (l *CircularLayout) buildLabels(rec *dnadata.Record, selected string, o Options) {
	type cand struct {
		feat  dnadata.Feature
		span  float64
		mid   float64
		arc   Arc
		sel   bool
		onArc bool
	}
	cands := make([]cand, 0, len(rec.Features))
	for _, f := range rec.Features {
		var c cand
		c.feat = f
		c.sel = f.ID == selected
		found := false
		for _, a := range l.Arcs {
			if a.FeatureID != f.ID {
				continue
			}
			sp := a.EndAngle - a.StartAngle
			c.span += sp
			if !found || sp > c.arc.EndAngle-c.arc.StartAngle {
				c.arc = a
				c.mid = (a.StartAngle + a.EndAngle) / 2
				found = true
			}
		}
		if !found {
			continue
		}
		c.onArc = (c.arc.EndAngle - c.arc.StartAngle) >= circArcMinAngle
		cands = append(cands, c)
	}

	// The competing geometry: the drawn footprint of every visible arc. A
	// hidden feature is already absent from l.Arcs, so only visible arcs
	// compete.
	fps := arcFootprints(l.Arcs)
	var labels []Label
	for _, c := range cands {
		if !c.onArc {
			continue
		}
		tw, th := o.Measure.Measure(c.feat.Name)
		r := c.arc.R1 + circLabelPad + th/2
		center := PointAt(l.Center, c.mid, r)
		angle := c.mid + math.Pi/2
		if math.Sin(c.mid) > 0 { // bottom half of the ring: flip to read upright
			angle += math.Pi
		}
		box := textBox(center, tw, th, angle)
		if l.labelBlockedByOtherArcs(fps, c.feat.ID, box, nil) {
			continue // the text would land on another visible arc: omit it
		}
		labels = append(labels, Label{
			FeatureID: c.feat.ID, Text: c.feat.Name, Center: center,
			Angle: angle, Box: box,
			OnArc: true, Selected: c.sel,
		})
	}

	// Callouts: greedy placement by priority (selected first, then larger
	// span), vertical stacking handled by overlap dropping.
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].sel != cands[j].sel {
			return cands[i].sel
		}
		return cands[i].span > cands[j].span
	})
	var boxes []Rect
	for _, c := range cands {
		if c.onArc {
			continue // already labelled along the arc
		}
		tw, th := o.Measure.Measure(c.feat.Name)
		anchor := PointAt(l.Center, c.mid, c.arc.R1+2)
		end := PointAt(l.Center, c.mid, c.arc.R1+2+circLeaderLen)
		cx := end.X + circLeaderPad + tw/2
		if math.Cos(c.mid) < 0 {
			cx = end.X - circLeaderPad - tw/2
		}
		cy := end.Y
		box := Rect{X0: cx - tw/2 - 2, Y0: cy - th/2 - 2, X1: cx + tw/2 + 2, Y1: cy + th/2 + 2}
		if box.Y0 < circPad { // keep callouts inside the widget
			d := circPad - box.Y0
			box = shiftRect(box, d)
			cy += d
		}
		if box.Y1 > l.Height-circPad {
			d := box.Y1 - (l.Height - circPad)
			box = shiftRect(box, -d)
			cy -= d
		}
		leader := []Point{anchor, {X: end.X, Y: cy}}
		if l.labelBlockedByOtherArcs(fps, c.feat.ID, box, leader) {
			continue // the leader or the text would land on another visible arc
		}
		if !c.sel && intersectsAny(boxes, box) {
			continue // no room left and the feature is neither selected nor big
		}
		boxes = append(boxes, box)
		labels = append(labels, Label{
			FeatureID: c.feat.ID, Text: c.feat.Name,
			Center: Point{X: (box.X0 + box.X1) / 2, Y: cy}, Angle: 0, Box: box,
			Leader:   leader,
			Selected: c.sel,
		})
	}
	l.Labels = labels
}

// circFootprint is the drawn footprint of one visible arc in the turned
// view space: the angular range of the band — the arrow head spans inside
// it, so the band's own angles bound the whole silhouette — and the radial
// range the head's overhang widens the band to on both sides.
type circFootprint struct {
	featureID string
	a0, a1    float64
	r0, r1    float64
}

// arcFootprints lists the drawn footprint of every arc of the layout, one
// entry per part: the visible geometry a feature label must not land on.
func arcFootprints(arcs []Arc) []circFootprint {
	out := make([]circFootprint, 0, len(arcs))
	for _, a := range arcs {
		out = append(out, circFootprint{
			featureID: a.FeatureID,
			a0:        a.StartAngle,
			a1:        a.EndAngle,
			r0:        a.R0 - circHeadOverhang,
			r1:        a.R1 + circHeadOverhang,
		})
	}
	return out
}

// labelBlockedByOtherArcs reports whether the label geometry — its box and,
// when the label is a callout, its leader — may land on the drawn footprint
// of any visible arc that does not belong to featureID. The feature's own
// arcs never compete: a label sits outside its own band by construction.
func (l *CircularLayout) labelBlockedByOtherArcs(fps []circFootprint, featureID string, box Rect, leader []Point) bool {
	for _, fp := range fps {
		if fp.featureID == featureID {
			continue
		}
		if rectMayOverlapSector(l.Center, box, fp) {
			return true
		}
		if len(leader) == 2 && segMayCrossSector(l.Center, leader[0], leader[1], fp) {
			return true
		}
	}
	return false
}

// rectMayOverlapSector reports whether rect r may overlap the annular
// sector r0..r1 between angles a0..a1 around center. The rect's radial and
// angular extents about the centre are conservative bounds of its true
// extents — exact for a rect that does not contain the centre, full-circle
// for one that does — so a real overlap is never missed; a box whose
// extents only touch without sharing a point counts as an overlap.
func rectMayOverlapSector(center Point, r Rect, fp circFootprint) bool {
	near, far := rectRadialRange(center, r)
	if far < fp.r0 || near > fp.r1 {
		return false
	}
	return rectMaySpanSector(center, r, fp.a0, fp.a1)
}

// rectRadialRange returns the smallest and largest distance from center to
// a point of rect r: the exact radii the rect covers. The nearest point is
// the clamped centre (zero when the centre lies inside the rect); the
// farthest is a corner, the maximum of a convex function over the box.
func rectRadialRange(center Point, r Rect) (near, far float64) {
	px := math.Max(r.X0, math.Min(center.X, r.X1))
	py := math.Max(r.Y0, math.Min(center.Y, r.Y1))
	near = math.Hypot(center.X-px, center.Y-py)
	for _, c := range [4]Point{
		{r.X0, r.Y0}, {r.X0, r.Y1}, {r.X1, r.Y0}, {r.X1, r.Y1},
	} {
		if d := math.Hypot(center.X-c.X, center.Y-c.Y); d > far {
			far = d
		}
	}
	return
}

// rectMaySpanSector reports whether the angles covered by rect r around
// center overlap the sector [a0, a1] (span a1-a0, which may wrap). A convex
// rect that does not contain the centre covers one contiguous arc of at
// most π, its extremes attained at corners; the corner offsets relative to
// the first corner give that arc exactly.
func rectMaySpanSector(center Point, r Rect, a0, a1 float64) bool {
	if r.Contains(center) {
		return true // the centre is a rect point: every angle is covered
	}
	corners := [4]Point{
		{r.X0, r.Y0}, {r.X0, r.Y1}, {r.X1, r.Y0}, {r.X1, r.Y1},
	}
	ref := math.Atan2(corners[0].Y-center.Y, corners[0].X-center.X)
	lo, hi := 0.0, 0.0
	for _, c := range corners[1:] {
		d := wrapPi(math.Atan2(c.Y-center.Y, c.X-center.X) - ref)
		lo = math.Min(lo, d)
		hi = math.Max(hi, d)
	}
	span := a1 - a0
	if span <= 0 {
		return false
	}
	if span >= 2*math.Pi {
		return true
	}
	// The rect covers [ref+lo, ref+hi]; the sector is tested at the turns
	// around it so a wrapped or rotated view compares on the same circle.
	for _, k := range [3]float64{-2 * math.Pi, 0, 2 * math.Pi} {
		if math.Max(ref+lo, a0+k) <= math.Min(ref+hi, a0+span+k) {
			return true
		}
	}
	return false
}

// wrapPi folds an angle difference to (−π, π].
func wrapPi(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

// segMayCrossSector reports whether the segment a-b (logical pixels, around
// center) passes through the annular sector r0..r1 between angles a0..a1.
// Exact: the radial condition is a quadratic in the segment parameter and
// the angular condition switches only where the segment crosses the
// sector's two rays, so testing the midpoints of the intersections of the
// two parameter sets decides the overlap.
func segMayCrossSector(center Point, a, b Point, fp circFootprint) bool {
	A := Point{a.X - center.X, a.Y - center.Y}
	B := Point{b.X - center.X, b.Y - center.Y}
	radial := radialIntervals(A, B, fp.r0, fp.r1)
	if len(radial) == 0 {
		return false
	}
	cuts := []float64{0, 1}
	for _, ray := range [2]float64{fp.a0, fp.a1} {
		dir := Point{math.Cos(ray), math.Sin(ray)}
		den := dir.X*(B.Y-A.Y) - dir.Y*(B.X-A.X)
		if den == 0 {
			continue // parallel to the ray: the angle cannot switch wedges here
		}
		t := -(dir.X*A.Y - dir.Y*A.X) / den
		if t <= 0 || t >= 1 {
			continue
		}
		p := Point{A.X + t*(B.X-A.X), A.Y + t*(B.Y-A.Y)}
		if dir.X*p.X+dir.Y*p.Y > 0 { // on the ray itself, not its opposite
			cuts = append(cuts, t)
		}
	}
	sort.Float64s(cuts)
	for i := 0; i+1 < len(cuts); i++ {
		for _, rr := range radial {
			s0, s1 := math.Max(cuts[i], rr[0]), math.Min(cuts[i+1], rr[1])
			if s1 <= s0 {
				continue
			}
			t := (s0 + s1) / 2
			p := Point{A.X + t*(B.X-A.X), A.Y + t*(B.Y-A.Y)}
			if AngleInside(math.Atan2(p.Y, p.X), fp.a0, fp.a1) {
				return true
			}
		}
	}
	return false
}

// radialIntervals lists the sub-intervals of the segment parameter [0, 1]
// where the point A+t(B−A) has radius within r0..r1 around the origin: the
// quadratic radius condition, solved exactly.
func radialIntervals(A, B Point, r0, r1 float64) [][2]float64 {
	D := Point{B.X - A.X, B.Y - A.Y}
	dd := D.X*D.X + D.Y*D.Y
	if dd == 0 {
		aa := A.X*A.X + A.Y*A.Y
		if aa >= r0*r0 && aa <= r1*r1 {
			return [][2]float64{{0, 1}}
		}
		return nil
	}
	ad := A.X*D.X + A.Y*D.Y
	aa := A.X*A.X + A.Y*A.Y
	// q(t) ≥ r0²: outside the roots when the quadratic has them, and
	// everywhere otherwise — the leading coefficient is positive.
	outer := [][2]float64{{0, 1}}
	if t1, t2, ok := quadRoots(dd, 2*ad, aa-r0*r0); ok {
		outer = nil
		if t1 > 0 {
			outer = append(outer, [2]float64{0, t1})
		}
		if t2 < 1 {
			outer = append(outer, [2]float64{t2, 1})
		}
	}
	// q(t) ≤ r1²: between the roots.
	t1, t2, ok := quadRoots(dd, 2*ad, aa-r1*r1)
	if !ok {
		return nil // q(t) stays above r1²: the segment never enters the band
	}
	var out [][2]float64
	for _, o := range outer {
		s0, s1 := math.Max(o[0], t1), math.Min(o[1], t2)
		if s1 > s0 {
			out = append(out, [2]float64{s0, s1})
		}
	}
	return out
}

// quadRoots returns the two roots of dd·t² + b·t + c = 0 (dd > 0), or
// ok=false when the discriminant is negative.
func quadRoots(dd, b, c float64) (t1, t2 float64, ok bool) {
	disc := b*b - 4*dd*c
	if disc < 0 {
		return 0, 0, false
	}
	sq := math.Sqrt(disc)
	return (-b - sq) / (2 * dd), (-b + sq) / (2 * dd), true
}

func shiftRect(r Rect, dy float64) Rect {
	return Rect{X0: r.X0, Y0: r.Y0 + dy, X1: r.X1, Y1: r.Y1 + dy}
}

func intersectsAny(boxes []Rect, r Rect) bool {
	for _, b := range boxes {
		if r.X0 < b.X1 && b.X0 < r.X1 && r.Y0 < b.Y1 && b.Y0 < r.Y1 {
			return true
		}
	}
	return false
}

// textBox returns the axis-aligned bounding box of text rotated by angle.
func textBox(c Point, w, h, angle float64) Rect {
	cos, sin := math.Abs(math.Cos(angle)), math.Abs(math.Sin(angle))
	bw, bh := w*cos+h*sin, w*sin+h*cos
	return Rect{X0: c.X - bw/2, Y0: c.Y - bh/2, X1: c.X + bw/2, Y1: c.Y + bh/2}
}

type noopMeasurer struct{}

func (noopMeasurer) Measure(string) (float64, float64) { return 40, 12 }
