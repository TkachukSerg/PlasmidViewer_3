package seqio

import (
	"strings"
)

// iupacDNA lists the characters accepted in a DNA sequence after
// upper-casing: the bases plus the IUPAC ambiguity codes. Everything else
// (gaps, RNA-only characters, control characters) is rejected with the
// position of the first offending character.
const iupacDNA = "ACGTRYKMSWBDHVN"

// validateSequence checks a sequence for emptiness and for characters
// outside the IUPAC DNA alphabet. entryName is used in the error message.
func validateSequence(seq, entryName string) error {
	if seq == "" {
		return newDiagError(nil, "запись %q: пустая последовательность",
			"record %q: empty sequence", entryName)
	}
	for i := 0; i < len(seq); i++ {
		if !strings.ContainsRune(iupacDNA, rune(seq[i])) {
			return newDiagError(nil, "запись %q: недопустимый символ %q в позиции %d",
				"record %q: invalid character %q at position %d", entryName, string(seq[i]), i+1)
		}
	}
	return nil
}
