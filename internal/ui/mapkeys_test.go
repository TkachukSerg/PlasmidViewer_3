package ui

// Keyboard navigation tests (post-v0.1.0 milestone): the map joins the
// focus chain (Tab reaches it, a tap focuses it), the focused linear map
// pans/zooms/fits with Left/Right/«+»/«−»/Home through the controller
// geometry, the keys are no-ops on the ring and for unrelated keys, and
// typing in the search entry never touches the map window.

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// keyEvent builds a key event the way the drivers deliver it to the
// focused object.
func keyEvent(name fyne.KeyName) *fyne.KeyEvent {
	return &fyne.KeyEvent{Name: name}
}

// newKeysWindow builds a shown, captured window around ctrl — the setup
// every keyboard test starts from. Capture renders the tree, which the
// visible focus walk needs before it can hand out focus.
func newKeysWindow(t *testing.T, ctrl *Controller, openSettings bool) (fyne.Window, *Controls) {
	t.Helper()
	w := test.NewApp().NewWindow("keys")
	content, ctl := NewContentControls(ctrl, testFaces(t))
	if openSettings {
		// The settings area is opened before the first layout, the pattern
		// the settings captures use, and the «Поиск ДНК» tab is selected so
		// the search entry exists in a settled, visible tree.
		ctl.Settings.Open(0)
		ctl.SettingsTabs.SelectTab(SettingsTabSearch)
	}
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	return w, ctl
}

// focusMap focuses the map through the canvas focus manager — the same
// path Tab and tap take — and fails when the map did not take the focus.
func focusMap(t *testing.T, w fyne.Window, ctl *Controls) {
	t.Helper()
	w.Canvas().Focus(ctl.Map)
	if m, ok := w.Canvas().Focused().(*MapWidget); !ok || m != ctl.Map {
		t.Fatalf("focus manager did not focus the map, got %v", w.Canvas().Focused())
	}
	if !ctl.Map.focused || !ctl.Map.ring.Visible() {
		t.Fatal("focused map must be marked focused and show the focus ring")
	}
}

// TestMapKeysTabChainReachesMap checks that the focus manager walks the
// visible widget tree down to the map like any other control, that the
// focus indication follows the focus, and that it clears when focus moves
// on. This is the Tab reachability guarantee.
func TestMapKeysTabChainReachesMap(t *testing.T) {
	ctrl := NewController(demo.Record())
	w, ctl := newKeysWindow(t, ctrl, false)

	reached := false
	for i := 0; i < 12; i++ {
		w.Canvas().FocusNext()
		if m, ok := w.Canvas().Focused().(*MapWidget); ok && m == ctl.Map {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatal("Tab focus chain never reached the map")
	}
	if !ctl.Map.focused || !ctl.Map.ring.Visible() {
		t.Fatal("focused map must show the focus ring")
	}

	// Moving the focus on must clear the indication.
	w.Canvas().FocusNext()
	if ctl.Map.focused || ctl.Map.ring.Visible() {
		t.Fatal("map must lose the focus indication when focus leaves it")
	}
}

// TestMapKeysFocusedObjectKeyDispatch pins the native key routing end to
// end: the glfw driver delivers every key event to canvas.Focused().
// TypedKey and nowhere else (window.processKeyPressed), so a key only
// acts on the map while the map itself holds the focus. The test drives
// the whole cycle the way the driver does — Tab through the canvas focus
// manager, keys to the focused object, a tap to re-focus — including the
// toolbar case where the same keys dispatched to the newly focused
// control must leave the map window untouched, which is the native
// failure mode when the map's focus is not recognised.
func TestMapKeysFocusedObjectKeyDispatch(t *testing.T) {
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	w, ctl := newKeysWindow(t, ctrl, false)

	// Tab reaches the map and the focus indication appears.
	reached := false
	for i := 0; i < 12 && !reached; i++ {
		w.Canvas().FocusNext()
		if m, ok := w.Canvas().Focused().(*MapWidget); ok && m == ctl.Map {
			reached = true
		}
	}
	if !reached {
		t.Fatal("Tab focus chain never reached the map")
	}
	if !ctl.Map.focused || !ctl.Map.ring.Visible() {
		t.Fatal("focused map must be marked focused and show the focus ring")
	}

	// Keys dispatched to the focused object navigate the linear window.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	w.Canvas().Focused().TypedKey(keyEvent(fyne.KeyRight))
	if v := ctrl.View(); v != (mapgeom.View{Start: 1100, End: 2100}) {
		t.Fatalf("Right via the focused map: %+v, want [1100,2100)", v)
	}
	w.Canvas().Focused().TypedKey(keyEvent(fyne.KeyHome))
	if v := ctrl.View(); v != mapgeom.FullView(demo.DemoLength) {
		t.Fatalf("Home via the focused map: %+v, want the full record", v)
	}

	// Tab moves the focus to a toolbar control: the same keys dispatched
	// to the new focused object must not move the map window.
	w.Canvas().FocusNext()
	if _, ok := w.Canvas().Focused().(*MapWidget); ok {
		t.Fatal("focus must have left the map")
	}
	if ctl.Map.focused || ctl.Map.ring.Visible() {
		t.Fatal("map must lose the focus indication when focus leaves it")
	}
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	view := ctrl.View()
	for _, k := range []fyne.KeyName{fyne.KeyLeft, fyne.KeyRight, fyne.KeyPlus, fyne.KeyMinus, fyne.KeyHome} {
		w.Canvas().Focused().TypedKey(keyEvent(k))
	}
	if ctrl.View() != view {
		t.Fatalf("keys dispatched while a toolbar control holds the focus moved the map window: %+v", ctrl.View())
	}

	// A tap on the map focuses it again, and the key dispatch follows.
	test.TapAt(ctl.Map, fyne.NewPos(4, 4))
	if m, ok := w.Canvas().Focused().(*MapWidget); !ok || m != ctl.Map {
		t.Fatalf("tap did not focus the map, got %v", w.Canvas().Focused())
	}
	w.Canvas().Focused().TypedKey(keyEvent(fyne.KeyPlus))
	if v := ctrl.View(); v.Span() >= 1000 {
		t.Fatalf("«+» via the focused map must zoom in, got %+v", v)
	}
}

// TestMapKeysTapFocusesMap checks the pointer path: a tap on the map — on
// empty space, where the selection only clears — focuses the map through
// the focus manager without changing selection or mode.
func TestMapKeysTapFocusesMap(t *testing.T) {
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	w, ctl := newKeysWindow(t, ctrl, false)
	ctrl.Select("C")
	mode := ctrl.Mode()

	test.TapAt(ctl.Map, fyne.NewPos(4, 4)) // empty corner: no feature here

	if m, ok := w.Canvas().Focused().(*MapWidget); !ok || m != ctl.Map {
		t.Fatalf("tap on the map did not focus it, got %v", w.Canvas().Focused())
	}
	if !ctl.Map.focused || !ctl.Map.ring.Visible() {
		t.Fatal("tapped map must be focused and show the focus ring")
	}
	if ctrl.Mode() != mode {
		t.Fatalf("tap changed the mode to %v", ctrl.Mode())
	}
}

// TestMapKeysPanLeftRightClamped checks the focused linear pan: Right and
// Left shift the window by a tenth of the visible span with the span kept,
// the pan clamps at the record edges, the full view does not move, and the
// selection survives.
func TestMapKeysPanLeftRightClamped(t *testing.T) {
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	w, ctl := newKeysWindow(t, ctrl, false)
	focusMap(t, w, ctl)
	m := ctl.Map

	// Right/Left pan by 10% of the visible span, span unchanged.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	m.TypedKey(keyEvent(fyne.KeyRight))
	if v := ctrl.View(); v != (mapgeom.View{Start: 1100, End: 2100}) {
		t.Fatalf("Right pan: %+v, want [1100,2100)", v)
	}
	m.TypedKey(keyEvent(fyne.KeyLeft))
	if v := ctrl.View(); v != (mapgeom.View{Start: 1000, End: 2000}) {
		t.Fatalf("Left pan: %+v, want [1000,2000)", v)
	}

	// The pan clamps to the record: at the edges the window does not move.
	ctrl.SetView(mapgeom.View{Start: 4500, End: 5000})
	m.TypedKey(keyEvent(fyne.KeyRight))
	if v := ctrl.View(); v != (mapgeom.View{Start: 4500, End: 5000}) {
		t.Fatalf("Right pan at the record end moved the window: %+v", v)
	}
	ctrl.SetView(mapgeom.View{Start: 0, End: 500})
	m.TypedKey(keyEvent(fyne.KeyLeft))
	if v := ctrl.View(); v != (mapgeom.View{Start: 0, End: 500}) {
		t.Fatalf("Left pan at the record start moved the window: %+v", v)
	}

	// The full view covers the record: panning is a no-op.
	ctrl.SetView(mapgeom.FullView(demo.DemoLength))
	m.TypedKey(keyEvent(fyne.KeyRight))
	if v := ctrl.View(); v != mapgeom.FullView(demo.DemoLength) {
		t.Fatalf("Right pan on the full view moved the window: %+v", v)
	}

	// The selection survives the keyboard panning.
	ctrl.Select("C")
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	m.TypedKey(keyEvent(fyne.KeyRight))
	if ctrl.Selected() != "C" {
		t.Fatalf("pan changed the selection to %q", ctrl.Selected())
	}
}

// TestMapKeysZoomSymmetricHomeAndLimits checks the focused linear zoom:
// «+» and «−» scale the window about its own midpoint through the
// controller geometry in the toolbar-button directions, the zoom stops at
// MinViewSpan and at the full record, and Home fits the whole record.
func TestMapKeysZoomSymmetricHomeAndLimits(t *testing.T) {
	ctrl := NewController(demo.Record())
	ctrl.SetMode(ModeLine)
	w, ctl := newKeysWindow(t, ctrl, false)
	focusMap(t, w, ctl)
	m := ctl.Map

	// «+» shrinks the window about its midpoint, «−» widens it back.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	m.TypedKey(keyEvent(fyne.KeyPlus))
	v := ctrl.View()
	if v.Span() >= 1000 || v.Span() < 700 {
		t.Fatalf("«+» must shrink the window towards 1000/1.4, got span %d", v.Span())
	}
	if mid := (v.Start + v.End) / 2; mid < 1499 || mid > 1501 {
		t.Fatalf("«+» must zoom about the midpoint 1500, got midpoint %d", mid)
	}
	m.TypedKey(keyEvent(fyne.KeyMinus))
	v = ctrl.View()
	if v.Span() < 998 || v.Span() > 1002 {
		t.Fatalf("«−» must widen back to ~1000, got span %d", v.Span())
	}
	if mid := (v.Start + v.End) / 2; mid < 1498 || mid > 1502 {
		t.Fatalf("«−» must keep the midpoint 1500, got midpoint %d", mid)
	}

	// The = key is the «+» key without Shift (the glfw driver reports the
	// physical key) and zooms in the same direction.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	m.TypedKey(keyEvent(fyne.KeyEqual))
	if v := ctrl.View(); v.Span() >= 1000 {
		t.Fatalf("= must zoom in like «+», got span %d", v.Span())
	}

	// Zoom-in stops at MinViewSpan, zoom-out at the full record.
	ctrl.SetView(mapgeom.View{Start: 2400, End: 2500})
	for i := 0; i < 10; i++ {
		m.TypedKey(keyEvent(fyne.KeyPlus))
	}
	if v := ctrl.View(); v.Span() != mapgeom.MinViewSpan {
		t.Fatalf("repeated «+» must stop at MinViewSpan %d, got span %d", mapgeom.MinViewSpan, v.Span())
	}
	for i := 0; i < 20; i++ {
		m.TypedKey(keyEvent(fyne.KeyMinus))
	}
	if v := ctrl.View(); v != mapgeom.FullView(demo.DemoLength) {
		t.Fatalf("repeated «−» must end at the full record, got %+v", v)
	}

	// Home fits the whole record from any window.
	ctrl.SetView(mapgeom.View{Start: 1234, End: 1800})
	m.TypedKey(keyEvent(fyne.KeyHome))
	if v := ctrl.View(); v != mapgeom.FullView(demo.DemoLength) {
		t.Fatalf("Home must fit the record, got %+v", v)
	}
}

// TestMapKeysRingModeNoOp checks that every navigation key is an
// intentional no-op on the ring, where the linear window does not exist:
// view, selection and mode stay untouched even with the map focused.
func TestMapKeysRingModeNoOp(t *testing.T) {
	ctrl := NewController(demo.Record()) // circular record: ring mode
	w, ctl := newKeysWindow(t, ctrl, false)
	focusMap(t, w, ctl)
	ctrl.Select("C")
	before, sel, mode := ctrl.View(), ctrl.Selected(), ctrl.Mode()

	for _, k := range []fyne.KeyName{fyne.KeyLeft, fyne.KeyRight, fyne.KeyPlus, fyne.KeyMinus, fyne.KeyHome} {
		ctl.Map.TypedKey(keyEvent(k))
	}
	if ctrl.View() != before || ctrl.Selected() != sel || ctrl.Mode() != mode {
		t.Fatal("keys must be no-ops on the ring")
	}
}

// TestMapKeysInputSafety checks that the navigation keys never leak into
// the other controls: an unfocused map ignores them all, focus moving to
// the search entry clears the map's focused state, typing in the entry
// leaves the map window untouched, and with the map focused again the
// unrelated keys are no-ops.
func TestMapKeysInputSafety(t *testing.T) {
	ctrl := newRussianController(demo.Record())
	ctrl.SetMode(ModeLine)
	w, ctl := newKeysWindow(t, ctrl, true) // settings open: the entry exists

	// An unfocused map ignores every key, even the navigation ones.
	ctrl.SetView(mapgeom.View{Start: 1000, End: 2000})
	for _, k := range []fyne.KeyName{fyne.KeyLeft, fyne.KeyRight, fyne.KeyPlus, fyne.KeyMinus, fyne.KeyHome} {
		ctl.Map.TypedKey(keyEvent(k))
	}
	if v := ctrl.View(); v != (mapgeom.View{Start: 1000, End: 2000}) {
		t.Fatalf("unfocused map moved the window: %+v", v)
	}

	// Focus moves to the search entry through the focus manager; the map
	// loses its focused state with it.
	w.Canvas().Focus(ctl.SearchEntry)
	if e, ok := w.Canvas().Focused().(*widget.Entry); !ok || e != ctl.SearchEntry {
		t.Fatalf("focus did not move to the search entry: %v", w.Canvas().Focused())
	}
	if ctl.Map.focused || ctl.Map.ring.Visible() {
		t.Fatal("map must not stay focused or ringed while the entry holds it")
	}

	// Typing into the entry never touches the map window.
	test.Type(ctl.SearchEntry, "ACGT")
	if ctl.SearchEntry.Text != "ACGT" {
		t.Fatalf("entry text %q, want «ACGT»", ctl.SearchEntry.Text)
	}
	if v := ctrl.View(); v != (mapgeom.View{Start: 1000, End: 2000}) {
		t.Fatalf("typing in the search entry moved the map window: %+v", v)
	}
	// Even a misrouted key delivery cannot move the unfocused map.
	ctl.Map.TypedKey(keyEvent(fyne.KeyRight))
	if v := ctrl.View(); v != (mapgeom.View{Start: 1000, End: 2000}) {
		t.Fatalf("map keys reached while the entry is focused moved the window: %+v", v)
	}

	// With the map focused again, unrelated keys are no-ops.
	focusMap(t, w, ctl)
	ctrl.Select("C")
	view := ctrl.View()
	for _, k := range []fyne.KeyName{fyne.KeyPageUp, fyne.KeyPageDown, fyne.KeyUp, fyne.KeyDown, fyne.KeyA, fyne.KeyReturn, fyne.KeySpace, fyne.KeyTab} {
		ctl.Map.TypedKey(keyEvent(k))
	}
	if ctrl.View() != view || ctrl.Selected() != "C" {
		t.Fatal("unrelated keys must be no-ops on the focused map")
	}
}
