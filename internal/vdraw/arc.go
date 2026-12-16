package vdraw

// arc.go appends circular-arc points shared by the ring canvases: the
// vector canvases sample the annular sectors themselves, and the map
// renderer's ring band uses the very same sampling so every surface draws
// the same polygon.

import (
	"math"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// AppendArc appends points of a circular arc from a0 to a1 (polygonal
// approximation with at most ~2 degree segments).
func AppendArc(pts []mapgeom.Point, cx, cy, rad, a0, a1 float64) []mapgeom.Point {
	n := int(math.Ceil(math.Abs(a1-a0) / 0.035))
	if n < 4 {
		n = 4
	}
	step := (a1 - a0) / float64(n)
	for i := 0; i <= n; i++ {
		a := a0 + step*float64(i)
		pts = append(pts, mapgeom.Point{X: cx + rad*math.Cos(a), Y: cy + rad*math.Sin(a)})
	}
	return pts
}
