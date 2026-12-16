package ui

// Display-only rotation of the ring map (mapgeom.Options.Angle): a drag
// on the ring turns the whole ring picture about its centre — arcs, arrow
// heads, ticks with their coordinate labels, marks, labels and the display
// bands travel together, paint and hit stay in lockstep because both come
// from the same turned layout. The gesture is captured once and retained
// until DragEnd like the linear pan and the marker drag (mapwidget.go),
// and it changes no record, selection, search or matching state: only the
// view angle the ring layout is built with.

import (
	"math"

	"fyne.io/fyne/v2"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// rotateDeadZonePx is the radius around the ring centre where the pointer
// angle is not a rotation input: atan2 is unstable arbitrarily close to
// the centre, and a gesture that starts there has no meaningful reference
// angle. Inside the dead zone a drag event neither turns the ring nor
// seeds the gesture reference; the first position outside the zone becomes
// the reference, so crossing the centre mid-gesture re-seeds instead of
// jumping by a seam-crossing delta.
const rotateDeadZonePx = 16.0

// rotateRing turns the ring by the pointer's angular motion around the
// ring centre, one wrapped per-event delta at a time (Controller.SetRotation).
//
// The first Dragged event of a GLFW gesture already carries the whole
// displacement since the press — Position is the post-delta position and
// Dragged the accumulated delta, the convention newGesture documents — so
// the gesture reference angle is seeded from the press point, Position
// minus Dragged, when the press lies outside the centre dead zone. The
// ring then turns by exactly the angular motion of the pointer, with no
// jump on the first event of the gesture.
func (m *MapWidget) rotateRing(e *fyne.DragEvent) {
	g := m.gesture
	if g == nil {
		g = &mapGesture{rec: m.ctrl.Record(), mode: m.ctrl.Mode(), rotate: true}
		m.gesture = g
	}
	lay := m.circLayout()
	cur := mapgeom.Point{X: float64(e.Position.X), Y: float64(e.Position.Y)}
	ang, rad := mapgeom.PolarOf(lay.Center, cur)
	if !g.seeded {
		press := mapgeom.Point{
			X: float64(e.Position.X) - float64(e.Dragged.DX),
			Y: float64(e.Position.Y) - float64(e.Dragged.DY),
		}
		if pa, pr := mapgeom.PolarOf(lay.Center, press); pr > rotateDeadZonePx {
			g.prevAngle, g.seeded = pa, true
		}
	}
	if rad <= rotateDeadZonePx {
		// Inside the dead zone the pointer angle carries no rotation
		// information: drop the reference so leaving the zone re-seeds
		// instead of turning the ring by a seam-crossing jump.
		g.seeded = false
		return
	}
	if !g.seeded {
		// The gesture has no usable reference yet — it started inside the
		// dead zone, or it is crossing back out of one: the current
		// position becomes the reference and this event turns nothing.
		g.prevAngle, g.seeded = ang, true
		return
	}
	d := wrapAngleDelta(ang - g.prevAngle)
	g.prevAngle = ang
	if d != 0 {
		m.ctrl.SetRotation(m.ctrl.Rotation() + d)
	}
}

// wrapAngleDelta normalises a raw angle difference to (-π, π]: the atan2
// seam maps a small true motion across ±π to a near-full-turn difference,
// and the shortest representative is the one the ring must turn by.
func wrapAngleDelta(d float64) float64 {
	const twoPi = 2 * math.Pi
	d = math.Mod(d, twoPi)
	if d > math.Pi {
		d -= twoPi
	} else if d <= -math.Pi {
		d += twoPi
	}
	return d
}
