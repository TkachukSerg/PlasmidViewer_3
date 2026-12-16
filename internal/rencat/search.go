package rencat

import (
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// Hit is one recognition-site occurrence of one enzyme: a single result
// per start position, with every part of its span. Overlapping occurrences
// at different starts are all reported; the same start is reported once
// even when a palindromic motif matches both orientations.
type Hit struct {
	// Enzyme is the catalog name of the enzyme.
	Enzyme string
	// Start is the zero-based forward-strand position of the first base of
	// the matched window.
	Start int
	// Parts are the matched window's intervals: one for a match that fits
	// inside the sequence, two for a circular wrap (the second part starts
	// at 0). Linear records never wrap.
	Parts []dnadata.Interval
	// Reverse marks a match found in the reverse-complement orientation of
	// the window. Palindromic motifs match forward and reverse at the same
	// window; the forward orientation wins and Reverse stays false.
	Reverse bool
}

// ReverseComplement returns the reverse complement of a validated
// A/C/G/T motif.
func ReverseComplement(motif string) string {
	var b strings.Builder
	b.Grow(len(motif))
	for i := len(motif) - 1; i >= 0; i-- {
		switch motif[i] {
		case 'A':
			b.WriteByte('T')
		case 'T':
			b.WriteByte('A')
		case 'G':
			b.WriteByte('C')
		case 'C':
			b.WriteByte('G')
		default:
			// Validated motifs contain no other bases; an unvalidated one
			// simply matches nothing.
			return ""
		}
	}
	return b.String()
}

// Find returns every occurrence of motif in the record sequence: one hit
// per start position, in ascending start order, overlapping matches
// included. A circular record wraps the last motif length bases into the
// first ones; a wrapped match is one hit with two Parts, never two hits.
// An empty, unsupported-alphabet or longer-than-the-sequence motif
// produces no hits. The record is only read, never modified.
func Find(rec *dnadata.Record, motif string) []Hit {
	if rec == nil || motif == "" || len(motif) > rec.Length() {
		return nil
	}
	n := len(motif)
	rc := ReverseComplement(motif)
	if rc == "" {
		return nil
	}
	circular := rec.Topology == dnadata.TopologyCircular
	L := rec.Length()
	// The last legal start: a circular record tries every position (the
	// window may wrap); a linear record stops where the whole window fits.
	last := L - 1
	if !circular {
		last = L - n
	}
	if last < 0 {
		return nil
	}
	var hits []Hit
	win := make([]byte, n)
	seq := rec.Sequence
	for s := 0; s <= last; s++ {
		for i := 0; i < n; i++ {
			pos := s + i
			if pos >= L {
				pos -= L
			}
			win[i] = seq[pos]
		}
		var matched, reverse bool
		if string(win) == motif {
			matched = true
		} else if string(win) == rc {
			matched, reverse = true, true
		}
		if !matched {
			continue
		}
		h := Hit{Enzyme: "", Start: s, Reverse: reverse}
		if circular && s+n > rec.Length() {
			h.Parts = []dnadata.Interval{{Start: s, End: rec.Length()}, {Start: 0, End: s + n - rec.Length()}}
		} else {
			h.Parts = []dnadata.Interval{{Start: s, End: s + n}}
		}
		hits = append(hits, h)
	}
	return hits
}

// FindAll returns the hits of every enzyme whose visible(name) reports
// true, in catalog order and then ascending start order within one enzyme.
// It is the deterministic hit source of the restriction layer.
func (c *Catalog) FindAll(rec *dnadata.Record, visible func(name string) bool) []Hit {
	if c == nil {
		return nil
	}
	var out []Hit
	for _, e := range c.Enzymes {
		if visible != nil && !visible(e.Name) {
			continue
		}
		for _, h := range Find(rec, e.Motif) {
			h.Enzyme = e.Name
			out = append(out, h)
		}
	}
	return out
}
