package ui

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
)

// MapWidget draws the overview through an embedded canvas.Raster: geometry
// comes from internal/mapgeom and pixels from internal/maprender, so what
// is hit-tested is what is drawn. The widget routes pointer events and,
// as a fyne.Focusable (mapkeys.go), keyboard navigation of the linear
// window: Tab reaches the map, a tap focuses it, and only the focused map
// acts on key events. Hovering a feature shows a small tooltip overlay
// under the pointer (see tooltip.go) without touching selection, mode or
// the details panel.
//
// Coordinates: the widget works in logical pixels (Size()); the raster is
// generated in device pixels at the current scale. Hit tests rebuild the
// layout with the same geometry functions and options, so the hit model
// always matches the rendered one. The last built layouts are cached, so
// repeated hit tests (tap, hover, drag, scroll) reuse the geometry of the
// current state instead of rebuilding it on every pointer event.
//
// A drag that starts on the rendered details marker (the teal band above
// the linear axis) scrolls the details panel instead of panning the map
// window (Dragged, the second slice of the overview↔details link); every
// other linear drag keeps the ordinary pan. In ring mode a drag rotates
// the ring about its centre as a display-only view angle (maprotate.go);
// a plain click still selects, because the driver suppresses the tap of a
// drag that started.
type MapWidget struct {
	widget.BaseWidget
	ctrl   *Controller
	faces  *maprender.Faces
	raster *canvas.Raster
	// details is the details panel the marker drag scrolls, bound by
	// linkDetails when the window content is assembled. The panel owns its
	// scroll state; the map only sends the absolute top base a gesture asks
	// for. Without a bound panel (a widget built standalone) a drag on the
	// marker footprint degrades to the ordinary pan.
	details *DetailsPanel
	// gesture is the pointer drag currently in flight, captured on its
	// first Dragged event and retained until DragEnd or a record/mode
	// change (Dragged, mapGesture).
	gesture *mapGesture
	// dragSuppressed blocks Dragged once a record/mode change has ended an
	// in-flight gesture: the leftover events of that drag still belong to
	// the old record or mode, so they are dropped instead of being read as
	// a new press — a mid-drag per-event delta would otherwise recapture a
	// gesture at Position minus Dragged, i.e. reinterpret the tail of the
	// cancelled drag as its own start. DragEnd lifts the block, so the next
	// real drag captures afresh.
	dragSuppressed bool
	// tip is the hover tooltip: a small non-interactive raster over the
	// map, refreshed only when the hovered feature or its wrapped text
	// changes; while it stays on the same feature, moves only reposition it.
	tip      *canvas.Raster
	tipID    string
	tipLines []string
	// hover tracks the pointer: hoverPos is the last position inside the
	// widget and hoverIn reports whether the pointer is currently inside.
	hoverIn  bool
	hoverPos fyne.Position
	cache    layoutCache
	// tipKey identifies the state the wrapped tooltip lines belong to and
	// tipWraps counts rewraps; hover tests assert that stable pointer
	// moves inside one feature reuse the wrap instead of redoing it.
	tipKey   tooltipKey
	tipWraps int
	// cycle is the deterministic pick chain for overlapping site marks
	// (spec §6, sitecycle.go): repeated taps at one point cycle through
	// the site features whose marks overlap it.
	cycle siteCycle
	// focused reports that the focus manager currently routes keys to this
	// map (FocusGained/FocusLost, mapkeys.go); only a focused map acts on
	// key events, and the indication ring shows while it is set.
	focused bool
	// ring is the focus indication: a non-interactive rectangle stroked in
	// the theme's focus colour while the map holds focus. Being last in the
	// renderer's object list it paints over the map but receives no events,
	// so pointer, hover and selection behaviour is unchanged.
	ring *canvas.Rectangle
}

// layoutCache memoises the last built layouts of both modes. It is only
// ever touched from the UI goroutine, like the rest of the widget. Each
// layout carries its own invalidation key: with one shared key a rebuild
// in one mode would hand the other mode a stale layout — a record swap at
// equal length or a selection/size change would refresh the key without
// refreshing the untouched mode's geometry.
type layoutCache struct {
	circKey circKey
	circ    *mapgeom.CircularLayout
	linKey  linKey
	lin     *mapgeom.LinearLayout
}

// circKey is the invalidation key of the cached circular layout. rot is
// the display-only view angle: the rotation turns the whole ring picture,
// so a changed angle rebuilds the layout like any other state change.
// labOff and trkOff are the two restriction spacing preferences of the
// «Вид» tab: both move the ring geometry, so a slider change rebuilds the
// layout immediately.
type circKey struct {
	rec            *dnadata.Record
	sel            string
	hl             int
	nav            int
	ann            int
	colr           int
	restr          int
	rot            float64
	labOff, trkOff float64
	w, h           float64
}

// linKey is the invalidation key of the cached linear layout. labOff is
// the restriction label spacing preference: it shifts the enzyme labels
// horizontally, so a slider change rebuilds the layout immediately. The
// track spacing preference is ring-only and keys nothing here.
type linKey struct {
	rec    *dnadata.Record
	sel    string
	view   mapgeom.View
	hl     int
	nav    int
	ann    int
	colr   int
	det    int
	restr  int
	labOff float64
	w, h   float64
}

// tooltipKey is the invalidation key of the wrapped tooltip lines: the
// same feature of the same record inside the same widget size keeps its
// wrap across pointer moves. n is the number of site features sharing the
// pick point (the overlap hint, spec §6): a change rewraps even for the
// same feature. lang is the language the lines were composed in: a
// language switch rewraps a visible tooltip in the new language.
type tooltipKey struct {
	rec  *dnadata.Record
	id   string
	n    int
	lang Language
	w, h float64
}

// focusRingWidth is the stroke width of the focus indication ring; the
// ring is inset by half of it so the stroke stays inside the widget.
const focusRingWidth = 2.0

// mapGesture is one pointer drag on the map, captured once on its first
// Dragged event and retained until DragEnd or a record/mode change: the
// mode is decided a single time so a drag that wanders off the marker
// strip keeps doing what it started doing.
//
//   - marker drags scroll the details panel: anchor is the panel's top
//     base when the gesture started and cumDX the accumulated horizontal
//     pointer displacement in logical pixels. Computing the target from
//     the anchor and the cumulative delta (never from the marker band as
//     it is re-rendered between events) keeps sub-row moves from drifting.
//   - pan drags keep the ordinary per-event pan and use neither field.
//   - rotate drags turn the ring (maprotate.go) and use seeded/prevAngle:
//     the pointer angle of the gesture reference the next event's delta is
//     measured from, wrapped across the atan2 seam per event.
type mapGesture struct {
	// rec and mode are the record and mode the gesture was captured in;
	// onStateChange drops the gesture once either no longer matches.
	rec    *dnadata.Record
	mode   Mode
	marker bool
	anchor int
	cumDX  float64
	// rotate marks a ring rotation gesture (dragSuppressed and the
	// record/mode drop treat it like any other gesture).
	rotate bool
	// seeded reports that prevAngle holds the gesture's reference pointer
	// angle around the ring centre; it starts false, so the first usable
	// position of the gesture becomes the reference instead of the raw
	// press position when the press lies in the centre dead zone.
	seeded    bool
	prevAngle float64
}

// linkDetails binds the details panel the marker drag scrolls (see the
// details field). The window content calls it once, after both widgets
// exist; the panel is never rebuilt underneath an active gesture — a
// record or mode change drops the gesture instead.
func (m *MapWidget) linkDetails(p *DetailsPanel) { m.details = p }

// NewMapWidget builds the map widget bound to ctrl.
func NewMapWidget(ctrl *Controller, faces *maprender.Faces) *MapWidget {
	m := &MapWidget{ctrl: ctrl, faces: faces}
	m.raster = canvas.NewRaster(m.generate)
	m.tip = canvas.NewRaster(m.generateTip)
	m.tip.Hide()
	m.ring = canvas.NewRectangle(color.Transparent)
	m.ring.StrokeWidth = focusRingWidth
	m.ring.Hide()
	m.ExtendBaseWidget(m)
	// Register the widget for the export workflow (export.go): the two
	// map exports draw the very cached layouts the screen shows.
	ctrl.SetMapWidget(m)
	ctrl.OnChange(m.onStateChange)
	return m
}

// CreateRenderer implements fyne.Widget.
func (m *MapWidget) CreateRenderer() fyne.WidgetRenderer {
	return &mapRenderer{owner: m}
}

type mapRenderer struct{ owner *MapWidget }

func (r *mapRenderer) Destroy() {}

func (r *mapRenderer) Layout(size fyne.Size) {
	r.owner.raster.Move(fyne.NewPos(0, 0))
	r.owner.raster.Resize(size)
	r.owner.layoutFocusRing(size)
	// A resize moves features relative to the pointer and shrinks the room
	// for the tooltip: re-evaluate instead of leaving a stale tooltip.
	if r.owner.hoverIn {
		r.owner.updateHover(r.owner.hoverPos)
	}
}

func (r *mapRenderer) MinSize() fyne.Size { return fyne.NewSize(320, 200) }

func (r *mapRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.owner.raster, r.owner.tip, r.owner.ring}
}

func (r *mapRenderer) Refresh() { r.owner.raster.Refresh() }

// options returns the layout options for the current logical size, incl.
// the search-match highlights of the current search state, the
// coordinate-jump marker, the details-panel visible range, the feature IDs
// hidden by the annotation layer toggles (spec §6), the display-only
// view angle of the ring (Rotation; the linear layout ignores it) and the
// two restriction spacing preferences of the «Вид» tab (the label
// spacing drives both views, the track spacing the ring only).
func (m *MapWidget) options() mapgeom.Options {
	sz := m.Size()
	var details *dnadata.Interval
	if iv, ok := m.ctrl.DetailsRange(); ok {
		details = &iv
	}
	return mapgeom.Options{
		Width:      float64(sz.Width),
		Height:     float64(sz.Height),
		Measure:    m.faces.Measurer(),
		Angle:      m.ctrl.Rotation(),
		Highlight:  m.ctrl.SearchHighlights(),
		Nav:        m.ctrl.NavHighlights(),
		Details:    details,
		Hidden:     m.ctrl.HiddenFeatureIDs(),
		LayerColor: m.ctrl.AnnLayerColor,
		// Restriction (spec §8): the visible occurrences of the enzyme
		// catalog; nil disables the layer's track/row entirely.
		Restriction: m.ctrl.RestrictionSites(m.ctrl.Record()),
		// The two restriction spacing sliders of the «Вид» tab: the label
		// spacing drives both views, the track spacing the ring only
		// (mapgeom.Options.RestrictionTrackOffset).
		RestrictionLabelOffset: float64(m.ctrl.RestrictionLabelOffset()),
		RestrictionTrackOffset: float64(m.ctrl.RestrictionTrackOffset()),
	}
}

// circLayout builds the circular geometry for the current state, reusing
// the cached layout while record, selection, search highlights, navigation
// marker, annotation layers, view angle and size are unchanged.
func (m *MapWidget) circLayout() *mapgeom.CircularLayout {
	rec, sel := m.ctrl.Record(), m.ctrl.Selected()
	hl := m.ctrl.SearchVersion()
	nav := m.ctrl.NavVersion()
	ann := m.ctrl.AnnVersion()
	colr := m.ctrl.AnnColorVersion()
	restr := m.ctrl.RestrictionVersion()
	rot := m.ctrl.Rotation()
	labOff := float64(m.ctrl.RestrictionLabelOffset())
	trkOff := float64(m.ctrl.RestrictionTrackOffset())
	sz := m.Size()
	w, h := float64(sz.Width), float64(sz.Height)
	key := circKey{rec: rec, sel: sel, hl: hl, nav: nav, ann: ann, colr: colr, restr: restr, rot: rot, labOff: labOff, trkOff: trkOff, w: w, h: h}
	if c := m.cache.circ; c != nil && m.cache.circKey == key {
		return c
	}
	lay := mapgeom.LayoutCircular(rec, sel, m.options())
	m.cache.circKey = key
	m.cache.circ = lay
	return lay
}

// linLayout builds the linear geometry for the current state, reusing the
// cached layout while record, selection, search highlights, navigation
// marker, details-panel range, annotation layers, window and size are
// unchanged.
func (m *MapWidget) linLayout() *mapgeom.LinearLayout {
	rec, sel, view := m.ctrl.Record(), m.ctrl.Selected(), m.ctrl.View()
	hl := m.ctrl.SearchVersion()
	nav := m.ctrl.NavVersion()
	ann := m.ctrl.AnnVersion()
	colr := m.ctrl.AnnColorVersion()
	det := m.ctrl.DetailsVersion()
	restr := m.ctrl.RestrictionVersion()
	labOff := float64(m.ctrl.RestrictionLabelOffset())
	sz := m.Size()
	w, h := float64(sz.Width), float64(sz.Height)
	key := linKey{rec: rec, sel: sel, view: view, hl: hl, nav: nav, ann: ann, colr: colr, det: det, restr: restr, labOff: labOff, w: w, h: h}
	if c := m.cache.lin; c != nil && m.cache.linKey == key {
		return c
	}
	lay := mapgeom.LayoutLinear(rec, sel, view, m.options())
	m.cache.linKey = key
	m.cache.lin = lay
	return lay
}

// generate renders the current state at device size (w, h).
func (m *MapWidget) generate(w, h int) image.Image {
	sz := m.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	scale := float64(w) / float64(sz.Width)
	if m.ctrl.Mode() == ModeLine {
		return maprender.RenderLinear(m.linLayout(), scale, m.faces)
	}
	return maprender.RenderCircular(m.circLayout(), scale, m.faces)
}

// hit resolves a tap position (logical, object-relative) to a feature ID.
func (m *MapWidget) hitAt(pos fyne.Position) (string, bool) {
	p := mapgeom.Point{X: float64(pos.X), Y: float64(pos.Y)}
	if m.ctrl.Mode() == ModeLine {
		return mapgeom.HitLinear(m.linLayout(), p)
	}
	return mapgeom.HitCircular(m.circLayout(), p)
}

// onStateChange reacts to every controller change: the map raster is
// rebuilt and the tooltip re-evaluated at the last pointer position, so a
// record, mode, selection or view change can never leave a stale tooltip.
// A record or mode change also ends an in-flight gesture: its anchor and
// marker footprint belonged to the previous record or mode, and the rest
// of that drag is suppressed (dragSuppressed) until DragEnd instead of
// being read as a new press.
func (m *MapWidget) onStateChange() {
	if g := m.gesture; g != nil && (g.rec != m.ctrl.Record() || g.mode != m.ctrl.Mode()) {
		m.gesture = nil
		m.dragSuppressed = true
	}
	m.Refresh()
	if m.hoverIn {
		m.updateHover(m.hoverPos)
	} else {
		m.clearHover()
	}
}

// MouseIn and MouseMoved implement desktop.Hoverable: while the pointer
// moves over the map, the tooltip follows it across feature hit targets —
// including unlabelled features and any part of a compound feature — and
// clears over empty space. Hovering never selects, changes the mode or
// scrolls the details panel, and the tooltip is a plain non-interactive
// raster, so clicks, drags and scroll keep working as before.
func (m *MapWidget) MouseIn(e *desktop.MouseEvent) {
	m.hoverIn = true
	m.updateHover(e.Position)
}

func (m *MapWidget) MouseMoved(e *desktop.MouseEvent) {
	m.hoverIn = true
	m.updateHover(e.Position)
}

// MouseOut hides the tooltip when the pointer leaves the map and breaks
// any pick chain: the next tap on a site mark starts fresh.
func (m *MapWidget) MouseOut() {
	m.hoverIn = false
	m.cycle.reset()
	m.clearHover()
}

// updateHover re-resolves the hit target at pos and shows or clears the
// tooltip accordingly.
func (m *MapWidget) updateHover(pos fyne.Position) {
	m.hoverPos = pos
	sz := m.Size()
	if sz.Width <= 0 || sz.Height <= 0 || pos.X < 0 || pos.Y < 0 ||
		float64(pos.X) >= float64(sz.Width) || float64(pos.Y) >= float64(sz.Height) {
		m.clearHover()
		return
	}
	// Restriction marks (spec §8) win the hover: they sit on their own
	// track/row outside the feature targets, and the tooltip carries the
	// enzyme name and coordinates instead of a feature name.
	if rm := m.restrictionMarkAt(pos); rm != nil {
		m.showRestrictionTooltip(pos, rm)
		return
	}
	id, ok := m.hitAt(pos)
	if !ok {
		m.clearHover()
		return
	}
	m.showTooltip(pos, id, len(m.siteCandidatesAt(pos)))
}

// restrictionMarkAt resolves the restriction mark (if any) under the
// pointer in the current mode. Marks are hover-only: they never enter the
// feature hit tests.
func (m *MapWidget) restrictionMarkAt(pos fyne.Position) *mapgeom.RestrictionMark {
	p := mapgeom.Point{X: float64(pos.X), Y: float64(pos.Y)}
	if m.ctrl.Mode() == ModeLine {
		return mapgeom.RestrictionMarkAt(m.linLayout().Restrictions, p)
	}
	return mapgeom.RestrictionMarkAt(m.circLayout().Restrictions, p)
}

// showRestrictionTooltip renders the enzyme name, the one-based match
// coordinates of every part of the occurrence and the orientation of the
// hovered mark (spec §8: an origin wrap is one result with two visible
// parts, so both parts are shown from either mark), keeping the box inside
// the widget exactly like the feature tooltip.
func (m *MapWidget) showRestrictionTooltip(pos fyne.Position, rm *mapgeom.RestrictionMark) {
	sz := m.Size()
	lang := m.ctrl.Language()
	key := tooltipKey{rec: m.ctrl.Record(), id: restrictionTipID(rm.Enzyme, rm.Parts), n: 0, lang: lang, w: float64(sz.Width), h: float64(sz.Height)}
	if m.tipID == key.id && m.tipKey == key {
		m.positionTooltip(pos)
		return
	}
	m.tipWraps++
	meas := m.faces.Measurer()
	maxW := float64(sz.Width) - 2*(tipMargin+tipPadX)
	maxH := float64(sz.Height) - 2*tipMargin
	lines := restrictionTooltipLines(lang, rm.Enzyme, rm.Parts, rm.Reverse)
	fitted := fitTooltipLines(meas, lines, maxW, maxH)
	if len(fitted) == 0 {
		m.clearHover()
		return
	}
	m.tipID = key.id
	m.tipLines = fitted
	m.tipKey = key
	m.tip.Resize(tooltipSize(meas, fitted))
	m.tip.Refresh()
	if !m.tip.Visible() {
		m.tip.Show()
	}
	m.positionTooltip(pos)
}

// restrictionTipID namespaces the synthetic tooltip ID of one enzyme
// occurrence so it can never collide with a feature ID of the record: the
// enzyme name plus every matched interval of the occurrence. The parts are
// the occurrence identity, not just the enzyme: overlapping occurrences of
// one enzyme at distinct starts must keep distinct tooltip identities
// (otherwise the second hover would keep the first occurrence's wrapped
// lines), while the two marks of one origin wrap share a single ID — they
// carry the same parts and therefore the same tooltip content.
func restrictionTipID(enzyme string, parts []dnadata.Interval) string {
	var b strings.Builder
	b.WriteString("restriction:")
	b.WriteString(enzyme)
	for _, p := range parts {
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(p.Start))
		b.WriteByte('-')
		b.WriteString(strconv.Itoa(p.End))
	}
	return b.String()
}

// siteCandidatesAt returns the site features whose marks contain pos in
// the current mode — the pick-cycle candidate set (sitecycle.go). Marks of
// distinct centers never share a candidate point beyond the overlap case,
// so for ordinary features the set has at most one entry.
func (m *MapWidget) siteCandidatesAt(pos fyne.Position) []string {
	p := mapgeom.Point{X: float64(pos.X), Y: float64(pos.Y)}
	if m.ctrl.Mode() == ModeLine {
		return mapgeom.SiteMarkCandidates(m.linLayout().Sites, p)
	}
	return mapgeom.SiteMarkCandidates(m.circLayout().Sites, p)
}

// showTooltip renders the tooltip of the hovered feature at pos and keeps
// it inside the widget: it flips to the other side of the pointer when it
// would overflow and clamps to the widget bounds. The raster is only
// resized and refreshed when the feature or its wrapped lines changed; on
// a plain move within the same feature it is just repositioned. overlap is
// the number of site features sharing the pick point: when it is more than
// one the tooltip carries the multiplicity hint (spec §6).
func (m *MapWidget) showTooltip(pos fyne.Position, id string, overlap int) {
	f, ok := m.ctrl.FeatureByID(id)
	if !ok {
		m.clearHover()
		return
	}
	sz := m.Size()
	lang := m.ctrl.Language()
	key := tooltipKey{rec: m.ctrl.Record(), id: id, n: overlap, lang: lang, w: float64(sz.Width), h: float64(sz.Height)}
	// Stable hover inside the same feature of the same record and size:
	// the wrapped lines are already correct, only reposition the box.
	if id == m.tipID && m.tipKey == key {
		m.positionTooltip(pos)
		return
	}
	m.tipWraps++
	meas := m.faces.Measurer()
	maxW := float64(sz.Width) - 2*(tipMargin+tipPadX)
	maxH := float64(sz.Height) - 2*tipMargin
	lines := featureTooltipLines(lang, f)
	if overlap > 1 {
		lines = append(lines, siteOverlapHint(lang, overlap))
	}
	fitted := fitTooltipLines(meas, lines, maxW, maxH)
	if len(fitted) == 0 {
		m.clearHover()
		return
	}
	m.tipID = id
	m.tipLines = fitted
	m.tipKey = key
	m.tip.Resize(tooltipSize(meas, fitted))
	m.tip.Refresh()
	if !m.tip.Visible() {
		m.tip.Show()
	}
	m.positionTooltip(pos)
}

// positionTooltip places the visible tooltip next to pos, flipping to the
// other side of the pointer and clamping to the widget bounds so the box
// never leaves the viewport.
func (m *MapWidget) positionTooltip(pos fyne.Position) {
	sz := m.Size()
	size := m.tip.Size()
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
	m.tip.Move(fyne.NewPos(float32(x), float32(y)))
}

// clearHover hides the tooltip and forgets its feature and wrap key.
func (m *MapWidget) clearHover() {
	m.tipID = ""
	m.tipLines = nil
	m.tipKey = tooltipKey{}
	if m.tip.Visible() {
		m.tip.Hide()
	}
}

// generateTip renders the tooltip box at device size (w, h) with the same
// logical-to-device mapping as the map raster.
func (m *MapWidget) generateTip(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sz := m.tip.Size()
	if w <= 0 || h <= 0 || len(m.tipLines) == 0 || sz.Width <= 0 || sz.Height <= 0 {
		return img
	}
	scale := float64(w) / float64(sz.Width)
	drawTooltip(img, w, h, scale, m.tipLines, m.faces)
	return img
}

// Tapped selects the feature under the pointer; tapping outside any
// feature clears the selection. When several site features overlap at the
// pick point (spec §6), repeated taps at the same position cycle through
// them in record order (siteCycle), so every imported item at the point
// stays selectable. The tap also focuses the map (focusOnTap), so keyboard
// navigation follows pointer interaction without changing hit handling.
func (m *MapWidget) Tapped(e *fyne.PointEvent) {
	m.focusOnTap()
	id, ok := m.hitAt(e.Position)
	if !ok {
		m.cycle.reset()
		m.ctrl.Select("")
		return
	}
	if cands := m.siteCandidatesAt(e.Position); len(cands) > 1 {
		sz := m.Size()
		key := siteCycleKey{rec: m.ctrl.Record(), mode: m.ctrl.Mode(), w: float64(sz.Width), h: float64(sz.Height)}
		id = m.cycle.advance(key, e.Position, cands, m.ctrl.Selected())
	} else {
		m.cycle.reset()
	}
	m.ctrl.Select(id)
}

// Scrolled zooms the linear window around the pointer base.
func (m *MapWidget) Scrolled(e *fyne.ScrollEvent) {
	if m.ctrl.Mode() != ModeLine {
		return
	}
	lin := m.linLayout()
	bp := lin.XToBP(float64(e.Position.X))
	factor := 1.25
	if e.Scrolled.DY > 0 {
		factor = 0.8
	}
	m.ctrl.SetView(mapgeom.ZoomAtBP(m.ctrl.View(), bp, factor, m.ctrl.Record().Length()))
}

// Dragged rotates the ring when the gesture runs in ring mode (see
// maprotate.go), pans the linear window otherwise — the content follows the
// pointer — or, when the linear gesture started on the rendered details
// marker, scrolls the details panel horizontally in coordinate space (the
// overview↔details link, second slice): the first visible wrapped row moves
// by the pointer displacement converted through the map window,
// row-snapped and clamped by the panel itself (DetailsPanel.MarkerScrollTo).
// The mode is captured once per gesture (newGesture) and retained until
// DragEnd or a record or mode change, so a drag that leaves the marker strip
// keeps moving the details instead of switching to a pan; a plain click
// never reaches here and keeps its ordinary selection semantics (the driver
// suppresses the tap of a drag that started). A record/mode change cancels
// the drag outright: its leftover events are dropped until DragEnd
// (dragSuppressed) rather than reinterpreted as a new press.
func (m *MapWidget) Dragged(e *fyne.DragEvent) {
	if m.dragSuppressed {
		return // the in-flight gesture was cancelled mid-drag; see DragEnd
	}
	if m.ctrl.Mode() != ModeLine {
		// Ring mode: the drag turns the ring about its centre as a
		// display-only view angle (maprotate.go); nothing else moves.
		m.rotateRing(e)
		return
	}
	lin := m.linLayout()
	g := m.gesture
	if g == nil {
		g = m.newGesture(e, lin)
		m.gesture = g
	}
	if !g.marker {
		m.panLinear(e, lin)
		return
	}
	g.cumDX += float64(e.Dragged.DX)
	span := float64(lin.ViewEnd - lin.ViewStart)
	plotW := float64(lin.Plot.X1 - lin.Plot.X0)
	if span <= 0 || plotW <= 0 {
		return
	}
	// One conversion of the cumulative pointer displacement through the
	// map window, added to the gesture-start anchor: the marker band is
	// re-rendered from the panel's published range between events, so it
	// is never read back as a computation input.
	target := g.anchor + int(math.Round(g.cumDX*span/plotW))
	m.details.MarkerScrollTo(target)
}

// panLinear is the ordinary linear pan: the content follows the pointer by
// the per-event horizontal displacement, clamped to the record.
func (m *MapWidget) panLinear(e *fyne.DragEvent, lin *mapgeom.LinearLayout) {
	span := float64(lin.ViewEnd - lin.ViewStart)
	plotW := float64(lin.Plot.X1 - lin.Plot.X0)
	if plotW <= 0 {
		return
	}
	dbp := float64(e.Dragged.DX) * span / plotW
	m.ctrl.SetView(mapgeom.PanBP(m.ctrl.View(), -dbp, m.ctrl.Record().Length()))
}

// newGesture captures the gesture mode once, on the first Dragged event.
// The GLFW driver delivers that first event already carrying the whole
// displacement since the press: Position is the post-delta position and
// Dragged the accumulated delta (fyne v2.8.4, internal/driver/glfw/
// window.go processMouseMoved), so the press point — the surface the drag
// must have started on — is Position minus Dragged. A press on the
// rendered marker strip captures a marker drag anchored at the panel's
// current top base; any other press captures the ordinary pan.
func (m *MapWidget) newGesture(e *fyne.DragEvent, lin *mapgeom.LinearLayout) *mapGesture {
	g := &mapGesture{rec: m.ctrl.Record(), mode: m.ctrl.Mode()}
	press := mapgeom.Point{
		X: float64(e.Position.X) - float64(e.Dragged.DX),
		Y: float64(e.Position.Y) - float64(e.Dragged.DY),
	}
	if m.details != nil && m.markerStripContains(lin, press) {
		g.marker = true
		g.anchor = m.details.TopBP()
	}
	return g
}

// markerStripBounds returns the vertical grab range of the rendered marker
// strip in logical pixels: from the tick top (maprender.DetailsTickH above
// the axis) down to one pixel above the axis — the full painted footprint
// height, so a press on the end caps grabs the marker too.
func markerStripBounds(lin *mapgeom.LinearLayout) (y0, y1 float64) {
	return lin.AxisY - maprender.DetailsTickH, lin.AxisY - 1
}

// markerStripContains reports whether p lies on the rendered marker
// strip: the band and end caps the linear renderer paints above the axis
// (maprender.RenderLinear), over the exact clipped band extents — so a
// marker cut at a plot edge stays grabbable at the cut, and a press on the
// axis, a track or empty space starts an ordinary pan instead.
func (m *MapWidget) markerStripContains(lin *mapgeom.LinearLayout, p mapgeom.Point) bool {
	y0, y1 := markerStripBounds(lin)
	if p.Y < y0 || p.Y >= y1 {
		return false
	}
	for _, d := range lin.Details {
		if p.X >= d.X0 && p.X < d.X1 {
			return true
		}
	}
	return false
}

// MarkerRects returns the rendered marker grab strip as widget-local logical
// pixel rectangles (mapgeom.Rect): one per painted band, spanning the band
// width and the full strip height (markerStripBounds) — the exact surface a
// drag grabs and the renderer paints. Headless drivers (smokeshot) use it
// to start a drag on the marker without duplicating the display geometry.
func (m *MapWidget) MarkerRects() []mapgeom.Rect {
	lin := m.linLayout()
	y0, y1 := markerStripBounds(lin)
	rects := make([]mapgeom.Rect, 0, len(lin.Details))
	for _, d := range lin.Details {
		rects = append(rects, mapgeom.Rect{X0: d.X0, Y0: y0, X1: d.X1, Y1: y1})
	}
	return rects
}

// DragEnd completes fyne.Draggable and ends the in-flight gesture: the
// next drag captures a fresh mode, and a gesture cancelled mid-drag by a
// record/mode change stops being suppressed (dragSuppressed). Drivers
// (glfw and the test driver) route drag events only to objects
// implementing the whole interface, so without this method the linear pan
// above would never fire.
func (m *MapWidget) DragEnd() {
	m.gesture = nil
	m.dragSuppressed = false
}
