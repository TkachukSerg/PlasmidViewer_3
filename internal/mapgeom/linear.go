package mapgeom

import (
	"image/color"
	"math"
	"sort"
	"strconv"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// Layout constants for the linear view (logical pixels).
const (
	linPadL   = 16.0
	linPadR   = 16.0
	linPadTop = 10.0
	// linLabelSpace is reserved above the first track for labels stacked
	// above arrows, so they are never clipped by the widget edge.
	linLabelSpace = 18.0
	// linAxisGap keeps the scale directly below the last track so features
	// and scale read as one cohesive block.
	linAxisGap    = 8.0
	linAxisLabelH = 26.0
	linArrowH     = 12.0
	linArrowGap   = 6.0
	linHeadFrac   = 0.4
	linHeadMax    = 12.0
	linTickMinPx  = 64.0
	linLabelGap   = 3.0
	// linMinHighlightW and linCurrentHighlightW keep short search matches
	// visible on the linear overview, like the sub-pixel features; the
	// current match gets a wider mark so it stands out among the others.
	linMinHighlightW     = 3.0
	linCurrentHighlightW = 8.0
	// linMinArrowW keeps sub-pixel features (e.g. one-base intervals) as a
	// visible, selectable sliver instead of an invisible line.
	linMinArrowW = 3.0
	// linSelHaloPad is the halo the renderer paints around a selected arrow
	// (body and head grown by 1.5 logical pixels); a label's obstacle bound
	// and inside-lane bound account for it.
	linSelHaloPad = 1.5
)

// LayoutLinear computes the horizontal view: axis with 1-2-5 ticks,
// proportional feature arrows on stable tracks and labels inside or above
// the arrows with collision control. The window v bounds the visible bases.
func LayoutLinear(rec *dnadata.Record, selected string, v View, o Options) *LinearLayout {
	l := &LinearLayout{
		Width: o.Width, Height: o.Height, Selected: selected,
		ViewStart: v.Start, ViewEnd: v.End,
	}
	if o.Measure == nil {
		o.Measure = noopMeasurer{}
	}
	laneOf := assignLanes(rec)
	nLanes := 1
	for _, li := range laneOf {
		if li+1 > nLanes {
			nLanes = li + 1
		}
	}
	laneH := linArrowH + linArrowGap
	// The site row (spec §6) is reserved for the record, not for the
	// visibility state: toggling the site layer never shifts the generic
	// tracks or the axis.
	siteRows := 0
	if rec.HasSiteFeatures() {
		siteRows = 1
	}
	// The restriction row (spec §8) is reserved whenever the layer is
	// available, not per visibility state: toggling enzymes never shifts
	// the tracks or the axis.
	resRows := 0
	if o.Restriction != nil {
		resRows = 1
	}
	maxLanes := int((o.Height - 2*linPadTop - linLabelSpace - float64(siteRows+resRows)*laneH - linAxisGap - linAxisLabelH) / laneH)
	if maxLanes < 1 {
		maxLanes = 1
	}
	if nLanes > maxLanes {
		nLanes = maxLanes
	}
	// Lanes, the site row, the restriction row and scale form one block:
	// tracks at the top of it, the site row directly below the last generic
	// track, the restriction row below the site row, the axis directly below
	// the restriction row, the block centered in the widget.
	blockH := linLabelSpace + float64(nLanes+siteRows+resRows)*laneH + linAxisGap + linAxisLabelH
	blockTop := linPadTop
	if o.Height-blockH > 2*linPadTop {
		blockTop = (o.Height - blockH) / 2
	}
	l.TopY = blockTop
	l.Plot = Rect{X0: linPadL, Y0: blockTop + linLabelSpace, X1: o.Width - linPadR, Y1: o.Height - linAxisLabelH}
	l.AxisY = l.Plot.Y0 + float64(nLanes+siteRows+resRows)*laneH + linAxisGap

	l.buildTicks(rec, o)
	trackBottom := l.Plot.Y0 + float64(nLanes)*laneH
	l.buildArrows(rec, selected, laneOf, trackBottom, o.Hidden, o.LayerColor)
	if siteRows > 0 {
		l.buildSiteMarks(rec, selected, o.Hidden, o.LayerColor, nLanes)
	}
	if resRows > 0 {
		l.buildRestrictionMarks(o.Restriction, nLanes, siteRows, o.Measure, o.RestrictionLabelOffset)
	}
	l.buildLabels(rec, selected, o)
	l.buildHighlights(o)
	l.buildDetails(o)
	return l
}

// buildRestrictionMarks places the diamond marks of the restriction layer
// (spec §8) on the dedicated row between the site row and the axis: one
// mark per matched part clipped to the visible window, with the short
// enzyme name to the right of the mark when it fits without colliding.
// labelOffset is the user spacing (Options.RestrictionLabelOffset) added
// to the horizontal gap between the mark and its label; it moves the
// label only, never the mark.
func (l *LinearLayout) buildRestrictionMarks(sites []RestrictionSite, nLanes, siteRows int, meas TextMeasurer, labelOffset float64) {
	laneH := linArrowH + linArrowGap
	cy := l.Plot.Y0 + float64(nLanes+siteRows)*laneH + linArrowH/2
	var boxes []Rect
	for _, s := range sites {
		for _, iv := range s.Parts {
			vs, ve := maxInt(iv.Start, l.ViewStart), minInt(iv.End, l.ViewEnd)
			if vs >= ve {
				continue // part outside the visible window
			}
			x := (l.BPToX(float64(vs)) + l.BPToX(float64(ve))) / 2
			l.Restrictions = append(l.Restrictions, RestrictionMark{
				Enzyme: s.Enzyme, Part: dnadata.Interval{Start: vs, End: ve}, Parts: s.Parts,
				X: x, Y: cy, R: SiteMarkR, Color: s.Color, Reverse: s.Reverse,
			})
			tw, th := meas.Measure(s.Enzyme)
			cx := x + SiteMarkR + linLabelGap + labelOffset + tw/2
			// Flush floor: the label box always spans the diamond's vertical
			// extent, so box-vs-diamond overlap reduces to the left edge
			// against the tip — a negative gap never pushes the label past
			// flush contact (a no-op for offsets >= -3, the existing flush
			// point; the tightened minimum keeps the linear label flush
			// instead of overlapping its own mark).
			if left := cx - tw/2; left < x+SiteMarkR {
				cx = x + SiteMarkR + tw/2
			}
			if cx+tw/2 > l.Plot.X1 {
				continue // no room to the right: the tooltip carries the name
			}
			box := Rect{X0: cx - tw/2, Y0: cy - th/2 - 1, X1: cx + tw/2, Y1: cy + th/2 + 1}
			if intersectsAny(boxes, box) {
				continue // colliding label: the tooltip carries the name
			}
			boxes = append(boxes, box)
			l.RestrictionLabels = append(l.RestrictionLabels, Label{
				Text: s.Enzyme, Center: Point{X: cx, Y: cy}, Angle: 0, Box: box,
			})
		}
	}
}

// buildSiteMarks places the diamond marks of the site layer (spec §6) on
// the dedicated site row between the generic tracks and the axis: one mark
// per visible interval part, clipped to the visible window. The row is
// reserved for the record, so hiding the layer never moves the tracks.
func (l *LinearLayout) buildSiteMarks(rec *dnadata.Record, selected string, hidden map[string]bool, colorOf func(dnadata.Feature) (color.RGBA, bool), nLanes int) {
	laneH := linArrowH + linArrowGap
	cy := l.Plot.Y0 + float64(nLanes)*laneH + linArrowH/2
	l.Sites = buildSiteMarks(rec, selected, hidden, colorOf, func(iv dnadata.Interval) (dnadata.Interval, float64, float64, bool) {
		vs, ve := maxInt(iv.Start, l.ViewStart), minInt(iv.End, l.ViewEnd)
		if vs >= ve {
			return iv, 0, 0, false // part outside the visible window
		}
		x := (l.BPToX(float64(vs)) + l.BPToX(float64(ve))) / 2
		return dnadata.Interval{Start: vs, End: ve}, x, cy, true
	})
}

// buildHighlights turns the display requests into bands below the axis:
// the search matches (spec §7) and the coordinate-jump marker (spec §3).
// The navigation marker keeps the wider current-match minimum so a jump to
// a single base stays findable.
func (l *LinearLayout) buildHighlights(o Options) {
	l.Highlight = append(l.Highlight, linearBands(l, o.Highlight, func(h HighlightReq) float64 {
		if h.Current {
			return linCurrentHighlightW
		}
		return linMinHighlightW
	})...)
	l.Nav = append(l.Nav, linearBands(l, o.Nav, func(HighlightReq) float64 {
		return linCurrentHighlightW
	})...)
}

// buildDetails clips the details-panel visible range (the overview↔details
// link, first slice) to the window with the same linearBands clip the search
// and jump bands use: a range crossing an edge is cut at it, a range wholly
// outside the window or empty is dropped, and a sub-pixel remainder keeps
// linMinHighlightW so the marker stays findable. The marker is display-only:
// nothing hit-tests it.
func (l *LinearLayout) buildDetails(o Options) {
	rng := o.Details
	if rng == nil || rng.End <= rng.Start {
		return
	}
	l.Details = linearBands(l, []HighlightReq{{Parts: []dnadata.Interval{*rng}}},
		func(HighlightReq) float64 { return linMinHighlightW })
	// linearBands widens a sub-pixel remainder around its centre, so a
	// range that only grazes the first/last axis edge would push its band —
	// and the end caps the renderer paints at the band edges — past the
	// plot. Pull such a band back inside at the full minimum width; a band
	// already inside keeps its exact clipped edges. The search and jump
	// bands keep linearBands' centre widening untouched.
	for i := range l.Details {
		b := &l.Details[i]
		if b.X0 < l.Plot.X0 {
			b.X1 += l.Plot.X0 - b.X0
			b.X0 = l.Plot.X0
		}
		if b.X1 > l.Plot.X1 {
			b.X0 -= b.X1 - l.Plot.X1
			b.X1 = l.Plot.X1
		}
	}
}

// linearBands turns highlight requests into bands, clipped to the visible
// window: a part outside the window is dropped, a part crossing an edge is
// cut at it, so a match wrapping the origin of a circular record can show
// two clipped bands at the two edges. Callers place the bands: the search
// and jump bands below the axis, the details-panel marker above it. minW is
// the minimum band width in pixels of a request.
func linearBands(l *LinearLayout, reqs []HighlightReq, minW func(HighlightReq) float64) []LinearHighlight {
	var out []LinearHighlight
	for _, h := range reqs {
		for _, iv := range h.Parts {
			vs, ve := maxInt(iv.Start, l.ViewStart), minInt(iv.End, l.ViewEnd)
			if vs >= ve {
				continue
			}
			x0, x1 := l.BPToX(float64(vs)), l.BPToX(float64(ve))
			// A short mark is sub-pixel on the overview: keep it visible
			// like the sub-pixel features (linMinArrowW), and give the
			// current match a wider mark so the eye finds it among the
			// dots of the other matches.
			if w := minW(h); x1-x0 < w {
				c := (x0 + x1) / 2
				x0, x1 = c-w/2, c+w/2
			}
			out = append(out, LinearHighlight{
				X0: x0, X1: x1, Current: h.Current,
			})
		}
	}
	return out
}

// buildTicks picks a 1-2-5 × 10ⁿ step that fits the available width and
// emits labelled major ticks plus optional unlabelled minor ticks.
func (l *LinearLayout) buildTicks(rec *dnadata.Record, o Options) {
	span := float64(l.ViewEnd - l.ViewStart)
	if span <= 0 {
		return
	}
	plotW := l.Plot.X1 - l.Plot.X0
	step := TickStep(span * linTickMinPx / plotW)
	if step < 1 {
		step = 1
	}
	minorStep := step / 5
	showMinor := float64(minorStep)*plotW/span >= 8
	// The loop stride must be positive: the 1-2-5 members below 5 (major
	// steps 1 and 2 of narrow windows) have no integral fifth, and a zero
	// minor stride would divide by zero below. Without visible minor ticks
	// the finer stride buys nothing either, so the loop runs by the major
	// step whenever minors are off; when on, minorStep divides the major
	// step exactly (every series member >= 5 is a multiple of 5), so the
	// labelled majors are never skipped.
	stride := step
	if showMinor {
		stride = minorStep
	}
	for bp := l.ViewStart - l.ViewStart%stride; bp < l.ViewEnd; bp += stride {
		if bp < 0 {
			continue
		}
		major := bp%step == 0
		if !major && !showMinor {
			continue
		}
		t := LinearTick{BP: bp, X: l.BPToX(float64(bp)), Major: major}
		if major {
			t.Label = strconv.Itoa(bp + 1)
		}
		l.Ticks = append(l.Ticks, t)
	}
}

// buildArrows emits one clipped arrow per visible interval. All parts of a
// feature stay on the feature's track; reverse-strand parts point left. Only
// the biological terminal part of a feature carries an arrow head, and only
// while that end is inside the visible window. Features marked in hidden are
// skipped (annotation layers, spec §6); their lane stays reserved so the
// visible arrows do not move.
func (l *LinearLayout) buildArrows(rec *dnadata.Record, selected string, laneOf map[string]int, trackBottom float64, hidden map[string]bool, colorOf func(dnadata.Feature) (color.RGBA, bool)) {
	laneH := linArrowH + linArrowGap
	for _, f := range rec.Features {
		if hidden[f.ID] || dnadata.IsSiteType(f.Type) {
			continue // layer hidden or site feature: not a generic arrow (spec §6)
		}
		lane := laneOf[f.ID]
		y0 := l.Plot.Y0 + float64(lane)*laneH
		y1 := y0 + linArrowH
		if y1 > trackBottom {
			break // tracks do not fit: keep the record readable, not complete
		}
		sel := f.ID == selected
		termIdx := terminalPartIndex(f)
		for i, iv := range f.Intervals {
			vs, ve := maxInt(iv.Start, l.ViewStart), minInt(iv.End, l.ViewEnd)
			if vs >= ve {
				continue // interval outside the visible window
			}
			x0, x1 := l.BPToX(float64(vs)), l.BPToX(float64(ve))
			if x1-x0 < linMinArrowW {
				c := (x0 + x1) / 2
				x0, x1 = c-linMinArrowW/2, c+linMinArrowW/2
			}
			a := Arrow{
				FeatureID: f.ID, Part: dnadata.Interval{Start: vs, End: ve},
				X0: x0, X1: x1, Y0: y0, Y1: y1,
				Color: layerColor(f, colorOf), Direction: f.Direction, Selected: sel,
			}
			if i == termIdx && headEndVisible(f, iv, l) {
				a.Head = linearHead(a)
			}
			a.BodyX0, a.BodyX1 = a.X0, a.X1
			if len(a.Head) == 3 {
				if f.Direction == dnadata.DirectionForward {
					a.BodyX1 = a.X1 - (a.X1 - a.Head[1].X)
				} else {
					a.BodyX0 = a.Head[1].X
				}
			}
			l.Arrows = append(l.Arrows, a)
		}
	}
}

// headEndVisible reports whether the biological end of a part (its max
// coordinate on the forward strand, its min on the reverse one) lies inside
// the visible window, so an arrow head is not drawn at a clipped cut.
func headEndVisible(f dnadata.Feature, iv dnadata.Interval, l *LinearLayout) bool {
	if f.Direction == dnadata.DirectionForward {
		return iv.End <= l.ViewEnd
	}
	return iv.Start >= l.ViewStart
}

// linearHead builds the arrow-head triangle: at the right end for forward
// strand, at the left end for reverse; unknown direction yields no head.
// The head length is bounded by the visible part width.
func linearHead(a Arrow) []Point {
	if a.Direction == dnadata.DirectionUnknown {
		return nil
	}
	w := a.X1 - a.X0
	head := math.Min(linHeadMax, w*linHeadFrac)
	if head < 2 {
		return nil
	}
	midY := (a.Y0 + a.Y1) / 2
	half := linArrowH * 0.75
	if a.Direction == dnadata.DirectionForward {
		return []Point{{X: a.X1, Y: midY}, {X: a.X1 - head, Y: midY - half}, {X: a.X1 - head, Y: midY + half}}
	}
	return []Point{{X: a.X0, Y: midY}, {X: a.X0 + head, Y: midY - half}, {X: a.X0 + head, Y: midY + half}}
}

// buildLabels places labels inside the arrow body when they fit, otherwise
// above the arrow. Every placed label is checked against the boxes of all
// arrows and of all already placed labels, so a label never covers another
// track's region or another label; candidates are taken closest to their own
// arrow first and stay inside the reserved label zone and the plot, so a
// label never leaves the visible canvas either. When no safe position exists
// the label is dropped — the hover tooltip still carries the name — and
// selected features sort first, so they win the contested positions but are
// held to the same bounds.
func (l *LinearLayout) buildLabels(rec *dnadata.Record, selected string, o Options) {
	type cand struct {
		feat   dnadata.Feature
		arrows []Arrow
		sel    bool
	}
	byFeat := map[string][]Arrow{}
	for _, a := range l.Arrows {
		byFeat[a.FeatureID] = append(byFeat[a.FeatureID], a)
	}
	cands := make([]cand, 0, len(rec.Features))
	for _, f := range rec.Features {
		arrows := byFeat[f.ID]
		if len(arrows) == 0 {
			continue
		}
		cands = append(cands, cand{feat: f, arrows: arrows, sel: f.ID == selected})
	}
	// Wider visible extent first: selected features win tight spaces.
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].sel != cands[j].sel {
			return cands[i].sel
		}
		return widthSum(cands[i].arrows) > widthSum(cands[j].arrows)
	})

	// occupied collects the boxes a label must not cover: every arrow's
	// painted footprint — so an above-label never sits on another track's
	// region — and every already placed label box, inside ones included, for
	// label-label clearance. featOf keeps the feature an obstacle belongs to
	// so a label may sit on its own arrow's footprint; empty marks a placed
	// label, which every candidate must clear.
	occupied := make([]Rect, 0, len(l.Arrows))
	featOf := make([]string, 0, len(l.Arrows))
	for _, a := range l.Arrows {
		occupied = append(occupied, arrowObstacle(a))
		featOf = append(featOf, a.FeatureID)
	}
	freeOf := func(r Rect, skip string) bool {
		for i, b := range occupied {
			if featOf[i] == skip {
				continue
			}
			if r.X0 < b.X1 && b.X0 < r.X1 && r.Y0 < b.Y1 && b.Y0 < r.Y1 {
				return false
			}
		}
		return true
	}

	var labels []Label
	for _, c := range cands {
		// Prefer the widest visible part for placement.
		best := c.arrows[0]
		for _, a := range c.arrows {
			if a.X1-a.X0 > best.X1-best.X0 {
				best = a
			}
		}
		tw, th := o.Measure.Measure(c.feat.Name)
		// The usable body excludes the arrow head: an inside label neither
		// covers the head nor claims space beyond it, and centres on the
		// body it actually sits in.
		bodyW := best.X1 - best.X0
		if headLen(best) > 0 {
			bodyW -= headLen(best)
		}
		if bodyW >= tw+8 && best.Y1-best.Y0 >= th-2 {
			cx := (best.BodyX0 + best.BodyX1) / 2
			cy := (best.Y0 + best.Y1) / 2
			box := Rect{X0: cx - tw/2, Y0: cy - th/2 - 1, X1: cx + tw/2, Y1: cy + th/2 + 1}
			// The padded box must stay in the arrow's own lane band — a tall
			// font must not spill a painted label onto neighbouring tracks —
			// stay inside the canvas and clear of every other arrow's painted
			// footprint and of placed labels. When it does not fit safely the
			// candidate falls through to the above-arrow placement instead of
			// being painted over something else.
			if box.Y0 >= best.Y0-linSelHaloPad && box.Y1 <= best.Y1+linSelHaloPad &&
				box.Y0 >= 0 && box.Y1 <= l.Height && freeOf(box, c.feat.ID) {
				labels = append(labels, Label{
					FeatureID: c.feat.ID, Text: c.feat.Name,
					Center: Point{X: cx, Y: cy}, Angle: 0, Box: box,
					Inside: true, Selected: c.sel,
				})
				occupied = append(occupied, box)
				featOf = append(featOf, "")
				continue
			}
		}
		// Above the arrow, horizontally anchored to it: the anchor keeps the
		// label visually tied to its own arrow, clamped into the plot only
		// when the text would otherwise leave the visible canvas.
		halfW := tw/2 + 2
		if 2*halfW > l.Plot.X1-l.Plot.X0 {
			continue // the text is wider than the plot: no anchored position fits
		}
		cx := (best.X0 + best.X1) / 2
		if cx-halfW < l.Plot.X0 {
			cx = l.Plot.X0 + halfW
		}
		if cx+halfW > l.Plot.X1 {
			cx = l.Plot.X1 - halfW
		}
		// Candidate rows, closest to the arrow first: just above the arrow's
		// painted footprint, then stacked upwards within the canvas. Every
		// candidate must stay strictly above its own arrow with the label
		// gap and inside the canvas; the first row clear of every other
		// arrow's footprint and of placed labels wins, and when none fits the
		// label is dropped and the hover tooltip carries the name.
		limit := arrowObstacle(best).Y0 - linLabelGap
		tryBox := func(cy float64) (Rect, bool) {
			b := Rect{X0: cx - halfW, Y0: cy - th/2 - 1, X1: cx + halfW, Y1: cy + th/2 + 1}
			if b.Y1 > limit || b.Y0 < 0 || b.Y1 > l.Height {
				return b, false
			}
			return b, freeOf(b, c.feat.ID)
		}
		var box Rect
		placed := false
		cy := limit - th/2 - 1
		for ; cy-th/2-1 >= 0; cy -= th + 2 {
			if box, placed = tryBox(cy); placed {
				break
			}
		}
		// One last candidate pinned to the canvas top: the stack grid can
		// step past a free slot there when lower rows are blocked. A text too
		// tall to sit above its own arrow with the label gap is rejected
		// here rather than painted below or across the arrow.
		if !placed {
			cy = th/2 + 1
			if box, placed = tryBox(cy); !placed {
				continue
			}
		}
		occupied = append(occupied, box)
		featOf = append(featOf, "")
		labels = append(labels, Label{
			FeatureID: c.feat.ID, Text: c.feat.Name,
			Center: Point{X: cx, Y: cy}, Angle: 0, Box: box,
			Selected: c.sel,
		})
	}
	l.Labels = labels
}

// arrowObstacle returns the painted footprint of an arrow that a label of
// another feature must not cover: the body rect widened vertically by the
// arrow-head vertices — the head triangle reaches 3px beyond the lane on
// both sides — and, for a selected arrow, by the halo the renderer paints
// around body and head.
func arrowObstacle(a Arrow) Rect {
	r := Rect{X0: a.X0, Y0: a.Y0, X1: a.X1, Y1: a.Y1}
	for _, p := range a.Head {
		if p.Y < r.Y0 {
			r.Y0 = p.Y
		}
		if p.Y > r.Y1 {
			r.Y1 = p.Y
		}
	}
	if a.Selected {
		r = Rect{X0: r.X0 - linSelHaloPad, Y0: r.Y0 - linSelHaloPad,
			X1: r.X1 + linSelHaloPad, Y1: r.Y1 + linSelHaloPad}
	}
	return r
}

func widthSum(arrows []Arrow) float64 {
	w := 0.0
	for _, a := range arrows {
		w += a.X1 - a.X0
	}
	return w
}

// headLen returns the arrow-head length of the widest visible part, 0 when
// the direction is unknown.
func headLen(a Arrow) float64 {
	if len(a.Head) == 0 {
		return 0
	}
	if a.Direction == dnadata.DirectionForward {
		return a.X1 - a.Head[1].X
	}
	return a.Head[1].X - a.X0
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
