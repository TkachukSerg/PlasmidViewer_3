// Package seqsearch finds exact DNA substring matches of a user query in
// a record's stored sequence (spec §7). It is pure: no UI, no rendering.
//
// The query is restricted to the letters A, C, G, T (case-insensitive);
// surrounding whitespace is ignored. Matching is exact: ambiguous bases
// stored in the record (for example N) never act as wildcards, because a
// query base is only ever equal to the very same base.
package seqsearch

import (
	"fmt"
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// QueryCharError is the typed cause of a rejected sequence-search query:
// the first character outside the A/C/G/T alphabet. UI layers match the
// cause and render their own localized wording instead of matching the
// message text; Error keeps the package's legacy Russian message for
// callers that only need a string.
type QueryCharError struct {
	// Char is the rejected character: one byte of the trimmed query.
	Char byte
}

// Error returns the legacy Russian rejection message.
func (e *QueryCharError) Error() string {
	return fmt.Sprintf("допустимы только буквы A, C, G, T; найден символ %q", e.Char)
}

// Normalize trims the whitespace around raw and validates the remaining
// query: only the letters A, C, G, T in either case are allowed. The
// returned query is uppercase; an empty result means the user typed only
// whitespace, which callers treat as «clear the search». Any other
// character is rejected with a *QueryCharError carrying the rejected
// character.
func Normalize(raw string) (string, error) {
	q := strings.TrimSpace(raw)
	for i := 0; i < len(q); i++ {
		switch q[i] {
		case 'A', 'C', 'G', 'T', 'a', 'c', 'g', 't':
		default:
			return "", &QueryCharError{Char: q[i]}
		}
	}
	return strings.ToUpper(q), nil
}

// Match is one logical search hit: a single distinct start position in
// record coordinates. Parts holds the drawn pieces of the match — one
// interval for a match inside the record, two when a circular match wraps
// across the origin ([Start, L) and [0, remainder)). Every start position
// appears exactly once, no matter how many parts it has.
type Match struct {
	Start int
	Parts []dnadata.Interval
}

// Find returns every overlapping occurrence of query (already normalized
// by Normalize) in the record's stored sequence, ordered by start.
//
// The search always walks the stored text forward, case-insensitively.
// The topology comes from the record, never from the display mode: a
// circular record allows one occurrence to wrap across the origin, a
// linear record never does — even when it is displayed as a ring. A query
// longer than the record cannot match and yields no results; an empty
// query likewise yields none.
func Find(rec *dnadata.Record, query string) []Match {
	qLen := len(query)
	L := rec.Length()
	if qLen == 0 || qLen > L {
		return nil
	}
	// The stored text is searched case-insensitively; the record's bases
	// are uppercased once so the comparison stays a plain byte equality.
	hay := strings.ToUpper(rec.Sequence)
	circular := rec.Topology == dnadata.TopologyCircular
	if circular {
		// One wrap across the origin: appending the query-length prefix
		// makes wrapped occurrences visible to the same forward scan.
		// The doubled tail can only produce starts < L, so every distinct
		// start is still found exactly once.
		hay = hay + hay[:qLen-1]
	}
	var out []Match
	limit := L - qLen
	if circular {
		limit = L - 1
	}
	from := 0
	for from <= limit {
		i := strings.Index(hay[from:], query)
		if i < 0 {
			break
		}
		s := from + i
		if s >= L {
			break
		}
		m := Match{Start: s}
		if circular && s+qLen > L {
			m.Parts = []dnadata.Interval{{Start: s, End: L}, {Start: 0, End: qLen - (L - s)}}
		} else {
			m.Parts = []dnadata.Interval{{Start: s, End: s + qLen}}
		}
		out = append(out, m)
		from = s + 1
	}
	return out
}
