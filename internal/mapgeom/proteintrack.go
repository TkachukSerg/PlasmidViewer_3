package mapgeom

import (
	"sort"
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// Protein track (spec §9): the placement of an imported /translation text
// onto the record coordinates of its CDS. This is coordinate geometry and
// typography only — it never reads the nucleotide sequence, never
// translates, never looks for ORFs or sites and never completes missing
// metadata: the letters are exactly the file's text and the coordinates
// come only from the feature's intervals, strand and the explicit
// /codon_start metadata (dnadata.Feature.CodonStart).

// ProteinGlyph is one imported amino-acid letter placed on the details
// panel's column grid.
type ProteinGlyph struct {
	// Base is the zero-based record coordinate of the codon's anchor
	// base: the first base of the codon in the strand's reading
	// direction. The panel maps the anchor onto the sequence column of
	// the row whose window contains it, so the letter sits on the
	// coordinate ruler of its codon.
	Base int
	// Letter is one imported character of the /translation text, kept
	// exactly as the parser supplied it: no substitutions, no filtering.
	Letter string
}

// ProteinFallback is the reason an imported /translation cannot be tied to
// the record coordinates. The UI renders the explanation; the geometry
// package holds no user-facing text.
type ProteinFallback int

const (
	// ProteinFallbackNone means the track is drawable: Glyphs carries
	// every letter of the text at its codon anchor.
	ProteinFallbackNone ProteinFallback = iota
	// ProteinFallbackNoText means the feature carries no translation
	// text at all.
	ProteinFallbackNoText
	// ProteinFallbackUnknownDirection means the strand is not recorded,
	// so the reading order of the text is undefined.
	ProteinFallbackUnknownDirection
	// ProteinFallbackMixedStrand means a composite location whose parts
	// carry conflicting strand markers: the file order of the parts does
	// not determine the biological reading order.
	ProteinFallbackMixedStrand
	// ProteinFallbackBadCodonStart means the imported /codon_start value
	// is not 1, 2 or 3; the reading-frame offset is unknown.
	ProteinFallbackBadCodonStart
	// ProteinFallbackTooLong means the text claims more letters than the
	// coordinates provide complete codon slots — the metadata is not
	// consistent and no faithful placement exists.
	ProteinFallbackTooLong
)

// ProteinTrack is the mapping of one feature's imported /translation text
// onto record coordinates. Glyphs is empty and Fallback names the reason
// whenever the text cannot be drawn as an aligned track; the UI then keeps
// the raw text with a short explanation instead of a misleading track.
type ProteinTrack struct {
	// Glyphs holds the placed letters in ascending Base order, so a row
	// window can scan them without re-sorting. Every letter of the text
	// is placed exactly once, also when the codon span crosses a visual
	// row break: the row windows are disjoint.
	Glyphs []ProteinGlyph
	// NBase and CBase are the record coordinates of the anchor bases of
	// the first and the last placed letter — the N- and C-terminal ends
	// of the shown protein text. Meaningless when Fallback is not
	// ProteinFallbackNone.
	NBase, CBase int
	// Fallback is the reason the text cannot be aligned; zero when the
	// track is drawable.
	Fallback ProteinFallback
	// TextLen and Slots support the fallback explanation: the number of
	// characters of the imported text and the number of complete codon
	// slots the coordinates provide after the /codon_start offset. They
	// are filled for ProteinFallbackTooLong and zero otherwise.
	TextLen, Slots int
}

// ProteinTrackLayout maps the imported /translation text of f onto record
// coordinates. The biological reading order follows the model's explicit
// semantics: forward strand reads the parts in file order and the bases
// within a part ascending; reverse strand reads the parts in reversed file
// order (the TerminalPart convention) and the bases within a part
// descending; the /codon_start metadata (dnadata.Feature.CodonStart) is
// the only offset applied — absent means the GenBank default of 1, an
// invalid value falls back. Text shorter than the codon space is a faithful
// prefix (the GenBank convention leaves the terminal stop codon untranslated);
// text longer than the codon space is inconsistent and falls back.
func ProteinTrackLayout(f dnadata.Feature) ProteinTrack {
	// Whitespace-only text carries no letters to place: the panel gates
	// on the trimmed text and the track reports the same fallback.
	if strings.TrimSpace(f.Translation) == "" {
		return ProteinTrack{Fallback: ProteinFallbackNoText}
	}
	run := []rune(f.Translation)
	if f.Direction != dnadata.DirectionForward && f.Direction != dnadata.DirectionReverse {
		return ProteinTrack{Fallback: ProteinFallbackUnknownDirection}
	}
	if f.StrandMixed {
		return ProteinTrack{Fallback: ProteinFallbackMixedStrand}
	}
	if f.CodonStart == dnadata.CodonStartInvalid {
		return ProteinTrack{Fallback: ProteinFallbackBadCodonStart}
	}
	// Absent /codon_start keeps the GenBank default of 1: no offset.
	offset := 0
	if f.CodonStart > 1 {
		offset = f.CodonStart - 1
	}
	span := f.TotalLength()
	slots := 0
	if offset < span {
		slots = (span - offset) / 3
	}
	if len(run) > slots {
		return ProteinTrack{
			Fallback: ProteinFallbackTooLong,
			TextLen:  len(run),
			Slots:    slots,
		}
	}
	glyphs := make([]ProteinGlyph, 0, len(run))
	s := offset
	for _, ch := range run {
		base, ok := featureBaseAt(f, s)
		if !ok {
			// Unreachable while len(run) <= slots: the codon walk stays
			// inside the feature. Kept explicit so a future metadata
			// change can never drop or move a letter silently.
			return ProteinTrack{Fallback: ProteinFallbackTooLong, TextLen: len(run), Slots: slots}
		}
		glyphs = append(glyphs, ProteinGlyph{Base: base, Letter: string(ch)})
		s += 3
	}
	track := ProteinTrack{
		Glyphs: glyphs,
		NBase:  glyphs[0].Base,
		CBase:  glyphs[len(glyphs)-1].Base,
	}
	sort.Slice(glyphs, func(i, j int) bool { return glyphs[i].Base < glyphs[j].Base })
	return track
}

// featureBaseAt maps a position s (zero-based, in the feature's biological
// base sequence — its parts in the strand's reading order) to the record
// coordinate of that base. The second result is false when s lies past the
// feature. This is the model's explicit part order (dnadata.Feature
// .Intervals keeps file order, TerminalPart marks the biological terminal
// part) — no geometry is guessed.
func featureBaseAt(f dnadata.Feature, s int) (int, bool) {
	if f.Direction == dnadata.DirectionReverse {
		for i := len(f.Intervals) - 1; i >= 0; i-- {
			iv := f.Intervals[i]
			if s < iv.Len() {
				return iv.End - 1 - s, true
			}
			s -= iv.Len()
		}
		return 0, false
	}
	for _, iv := range f.Intervals {
		if s < iv.Len() {
			return iv.Start + s, true
		}
		s -= iv.Len()
	}
	return 0, false
}
