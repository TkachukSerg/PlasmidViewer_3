package maprender

// export.go exposes the parts of the on-screen map render the vector
// export scenes (internal/vexport) need: the colour palette and the two
// selection-geometry helpers. Nothing here changes the raster render —
// the wrappers forward to the renderer's own functions and constants, so
// an export can never drift from what the screen shows.

import (
	"image/color"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// Palette is the map's on-screen colour palette. The vector export scenes
// draw it verbatim so exports and screen agree on every colour; the values
// are the renderer's own constants (draw.go), copied once at package init.
type Palette struct {
	Background    color.RGBA
	Axis          color.RGBA
	TickText      color.RGBA
	Label         color.RGBA
	Leader        color.RGBA
	Select        color.RGBA
	SelectTint    color.RGBA
	Search        color.RGBA
	SearchCurrent color.RGBA
	Nav           color.RGBA
	Details       color.RGBA
}

// Palette returns the map colour palette of the raster renderer.
func PaletteColors() Palette {
	return Palette{
		Background:    colBackground,
		Axis:          colAxis,
		TickText:      colTickText,
		Label:         colLabel,
		Leader:        colLeader,
		Select:        colSelect,
		SelectTint:    colSelectTint,
		Search:        colSearch,
		SearchCurrent: colSearchCurrent,
		Nav:           colNav,
		Details:       colDetails,
	}
}

// ExportArcJunctions reports, for each body end of every arc, whether
// another part of the same feature meets it at the same ring angle — the
// junction table the circular selection silhouette is built from
// (selection.go).
func ExportArcJunctions(arcs []mapgeom.Arc) [][2]bool {
	src := arcJunctionsFor(arcs)
	out := make([][2]bool, len(src))
	for i, j := range src {
		out[i] = j
	}
	return out
}

// ExportOffsetHead returns the arrow-head triangle dilated by d, the same
// round-joined dilation the circular selection halo uses (selection.go).
func ExportOffsetHead(tri []mapgeom.Point, d float64) []mapgeom.Point {
	return offsetPolygon(tri, d)
}

// ExportExpandTri pushes every vertex of a triangle away from its centroid
// by d — the linear selection halo's dilation (render.go).
func ExportExpandTri(tri []mapgeom.Point, d float64) []mapgeom.Point {
	return expandTri(tri, d)
}

// ExportArrowColor returns the colour of the widest visible arrow of a
// feature, used to choose a contrasting label colour inside the arrow
// (render.go).
func ExportArrowColor(l *mapgeom.LinearLayout, id string) color.RGBA {
	return arrowColor(l, id)
}

// SelectHaloWidth is the logical width of the dark selection border around
// a circular band and its arrow head (selection.go).
const SelectHaloWidth = selectHalo

// SelectHeadOverlap is the sub-pixel overlap the colour band reaches past
// a body end on a selected arc (selection.go).
const SelectHeadOverlap = selectHeadOverlap
