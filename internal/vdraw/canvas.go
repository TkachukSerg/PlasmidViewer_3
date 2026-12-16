package vdraw

// canvas.go defines the drawing surfaces shared by every renderer of a
// plasmid map, a sequence-panel fragment or a record-info report: the
// on-screen raster surface (maprender), the panel's raster canvas and the
// two vector export canvases (SVG, PDF). All geometry is expressed in
// logical pixels — the same units the layout packages (internal/mapgeom)
// and the on-screen renderers use — and every canvas maps those units to
// its own output space (device pixels for rasters, points for PDF, user
// units for SVG). Keeping one scene description per drawing and only the
// surface behind is what guarantees the exports cannot drift from what
// the screen shows.

import (
	"image/color"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// FontKind selects one of the two packaged typefaces (internal/fontres):
// the proportional sans for labels, captions and reports, the monospace
// font for sequence text.
type FontKind int

const (
	FontLabel FontKind = iota
	FontMono
)

// Font is a typeface at one logical size, used for text metrics and for
// the glyph outlines a vector canvas emits. Width, Advance, Ascent and
// Descent are logical pixels; a raster canvas scales them internally by
// its device scale, a vector canvas treats them as output units.
type Font interface {
	// Width returns the total advance width of s at this size.
	Width(s string) float64
	// Advance returns the advance width of one rune.
	Advance(r rune) float64
	// Ascent returns the distance from the text top to the baseline.
	Ascent() float64
	// Descent returns the distance from the baseline to the text bottom.
	Descent() float64
}

// FontSource provides fonts of one kind at logical sizes. A Canvas is
// itself a FontSource; layout code that only needs metrics (without
// drawing) can take a standalone source.
type FontSource interface {
	Font(kind FontKind, size float64) Font
}

// Canvas is the shared drawing core of every surface. Every method takes
// logical-pixel coordinates with the origin at the top-left and the y axis
// pointing down, matching internal/mapgeom and the on-screen renderers.
//
// Text methods place text by its top edge (the ascender line) except
// RotatedText, which rotates around a center point. Fonts passed to text
// methods must come from the same canvas — a canvas renders glyphs with
// its own backend.
type Canvas interface {
	FontSource

	// FillPolygon fills the closed polygon pts with col (non-zero
	// winding; the raster canvases use their existing scanline/AA
	// algorithms, the vector canvases emit one path).
	FillPolygon(pts []mapgeom.Point, col color.RGBA)
	// FillRect fills the axis-aligned rectangle from (x0,y0) to (x1,y1)
	// with col, compositing over the current content (opaque colours
	// render identically to a replace fill).
	FillRect(x0, y0, x1, y1 float64, col color.RGBA)
	// Text draws s with its top-left at (x, top).
	Text(x, top float64, s string, f Font, col color.RGBA)
	// TextRight draws s right-aligned to x, top at top.
	TextRight(x, top float64, s string, f Font, col color.RGBA)
	// TextCentered draws s horizontally centered on cx, top at top.
	TextCentered(cx, top float64, s string, f Font, col color.RGBA)

	// Size returns the logical width and height of the surface.
	Size() (w, h float64)
}

// PanelCanvas is the surface the details panel and the sequence export
// draw with: the core plus the one-pixel rectangle outline of the panel's
// selection and highlight strokes.
type PanelCanvas interface {
	Canvas
	// StrokeRect outlines the axis-aligned rectangle from (x0,y0) to
	// (x1,y1) with a one-pixel-wide outline in col.
	StrokeRect(x0, y0, x1, y1 float64, col color.RGBA)
}

// RingCanvas is the surface the circular and linear map scenes draw with:
// the core plus the ring-map primitives (annular sectors, thin segments
// and the rotated arc labels).
type RingCanvas interface {
	Canvas
	// FillRingBand fills the annular sector between radii r0 and r1 and
	// angles a0 and a1 (radians, clockwise from the +x axis, matching
	// mapgeom.PointAt) with col.
	FillRingBand(cx, cy, r0, r1, a0, a1 float64, col color.RGBA)
	// StrokeSegment draws the segment p0→p1 with width w in col.
	StrokeSegment(p0, p1 mapgeom.Point, w float64, col color.RGBA)
	// RotatedText draws s rotated by angle radians (clockwise in the
	// screen convention, matching the on-screen ring labels) around
	// center, the unrotated text box centered on center.
	RotatedText(center mapgeom.Point, s string, angle float64, f Font, col color.RGBA)
}

// PageFlow is implemented by canvases with a paginated flow: the record
// report scene uses it to break long text across pages. The scene owns
// the margins; the canvas only reports where a page ends and starts the
// next one.
type PageFlow interface {
	// FlowLimit reports the output Y beyond which content must flow to a
	// new page.
	FlowLimit() float64
	// FlowBreak starts a new page; subsequent drawing lands on it.
	FlowBreak()
}
