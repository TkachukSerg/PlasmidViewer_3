// Package dnadata holds the pure data model of a DNA record: sequence,
// topology, and annotated features. It has no rendering or UI dependencies.
//
// Coordinates follow the project convention: half-open intervals [Start, End)
// with a zero-based start, while the user interface converts to one-based
// inclusive coordinates when displaying them.
package dnadata

import "image/color"

// Topology describes how the two ends of a sequence are connected.
type Topology int

const (
	// TopologyLinear means the sequence has two free ends.
	TopologyLinear Topology = iota
	// TopologyCircular means the sequence closes into a ring; the last
	// base is adjacent to the first base.
	TopologyCircular
)

// Direction is the biological strand orientation of a feature, stored
// separately from its intervals.
type Direction int

const (
	// DirectionUnknown means the orientation is not defined; the map draws
	// such a feature without an arrow head.
	DirectionUnknown Direction = iota
	// DirectionForward follows the stored sequence order.
	DirectionForward
	// DirectionReverse runs against the stored sequence order.
	DirectionReverse
)

// CodonStart values of Feature.CodonStart, the explicit /codon_start
// metadata of an imported CDS. The GenBank format defines the qualifier as
// 1, 2 or 3 — the number of bases to skip at the start of the feature's
// first base before the first complete codon — and defaults it to 1 when
// absent. CodonStartAbsent marks a missing qualifier (the format default
// applies), CodonStartInvalid marks a value that is unusable; neither is
// ever inferred from anything else.
const (
	// CodonStartAbsent is the zero value: the /codon_start qualifier is
	// missing and the format default of 1 applies.
	CodonStartAbsent = 0
	// CodonStartInvalid marks an imported /codon_start value that is not
	// 1, 2 or 3. Consumers must not correct or guess past it.
	CodonStartInvalid = -1
)

// Interval is a half-open base range [Start, End) in zero-based record
// coordinates. Start < End always holds; a feature that wraps a circular
// record is represented by several Intervals, not by one wrapping Interval.
type Interval struct {
	Start int
	End   int
}

// Len returns the number of bases in the interval.
func (iv Interval) Len() int { return iv.End - iv.Start }

// Overlaps reports whether two non-wrapping intervals share at least one base.
func (iv Interval) Overlaps(other Interval) bool {
	return iv.Start < other.End && other.Start < iv.End
}

// Contains reports whether the zero-based base position lies inside the interval.
func (iv Interval) Contains(pos int) bool {
	return pos >= iv.Start && pos < iv.End
}

// Feature is one annotated region. Composite features (for example a join
// across the ring origin) keep several Intervals in one object; all parts
// share the same identity, colour and direction.
type Feature struct {
	// ID is a stable identifier used for selection and hit testing.
	ID string
	// Name is the user visible label, e.g. «Участок A».
	Name string
	// Type is the feature type from the source file, e.g. GenBank's «CDS»
	// or «gene»; producers without a source type (the demo record) leave
	// it empty. It is annotation metadata searched by the annotation
	// search (spec §3) and read by the layout only to classify the
	// explicit already-annotated site layer (spec §6, IsSiteType):
	// generic lane assignment, colour and hit testing never read it.
	Type string
	// Direction is the strand orientation, independent of the intervals.
	Direction Direction
	// Intervals are the feature's parts: every interval is non-wrapping
	// and the parts do not overlap. Compound features keep the order of
	// the source location's parts (file order for parsed GenBank), which
	// TerminalPart refers to.
	Intervals []Interval
	// TerminalPart is the index into Intervals of the part that carries
	// the arrow head — the biological terminal part of the feature. It
	// follows the order of the location parts: the last part for a
	// forward feature, the first part when the whole location is
	// complemented. Single-part features use 0; producers of compound
	// features must set it explicitly — the map never guesses it from the
	// geometry. Features with unknown direction carry no head regardless.
	TerminalPart int
	// Color is the stable map and details colour of this feature.
	Color color.RGBA
	// FivePrimePartial and ThreePrimePartial are the GenBank partial
	// markers (<N and >N) of the feature's location. They carry no strand
	// meaning and do not change the intervals.
	FivePrimePartial  bool
	ThreePrimePartial bool
	// Translation is the raw text of the source /translation qualifier,
	// kept as passive metadata exactly as the parser supplied it: no
	// derivation, no character substitutions, no sequence analysis. It is
	// empty when the source carries no such qualifier. The «О записи»
	// card shows it read-only for a selected CDS feature, and the details
	// panel places it on the coordinate ruler of the selected CDS as the
	// imported protein track (mapgeom.ProteinTrackLayout).
	Translation string
	// CodonStart is the imported /codon_start metadata: 1, 2 or 3 when
	// the qualifier is present and valid, CodonStartAbsent when it is
	// missing (the GenBank default of 1 applies) and CodonStartInvalid
	// for any other value. It is the only explicit offset information of
	// the translation; nothing derives or repairs it.
	CodonStart int
	// StrandMixed marks a location whose parts carry conflicting strand
	// markers (a join with a complemented part that reaches the model).
	// The file order of the parts then does not determine the biological
	// reading order of the feature, so no track may assume one; simple
	// and uniformly complemented locations (complement(join(...))) keep
	// it false.
	StrandMixed bool
}

// TotalLength sums the lengths of all intervals.
func (f Feature) TotalLength() int {
	n := 0
	for _, iv := range f.Intervals {
		n += iv.Len()
	}
	return n
}

// Contains reports whether any interval of the feature contains pos.
func (f Feature) Contains(pos int) bool {
	for _, iv := range f.Intervals {
		if iv.Contains(pos) {
			return true
		}
	}
	return false
}

// Record is one DNA entry: a sequence plus its annotations.
type Record struct {
	Name     string
	Topology Topology
	Sequence string
	Features []Feature
}

// Length returns the sequence length in bases.
func (r *Record) Length() int { return len(r.Sequence) }

// FeatureByID returns the feature with the given ID, if any.
func (r *Record) FeatureByID(id string) (Feature, bool) {
	for _, f := range r.Features {
		if f.ID == id {
			return f, true
		}
	}
	return Feature{}, false
}

// ComplementBase returns the complementary DNA base. Non-IUPAC-DNA bases map
// to 'N' so callers always get a valid base back.
func ComplementBase(b byte) byte {
	switch b {
	case 'A':
		return 'T'
	case 'T':
		return 'A'
	case 'G':
		return 'C'
	case 'C':
		return 'G'
	case 'N':
		return 'N'
	default:
		return 'N'
	}
}

// Complement returns the reverse-complement-free complementary strand: base
// i of the result pairs with base i of seq, so column order is preserved for
// the two-strand details view.
func Complement(seq string) string {
	out := make([]byte, len(seq))
	for i := 0; i < len(seq); i++ {
		out[i] = ComplementBase(seq[i])
	}
	return string(out)
}
