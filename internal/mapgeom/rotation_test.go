package mapgeom

// The display-only ring rotation (Options.Angle) turns the whole ring
// geometry about its centre without touching any record, selection,
// search or matching state. These tests pin the two contracts of the view
// angle: the zero angle keeps the canonical layout exactly, and at any
// nonzero angle every ring artifact — arcs, arrow heads, ticks with their
// coordinate labels, site and restriction marks, labels and their hit
// boxes, highlight bands — turns rigidly together, so what is painted at
// a ring position is exactly what HitCircular answers there.

import (
	"math"
	"reflect"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// rotatedPoint turns p about center by dAngle, the rigid motion the view
// angle applies to every ring artifact.
func rotatedPoint(center Point, p Point, dAngle float64) Point {
	a, r := PolarOf(center, p)
	return PointAt(center, a+dAngle, r)
}

// almostPoint compares two logical points within a pixel-fraction.
func almostPoint(p, q Point) bool {
	const tol = 1e-9
	return math.Abs(p.X-q.X) <= tol && math.Abs(p.Y-q.Y) <= tol
}

// almostAngle compares two screen angles modulo 2π within a pixel-fraction
// of a radian.
func almostAngle(a, b float64) bool {
	const tol = 1e-9
	d := math.Mod(a-b, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return math.Min(d, 2*math.Pi-d) <= tol
}

// rotationOptions returns the demo-record options turned by ang.
func rotationOptions(ang float64) Options {
	o := testOptions(800, 600)
	o.Angle = ang
	return o
}

// fullRotationOptions layers the restriction track and display bands on
// top of the demo record so one test covers every ring artifact.
func fullRotationOptions(ang float64) Options {
	o := rotationOptions(ang)
	o.Restriction = restrictionSites()
	o.Highlight = []HighlightReq{
		{Parts: []dnadata.Interval{{Start: 900, End: 1100}}},
		{Parts: []dnadata.Interval{{Start: 2350, End: 2450}}, Current: true},
	}
	o.Nav = []HighlightReq{{Parts: []dnadata.Interval{{Start: 0, End: 120}}, Current: true}}
	return o
}

// TestCircularRotationZeroKeepsCanonicalLayout pins the no-drift half of
// the contract: with the zero angle every ring artifact keeps its exact
// canonical position — the geometry of the viewer the whole existing test
// suite pins, bit for bit: adding the normalised zero angle is exact.
func TestCircularRotationZeroKeepsCanonicalLayout(t *testing.T) {
	rec := demoRecord()
	l := LayoutCircular(rec, "C", fullRotationOptions(0))
	// Tick angles are the canonical BPAngle values exactly.
	for _, tk := range l.Ticks {
		if want := BPAngle(tk.BP, rec.Length()); tk.Angle != want {
			t.Fatalf("tick bp %d angle %v is not the canonical %v", tk.BP, tk.Angle, want)
		}
	}
	// Arc start angles likewise: the bands sit where they always sat.
	for _, a := range l.Arcs {
		if want := BPAngle(a.Part.Start, rec.Length()); a.StartAngle != want {
			t.Fatalf("arc %s start angle %v is not the canonical %v", a.FeatureID, a.StartAngle, want)
		}
	}
	// The display bands of the canonical request sit at their canonical
	// angles too.
	if len(l.Highlight) == 0 || len(l.Nav) == 0 {
		t.Fatal("the layered canonical layout should carry the highlight bands")
	}
	for _, h := range l.Highlight {
		if h.Current {
			continue
		}
		// The plain request {900, 1100} keeps its canonical angular span.
		if want := BPAngle(900, rec.Length()); !almostAngle(h.StartAngle, want) {
			t.Fatalf("plain highlight band start %v is not the canonical %v", h.StartAngle, want)
		}
	}
	// Centre text and centre never turn: they name the record.
	bare := LayoutCircular(rec, "C", testOptions(800, 600))
	if !reflect.DeepEqual(l.CenterText, bare.CenterText) || l.Center != bare.Center {
		t.Fatal("centre text or centre moved with the view angle")
	}
}

// TestCircularRotationTurnsArcsHeadsAndHits pins the rigid turn at a
// nonzero angle: every arc and arrow head lands at the rotated position,
// HitCircular answers the feature at the rotated ring position (and no
// longer at the canonical one), so paint and hit travel together.
func TestCircularRotationTurnsArcsHeadsAndHits(t *testing.T) {
	rec := demoRecord()
	const ang = math.Pi / 2
	canon := LayoutCircular(rec, "", testOptions(800, 600))
	rot := LayoutCircular(rec, "", rotationOptions(ang))
	if len(canon.Arcs) != len(rot.Arcs) {
		t.Fatalf("rotation changed the arc count: %d vs %d", len(canon.Arcs), len(rot.Arcs))
	}
	for i := range canon.Arcs {
		c, r := canon.Arcs[i], rot.Arcs[i]
		if c.FeatureID != r.FeatureID || c.Lane != r.Lane || c.Part != r.Part ||
			c.R0 != r.R0 || c.R1 != r.R1 || c.Color != r.Color || c.Selected != r.Selected {
			t.Fatalf("arc %d lost its identity under rotation", i)
		}
		// The angular span is untouched: the turn moves the band, it does
		// not stretch it.
		if math.Abs((c.EndAngle-c.StartAngle)-(r.EndAngle-r.StartAngle)) > 1e-9 {
			t.Fatalf("arc %d span changed under rotation", i)
		}
		if !almostAngle(r.StartAngle, c.StartAngle+ang) || !almostAngle(r.EndAngle, c.EndAngle+ang) {
			t.Fatalf("arc %d angles did not turn by the view angle", i)
		}
		// The arrow head turns rigidly with the band.
		if len(c.Head) != len(r.Head) {
			t.Fatalf("arc %d head vertex count changed under rotation", i)
		}
		for k := range c.Head {
			if want := rotatedPoint(rot.Center, c.Head[k], ang); !almostPoint(r.Head[k], want) {
				t.Fatalf("arc %d head vertex %d did not turn rigidly: got %v want %v", i, k, r.Head[k], want)
			}
		}
		// Hit at the rotated band midpoint selects the feature ...
		p := pointInArc(rot, r)
		if id, ok := HitCircular(rot, p); !ok || id != r.FeatureID {
			t.Fatalf("hit at rotated arc %d midpoint returned (%q, %v), want %q", i, id, ok, r.FeatureID)
		}
	}
	// ... while the canonical position of a turned feature no longer hits
	// it: the targets moved with the picture.
	cid := "C"
	var canonMid Point
	for _, a := range canon.Arcs {
		if a.FeatureID == cid {
			canonMid = pointInArc(canon, a)
			break
		}
	}
	if id, ok := HitCircular(rot, canonMid); ok && id == cid {
		t.Fatalf("feature %s still hit at its canonical position after rotation", cid)
	}
}

// TestCircularRotationTicksTurnWithStableLabels pins that the coordinate
// labels keep naming the same bases while their angles turn with the ring:
// BP numbers and label text are record state, their drawn position is not.
func TestCircularRotationTicksTurnWithStableLabels(t *testing.T) {
	rec := demoRecord()
	const ang = 1.1
	canon := LayoutCircular(rec, "", testOptions(800, 600))
	rot := LayoutCircular(rec, "", rotationOptions(ang))
	if len(canon.Ticks) != len(rot.Ticks) {
		t.Fatalf("rotation changed the tick count")
	}
	labeled := 0
	for i := range canon.Ticks {
		c, r := canon.Ticks[i], rot.Ticks[i]
		if c.BP != r.BP || c.Label != r.Label || c.Major != r.Major {
			t.Fatalf("tick %d lost its coordinate under rotation", i)
		}
		if !almostAngle(r.Angle, c.Angle+ang) {
			t.Fatalf("tick %d angle did not turn by the view angle", i)
		}
		if r.Label != "" {
			labeled++
		}
	}
	if labeled == 0 {
		t.Fatal("the demo ring should carry labeled ticks")
	}
}

// TestCircularRotationLabelsStayReadable pins the label half of the
// contract: on-arc labels keep their drawn angle rule at the rotated
// position — their hit box stays the exact bounding box of the rotated
// text at the rotated anchor — and callout labels stay horizontal with
// their leader turning to the rotated anchor, so the label a user reads
// names the band under it and the label hit box matches what is painted.
func TestCircularRotationLabelsStayReadable(t *testing.T) {
	rec := demoRecord()
	const ang = 1.1
	canon := LayoutCircular(rec, "", testOptions(800, 600))
	rot := LayoutCircular(rec, "", rotationOptions(ang))
	// On-arc labels are placed rigidly and the arc-collision omission judges
	// the same geometry in both views, so their set cannot change under
	// rotation. Callout boxes sit in screen space — the side of the leader
	// end flips with cos(mid) — so the same omission may hide a callout at
	// one view angle and keep it at another; callout presence is matched per
	// feature, never by count.
	for _, cl := range canon.Labels {
		if !cl.OnArc {
			continue
		}
		found := false
		for _, rl := range rot.Labels {
			if rl.FeatureID == cl.FeatureID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("on-arc label %q dropped under rotation", cl.FeatureID)
		}
	}
	onArc, callouts := 0, 0
	for _, rl := range rot.Labels {
		var cl *Label
		for i := range canon.Labels {
			if canon.Labels[i].FeatureID == rl.FeatureID {
				cl = &canon.Labels[i]
				break
			}
		}
		if cl == nil {
			// A callout kept here although the canonical view drops it: the
			// screen-space side flip moved its box clear of the competing arc
			// (or onto it). Only the angle-independent readability rules
			// apply; the rigid-turn rules need the canonical counterpart.
			if rl.OnArc {
				t.Fatalf("on-arc label %q appeared under rotation without its canonical counterpart", rl.FeatureID)
			}
			if rl.Angle != 0 || len(rl.Leader) != 2 || !rl.Box.Contains(rl.Center) {
				t.Fatalf("rotated-only callout %q lost its readability rules", rl.FeatureID)
			}
			leaderMid := Point{(rl.Leader[0].X + rl.Leader[1].X) / 2, (rl.Leader[0].Y + rl.Leader[1].Y) / 2}
			if id, ok := HitCircular(rot, leaderMid); !ok || id != rl.FeatureID {
				t.Fatalf("hit at callout leader %q midpoint returned (%q, %v)", rl.FeatureID, id, ok)
			}
			callouts++
			continue
		}
		if rl.Text != cl.Text || rl.Selected != cl.Selected || rl.OnArc != cl.OnArc {
			t.Fatalf("label %q identity changed under rotation", rl.FeatureID)
		}
		if rl.OnArc {
			onArc++
			// The anchor turns rigidly ...
			if want := rotatedPoint(rot.Center, cl.Center, ang); !almostPoint(rl.Center, want) {
				t.Fatalf("on-arc label %q centre did not turn rigidly", rl.FeatureID)
			}
			// ... and the drawn angle follows the same readability rule at
			// the rotated mid: tangent direction, flipped upright in the
			// bottom half of the ring.
			var mid float64
			for _, a := range rot.Arcs {
				if a.FeatureID == rl.FeatureID {
					mid = (a.StartAngle + a.EndAngle) / 2
					break
				}
			}
			wantAngle := mid + math.Pi/2
			if math.Sin(mid) > 0 {
				wantAngle += math.Pi
			}
			if !almostAngle(rl.Angle, wantAngle) {
				t.Fatalf("on-arc label %q angle %v does not follow the rotated tangent %v", rl.FeatureID, rl.Angle, wantAngle)
			}
			// The hit box is the exact bounding box of the rotated text at
			// the rotated anchor: what HitCircular answers is what paints.
			tw, th := runeMeasurer{}.Measure(rl.Text)
			wantBox := textBox(rl.Center, tw, th, rl.Angle)
			if !almostPoint(Point{wantBox.X0, wantBox.Y0}, Point{rl.Box.X0, rl.Box.Y0}) ||
				!almostPoint(Point{wantBox.X1, wantBox.Y1}, Point{rl.Box.X1, rl.Box.Y1}) {
				t.Fatalf("on-arc label %q hit box is not the rotated text box", rl.FeatureID)
			}
			if !rl.Box.Contains(rl.Center) {
				t.Fatalf("on-arc label %q box does not contain its anchor", rl.FeatureID)
			}
		} else {
			callouts++
			// Callout labels stay horizontal and their box contains the
			// anchor; the leader turns to the rotated ring position, and a
			// point on the leader hits the feature (the leader is a hit
			// target like anywhere else).
			if rl.Angle != 0 {
				t.Fatalf("callout label %q must stay horizontal, got angle %v", rl.FeatureID, rl.Angle)
			}
			if len(rl.Leader) != 2 || len(cl.Leader) != 2 {
				t.Fatalf("callout label %q lost its leader", rl.FeatureID)
			}
			cAng, cRad := PolarOf(canon.Center, cl.Leader[0])
			rAng, rRad := PolarOf(rot.Center, rl.Leader[0])
			if !almostAngle(rAng, cAng+ang) || math.Abs(rRad-cRad) > 1e-9 {
				t.Fatalf("callout leader %q did not turn rigidly", rl.FeatureID)
			}
			leaderMid := Point{(rl.Leader[0].X + rl.Leader[1].X) / 2, (rl.Leader[0].Y + rl.Leader[1].Y) / 2}
			if id, ok := HitCircular(rot, leaderMid); !ok || id != rl.FeatureID {
				t.Fatalf("hit at callout leader %q midpoint returned (%q, %v)", rl.FeatureID, id, ok)
			}
			if !rl.Box.Contains(rl.Center) {
				t.Fatalf("callout label %q box does not contain its anchor", rl.FeatureID)
			}
		}
	}
	if onArc == 0 || callouts == 0 {
		t.Fatalf("the demo ring should carry both label kinds: %d on-arc, %d callouts", onArc, callouts)
	}
}

// TestCircularRotationMarksTurnRigidly pins that the site diamonds and the
// restriction diamonds turn with the ring: their centres land at the
// rotated position at the same radius, and the shared diamond hit shape
// answers at the rotated centre.
func TestCircularRotationMarksTurnRigidly(t *testing.T) {
	rec := siteRecord()
	const ang = 1.1
	canonOpts := testOptions(800, 600)
	canonOpts.Restriction = restrictionSites()
	canon := LayoutCircular(rec, "", canonOpts)
	opts := rotationOptions(ang)
	opts.Restriction = restrictionSites()
	rot := LayoutCircular(rec, "", opts)
	if len(canon.Sites) != len(rot.Sites) {
		t.Fatalf("rotation changed the site mark count")
	}
	for i := range canon.Sites {
		c, r := canon.Sites[i], rot.Sites[i]
		if c.FeatureID != r.FeatureID || c.Part != r.Part || c.R != r.R {
			t.Fatalf("site mark %d lost its identity under rotation", i)
		}
		if want := rotatedPoint(rot.Center, Point{c.X, c.Y}, ang); !almostPoint(Point{r.X, r.Y}, want) {
			t.Fatalf("site mark %d did not turn rigidly", i)
		}
		if !r.Hit(Point{r.X, r.Y}) {
			t.Fatalf("site mark %d does not hit its own centre", i)
		}
		if id, ok := HitCircular(rot, Point{r.X, r.Y}); !ok || id != r.FeatureID {
			t.Fatalf("hit at rotated site mark %d centre returned (%q, %v)", i, id, ok)
		}
	}
	if len(canon.Restrictions) == 0 || len(rot.Restrictions) != len(canon.Restrictions) {
		t.Fatalf("rotation changed the restriction mark count: %d vs %d", len(canon.Restrictions), len(rot.Restrictions))
	}
	for i := range canon.Restrictions {
		c, r := canon.Restrictions[i], rot.Restrictions[i]
		if c.Enzyme != r.Enzyme || c.Part != r.Part {
			t.Fatalf("restriction mark %d lost its identity under rotation", i)
		}
		if want := rotatedPoint(rot.Center, Point{c.X, c.Y}, ang); !almostPoint(Point{r.X, r.Y}, want) {
			t.Fatalf("restriction mark %d did not turn rigidly", i)
		}
	}
}

// TestCircularRotationWrapAndSeam pins the wrap behaviour of the view
// angle: angles equal modulo 2π describe the same view (hits and heads
// agree), and a ring turned through the atan2 seam at ±π still hits at
// the positions it paints.
func TestCircularRotationWrapAndSeam(t *testing.T) {
	rec := demoRecord()
	base := rotationOptions(0.3)
	wrapped := rotationOptions(0.3 + 2*math.Pi)
	negative := rotationOptions(0.3 - 2*math.Pi)
	lBase := LayoutCircular(rec, "", base)
	lWrap := LayoutCircular(rec, "", wrapped)
	lNeg := LayoutCircular(rec, "", negative)
	if len(lBase.Arcs) != len(lWrap.Arcs) || len(lBase.Arcs) != len(lNeg.Arcs) {
		t.Fatal("the wrapped angles changed the arc count")
	}
	for i := range lBase.Arcs {
		for k := range lBase.Arcs[i].Head {
			if !almostPoint(lWrap.Arcs[i].Head[k], lBase.Arcs[i].Head[k]) ||
				!almostPoint(lNeg.Arcs[i].Head[k], lBase.Arcs[i].Head[k]) {
				t.Fatalf("arc %d head differs between equal angles modulo 2π", i)
			}
		}
	}
	// Hit agreement across the whole wrapped family at the rotated band
	// midpoints.
	for i, a := range lBase.Arcs {
		id, ok := HitCircular(lWrap, pointInArc(lWrap, a))
		if !ok || id != a.FeatureID {
			t.Fatalf("wrapped layout misses arc %d at its own rotated midpoint", i)
		}
	}
	// Seam: a ring turned by ≈π puts bands across the atan2 branch cut;
	// the hits must still answer exactly where the bands paint.
	turned := LayoutCircular(rec, "", rotationOptions(math.Pi-0.05))
	for i, a := range turned.Arcs {
		mid := (a.StartAngle + a.EndAngle) / 2
		p := PointAt(turned.Center, mid, (a.R0+a.R1)/2)
		if id, ok := HitCircular(turned, p); !ok || id != a.FeatureID {
			t.Fatalf("seam layout misses arc %d at its midpoint (%v, %v)", i, id, ok)
		}
	}
}

// TestCircularRotationHighlightBandsTurn pins that the display-only search
// and jump bands turn with the ring — angles shift by the view angle,
// spans and radii stay, a full-turn band stays a full turn — while their
// record-space meaning and the selection model stay untouched.
func TestCircularRotationHighlightBandsTurn(t *testing.T) {
	rec := demoRecord()
	const ang = 1.1
	canon := LayoutCircular(rec, "", fullRotationOptions(0))
	rot := LayoutCircular(rec, "", fullRotationOptions(ang))
	if len(canon.Highlight) != len(rot.Highlight) || len(canon.Nav) != len(rot.Nav) {
		t.Fatal("rotation changed the highlight band counts")
	}
	check := func(name string, c, r []RingHighlight) {
		for i := range c {
			if c[i].R0 != r[i].R0 || c[i].R1 != r[i].R1 || c[i].Current != r[i].Current {
				t.Fatalf("%s band %d radius or current flag moved under rotation", name, i)
			}
			if math.Abs((c[i].EndAngle-c[i].StartAngle)-(r[i].EndAngle-r[i].StartAngle)) > 1e-9 {
				t.Fatalf("%s band %d span changed under rotation", name, i)
			}
			if !almostAngle(r[i].StartAngle, c[i].StartAngle+ang) || !almostAngle(r[i].EndAngle, c[i].EndAngle+ang) {
				t.Fatalf("%s band %d angles did not turn by the view angle", name, i)
			}
		}
	}
	check("highlight", canon.Highlight, rot.Highlight)
	check("nav", canon.Nav, rot.Nav)
	// A request covering the whole record stays exactly one turn after the
	// rotation: the annulus polygon must keep closing cleanly.
	full := Options{Width: 800, Height: 600, Measure: runeMeasurer{}, Angle: ang,
		Nav: []HighlightReq{{Parts: []dnadata.Interval{{Start: 0, End: rec.Length()}}, Current: true}}}
	l := LayoutCircular(rec, "", full)
	if len(l.Nav) != 1 {
		t.Fatalf("full-record request produced %d bands", len(l.Nav))
	}
	if span := l.Nav[0].EndAngle - l.Nav[0].StartAngle; math.Abs(span-2*math.Pi) > 1e-9 {
		t.Fatalf("full-turn band span %v is not one turn under rotation", span)
	}
}

// TestLinearLayoutIgnoresRotationAngle pins that the view angle is a ring
// concept only: the linear layout is field-for-field identical with or
// without it.
func TestLinearLayoutIgnoresRotationAngle(t *testing.T) {
	rec := demoRecord()
	view := FullView(rec.Length())
	plain := LayoutLinear(rec, "C", view, testOptions(900, 700))
	turned := testOptions(900, 700)
	turned.Angle = 1.1
	if !reflect.DeepEqual(plain, LayoutLinear(rec, "C", view, turned)) {
		t.Fatal("the linear layout changed with the ring view angle")
	}
}
