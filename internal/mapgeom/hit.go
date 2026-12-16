package mapgeom

import "math"

// Hit tolerance for thin elements (callout leaders), logical pixels.
const hitLeaderTol = 4.0

// HitCircular returns the feature under a logical point of the circular
// layout. Visible parts in hit order: arrow heads, band bodies, site marks,
// callout leaders and labels. The band test uses BodyStartAngle/BodyEndAngle,
// so the gap beside an arrow head misses exactly as it looks. The returned ID
// selects the whole feature, including all parts of a join across the ring
// origin.
func HitCircular(l *CircularLayout, p Point) (string, bool) {
	for _, a := range l.Arcs {
		if len(a.Head) > 0 && pointInTriangle(p, a.Head) {
			return a.FeatureID, true
		}
	}
	for _, a := range l.Arcs {
		if a.R0-1 <= radiusOf(l, p) && radiusOf(l, p) <= a.R1+1 {
			ang, _ := PolarOf(l.Center, p)
			if AngleInside(ang, a.BodyStartAngle, a.BodyEndAngle) {
				return a.FeatureID, true
			}
		}
	}
	// Site marks (spec §6) sit on their own track outside the generic
	// lanes: the shared diamond shape decides, painting and hitting alike.
	for _, m := range l.Sites {
		if m.Hit(p) {
			return m.FeatureID, true
		}
	}
	for _, lab := range l.Labels {
		if len(lab.Leader) == 2 && distToSegment(p, lab.Leader[0], lab.Leader[1]) <= hitLeaderTol {
			return lab.FeatureID, true
		}
	}
	for _, lab := range l.Labels {
		if lab.Box.Contains(p) {
			return lab.FeatureID, true
		}
	}
	return "", false
}

// HitLinear returns the feature under a logical point of the linear layout.
// Arrow heads, clipped bands and site marks are tested before labels.
func HitLinear(l *LinearLayout, p Point) (string, bool) {
	if p.X < l.Plot.X0-2 || p.X > l.Plot.X1+2 {
		return "", false
	}
	for _, a := range l.Arrows {
		if len(a.Head) > 0 && pointInTriangle(p, a.Head) {
			return a.FeatureID, true
		}
	}
	for _, a := range l.Arrows {
		if p.X >= a.BodyX0 && p.X <= a.BodyX1 && p.Y >= a.Y0 && p.Y <= a.Y1 {
			return a.FeatureID, true
		}
	}
	// Site marks (spec §6) sit on their own row below the generic tracks:
	// the shared diamond shape decides, painting and hitting alike.
	for _, m := range l.Sites {
		if m.Hit(p) {
			return m.FeatureID, true
		}
	}
	for _, lab := range l.Labels {
		if lab.Box.Contains(p) {
			return lab.FeatureID, true
		}
	}
	return "", false
}

// HitDetailBands returns the feature under a logical point of the
// details-panel band layout. Bands of one row sit on separate lanes and
// rows never overlap vertically, so the first containing band is the only
// hit. Heads, continuation notches and labels are decorations inside the
// band bounds and need no separate test. Site marks (spec §6) sit on their
// own lane below the generic bands and share the diamond hit shape with
// their paint. The returned ID selects the whole feature, including every
// visible part of a join.
func HitDetailBands(rows []DetailBandRow, p Point) (string, bool) {
	for ri := range rows {
		for bi := range rows[ri].Bands {
			b := &rows[ri].Bands[bi]
			if p.X >= b.X0 && p.X <= b.X1 && p.Y >= b.Y0 && p.Y <= b.Y1 {
				return b.FeatureID, true
			}
		}
		for si := range rows[ri].Sites {
			if rows[ri].Sites[si].Hit(p) {
				return rows[ri].Sites[si].FeatureID, true
			}
		}
	}
	return "", false
}

func radiusOf(l *CircularLayout, p Point) float64 {
	_, r := PolarOf(l.Center, p)
	return r
}

// DetailSiteCandidates returns the feature IDs of the site marks containing
// p within the details-panel band rows, in row order and deduplicated by
// feature (a composite feature counts once per overlap target). It mirrors
// HitDetailBands exactly: a point over a generic band keeps the band as the
// pick target and yields no candidates, so site cycling only ever happens
// on points whose sole hit targets are site marks.
func DetailSiteCandidates(rows []DetailBandRow, p Point) []string {
	for ri := range rows {
		for bi := range rows[ri].Bands {
			b := &rows[ri].Bands[bi]
			if p.X >= b.X0 && p.X <= b.X1 && p.Y >= b.Y0 && p.Y <= b.Y1 {
				return nil // a generic band keeps its priority
			}
		}
	}
	var out []string
	seen := make(map[string]bool)
	for ri := range rows {
		for si := range rows[ri].Sites {
			m := &rows[ri].Sites[si]
			if m.Hit(p) && !seen[m.FeatureID] {
				seen[m.FeatureID] = true
				out = append(out, m.FeatureID)
			}
		}
	}
	return out
}

// pointInTriangle is the standard sign test of a point against a triangle.
func pointInTriangle(p Point, tri []Point) bool {
	if len(tri) != 3 {
		return false
	}
	d1 := sign(p, tri[0], tri[1])
	d2 := sign(p, tri[1], tri[2])
	d3 := sign(p, tri[2], tri[0])
	hasNeg := d1 < 0 || d2 < 0 || d3 < 0
	hasPos := d1 > 0 || d2 > 0 || d3 > 0
	return !(hasNeg && hasPos)
}

func sign(p, a, b Point) float64 {
	return (p.X-b.X)*(a.Y-b.Y) - (a.X-b.X)*(p.Y-b.Y)
}

// distToSegment returns the distance from p to the segment a-b.
func distToSegment(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	len2 := dx*dx + dy*dy
	if len2 == 0 {
		return math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / len2
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy))
}
