package mapgeom

// Site marks (spec §6, sites from the file): features whose imported
// GenBank feature type is one of the documented explicit site keys
// (dnadata.IsSiteType — «misc_binding», «protein_bind») form the separate
// site layer. They are drawn as fixed-size diamond marks on a dedicated
// site track (ring), site row (linear map) or site lane (details panel)
// instead of the generic feature lanes, so the generic geometry never
// duplicates them and toggling the site layer never shifts the other
// lanes. The marks carry no text labels — the hover tooltip carries the
// feature name, coordinates and strand — and every part of a composite
// feature (including a join across the ring origin) gets its own mark,
// while selection and hit testing keep the whole-feature identity.
//
// Nothing here is computed: the marks show the coordinates already present
// in the file. No recognition motifs, enzyme catalogs or sequence scans
// are involved.

import (
	"image/color"
	"math"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// SiteMarkR is the half-diagonal of the diamond mark in logical pixels.
// The mark is a fixed-size point marker shared by all three views: it
// marks the position of an interval, it does not encode its length (the
// generic bands do), which keeps one-base sites visible everywhere.
const SiteMarkR = 4.0

// siteHitTol widens the diamond hit shape by one logical pixel, the same
// tolerance the ring band hit test uses.
const siteHitTol = 1.0

// SiteMark is one display mark of an already-annotated site interval: a
// diamond centred on (X, Y) with half-diagonal R. Paint and hit testing
// share the very same shape (Diamond and Hit), so what is drawn is what
// selects, like every other layout artifact here.
type SiteMark struct {
	// FeatureID is the whole-feature identity: any mark of a feature
	// selects the whole feature, including all parts of a join.
	FeatureID string
	// Part is the record interval the mark belongs to; the linear view and
	// the details rows clip it to the visible window.
	Part dnadata.Interval
	// X and Y are the mark centre in logical pixels; R its half-diagonal.
	X, Y, R float64
	// Color is the display colour of the mark: the annotation-layer colour
	// of the feature's group when a projection is given, the feature's own
	// record colour otherwise — like every other feature artifact.
	Color color.RGBA
	// Selected mirrors the feature selection state.
	Selected bool
}

// Diamond returns the mark diamond as a closed polygon of four vertices
// (right, top, left, bottom) — the exact paint shape.
func (m SiteMark) Diamond() []Point {
	return []Point{
		{X: m.X + m.R, Y: m.Y},
		{X: m.X, Y: m.Y - m.R},
		{X: m.X - m.R, Y: m.Y},
		{X: m.X, Y: m.Y + m.R},
	}
}

// Hit reports whether p lies inside the mark diamond, with the one-pixel
// tolerance of the other thin hit targets. The selection halo painted by
// the renderers is decorative: it is wider than the mark but never part of
// the hit shape.
func (m SiteMark) Hit(p Point) bool {
	return math.Abs(p.X-m.X)+math.Abs(p.Y-m.Y) <= m.R+siteHitTol
}

// SiteMarkCandidates returns the feature IDs of all marks containing p, in
// mark order — the order buildSiteMarks emits them, i.e. record feature
// order, so pick cycling stays deterministic. Marks are deduplicated by
// feature: a composite feature with several visible parts at one point
// counts once for a single overlap target. The result is nil when no mark
// contains p. This is the candidate set behind the repeated-click cycling
// of overlapping site marks (spec §6): Hit and Diamond share the shape, so
// the candidates are exactly the features a tap at p can pick.
func SiteMarkCandidates(marks []SiteMark, p Point) []string {
	var out []string
	seen := make(map[string]bool, len(marks))
	for _, m := range marks {
		if !m.Hit(p) || seen[m.FeatureID] {
			continue
		}
		seen[m.FeatureID] = true
		out = append(out, m.FeatureID)
	}
	return out
}

// buildSiteMarks emits one diamond per visible interval part of every
// site feature: the layer filter (hidden) applies like everywhere else, and
// a join across the origin simply yields a mark per part. place positions
// one interval part: it returns the part to record on the mark (clipped to
// the visible window in the linear view and the details rows), the mark
// centre, and whether the part is visible at all.
func buildSiteMarks(rec *dnadata.Record, selected string, hidden map[string]bool,
	colorOf func(dnadata.Feature) (color.RGBA, bool),
	place func(iv dnadata.Interval) (part dnadata.Interval, x, y float64, ok bool)) []SiteMark {
	if !rec.HasSiteFeatures() {
		return nil
	}
	var out []SiteMark
	for _, f := range rec.Features {
		if !dnadata.IsSiteType(f.Type) || hidden[f.ID] {
			continue // not a site, or the site layer is hidden (spec §6)
		}
		sel := f.ID == selected
		for _, iv := range f.Intervals {
			part, x, y, ok := place(iv)
			if !ok {
				continue // part outside the visible window
			}
			out = append(out, SiteMark{
				FeatureID: f.ID, Part: part, X: x, Y: y, R: SiteMarkR,
				Color: layerColor(f, colorOf), Selected: sel,
			})
		}
	}
	return out
}
