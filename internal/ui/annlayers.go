package ui

// «Слои аннотаций» (spec §6): the settings-area toggles for groups of the
// already-imported annotation metadata. The groups are grounded in existing
// record fields only — one group per imported feature type, a single
// «без типа» group when the source carries no type, and the «Сайты (из
// файла)» group collecting the explicit already-annotated site types
// (dnadata.IsSiteType) — and each toggle hides/shows its group at the same
// time on the ring map, the linear map and the details panel: painted
// bands, labels, site marks, pointer hit targets and tooltips filter in
// lockstep.
//
// Under every toggle sits one colour square: a rounded colour chip, the
// group's display colour, with a hit target slightly larger than its
// visible fill. It opens the preset palette as a canvas overlay anchored at
// the square (never clipped by the capped pane); picking a colour repaints
// every view of the group at once — ring, linear overview, details bands
// and the imported site marks included. Taps outside the popup dismiss it. The colours are presentation state of the
// current record only (see layercolors.go and Controller.SetAnnGroupColor):
// the record and Feature.Color are never mutated, nothing is persisted, and
// a record replacement resets the colours to the deterministic defaults
// exactly like the visibility does. Tapping the square never toggles the
// visibility of the group.
//
// Next to the colour square sits one compact «Элементы» button per group:
// it opens the per-item visibility list of the group's annotation entries
// as the same kind of canvas overlay, each item an independent toggle keyed
// by the stable feature ID. The list works while the group itself is
// hidden, and the group checkbox above stays the bulk control: checked iff
// at least one item is visible, toggling it on or off shows or hides every
// item of the group. Hiding or showing individual items never resurrects or
// silences other groups (see Controller.AnnGroupEntries and
// Controller.SetAnnFeatureVisible).
//
// The layer state never mutates the record or the selection. A selection
// whose group is hidden keeps its ID and the details-panel header reports
// it as «выбор сохранён, но скрыт»; re-enabling the group restores the
// highlight. Sequence search, the coordinate jump, the «О записи» counts
// and the annotation search stay about the underlying record and are not
// affected by hidden layers.
//
// Deliberately deferred (spec §6 пп. 8–9, §9): computed site detection,
// the enzyme catalog, protein tracks and any other annotation the viewer
// derives itself — this slice shows, hides and colours imported metadata
// only, and the site layer is the explicit already-annotated site types of
// the file, never a computation.

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// annFlowGap is the horizontal space between two cells on the same row.
const annFlowGap = 4.0

// layerCellGap is the vertical space between the toggle and the colour
// square inside one group cell.
const layerCellGap = 1.0

// layerEntryButtonGap is the horizontal space between the group's colour
// square and its «Элементы» button on the cell's second row.
const layerEntryButtonGap = 4.0

// layerSquareSide is the size of the group's colour square widget: the hit
// target of the tap that opens the colour popup. Its visible rounded fill
// covers the whole widget — the same bounds as the adjacent «Элементы»
// button's frame (see layerColorSwatch.fullBounds) — and the size is small
// enough that a toggle with its square — plus a few pixels of slack — stays
// shorter than the capped «Слои» list viewport: at 800×600 the first row of
// squares stays reachable without scrolling.
const layerSquareSide = 30.0

// layerSwatchInset is the padding between the visible rounded colour fill
// and the edge of a palette swatch hit target in the popup on each side —
// the group's square under its toggle keeps no inset, so its fill covers
// the whole widget like the adjacent «Элементы» frame — and
// layerSwatchRadius rounds the corners of every fill so the colour reads
// as a chip, not as a tiny icon in an oversized invisible button.
const (
	layerSwatchInset  = 3.0
	layerSwatchRadius = 6.0
)

// annFlowLayout arranges the «Слои» cells (toggle + colour square) left to
// right at their natural widths and wraps a cell to a new line when it does
// not fit the remaining width of the row. Unlike a VBox (one cell per line)
// or a GridWrap (equal cells) no cell is resized, reordered or stretched —
// the controller group order is kept verbatim and the wrap only depends on
// the current width, so a window resize in either direction reflows the
// rows without rebuilding the cells.
//
// The wrapped height depends on the width, which fyne.Layout.MinSize does
// not receive, and the settings scroll measures its scroll range from the
// content size it hands down: Layout therefore records the wrapped height
// and re-asserts it against the container it arranges, so the box is
// always exactly as tall as its current wrap. Without this the bottom
// rows of a list wrapped narrower than the pane would be clipped and
// unreachable after a resize, and a list wrapped wider would keep stale
// scroll room for rows that are not there.
type annFlowLayout struct {
	// box is the container the cells live in; Layout re-asserts its
	// height after every wrap.
	box *fyne.Container
	// wrapH is the height of the wrap of the last layout; MinSize
	// reports it as the content height.
	wrapH float32
}

// newAnnFlowBox builds the cell container of the «Слои» pane: a plain
// fyne.Container — the object-tree walks (focus included) only descend
// into that concrete type — arranged by an annFlowLayout. sync fills it.
func newAnnFlowBox() *fyne.Container {
	l := &annFlowLayout{}
	box := container.New(l)
	l.box = box
	return box
}

// Layout places the cells in controller order and re-asserts the box
// height. The re-assertion re-enters Container.Resize, which converges:
// the second pass wraps at the same width and finds the height equal.
func (l *annFlowLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	x, y, rowH := float32(0), float32(0), float32(0)
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		s := o.MinSize()
		// A cell wider than the whole box (a pathological label) takes
		// the full width and its text is clipped at the pane edge instead
		// of stretching the box sideways into a horizontal overflow.
		w := s.Width
		if w > size.Width {
			w = size.Width
		}
		if x > 0 && x+w > size.Width {
			y += rowH
			x, rowH = 0, 0
		}
		o.Move(fyne.NewPos(x, y))
		o.Resize(fyne.NewSize(w, s.Height))
		x += w + annFlowGap
		if s.Height > rowH {
			rowH = s.Height
		}
	}
	l.wrapH = y + rowH
	if l.wrapH != size.Height && l.box != nil {
		l.box.Resize(fyne.NewSize(size.Width, l.wrapH))
	}
}

// MinSize keeps the width at zero on purpose: one pathological label must
// not widen the settings area (and with it the window minimum) so that
// normal windows would need a horizontal scroll — a cell wider than the
// pane is clipped at the pane edge instead. The height is the wrapped
// height of the last layout, which is what the scroll clamps its range to.
func (l *annFlowLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, l.wrapH)
}

// layerCellLayout stacks one group's toggle over its colour square and its
// «Элементы» button: the check keeps its natural size at the top of the
// cell, the square sits directly under it at the cell's left edge at
// layerSquareSide, and the entries button sits directly to the right of the
// square on the same row; the cell is as wide as the wider of the check and
// that square-plus-button row. The flow arranges cells, never the check
// alone, so the square and the button always belong to the toggle above
// them.
type layerCellLayout struct{}

// Layout places the check at the top of the cell (its text clipped at the
// cell width for a pathological label), the square directly below it and
// the entries button to the right of the square on the same row.
func (layerCellLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	check, square, button := objects[0], objects[1], objects[2]
	cs := check.MinSize()
	w := cs.Width
	if w > size.Width {
		w = size.Width
	}
	check.Move(fyne.Position{})
	check.Resize(fyne.NewSize(w, cs.Height))
	y := cs.Height + layerCellGap
	square.Move(fyne.NewPos(0, y))
	square.Resize(fyne.NewSize(layerSquareSide, layerSquareSide))
	bs := button.MinSize()
	button.Move(fyne.NewPos(layerSquareSide+layerEntryButtonGap, y))
	button.Resize(bs)
}

// MinSize is the wider of the check and the square-plus-button row, and the
// combined height of the check and the taller of the square and the button.
func (layerCellLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	cw, ch := objects[0].MinSize().Width, objects[0].MinSize().Height
	bs := objects[2].MinSize()
	rowW := layerSquareSide + layerEntryButtonGap + bs.Width
	w := cw
	if rowW > w {
		w = rowW
	}
	rowH := float32(layerSquareSide)
	if bs.Height > rowH {
		rowH = bs.Height
	}
	return fyne.NewSize(w, ch+layerCellGap+rowH)
}

// annPaletteCols is the number of swatch columns of the colour popup, and
// annPaletteGridCell the fixed cell size of the preset grid: every swatch
// is the same rounded colour chip widget as the group squares, laid out at
// a fixed comfortable cell even with the current colour added in front of
// the presets.
const (
	annPaletteCols     = 6
	annPaletteGridCell = 28.0
)

// annPaletteGridLayout packs the swatch buttons into a fixed-cell grid of
// annPaletteCols columns, so the popup keeps one predictable compact size
// no matter how many entries it offers.
type annPaletteGridLayout struct{ cols int }

func (l annPaletteGridLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for i, o := range objects {
		r, c := i/l.cols, i%l.cols
		o.Move(fyne.NewPos(float32(c)*annPaletteGridCell, float32(r)*annPaletteGridCell))
		o.Resize(fyne.NewSize(annPaletteGridCell, annPaletteGridCell))
	}
}

func (l annPaletteGridLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	n := len(objects)
	if n == 0 {
		return fyne.Size{}
	}
	cols := min(n, l.cols)
	rows := (n + l.cols - 1) / l.cols
	return fyne.NewSize(float32(cols)*annPaletteGridCell, float32(rows)*annPaletteGridCell)
}

// layerColorSwatch is one colour chip of the «Слои» section — the group's
// square under its toggle and the swatches of the open popup. The visible
// surface is a rounded rectangle filled with the display colour, drawn in
// the hit target — covering its whole bounds for the group's square so the
// shape matches the adjacent «Элементы» button, inset by layerSwatchInset
// for the popup swatches — instead of a tiny icon in an oversized invisible
// button. It embeds widget.Button so taps, keyboard activation and the
// pointer cursor keep behaving like a button.
type layerColorSwatch struct {
	widget.Button
	// hit is the size of the hit target; the popup swatches inset their
	// visible fill by layerSwatchInset on each side inside it.
	hit float32
	// fullBounds makes the visible fill cover the whole hit target —
	// only the group's square under its toggle sets it, so its shape
	// matches the adjacent «Элементы» frame; the popup palette swatches
	// keep the layerSwatchInset (see layerColorSwatchRenderer.Layout).
	fullBounds bool
	fill       color.RGBA
	groupLabel string
	// lang is the language the accessibility text is composed in; a
	// language switch updates it in place (see relabelGroups).
	lang Language
	// focused drives the focus stroke; Button tracks its own flag for its
	// own renderer, which this swatch replaces.
	focused bool
}

// CreateRenderer paints the rounded colour fill and a focus stroke.
func (s *layerColorSwatch) CreateRenderer() fyne.WidgetRenderer {
	s.ExtendBaseWidget(s)
	fill := canvas.NewRectangle(s.fill)
	fill.CornerRadius = layerSwatchRadius
	focus := canvas.NewRectangle(color.Transparent)
	focus.StrokeWidth = 1
	return &layerColorSwatchRenderer{objects: []fyne.CanvasObject{fill, focus}, swatch: s, fill: fill, focus: focus}
}

// MinSize returns the size of the hit target.
func (s *layerColorSwatch) MinSize() fyne.Size {
	s.ExtendBaseWidget(s)
	return s.BaseWidget.MinSize()
}

// setFill repaints the chip when the display colour changed.
func (s *layerColorSwatch) setFill(col color.RGBA) {
	if s.fill == col {
		return
	}
	s.fill = col
	s.Refresh()
}

// FocusGained shows the focus stroke of the chip while it keeps focus.
func (s *layerColorSwatch) FocusGained() {
	s.focused = true
	s.Refresh()
}

// FocusLost clears the focus stroke of the chip.
func (s *layerColorSwatch) FocusLost() {
	s.focused = false
	s.Refresh()
}

// AccessibilityLabel names the chip for screen readers: the group and its
// display colour, in the swatch's language (lang).
func (s *layerColorSwatch) AccessibilityLabel() string {
	return fmt.Sprintf(s.lang.Text(TextPaletteAccessibility), s.groupLabel, formatLayerColor(s.fill))
}

// AccessibilityRole reports a button, like every other activatable chip.
func (s *layerColorSwatch) AccessibilityRole() fyne.AccessibleRole {
	return fyne.AccessibleRoleButton
}

// layerColorSwatchRenderer implements fyne.WidgetRenderer for the chip:
// the widget package keeps its BaseRenderer internal, so a renderer
// outside the package spells the interface out.
type layerColorSwatchRenderer struct {
	objects []fyne.CanvasObject
	swatch  *layerColorSwatch
	fill    *canvas.Rectangle
	focus   *canvas.Rectangle
}

func (r *layerColorSwatchRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *layerColorSwatchRenderer) Destroy() {}

// Layout covers the whole hit target with the focus stroke and places the
// rounded fill: the group's square (fullBounds) fills the whole target so
// its shape matches the adjacent «Элементы» frame, while the popup palette
// swatches inset the fill by layerSwatchInset on each side.
func (r *layerColorSwatchRenderer) Layout(size fyne.Size) {
	if r.swatch.fullBounds {
		r.fill.Move(fyne.Position{})
		r.fill.Resize(size)
	} else {
		r.fill.Move(fyne.NewPos(layerSwatchInset, layerSwatchInset))
		r.fill.Resize(fyne.NewSize(size.Width-2*layerSwatchInset, size.Height-2*layerSwatchInset))
	}
	r.focus.Move(fyne.Position{})
	r.focus.Resize(size)
}

func (r *layerColorSwatchRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.swatch.hit, r.swatch.hit)
}

func (r *layerColorSwatchRenderer) Refresh() {
	th := r.swatch.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	r.fill.FillColor = r.swatch.fill
	if r.swatch.focused {
		r.focus.StrokeColor = th.Color(theme.ColorNameFocus, v)
	} else {
		r.focus.StrokeColor = color.Transparent
	}
	r.fill.Refresh()
	r.focus.Refresh()
}

// layerEntriesChip is the compact «Элементы» control of one group: a
// fixed-size framed chip carrying a three-line list glyph, on the cell's
// second row next to the group's colour square. Tapping it opens the
// per-item visibility list; it never toggles the group visibility itself.
// Like layerColorSwatch it keeps its natural size at layerSquareSide so the
// capped list viewport never overflows, and it is keyboard- and
// screen-reader accessible like the square.
type layerEntriesChip struct {
	widget.Button
	// hit is the size of the hit target, which is also the visible frame.
	hit float32
	// groupLabel names the group for the accessibility text.
	groupLabel string
	// lang is the language the accessibility text is composed in; a
	// language switch updates it in place (see relabelGroups).
	lang Language
	// focused drives the focus stroke; Button tracks its own flag for its
	// own renderer, which this chip replaces.
	focused bool
}

// CreateRenderer paints the rounded frame, the three-line list glyph and a
// focus stroke. The frame and glyph start in the current theme foreground:
// the first paint may happen before any Refresh propagates.
func (s *layerEntriesChip) CreateRenderer() fyne.WidgetRenderer {
	s.ExtendBaseWidget(s)
	th := s.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	fg := th.Color(theme.ColorNameForeground, v)
	frame := canvas.NewRectangle(color.Transparent)
	frame.CornerRadius = layerSwatchRadius
	frame.StrokeWidth = 1
	frame.StrokeColor = fg
	lines := make([]*canvas.Rectangle, 3)
	objects := []fyne.CanvasObject{frame}
	for i := range lines {
		lines[i] = canvas.NewRectangle(fg)
		objects = append(objects, lines[i])
	}
	focus := canvas.NewRectangle(color.Transparent)
	focus.StrokeWidth = 1
	objects = append(objects, focus)
	return &layerEntriesChipRenderer{objects: objects, chip: s, frame: frame, lines: lines, focus: focus}
}

// MinSize returns the size of the hit target.
func (s *layerEntriesChip) MinSize() fyne.Size {
	s.ExtendBaseWidget(s)
	return s.BaseWidget.MinSize()
}

// FocusGained shows the focus stroke of the chip while it keeps focus.
func (s *layerEntriesChip) FocusGained() {
	s.focused = true
	s.Refresh()
}

// FocusLost clears the focus stroke of the chip.
func (s *layerEntriesChip) FocusLost() {
	s.focused = false
	s.Refresh()
}

// AccessibilityLabel names the chip for screen readers: the group whose
// item list it opens, in the chip's language (lang).
func (s *layerEntriesChip) AccessibilityLabel() string {
	return fmt.Sprintf(s.lang.Text(TextAnnEntriesAccessibility), s.groupLabel)
}

// AccessibilityRole reports a button, like every other activatable chip.
func (s *layerEntriesChip) AccessibilityRole() fyne.AccessibleRole {
	return fyne.AccessibleRoleButton
}

// layerEntriesChipRenderer implements fyne.WidgetRenderer for the chip:
// the widget package keeps its BaseRenderer internal, so a renderer
// outside the package spells the interface out.
type layerEntriesChipRenderer struct {
	objects []fyne.CanvasObject
	chip    *layerEntriesChip
	frame   *canvas.Rectangle
	lines   []*canvas.Rectangle
	focus   *canvas.Rectangle
}

func (r *layerEntriesChipRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *layerEntriesChipRenderer) Destroy() {}

// Layout covers the whole chip with the rounded frame and the focus stroke
// and centres the three glyph lines inside it.
func (r *layerEntriesChipRenderer) Layout(size fyne.Size) {
	r.frame.Move(fyne.Position{})
	r.frame.Resize(size)
	// The glyph: three horizontal lines centred in the chip, inset a
	// quarter of the chip width from each side.
	inset := size.Width * 0.25
	const lineH, gap = float32(2), float32(3)
	glyphH := 3*lineH + 2*gap
	y := (size.Height - glyphH) / 2
	for i, l := range r.lines {
		l.Move(fyne.NewPos(inset, y+float32(i)*(lineH+gap)))
		l.Resize(fyne.NewSize(size.Width-2*inset, lineH))
	}
	r.focus.Move(fyne.Position{})
	r.focus.Resize(size)
}

func (r *layerEntriesChipRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.chip.hit, r.chip.hit)
}

func (r *layerEntriesChipRenderer) Refresh() {
	th := r.chip.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	fg := th.Color(theme.ColorNameForeground, v)
	r.frame.StrokeColor = fg
	for _, l := range r.lines {
		l.FillColor = fg
		l.Refresh()
	}
	if r.chip.focused {
		r.focus.StrokeColor = th.Color(theme.ColorNameFocus, v)
	} else {
		r.focus.StrokeColor = color.Transparent
	}
	r.frame.Refresh()
	r.focus.Refresh()
}

// annPopupSurface wraps a popup card's content and consumes taps that land
// on the popup itself: a tap on the popup background never falls through to
// the toggles or the map underneath, which keeps the dismissal predictable.
// The colour palette and the «Элементы» entries list share it. It is a
// widget and not a bare fyne.Container on purpose: the object-tree walks
// the driver uses for hit testing and for AbsolutePositionForObject
// descend only into the concrete types *fyne.Container and fyne.Widget, so
// a wrapper struct embedding a container would hide the whole popup from
// the mouse.
type annPopupSurface struct {
	widget.BaseWidget
	content fyne.CanvasObject
}

// CreateRenderer renders the popup content as the single child.
func (s *annPopupSurface) CreateRenderer() fyne.WidgetRenderer {
	s.ExtendBaseWidget(s)
	return &annPopupSurfaceRenderer{objects: []fyne.CanvasObject{s.content}, content: s.content}
}

// Tapped consumes the tap; the popup is dismissed only by an explicit
// action (picking a swatch or an entry toggle, tapping outside the popup,
// tapping the same trigger again, switching record or group).
func (*annPopupSurface) Tapped(*fyne.PointEvent) {}

type annPopupSurfaceRenderer struct {
	objects []fyne.CanvasObject
	content fyne.CanvasObject
}

func (r *annPopupSurfaceRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *annPopupSurfaceRenderer) Destroy() {}

func (r *annPopupSurfaceRenderer) Layout(size fyne.Size) {
	r.content.Resize(size)
}

func (r *annPopupSurfaceRenderer) MinSize() fyne.Size {
	return r.content.MinSize()
}

func (r *annPopupSurfaceRenderer) Refresh() {}

// annPopupOverlay is the canvas overlay carrying a popup card — the colour
// palette or the «Элементы» entries list: it floats above the whole canvas
// instead of living inside the «Слои» pane, so the capped pane can never
// clip it and its controls stay reachable by mouse even at 800×600. Taps on
// the overlay background — everywhere outside the popup card — dismiss it;
// taps on the card are consumed by the surface. Like the surface it is a
// widget: the hit-test walks only descend into *fyne.Container and
// fyne.Widget, and an overlay reached through no such walk would be
// invisible to the mouse.
type annPopupOverlay struct {
	widget.BaseWidget
	surface   *annPopupSurface
	onDismiss func()
	// pos is the popup's desired top-left in overlay coordinates, set when
	// the popup opens; the renderer clamps it inside the current canvas.
	pos fyne.Position
}

// CreateRenderer renders the popup surface as the single child.
func (o *annPopupOverlay) CreateRenderer() fyne.WidgetRenderer {
	o.ExtendBaseWidget(o)
	return &annPopupOverlayRenderer{objects: []fyne.CanvasObject{o.surface}, overlay: o}
}

// Tapped dismisses the popup: it catches the taps that land on the overlay
// background, i.e. everywhere outside the popup card.
func (o *annPopupOverlay) Tapped(*fyne.PointEvent) {
	if o.onDismiss != nil {
		o.onDismiss()
	}
}

type annPopupOverlayRenderer struct {
	objects []fyne.CanvasObject
	overlay *annPopupOverlay
}

func (r *annPopupOverlayRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *annPopupOverlayRenderer) Destroy() {}

// Layout keeps the popup card inside the canvas: the desired position is
// clamped so the popup always fits the current canvas size.
func (r *annPopupOverlayRenderer) Layout(size fyne.Size) {
	s := r.overlay.surface
	ps := s.MinSize()
	s.Resize(ps)
	x, y := r.overlay.pos.X, r.overlay.pos.Y
	if x+ps.Width > size.Width {
		x = size.Width - ps.Width
	}
	if x < 0 {
		x = 0
	}
	if y+ps.Height > size.Height {
		y = size.Height - ps.Height
	}
	if y < 0 {
		y = 0
	}
	s.Move(fyne.NewPos(x, y))
}

func (r *annPopupOverlayRenderer) MinSize() fyne.Size {
	return r.overlay.surface.MinSize()
}

func (r *annPopupOverlayRenderer) Refresh() {}

// annPaletteEntry is one swatch of the open popup: the colour it applies
// and the chip that applies it.
type annPaletteEntry struct {
	col color.RGBA
	btn *layerColorSwatch
}

// annLayersUI drives the «Слои аннотаций» section: a header naming the
// source of the imported annotations — or reporting their absence — one
// toggle per group with its colour square underneath, and the compact
// colour popup. It is a pure view of the controller state: tapping a check
// or a popup swatch only writes the controller (SetAnnGroupVisible,
// SetAnnGroupColor), and the controller notification drives sync, so the
// maps, the details panel and the toggles can never disagree.
type annLayersUI struct {
	ctrl *Controller
	// header names the source of the imported annotations or reports
	// that the record carries none.
	header *widget.Label
	// box holds one cell per group (toggle + colour square), in AnnGroups
	// order, flowed left to right at natural widths (see annFlowLayout);
	// rows are only rebuilt when the group metadata of the record changed.
	box *fyne.Container
	// checks, squares and entryChips are per-group widgets keyed by group
	// key; squareColors remembers the colour each square was last painted
	// with, so sync only repaints the squares whose colour changed.
	checks       map[string]*widget.Check
	squares      map[string]*layerColorSwatch
	entryChips   map[string]*layerEntriesChip
	cells        map[string]*fyne.Container
	squareColors map[string]color.RGBA
	// listScroll wraps the cells: a long group list scrolls inside the
	// «Слои» pane instead of growing the settings area, while the header
	// above it stays pinned.
	listScroll *container.Scroll
	// built is the group metadata the current rows were built from.
	built []AnnGroup
	// builtRec is the record the built rows and the open entries popup's
	// entries belong to. A different pointer on a later sync is a record
	// replacement (a new generation of the layer state) even when the
	// group shape is identical, and closes the stale popup (see sync).
	builtRec *dnadata.Record
	root     *fyne.Container
	// The colour popup: one popup for the whole pane, reused for every
	// group. It lives in a canvas overlay so the capped «Слои» pane can
	// never clip it; paletteOpen tracks whether the overlay is on the
	// canvas, paletteKey is the group the popup currently colours (empty
	// when closed) and palette are its swatches in display order.
	paletteOpen    bool
	paletteOverlay *annPopupOverlay
	paletteSurface *annPopupSurface
	paletteTitle   *widget.Label
	paletteNow     *widget.Label
	paletteGrid    *fyne.Container
	paletteKey     string
	palette        []annPaletteEntry
	// The «Элементы» popup: the per-item visibility list, one popup for the
	// whole pane like the colour one, in its own canvas overlay. entriesOpen
	// tracks whether the overlay is on the canvas, entriesKey is the group
	// the popup lists (empty when closed), entriesChecks the per-entry
	// toggles keyed by the stable feature ID and entriesScroll the bounded
	// scroll viewport holding them.
	entriesOpen    bool
	entriesOverlay *annPopupOverlay
	entriesSurface *annPopupSurface
	entriesTitle   *widget.Label
	entriesList    *fyne.Container
	entriesScroll  *container.Scroll
	entriesKey     string
	entriesChecks  map[string]*widget.Check
}

// newAnnLayersUI builds the section for the controller and syncs it to
// the current record.
func newAnnLayersUI(ctrl *Controller) *annLayersUI {
	l := &annLayersUI{
		ctrl:          ctrl,
		checks:        map[string]*widget.Check{},
		squares:       map[string]*layerColorSwatch{},
		entryChips:    map[string]*layerEntriesChip{},
		cells:         map[string]*fyne.Container{},
		squareColors:  map[string]color.RGBA{},
		entriesChecks: map[string]*widget.Check{},
	}
	l.header = widget.NewLabel("")
	l.header.Wrapping = fyne.TextWrapWord
	l.box = newAnnFlowBox()
	l.listScroll = container.NewVScroll(l.box)
	l.buildPalette()
	l.buildEntries()
	l.root = container.NewBorder(l.header, nil, nil, nil, l.listScroll)
	l.sync()
	return l
}

// buildPalette builds the popup widgets once; openPalette fills their
// content per group.
func (l *annLayersUI) buildPalette() {
	l.paletteTitle = widget.NewLabel("")
	l.paletteNow = widget.NewLabel("")
	l.paletteGrid = container.New(annPaletteGridLayout{cols: annPaletteCols})
	content := container.NewVBox(l.paletteTitle, l.paletteNow, l.paletteGrid)
	l.paletteSurface = &annPopupSurface{content: widget.NewCard("", "", content)}
	l.paletteOverlay = &annPopupOverlay{surface: l.paletteSurface}
	l.paletteOverlay.onDismiss = l.closePalette
	// Extend both widgets up front: BaseWidget.Resize and Move only lay
	// the widget out once super() is set, and openPalette positions the
	// popup before the first render would have called CreateRenderer.
	l.paletteSurface.ExtendBaseWidget(l.paletteSurface)
	l.paletteOverlay.ExtendBaseWidget(l.paletteOverlay)
}

// buildEntries builds the «Элементы» popup widgets once; openEntries fills
// their content per group. The list scrolls inside a bounded viewport so a
// long group list keeps the popup inside the canvas at 800×600.
func (l *annLayersUI) buildEntries() {
	l.entriesTitle = widget.NewLabel("")
	l.entriesTitle.Wrapping = fyne.TextWrapWord
	l.entriesList = container.NewVBox()
	l.entriesScroll = container.NewVScroll(l.entriesList)
	content := container.NewVBox(l.entriesTitle, l.entriesScroll)
	l.entriesSurface = &annPopupSurface{content: widget.NewCard("", "", content)}
	l.entriesOverlay = &annPopupOverlay{surface: l.entriesSurface}
	l.entriesOverlay.onDismiss = l.closeEntries
	l.entriesSurface.ExtendBaseWidget(l.entriesSurface)
	l.entriesOverlay.ExtendBaseWidget(l.entriesOverlay)
}

// Object returns the section content for the «Слои» settings tab.
func (l *annLayersUI) Object() fyne.CanvasObject { return l.root }

// Check returns the group toggle with the given key, or nil when the
// record has no such group. Tests and the smoke check drive the toggles
// through it.
func (l *annLayersUI) Check(key string) *widget.Check { return l.checks[key] }

// ColorButton returns the colour square under the group toggle with the
// given key, or nil when the record has no such group. Tapping it opens
// the colour popup; it never toggles the group visibility.
func (l *annLayersUI) ColorButton(key string) *layerColorSwatch { return l.squares[key] }

// Cell returns the flow cell of the group with the given key — the toggle
// with its colour square underneath — or nil when the record has no such
// group. The cell is the unit the flow arranges.
func (l *annLayersUI) Cell(key string) fyne.CanvasObject { return l.cells[key] }

// HeaderText returns the section header text.
func (l *annLayersUI) HeaderText() string { return l.header.Text }

// PaletteVisible reports whether the colour popup is open.
func (l *annLayersUI) PaletteVisible() bool { return l.paletteOpen }

// PaletteKey returns the group key the colour popup currently colours, or
// the empty string when it is closed.
func (l *annLayersUI) PaletteKey() string { return l.paletteKey }

// PaletteButtonByColor returns the swatch button of the open popup that
// applies the given colour, or nil when the popup is closed or does not
// offer that colour. Tests and the smoke check drive the popup through it.
func (l *annLayersUI) PaletteButtonByColor(col color.RGBA) *layerColorSwatch {
	if !l.PaletteVisible() {
		return nil
	}
	for _, e := range l.palette {
		if e.col == col {
			return e.btn
		}
	}
	return nil
}

// PaletteNowText returns the popup's current-colour label text.
func (l *annLayersUI) PaletteNowText() string { return l.paletteNow.Text }

// EntryButton returns the «Элементы» chip of the group with the given
// key, or nil when the record has no such group. Tapping it opens the
// per-item visibility list; it never toggles the group visibility.
func (l *annLayersUI) EntryButton(key string) *layerEntriesChip { return l.entryChips[key] }

// EntriesVisible reports whether the «Элементы» popup is open.
func (l *annLayersUI) EntriesVisible() bool { return l.entriesOpen }

// EntriesKey returns the group key the «Элементы» popup currently lists, or
// the empty string when it is closed.
func (l *annLayersUI) EntriesKey() string { return l.entriesKey }

// EntryCheck returns the per-item toggle of the open «Элементы» popup for
// the feature with the given ID, or nil when the popup is closed or does
// not list that feature. Tests and the smoke check drive the list through
// it.
func (l *annLayersUI) EntryCheck(id string) *widget.Check {
	if !l.entriesOpen {
		return nil
	}
	return l.entriesChecks[id]
}

// sync rebuilds the section from the controller state: the header names
// the record's source, the checks mirror the group visibility and the
// colour squares mirror the group display colours. Assigning Checked or
// the icon directly never fires the controllers, so syncing cannot feed
// them back into themselves.
func (l *annLayersUI) sync() {
	groups := l.ctrl.AnnGroups()
	lang := l.ctrl.Language()
	source := sourceLabel(lang, l.ctrl.RecordInfo().Format)
	// A record replacement is a new generation of the layer state even
	// when the group shape and labels are identical: the open «Элементы»
	// popup holds the old record's feature IDs in its rows, and keeping it
	// open would toggle those stale IDs against the new record — an ID the
	// new record reuses would hide the wrong feature. Closing the popup
	// forces a fresh fillEntries on reopen instead. A same-pointer reset
	// keeps the popup: its IDs and labels are still the record's own, and
	// the refreshEntries below mirrors the reset visibility.
	if l.builtRec != nil && l.builtRec != l.ctrl.Record() {
		l.closeEntries()
	}
	l.builtRec = l.ctrl.Record()
	if len(groups) == 0 {
		// Absence of imported annotations: report it explicitly instead
		// of showing toggles for data that does not exist, so the no-data
		// header is never confused with a hidden layer.
		l.header.SetText(fmt.Sprintf(lang.Text(TextLayersNoData), source))
		l.closePalette()
		l.closeEntries()
		if len(l.built) > 0 {
			l.built = nil
			l.checks = map[string]*widget.Check{}
			l.squares = map[string]*layerColorSwatch{}
			l.entryChips = map[string]*layerEntriesChip{}
			l.cells = map[string]*fyne.Container{}
			l.squareColors = map[string]color.RGBA{}
			l.entriesChecks = map[string]*widget.Check{}
			l.box.Objects = nil
			l.box.Refresh()
		}
		return
	}
	l.header.SetText(fmt.Sprintf(lang.Text(TextLayersHeader), source))
	switch {
	case sameAnnGroups(l.built, groups):
		// Nothing changed: keep every control.
	case sameAnnGroupShape(l.built, groups):
		// Only the labels changed — a language switch: relabel the
		// existing toggles and squares in place instead of recreating the
		// controls, so the checked state, the square colours and the list
		// scroll survive the switch.
		l.relabelGroups(groups)
	default:
		l.built = groups
		l.checks = make(map[string]*widget.Check, len(groups))
		l.squares = make(map[string]*layerColorSwatch, len(groups))
		l.entryChips = make(map[string]*layerEntriesChip, len(groups))
		l.cells = make(map[string]*fyne.Container, len(groups))
		l.squareColors = make(map[string]color.RGBA, len(groups))
		l.entriesChecks = map[string]*widget.Check{}
		rows := make([]fyne.CanvasObject, 0, len(groups))
		for _, g := range groups {
			g := g
			check := widget.NewCheck(fmt.Sprintf("%s (%d)", g.Label, g.Count), nil)
			check.OnChanged = func(on bool) { l.ctrl.SetAnnGroupVisible(g.Key, on) }
			square := l.newSquare(g.Key)
			chip := l.newEntriesChip(g.Key)
			cell := container.New(layerCellLayout{}, check, square, chip)
			l.checks[g.Key] = check
			l.squares[g.Key] = square
			l.entryChips[g.Key] = chip
			l.cells[g.Key] = cell
			rows = append(rows, cell)
		}
		l.box.Objects = rows
		l.box.Refresh()
		// The popups belonged to the old record's groups: close them
		// instead of recolouring or listing a group that no longer exists.
		l.closePalette()
		l.closeEntries()
	}
	for _, g := range groups {
		check := l.checks[g.Key]
		want := l.ctrl.AnnGroupVisible(g.Key)
		if check.Checked != want {
			check.Checked = want
			check.Refresh()
		}
		l.updateSquare(g.Key)
	}
	if l.PaletteVisible() {
		// A programmatic recolour (or a record replacement that kept the
		// groups, or a language switch) can change the colour or the
		// wording while the popup is open: rebuild its content so the
		// title and the current-colour indication stay truthful.
		l.fillPalette(l.paletteKey)
	}
	if l.entriesOpen {
		// The per-item toggles mirror the controller's hidden IDs: an
		// item hidden elsewhere (bulk toggle, programmatic call) or shown
		// again must update in place while the list is open, and the group
		// checkbox above it follows the derived group visibility.
		l.refreshEntries()
	}
}

// relabelGroups updates the captions of the existing rows for a group set
// that differs from the built one only in labels — a language switch:
// the special-group captions («без типа», «Сайты (из файла)») and the
// swatch accessibility text change, while the toggles, their checked
// state and the square colours are kept as they are.
func (l *annLayersUI) relabelGroups(groups []AnnGroup) {
	l.built = groups
	lang := l.ctrl.Language()
	for _, g := range groups {
		if check, ok := l.checks[g.Key]; ok {
			check.SetText(fmt.Sprintf("%s (%d)", g.Label, g.Count))
		}
		if swatch, ok := l.squares[g.Key]; ok {
			swatch.groupLabel = g.Label
			swatch.lang = lang
			swatch.Refresh()
		}
		if chip, ok := l.entryChips[g.Key]; ok {
			chip.groupLabel = g.Label
			chip.lang = lang
			chip.Refresh()
		}
	}
	if l.entriesOpen {
		// The popup title names the group in the interface language.
		l.entriesTitle.SetText(fmt.Sprintf(lang.Text(TextAnnEntriesTitle), l.groupLabelOf(l.entriesKey)))
	}
}

// newSquare builds the colour square of one group: a rounded colour chip
// carrying the group's display colour, keyboard- and screen-reader
// accessible (the chip label carries the group and the colour). Its fill
// covers the whole widget (fullBounds), matching the adjacent «Элементы»
// button's frame. Tapping it opens the popup for the group — or closes it
// when it is already open for that group; it never touches the visibility.
func (l *annLayersUI) newSquare(key string) *layerColorSwatch {
	swatch := &layerColorSwatch{
		hit:        layerSquareSide,
		fullBounds: true,
		fill:       l.ctrl.AnnGroupColor(key),
		groupLabel: l.groupLabelOf(key),
		lang:       l.ctrl.Language(),
	}
	// Extend before the first render: the cell layout resizes the square
	// before anything renders it, and BaseWidget.Resize skips the layout
	// while super() is unset.
	swatch.ExtendBaseWidget(swatch)
	swatch.OnTapped = func() { l.onSquareTapped(key) }
	l.squares[key] = swatch
	l.updateSquare(key)
	return swatch
}

// updateSquare repaints the group's square when its display colour changed
// since the last paint.
func (l *annLayersUI) updateSquare(key string) {
	col := l.ctrl.AnnGroupColor(key)
	if swatch, ok := l.squares[key]; ok && l.squareColors[key] != col {
		l.squareColors[key] = col
		swatch.setFill(col)
	}
}

// onSquareTapped is the colour square's tap: it opens the popup for the
// group, or dismisses it when it is already open for that group. The
// visibility toggle is deliberately untouched.
func (l *annLayersUI) onSquareTapped(key string) {
	if l.PaletteVisible() && l.paletteKey == key {
		l.closePalette()
		return
	}
	// One popup card at a time: the colour popup replaces the «Элементы»
	// list instead of stacking a second card over it.
	l.closeEntries()
	l.openPalette(key)
}

// openPalette fills the popup for the group, puts its overlay on the
// canvas and anchors it just below the group's colour square, preferring
// above when there is no room below; the overlay renderer clamps the final
// position inside the canvas.
func (l *annLayersUI) openPalette(key string) {
	l.fillPalette(key)
	l.paletteKey = key
	canvas := l.paneCanvas()
	if canvas == nil {
		return
	}
	if !l.paletteOpen {
		canvas.Overlays().Add(l.paletteOverlay)
		l.paletteOpen = true
	}
	btn := l.squares[key]
	// The anchor is the square's position in overlay coordinates: the
	// absolute canvas positions of the square and of the overlay share the
	// same origin, and the overlay renderer clamps the result.
	drv := fyne.CurrentApp().Driver()
	pos := drv.AbsolutePositionForObject(btn).Subtract(drv.AbsolutePositionForObject(l.paletteOverlay))
	if pos.X < 0 || pos.Y < 0 {
		// The square is scrolled out of the pane: anchor at the overlay
		// corner instead of a negative position.
		pos = fyne.Position{}
	}
	// The popup size comes from the content, not from the surface widget:
	// the surface renderer only exists once something renders or lays the
	// surface out, and its MinSize would be empty before that.
	ps := l.paletteSurface.content.MinSize()
	_, safeSize := canvas.InteractiveArea()
	y := pos.Y + btn.Size().Height + 2
	if y+ps.Height > safeSize.Height {
		// No room below inside the canvas: prefer above the square, else
		// the overlay renderer clamps to the canvas edge.
		if pos.Y-ps.Height-2 >= 0 {
			y = pos.Y - ps.Height - 2
		}
	}
	l.paletteOverlay.pos = fyne.NewPos(pos.X, y)
	// The overlay gets the canvas size so hit testing sees it as the full
	// background that dismisses the popup, and the popup is positioned and
	// sized directly: the overlay has no layout manager, this keeps it
	// correct the moment it opens (the test driver never lays overlays out)
	// and the overlay renderer re-applies the same clamped geometry on
	// every real-driver frame.
	l.paletteOverlay.Resize(safeSize)
	l.paletteSurface.Move(l.paletteOverlay.pos)
	l.paletteSurface.Resize(ps)
	l.paletteOverlay.Refresh()
}

// paneCanvas returns the canvas carrying the «Слои» pane, or nil when the
// pane is not shown in a window yet.
func (l *annLayersUI) paneCanvas() fyne.Canvas {
	return fyne.CurrentApp().Driver().CanvasForObject(l.root)
}

// fillPalette (re)builds the popup content for the group: the title names
// the group, the second label shows the current colour, and the grid offers
// the preset palette — with the current colour in front when it is not one
// of the presets, so any colour can always be re-picked.
func (l *annLayersUI) fillPalette(key string) {
	lang := l.ctrl.Language()
	col := l.ctrl.AnnGroupColor(key)
	l.paletteTitle.SetText(fmt.Sprintf(lang.Text(TextPaletteTitle), l.groupLabelOf(key)))
	l.paletteNow.SetText(fmt.Sprintf(lang.Text(TextPaletteCurrent), formatLayerColor(col)))
	colors := layerPresetColors
	if !containsLayerPreset(col) {
		colors = append([]color.RGBA{col}, layerPresetColors...)
	}
	entries := make([]annPaletteEntry, 0, len(colors))
	objects := make([]fyne.CanvasObject, 0, len(colors))
	for _, c := range colors {
		c := c
		swatch := &layerColorSwatch{
			hit:        annPaletteGridCell,
			fill:       c,
			groupLabel: l.groupLabelOf(key),
			lang:       lang,
		}
		// Extend before the first render: the grid resizes the swatch
		// before anything renders it, and BaseWidget.Resize skips the
		// layout while super() is unset.
		swatch.ExtendBaseWidget(swatch)
		swatch.OnTapped = func() {
			l.ctrl.SetAnnGroupColor(key, c)
			l.closePalette()
		}
		entries = append(entries, annPaletteEntry{col: c, btn: swatch})
		objects = append(objects, swatch)
	}
	l.palette = entries
	l.paletteGrid.Objects = objects
	l.paletteGrid.Refresh()
}

// closePalette dismisses the popup without changing any colour: the
// overlay leaves the canvas and the focused object (possibly a swatch of
// the popup) is released first, so the content focus manager regains a
// clean focus chain.
func (l *annLayersUI) closePalette() {
	l.paletteKey = ""
	l.palette = nil
	if l.paletteOpen && l.paletteOverlay != nil {
		l.paletteOpen = false
		if canvas := l.paneCanvas(); canvas != nil {
			if canvas.Focused() != nil {
				canvas.Unfocus()
			}
			canvas.Overlays().Remove(l.paletteOverlay)
		}
	}
}

// newEntriesChip builds the «Элементы» chip of one group: the compact,
// localized per-group control that opens the per-item visibility list. It is
// separate from the bulk checkbox and the colour square and never toggles
// the group visibility itself; like the square it is keyboard- and
// screen-reader accessible (the chip label carries the group).
func (l *annLayersUI) newEntriesChip(key string) *layerEntriesChip {
	chip := &layerEntriesChip{
		hit:        layerSquareSide,
		groupLabel: l.groupLabelOf(key),
		lang:       l.ctrl.Language(),
	}
	// Extend before the first render: the cell layout resizes the chip
	// before anything renders it, and BaseWidget.Resize skips the layout
	// while super() is unset.
	chip.ExtendBaseWidget(chip)
	chip.OnTapped = func() { l.onEntryButtonTapped(key) }
	l.entryChips[key] = chip
	return chip
}

// onEntryButtonTapped is the «Элементы» button's tap: it opens the entries
// list for the group, or dismisses it when it is already open for that
// group. The group visibility is deliberately untouched, and the list works
// while the group itself is hidden.
func (l *annLayersUI) onEntryButtonTapped(key string) {
	if l.entriesOpen && l.entriesKey == key {
		l.closeEntries()
		return
	}
	// One popup card at a time: the entries list replaces the colour
	// popup instead of stacking a second card over it.
	l.closePalette()
	l.openEntries(key)
}

// openEntries fills the «Элементы» popup for the group, puts its overlay on
// the canvas and anchors it just below the group's «Элементы» button,
// preferring above when there is no room below; the overlay renderer
// clamps the final position inside the canvas. The anchoring mirrors
// openPalette.
func (l *annLayersUI) openEntries(key string) {
	l.fillEntries(key)
	l.entriesKey = key
	canvas := l.paneCanvas()
	if canvas == nil {
		return
	}
	if !l.entriesOpen {
		canvas.Overlays().Add(l.entriesOverlay)
		l.entriesOpen = true
	}
	btn := l.entryChips[key]
	drv := fyne.CurrentApp().Driver()
	pos := drv.AbsolutePositionForObject(btn).Subtract(drv.AbsolutePositionForObject(l.entriesOverlay))
	if pos.X < 0 || pos.Y < 0 {
		// The button is scrolled out of the pane: anchor at the overlay
		// corner instead of a negative position.
		pos = fyne.Position{}
	}
	// The popup size comes from the content: fillEntries bounded the list
	// viewport, so the card never stretches past the canvas on its own.
	ps := l.entriesSurface.content.MinSize()
	_, safeSize := canvas.InteractiveArea()
	y := pos.Y + btn.Size().Height + 2
	if y+ps.Height > safeSize.Height {
		if pos.Y-ps.Height-2 >= 0 {
			y = pos.Y - ps.Height - 2
		}
	}
	l.entriesOverlay.pos = fyne.NewPos(pos.X, y)
	l.entriesOverlay.Resize(safeSize)
	l.entriesSurface.Move(l.entriesOverlay.pos)
	l.entriesSurface.Resize(ps)
	l.entriesOverlay.Refresh()
}

// fillEntries (re)builds the popup content for the group: the title names
// the group and the list offers one toggle per entry, keyed by the stable
// feature ID, mirroring the controller's hidden IDs. The rows are rebuilt
// from the record's entries on every fill, so a record replacement that
// kept the group shape cannot leave stale rows behind, and the list
// viewport is bounded so the card stays inside the canvas.
func (l *annLayersUI) fillEntries(key string) {
	lang := l.ctrl.Language()
	l.entriesTitle.SetText(fmt.Sprintf(lang.Text(TextAnnEntriesTitle), l.groupLabelOf(key)))
	entries := l.ctrl.AnnGroupEntries(key)
	rows := make([]fyne.CanvasObject, 0, len(entries))
	checks := make(map[string]*widget.Check, len(entries))
	for _, e := range entries {
		e := e
		check := widget.NewCheck(e.Label, nil)
		check.Checked = l.ctrl.AnnFeatureVisible(e.ID)
		check.OnChanged = func(on bool) { l.ctrl.SetAnnFeatureVisible(e.ID, on) }
		checks[e.ID] = check
		rows = append(rows, check)
	}
	l.entriesChecks = checks
	l.entriesList.Objects = rows
	l.entriesList.Refresh()
	// The scroll's minimum height is what bounds the card: the list
	// scrolls inside the viewport instead of stretching the popup past the
	// canvas.
	listH := l.entriesList.MinSize().Height
	if maxH := l.entriesListCap(); listH > maxH {
		listH = maxH
	}
	l.entriesScroll.SetMinSize(fyne.NewSize(0, listH))
}

// entriesListCap returns the list viewport height the «Элементы» popup may
// use: a fixed comfortable cap, shrunk to the canvas when the pane is shown
// in a shorter window so the card never grows past the canvas.
func (l *annLayersUI) entriesListCap() float32 {
	const capH = 300.0
	if canvas := l.paneCanvas(); canvas != nil {
		_, safeSize := canvas.InteractiveArea()
		// The slack covers the card title, the card frame and the box
		// padding around the list viewport.
		if h := safeSize.Height - 96; h > 0 && h < capH {
			return h
		}
	}
	return capH
}

// refreshEntries mirrors the controller's per-item visibility into the open
// popup's toggles without rebuilding them: an item hidden by the bulk group
// toggle or shown again elsewhere updates in place, and assigning Checked
// directly never fires the entry toggles' own handler.
func (l *annLayersUI) refreshEntries() {
	for id, check := range l.entriesChecks {
		want := l.ctrl.AnnFeatureVisible(id)
		if check.Checked != want {
			check.Checked = want
			check.Refresh()
		}
	}
}

// closeEntries dismisses the entries popup without changing any visibility:
// the overlay leaves the canvas and the focused object (possibly an entry
// toggle) is released first, like closePalette does for the colour popup.
func (l *annLayersUI) closeEntries() {
	l.entriesKey = ""
	l.entriesChecks = map[string]*widget.Check{}
	if l.entriesOpen && l.entriesOverlay != nil {
		l.entriesOpen = false
		if canvas := l.paneCanvas(); canvas != nil {
			if canvas.Focused() != nil {
				canvas.Unfocus()
			}
			canvas.Overlays().Remove(l.entriesOverlay)
		}
	}
}

// groupLabelOf returns the user-readable label of the group key from the
// built rows, falling back to the key itself for an unknown group.
func (l *annLayersUI) groupLabelOf(key string) string {
	for _, g := range l.built {
		if g.Key == key {
			return g.Label
		}
	}
	return key
}

// containsLayerPreset reports whether col is one of the fixed presets.
func containsLayerPreset(col color.RGBA) bool {
	for _, p := range layerPresetColors {
		if p == col {
			return true
		}
	}
	return false
}

// sameAnnGroups reports whether the previously built rows still match
// the given groups exactly: same keys in the same order, same labels and
// same counts. Comparing the full metadata matters because a record
// replacement can keep the type keys while changing the counts, and the
// row labels carry those counts — reusing the rows then would leave
// stale counts on screen. Label-only differences take the relabel path
// (sameAnnGroupShape).
func sameAnnGroups(built, groups []AnnGroup) bool {
	if len(built) != len(groups) {
		return false
	}
	for i := range groups {
		if built[i] != groups[i] {
			return false
		}
	}
	return true
}

// sameAnnGroupShape reports whether the given groups differ from the
// built ones only in labels: same keys in the same order and same counts.
// That is the shape a language switch produces, where only the special
// group captions change and the rows can be relabeled in place.
func sameAnnGroupShape(built, groups []AnnGroup) bool {
	if len(built) != len(groups) {
		return false
	}
	for i := range groups {
		if built[i].Key != groups[i].Key || built[i].Count != groups[i].Count {
			return false
		}
	}
	return true
}
