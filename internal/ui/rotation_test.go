package ui

// Display-only ring rotation tests: the drag gesture on the ring turns the
// whole ring around its centre (controller rotation, maprotate.go), ordinary
// clicks still select, the reset button returns the view angle to zero in
// ring mode only, and the angle survives mode switches and language changes
// while a record replacement resets it. Events are built in the shape the
// GLFW driver delivers them (see dragEvent in detailslink_drag_test.go), so
// the press point is recovered the way production does and the first event
// carries the whole displacement since the press.

import (
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// rotationTolerance is the angular slack allowed between the rotation the
// widget derives from float32 event positions and the float64 reference the
// test computes from the same points: float32 rounding of the event fields
// moves an angle at radius ~100 px by well under this.
const rotationTolerance = 1e-4

// newRotationWindow builds a standard test window at size in ring mode and
// returns the controller, the controls and the window. The map widget is
// laid out and the ring geometry is taken from the widget's own layout, the
// way the renderer draws from it.
func newRotationWindow(t *testing.T, name string, size fyne.Size) (*Controller, *Controls, fyne.Window) {
	t.Helper()
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow(name)
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(size)
	w.Show()
	w.Canvas().Capture() // first paint: the ring layout is built
	return ctrl, ctl, w
}

// ringFrame is the widget-relative rotation frame: the displayed ring centre
// and the layout the widget paints from.
type ringFrame struct {
	center fyne.Position
	layout *mapgeom.CircularLayout
}

// frame returns the widget's current ring frame.
func (c *Controls) frame() ringFrame {
	m := c.Map
	l := m.circLayout()
	return ringFrame{
		center: fyne.NewPos(float32(l.Center.X), float32(l.Center.Y)),
		layout: l,
	}
}

// arcByID is the feature arc of the layout (local mirror of the mapgeom
// test helper).
func arcByID(l *mapgeom.CircularLayout, id string) mapgeom.Arc {
	for _, a := range l.Arcs {
		if a.FeatureID == id {
			return a
		}
	}
	panic("no arc for feature " + id)
}

// pointOnRing is a widget-relative point at the given angle and radius from
// the displayed centre.
func pointOnRing(f ringFrame, angle, radius float64) fyne.Position {
	p := mapgeom.PointAt(mapgeom.Point{X: float64(f.center.X), Y: float64(f.center.Y)}, angle, radius)
	return fyne.NewPos(float32(p.X), float32(p.Y))
}

// dragTo builds one Dragged event from the press point to pos, in the shape
// the GLFW driver delivers it (see dragEvent).
func dragTo(press, pos fyne.Position) *fyne.DragEvent {
	return dragEvent(pos, fyne.NewDelta(pos.X-press.X, pos.Y-press.Y))
}

// wrapRot mirrors the controller's canonicalisation: the rotation always
// lives in [0, 2π).
func wrapRot(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// TestRingDragRotatesRingAndKeepsClicks covers the gesture contract: one
// drag turn on the ring rotates the view angle by the swept angle around the
// displayed centre without selecting, changing the view or scrolling the
// panel; a later ordinary click still selects the feature under the cursor,
// now at its rotated position.
func TestRingDragRotatesRingAndKeepsClicks(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-drag", fyne.NewSize(1280, 800))
	f := ctl.frame()
	// Press on feature C's body, sweep a quarter turn clockwise.
	cArc := arcByID(f.layout, "C")
	r := float64(cArc.R0+cArc.R1) / 2
	press := pointOnRing(f, (cArc.BodyStartAngle+cArc.BodyEndAngle)/2, r)
	a0 := math.Pi / 2
	pos := pointOnRing(f, a0+math.Pi/2, r)

	view0, sel0, top0 := ctrl.View(), ctrl.Selected(), ctl.Details.TopBP()
	ctl.Map.Dragged(dragTo(press, pos))
	ctl.Map.DragEnd()

	want := wrapRot(a0 + math.Pi/2 - math.Atan2(float64(press.Y)-float64(f.center.Y), float64(press.X)-float64(f.center.X)))
	if math.Abs(ctrl.Rotation()-want) > rotationTolerance {
		t.Fatalf("rotation after quarter drag: %.6f, want %.6f", ctrl.Rotation(), want)
	}
	if s := ctrl.Selected(); s != sel0 {
		t.Fatalf("drag gesture selected %q, want the selection untouched", s)
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("drag gesture moved the view: %+v, want %+v", v, view0)
	}
	if got := ctl.Details.TopBP(); got != top0 {
		t.Fatalf("drag gesture scrolled the panel: top %d, want %d", got, top0)
	}
	if n := len(ctl.Map.circLayout().Arcs); n == 0 {
		t.Fatal("no arcs after the rotation")
	}

	// An ordinary click after the rotation still selects, at the rotated
	// position of the same feature: the hit model follows the view angle.
	rotArc := arcByID(ctl.Map.circLayout(), "C")
	mid := mapgeom.PointAt(f.layout.Center,
		(rotArc.BodyStartAngle+rotArc.BodyEndAngle)/2,
		(rotArc.R0+rotArc.R1)/2)
	test.TapAt(ctl.Map, fyne.NewPos(float32(mid.X), float32(mid.Y)))
	if s := ctrl.Selected(); s != "C" {
		t.Fatalf("click after rotation selected %q, want C", s)
	}
}

// TestRingDragSeamHasNoJump covers the atan2 seam: sweeping from just below
// π to just above −π (a tiny clockwise step across the −π/π seam) turns the
// ring by the small delta instead of a whole revolution.
func TestRingDragSeamHasNoJump(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-seam", fyne.NewSize(1280, 800))
	f := ctl.frame()
	r := 100.0
	press := pointOnRing(f, math.Pi-0.05, r)
	pos := pointOnRing(f, -math.Pi+0.05, r)
	ctl.Map.Dragged(dragTo(press, pos))
	ctl.Map.DragEnd()
	if math.Abs(ctrl.Rotation()-wrapRot(0.1)) > rotationTolerance {
		t.Fatalf("rotation across the seam: %.6f, want %.6f", ctrl.Rotation(), wrapRot(0.1))
	}
}

// TestRingDragDeadZone covers the centre dead zone: a press at the centre
// seeds the gesture from the first event that lands outside the zone instead
// of rotating from the centre angle, and a gesture that stays inside the zone
// rotates nothing.
func TestRingDragDeadZone(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-deadzone", fyne.NewSize(1280, 800))
	f := ctl.frame()
	c := mapgeom.Point{X: float64(f.center.X), Y: float64(f.center.Y)}
	centre := fyne.NewPos(float32(c.X), float32(c.Y))

	// Press at the centre, first event outside the zone: the gesture seeds
	// from that event (no rotation from the centre angle), the next event
	// rotates from the seeded angle.
	out := pointOnRing(f, 0, 40) // angle 0, radius 40 > dead zone
	ctl.Map.Dragged(dragTo(centre, out))
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("centre press rotated on the seeding event: %.6f, want 0", g)
	}
	next := pointOnRing(f, 0.5, 40)
	ctl.Map.Dragged(dragEvent(next, fyne.NewDelta(next.X-out.X, next.Y-out.Y)))
	ctl.Map.DragEnd()
	if math.Abs(ctrl.Rotation()-0.5) > rotationTolerance {
		t.Fatalf("rotation after the seeded gesture: %.6f, want 0.5", ctrl.Rotation())
	}

	// A gesture that stays inside the dead zone rotates nothing.
	ctrl.SetRotation(0)
	p0 := fyne.NewPos(float32(c.X)+3, float32(c.Y))
	p1 := fyne.NewPos(float32(c.X), float32(c.Y)+4) // both inside 16 px
	ctl.Map.Dragged(dragTo(centre, p0))
	ctl.Map.Dragged(dragEvent(p1, fyne.NewDelta(p1.X-p0.X, p1.Y-p0.Y)))
	ctl.Map.DragEnd()
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("gesture inside the dead zone rotated: %.6f, want 0", g)
	}
}

// TestRingDragMultiEventAccumulates covers the per-event deltas of a long
// gesture: several small steps of one gesture accumulate to their sum, and a
// new gesture after DragEnd rotates by its own delta only — the previous
// gesture's reference angle is not re-read.
func TestRingDragMultiEventAccumulates(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-multi", fyne.NewSize(1280, 800))
	f := ctl.frame()
	r := 100.0

	// Eight 0.2 rad steps crossing the π seam: the first event carries the
	// whole displacement since the press, later events only their own.
	prev := pointOnRing(f, math.Pi-0.3, r)
	press := prev
	step := 0.2
	for i := 1; i <= 8; i++ {
		pos := pointOnRing(f, math.Pi-0.3+step*float64(i), r)
		var d fyne.Delta
		if i == 1 {
			d = fyne.NewDelta(pos.X-press.X, pos.Y-press.Y)
		} else {
			d = fyne.NewDelta(pos.X-prev.X, pos.Y-prev.Y)
		}
		ctl.Map.Dragged(dragEvent(pos, d))
		prev = pos
	}
	ctl.Map.DragEnd()
	if math.Abs(ctrl.Rotation()-wrapRot(8*step)) > 1e-3 {
		t.Fatalf("rotation after the multi-step gesture: %.6f, want %.6f", ctrl.Rotation(), wrapRot(8*step))
	}

	// A new gesture after DragEnd: one small step rotates by that step only.
	before := ctrl.Rotation()
	p0 := pointOnRing(f, 1.0, r)
	p1 := pointOnRing(f, 1.1, r)
	ctl.Map.Dragged(dragTo(p0, p1))
	ctl.Map.DragEnd()
	if want2 := wrapRot(before + 0.1); math.Abs(ctrl.Rotation()-want2) > rotationTolerance {
		t.Fatalf("rotation after the second gesture: %.6f, want %.6f", ctrl.Rotation(), want2)
	}
}

// TestRotationResetButton covers the reset control: the button zeroes the
// view angle in ring mode, is a no-op in linear mode (the toolbar stays
// responsive), relabels in place with the interface language, and the angle
// survives the language switch.
func TestRotationResetButton(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-reset", fyne.NewSize(1280, 800))
	if txt := ctl.ResetRotation.Text; txt != "Reset rotation" {
		t.Fatalf("reset button caption (English default): %q", txt)
	}

	// Ring mode: the tap zeroes the angle.
	ctrl.SetRotation(1.0)
	test.Tap(ctl.ResetRotation)
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("rotation after reset tap (ring): %.6f, want 0", g)
	}

	// Linear mode: the tap changes nothing and the button stays tappable.
	ctrl.SetMode(ModeLine)
	ctrl.SetRotation(0.7)
	test.Tap(ctl.ResetRotation)
	if g := ctrl.Rotation(); g != 0.7 {
		t.Fatalf("rotation after reset tap (line): %.6f, want 0.7", g)
	}

	// Back to the ring the angle survived; the reset applies again.
	ctrl.SetMode(ModeRing)
	if g := ctrl.Rotation(); g != 0.7 {
		t.Fatalf("rotation after the mode round trip: %.6f, want 0.7", g)
	}

	// Language switch relabels the button in place and keeps the angle.
	ctrl.SetLanguage(LanguageRussian)
	if txt := ctl.ResetRotation.Text; txt != "Сбросить поворот" {
		t.Fatalf("reset button caption (Russian): %q", txt)
	}
	if g := ctrl.Rotation(); g != 0.7 {
		t.Fatalf("language switch changed the rotation: %.6f, want 0.7", g)
	}
	test.Tap(ctl.ResetRotation)
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("rotation after reset tap (ring, Russian): %.6f, want 0", g)
	}
}

// TestRotationStateLifecycle covers the state rules: the angle defaults to
// zero, survives mode switches and language changes, is canonicalised on
// assignment, and a record replacement resets it.
func TestRotationStateLifecycle(t *testing.T) {
	ctrl, _, _ := newRotationWindow(t, "rotation-lifecycle", fyne.NewSize(1280, 800))
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("default rotation: %.6f, want 0", g)
	}

	ctrl.SetRotation(2*math.Pi + 0.5)
	if g := ctrl.Rotation(); math.Abs(g-0.5) > 1e-12 {
		t.Fatalf("rotation after wrapping above 2π: %.6f, want 0.5", g)
	}
	ctrl.SetRotation(-0.5)
	if g := ctrl.Rotation(); math.Abs(g-(2*math.Pi-0.5)) > 1e-12 {
		t.Fatalf("rotation after a negative angle: %.6f, want %.6f", g, 2*math.Pi-0.5)
	}

	// Mode switches and language changes preserve it.
	rot := ctrl.Rotation()
	ctrl.SetMode(ModeLine)
	if g := ctrl.Rotation(); g != rot {
		t.Fatalf("mode switch changed the rotation: %.6f, want %.6f", g, rot)
	}
	ctrl.SetLanguage(LanguageRussian)
	if g := ctrl.Rotation(); g != rot {
		t.Fatalf("language switch changed the rotation: %.6f, want %.6f", g, rot)
	}
	ctrl.SetMode(ModeRing)
	if g := ctrl.Rotation(); g != rot {
		t.Fatalf("mode round trip changed the rotation: %.6f, want %.6f", g, rot)
	}

	// A record replacement resets it.
	ctrl.SetRecord(demo.Record())
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("rotation after the record replacement: %.6f, want 0", g)
	}
}

// TestRotationHitTargetsFollowRotation covers the cache contract: after the
// view angle changes, the widget's layout (and therefore paint, hit and
// hover) uses the rotated geometry — the cached layout is invalidated by the
// rotation, not reused.
func TestRotationHitTargetsFollowRotation(t *testing.T) {
	ctrl, ctl, _ := newRotationWindow(t, "rotation-hit", fyne.NewSize(1280, 800))
	before := ctl.Map.circLayout()
	beforeArc := arcByID(before, "C")
	ctrl.SetRotation(math.Pi / 2)
	after := ctl.Map.circLayout()
	afterArc := arcByID(after, "C")
	if got := wrapRot(afterArc.BodyStartAngle - beforeArc.BodyStartAngle); math.Abs(got-math.Pi/2) > 1e-12 {
		t.Fatalf("rotation did not turn the hit geometry: %.6f → %.6f",
			beforeArc.BodyStartAngle, afterArc.BodyStartAngle)
	}

	// Hover resolves the feature at its rotated position.
	mid := mapgeom.PointAt(after.Center,
		(afterArc.BodyStartAngle+afterArc.BodyEndAngle)/2,
		(afterArc.R0+afterArc.R1)/2)
	ctl.Map.updateHover(fyne.NewPos(float32(mid.X), float32(mid.Y)))
	if ctl.Map.tipID != "C" {
		t.Fatalf("hover at the rotated C position: tip %q, want C", ctl.Map.tipID)
	}

	// And a click there selects it.
	test.TapAt(ctl.Map, fyne.NewPos(float32(mid.X), float32(mid.Y)))
	if s := ctrl.Selected(); s != "C" {
		t.Fatalf("selection at the rotated C position: %q, want C", s)
	}
}

// TestRotationAt800x600 covers the acceptance checkpoint: at the required
// small size the reset button is reachable inside the window, the ring drag
// still rotates, and the toolbar stays responsive (the reset tap works
// afterwards).
func TestRotationAt800x600(t *testing.T) {
	ctrl, ctl, w := newRotationWindow(t, "rotation-800x600", fyne.NewSize(800, 600))
	// The button is laid out inside the window and tappable.
	btn := ctl.ResetRotation
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(btn)
	sz := btn.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		t.Fatalf("reset button has no size at 800x600: %v", sz)
	}
	if pos.X < 0 || pos.Y < 0 ||
		pos.X+float32(sz.Width) > 800 || pos.Y+float32(sz.Height) > 600 {
		t.Fatalf("reset button not reachable at 800x600: pos %v size %v", pos, sz)
	}

	// The ring drag still rotates at the small size.
	f := ctl.frame()
	r := 80.0
	press := pointOnRing(f, 0, r)
	posP := pointOnRing(f, math.Pi/4, r)
	ctl.Map.Dragged(dragTo(press, posP))
	ctl.Map.DragEnd()
	if math.Abs(ctrl.Rotation()-wrapRot(math.Pi/4)) > rotationTolerance {
		t.Fatalf("rotation after the 800x600 drag: %.6f, want %.6f", ctrl.Rotation(), wrapRot(math.Pi/4))
	}

	// The toolbar stayed responsive: the reset tap zeroes the angle.
	test.Tap(ctl.ResetRotation)
	if g := ctrl.Rotation(); g != 0 {
		t.Fatalf("rotation after the 800x600 reset tap: %.6f, want 0", g)
	}
	// The capture at the small size renders the rotated ring without error.
	w.Canvas().Capture()
}
