package ui

// Keyboard navigation of the linear overview and its focus indication.
//
// The map joins Fyne's focus model by implementing fyne.Focusable: Tab
// walks the visible widget tree and reaches the map like any other control,
// and a tap on the map focuses it as well (MapWidget.Tapped), so keyboard
// navigation follows pointer interaction. Key events reach the focused
// object alone — both the glfw and the test driver deliver TypedKey only
// to it — so typing, arrow and Page keys in the search/jump entries, in
// dialogs and in the other controls keep their normal behaviour, and no
// global window key binding is registered.
//
// With the map focused in linear mode:
//
//	Left / Right  pan the window by keyPanFraction of the visible span,
//	             clamped to the record, the span unchanged;
//	«+» / «−»     zoom symmetrically about the window midpoint through the
//	             controller geometry (ZoomAtBP at the midpoint), the same
//	             step as the toolbar zoom buttons; the «+» key is the = key
//	             (the glfw driver reports the physical key, so Shift+= and
//	             the keypad + may arrive as KeyEqual or KeyPlus);
//	Home          fits the whole record.
//
// Every other key is an intentional no-op, and in ring mode all of them
// are: the linear window does not exist there. While focused, the map
// shows a border in the theme's focus colour (MapWidget.ring).

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// The map must stay a valid fyne.Focusable target for the focus manager.
var _ fyne.Focusable = (*MapWidget)(nil)

const (
	// keyPanFraction is the fraction of the visible span that one Left or
	// Right press pans the window by.
	keyPanFraction = 0.1
	// keyZoomFactor is the span multiplier of one «−» (zoom out) press;
	// «+» (zoom in) uses the reciprocal — the same step as the toolbar
	// zoom buttons.
	keyZoomFactor = 1.4
)

// FocusGained marks the map as the focused object and shows the focus
// indication: a border in the theme's focus colour around the widget.
//
// The repaint is scheduled through the widget itself, not through the
// ring: drivers only associate visible objects with the canvas, and the
// ring starts out hidden, so ring.Refresh() alone would never dirty the
// canvas and the ring would never appear. The map widget is always
// visible; its refresh dirties the canvas, which repaints the whole tree
// including the now-visible ring.
func (m *MapWidget) FocusGained() {
	m.focused = true
	m.ring.StrokeColor = theme.Color(theme.ColorNameFocus)
	m.ring.Show()
	m.Refresh()
}

// FocusLost hides the focus indication; an unfocused map ignores every key
// event (TypedKey), which is what keeps the navigation keys away from the
// search/jump entries and dialogs whenever they hold the focus. The
// widget refresh clears the ring promptly even when no other event happens
// to repaint the canvas, e.g. focus cleared by tapping empty space.
func (m *MapWidget) FocusLost() {
	m.focused = false
	m.ring.Hide()
	m.Refresh()
}

// TypedRune ignores text input: the map has no text editing.
func (m *MapWidget) TypedRune(rune) {}

// TypedKey routes the keyboard navigation of the focused linear map. The
// driver only calls it while the map holds the focus, and the mode guard
// makes every key an intentional no-op on the ring, where the linear
// window does not exist.
func (m *MapWidget) TypedKey(ev *fyne.KeyEvent) {
	if !m.focused || m.ctrl.Mode() != ModeLine {
		return
	}
	switch ev.Name {
	case fyne.KeyLeft:
		m.keyPan(-1)
	case fyne.KeyRight:
		m.keyPan(1)
	case fyne.KeyPlus, fyne.KeyEqual: // the «+» key without and with Shift
		m.keyZoom(1 / keyZoomFactor)
	case fyne.KeyMinus:
		m.keyZoom(keyZoomFactor)
	case fyne.KeyHome:
		m.ctrl.SetView(mapgeom.FullView(m.ctrl.Record().Length()))
	}
}

// keyPan shifts the window by keyPanFraction of the visible span in the
// given direction (−1 left, +1 right). PanBP keeps the span and the
// controller clamps the result to the record, so panning at a record edge
// — or at the full view, whose span already covers the record — is a
// no-op.
func (m *MapWidget) keyPan(dir int) {
	v := m.ctrl.View()
	d := float64(v.Span()) * keyPanFraction * float64(dir)
	m.ctrl.SetView(mapgeom.PanBP(v, d, m.ctrl.Record().Length()))
}

// keyZoom scales the window about its own midpoint by factor — the
// toolbar-button convention (>1 widens, <1 shrinks) — through the same
// ZoomAtBP geometry the wheel and the toolbar buttons use, so the midpoint
// stays fixed and the result clamps to the record and MinViewSpan.
func (m *MapWidget) keyZoom(factor float64) {
	v := m.ctrl.View()
	mid := float64(v.Start+v.End) / 2
	m.ctrl.SetView(mapgeom.ZoomAtBP(v, mid, factor, m.ctrl.Record().Length()))
}

// focusOnTap gives the map keyboard focus when the pointer taps it, so a
// click on a feature is immediately followed by keyboard navigation of
// the same map; the focus manager keeps the Tab order for every other
// control. Taps never change selection or mode beyond the normal hit
// handling of Tapped.
func (m *MapWidget) focusOnTap() {
	if m.focused {
		return
	}
	if c := fyne.CurrentApp().Driver().CanvasForObject(m); c != nil {
		c.Focus(m)
	}
}

// layoutFocusRing keeps the focus indication inside the widget bounds: the
// ring is inset by half its stroke width so the centred stroke paints
// entirely within the widget and never overlaps the neighbouring controls.
func (m *MapWidget) layoutFocusRing(size fyne.Size) {
	w := float64(size.Width) - focusRingWidth
	h := float64(size.Height) - focusRingWidth
	if w <= 0 || h <= 0 {
		return
	}
	m.ring.Move(fyne.NewPos(float32(focusRingWidth/2), float32(focusRingWidth/2)))
	m.ring.Resize(fyne.NewSize(float32(w), float32(h)))
}
