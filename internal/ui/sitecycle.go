package ui

// Deterministic pick cycling for overlapping site marks (spec §6).
//
// Site marks are fixed-size diamonds on a shared site track/row/lane, so
// two site features with nearby coordinates can overlap at one pick point.
// Without a cycle the first mark in record order would win every tap and
// the later features could never be picked. siteCycle resolves this: the
// first tap at a multi-candidate point selects the first candidate, and
// every repeated tap at the same position advances to the next candidate
// in record order, wrapping around. The tooltip shows the multiplicity
// hint (siteOverlapHint), so the overlap is discoverable and every
// imported item at the point can be selected.
//
// The chain breaks — the next tap starts fresh — on any interruption:
//
//   - a tap at another position, or on a single-candidate/empty point;
//   - a candidate-set change (layer toggle, geometry change): the set is
//     compared element-wise on every tap;
//   - a record, mode or widget-size change (siteCycleKey);
//   - an external selection change: the selection must still sit on the
//     candidate the chain last selected;
//   - the pointer leaving the widget (MouseOut).
//
// The selection halo of a site mark is decorative and stays
// non-interactive: the hit shape is the shared diamond
// (mapgeom.SiteMark.Hit), and the candidates are exactly the features a
// tap there can pick.

import (
	"math"

	"fyne.io/fyne/v2"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// siteCycleTol is the position tolerance of a continued chain in logical
// pixels: two clicks a few pixels apart are the same gesture, and any
// point that contains several marks is an overlap anyway.
const siteCycleTol = 2.0

// siteCycleKey is the context a pick chain belongs to: the same record,
// mode and widget size. Any change invalidates the chain.
type siteCycleKey struct {
	rec  *dnadata.Record
	mode Mode
	w, h float64
}

// siteCycle is the pick-chain state of one widget (the map or the details
// panel). Like the rest of the widget it is only touched from the UI
// goroutine.
type siteCycle struct {
	key  siteCycleKey
	pos  fyne.Position
	ids  []string
	idx  int
	used bool
}

// advance resolves one tap at pos over the candidate set cands (the site
// features whose marks contain pos, in deterministic record order; len ≥ 2)
// and returns the ID to select. A continued chain advances to the next
// candidate and wraps around; anything else starts a fresh chain on
// cands[0]. sel is the current selection and participates in the
// continuation check so an external selection change breaks the chain
// instead of cycling away from it.
func (c *siteCycle) advance(key siteCycleKey, pos fyne.Position, cands []string, sel string) string {
	if c.used && c.key == key && nearPos(c.pos, pos) && len(cands) == len(c.ids) &&
		sameIDs(cands, c.ids) && sel == c.ids[c.idx] {
		c.idx = (c.idx + 1) % len(c.ids)
		return c.ids[c.idx]
	}
	c.key, c.pos, c.ids, c.idx, c.used = key, pos, cands, 0, true
	return cands[0]
}

// reset forgets the chain; the next tap starts fresh.
func (c *siteCycle) reset() {
	c.key = siteCycleKey{}
	c.pos = fyne.Position{}
	c.ids = nil
	c.idx = 0
	c.used = false
}

// nearPos reports whether a and b are within the cycling tolerance.
func nearPos(a, b fyne.Position) bool {
	return math.Abs(float64(a.X)-float64(b.X)) <= siteCycleTol &&
		math.Abs(float64(a.Y)-float64(b.Y)) <= siteCycleTol
}

// sameIDs reports whether two candidate sets are element-wise equal.
func sameIDs(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
