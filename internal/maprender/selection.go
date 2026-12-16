package maprender

import (
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// selectHalo is the logical width of the dark selection border around a
// circular band and its arrow head. selectHeadOverlap is the sub-pixel
// overlap the colour band reaches past a body end: band, head and
// neighbouring parts are separate antialiased polygons, and without the
// overlap their partial edge coverages leave a hairline of the dark halo
// through every junction.
const (
	selectHalo        = 1.6
	selectHeadOverlap = 0.5
)

// arcJunctions reports, for each body end of an arc, whether another part
// of the same feature meets it at the same ring angle.
type arcJunctions [2]bool

// fillCircularSelection paints the dark selection silhouette of one arc as
// a single connected contour around band and arrow head: an angular slab
// offset from the band by selectHalo in radius and past the open ends, plus
// the arrow-head triangle offset by the same width with round joins at tip
// and base corners. The colour fill drawn on top turns the union into a
// continuous border: a closed radial cap at the non-arrow end, the full
// width along the barbs and no line across a junction. Ends that meet
// another part of the same feature get no cap: the silhouette continues
// into the neighbour instead of closing there.
func (s *surface) fillCircularSelection(cx, cy float64, a mapgeom.Arc, jun arcJunctions, scale float64) {
	head := len(a.Head) == 3
	a0, a1 := a.BodyStartAngle, a.BodyEndAngle
	// The open end away from the head gets the closed radial cap; the end
	// past the band is the arrow-head junction, where the slab only needs
	// to reach under the head base.
	e0, e1 := selectHalo/a.R0, selectHalo/a.R0
	if head {
		reach := selectHalo / ((a.R0 + a.R1) / 2)
		if a.Direction == dnadata.DirectionForward {
			e0, e1 = selectHalo/a.R0, reach
		} else {
			e0, e1 = reach, selectHalo/a.R0
		}
	}
	if jun[0] {
		e0 = 0
	}
	if jun[1] {
		e1 = 0
	}
	// Keep the slab sweep under a full turn: an annular polygon whose
	// sweep reaches 2*pi overlaps itself and rasterises with a hole at the
	// slit, so an exact full turn keeps the plain annulus with no cap.
	if budget := 2*math.Pi - 1e-4 - (a1 - a0); budget <= 0 {
		e0, e1 = 0, 0
	} else if (a1-a0)+e0+e1 > 2*math.Pi-1e-4 {
		f := budget / (e0 + e1)
		e0, e1 = e0*f, e1*f
	}
	s.fillRingBand(cx, cy, a.R0-selectHalo, a.R1+selectHalo, a0-e0, a1+e1, colSelect, scale)
	if head {
		s.fillPolygon(offsetPolygon(a.Head, selectHalo), colSelect, scale)
	}
}

// fillCircularArcColour paints the coloured band and head of one arc. On a
// selected arc, at an end carrying an arrow head or meeting another part of
// the same feature, the band overlaps by selectHeadOverlap so the colour
// polygons share no partial-coverage edge and the junction stays a single
// colour; unselected arcs keep the plain band edges.
func (s *surface) fillCircularArcColour(cx, cy float64, a mapgeom.Arc, jun arcJunctions, selected bool, scale float64) {
	a0, a1 := a.BodyStartAngle, a.BodyEndAngle
	overlap := selectHeadOverlap / ((a.R0 + a.R1) / 2)
	if selected && (jun[0] || (len(a.Head) == 3 && a.Direction != dnadata.DirectionForward)) {
		a0 -= overlap
	}
	if selected && (jun[1] || (len(a.Head) == 3 && a.Direction == dnadata.DirectionForward)) {
		a1 += overlap
	}
	s.fillRingBand(cx, cy, a.R0, a.R1, a0, a1, a.Color, scale)
	if len(a.Head) == 3 {
		s.fillPolygon(a.Head, a.Color, scale)
	}
}

// offsetPolygon returns the triangle dilated by d: every edge moves d along
// its outward normal and every vertex gains a round join arc of radius d,
// so tip and base corners keep the full border width (a plain vertex push
// would leave the barbs only a fraction of d).
func offsetPolygon(tri []mapgeom.Point, d float64) []mapgeom.Point {
	if len(tri) != 3 {
		return tri
	}
	// Signed area fixes the winding so edge normals point outward.
	area := 0.0
	for i := range tri {
		p, q := tri[i], tri[(i+1)%3]
		area += p.X*q.Y - q.X*p.Y
	}
	sign := 1.0
	if area < 0 {
		sign = -1.0
	}
	// Outward unit normal of each edge.
	nx := [3]float64{}
	ny := [3]float64{}
	for i := range tri {
		p, q := tri[i], tri[(i+1)%3]
		ex, ey := q.X-p.X, q.Y-p.Y
		n := math.Hypot(ex, ey)
		if n == 0 {
			continue
		}
		nx[i], ny[i] = sign*ey/n, -sign*ex/n
	}
	var out []mapgeom.Point
	for i := range tri {
		v := tri[i]
		// Round join at the vertex: from the incoming edge normal to the
		// outgoing one, the short way around the outside of the corner.
		inA := math.Atan2(ny[(i+2)%3], nx[(i+2)%3])
		outA := math.Atan2(ny[i], nx[i])
		sweep := math.Mod(outA-inA+3*math.Pi, 2*math.Pi) - math.Pi
		const steps = 5
		for k := 0; k <= steps; k++ {
			ang := inA + sweep*float64(k)/steps
			out = append(out, mapgeom.Point{X: v.X + d*math.Cos(ang), Y: v.Y + d*math.Sin(ang)})
		}
		// Offset edge to the next vertex join start.
		w := tri[(i+1)%3]
		out = append(out, mapgeom.Point{X: w.X + d*nx[i], Y: w.Y + d*ny[i]})
	}
	return out
}

// arcJunctionsFor marks the body ends where another arc of the same feature
// starts or ends at the same ring angle: those parts form one continuous
// silhouette and must not get a cap border between them.
func arcJunctionsFor(arcs []mapgeom.Arc) []arcJunctions {
	jun := make([]arcJunctions, len(arcs))
	for i := range arcs {
		for j := range arcs {
			if i == j || arcs[i].FeatureID != arcs[j].FeatureID {
				continue
			}
			if ringAngleEqual(arcs[i].BodyEndAngle, arcs[j].BodyStartAngle) {
				jun[i][1], jun[j][0] = true, true
			}
		}
	}
	return jun
}

// ringAngleEqual compares two screen angles on the ring, ignoring the 2*pi
// wrap a part crossing the origin introduces.
func ringAngleEqual(a0, a1 float64) bool {
	d := math.Mod(a0-a1, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return math.Min(d, 2*math.Pi-d) < 1e-9
}
