package dnadata

import "strings"

// siteGenBankTypes lists the documented explicit GenBank feature keys that
// name an already-annotated site: «misc_binding» (other binding site) and
// «protein_bind» (protein binding site). The list is deliberately
// conservative: «regulatory» (a regulatory element, not automatically a
// site), «misc_feature» and every other key stay ordinary annotations, and
// nothing else — no name, qualifier, sequence content or length heuristic,
// no recognition-motif matching — classifies a feature as a site.
var siteGenBankTypes = []string{"misc_binding", "protein_bind"}

// IsSiteType reports whether typ is one of the documented explicit GenBank
// site keys (siteGenBankTypes). The GenBank feature-key table is
// case-insensitive, so the comparison is an exact, case-insensitive match
// of the imported feature key itself — never an inference from the feature
// name, qualifiers, sequence or length. The classification is pure metadata
// of the source file: the viewer never computes or scans for sites.
func IsSiteType(typ string) bool {
	for _, k := range siteGenBankTypes {
		if strings.EqualFold(typ, k) {
			return true
		}
	}
	return false
}

// HasSiteFeatures reports whether the record carries at least one feature
// whose type is an explicit site key. Records without such types (FASTA,
// the demo record) have no site layer at all, and the views must not invent
// one for them.
func (r *Record) HasSiteFeatures() bool {
	for _, f := range r.Features {
		if IsSiteType(f.Type) {
			return true
		}
	}
	return false
}
