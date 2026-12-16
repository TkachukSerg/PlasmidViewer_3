package seqio

// sanitize.go is the narrowly isolated adapter around the pinned Poly
// GenBank parser (github.com/bebop/poly v0.31.2, io/genbank).
//
// Evidence (upstream source plus targeted probes against synthetic files):
//
//   - parseLocus panics (index out of range) on a LOCUS line without a
//     name token.
//   - parseLocation panics on a zero-length or inverted range such as
//     "1..0": the root node trims itself to SubLocations[0] of an empty
//     slice.
//   - parseLocation panics on the unsupported operators unknown(...),
//     order(...) and gap(...): its command switch has no default case, the
//     root stays zero-valued and trims to SubLocations[0] of an empty
//     slice.
//   - parseLocation fails the whole file with an Atoi error on partial
//     single positions ("<42", ">42"); partial markers are only stripped
//     from range forms.
//   - parseLocation fails the whole file on a mixed join such as
//     "join(10..20,complement(30..40),50..60)": the comma scan starts
//     after the first inner parenthesis and never splits on the comma
//     before it, ending in "Unbalanced parentheses".
//   - parseLocation fails the whole file on spaces inside a location, e.g.
//     "join(10..20, 30..40)" (Atoi on "40)").
//   - a lone position "42" parses to Start=42, End=42 instead of the
//     half-open one-base interval [41,42).
//   - two adjacent feature lines without an intervening qualifier merge:
//     the second line is appended to the first feature's attributes under
//     an empty key (silent data loss).
//   - qualifier values are truncated at the first "=" and all quote
//     characters are stripped (silent data loss); continuation lines of a
//     qualifier are appended in full (trimmed at both ends, double quotes
//     stripped except on the exception path for lines containing "/"),
//     without any "=" splitting.
//
// sanitize mirrors Poly's line-classification loop (ParseMultiNth in
// io/genbank/genbank.go) and applies the minimal repair per feature
// location:
//
//   - locations Poly panics on or fails the file on (unknown/order/gap,
//     mixed joins) are replaced with skipMarker so the record still
//     parses; the feature is dropped after parsing and reported as a
//     warning naming the feature.
//   - locations with a faithful textual form Poly accepts are rewritten:
//     spaces are removed, a lone position N becomes N..N and partial
//     singles <N / >N become <N..N / N..>N.
//   - malformed locations are a fatal error before Poly ever runs.
//   - a /label qualifier line whose value contains "=" is rewritten: the
//     text up to the first "=" stays on the qualifier line and the rest of
//     the line moves to one continuation line at the same indent, so Poly
//     reassembles the full value instead of cutting it at the first "=".
//   - a well-formed feature line written at the same indent as the
//     previous feature line (a key token plus one Poly-parseable
//     location) is counted as a feature by the pre-scan, and
//     applyRepairs inserts a neutral qualifier line before it. Poly
//     classifies a line as a new top-level feature only when its indent
//     is strictly smaller than the previous line's, so the inserted
//     qualifier (standard qualifier column, deeper than any feature key)
//     makes Poly treat the feature line as separate without altering any
//     existing line.
//   - everything else passes through untouched.
//
// The adjacent-feature merge is therefore repaired for well-formed
// feature lines; merged lines that do not match that shape (unsupported
// or malformed locations, extra tokens) still merge, and the
// empty-attribute-key detection after parsing keeps warning about them.
// Qualifier truncation is repaired for /label only — the display label is
// opaque text and the rewrite only moves the text after the first "=" to a
// continuation line, never re-quoting it. Other qualifiers keep Poly's
// truncation at the first "=". Quote handling follows ordinary Poly
// attribute handling: the rewritten qualifier line's value segment keeps
// its quotes for Poly to strip, and the inserted continuation is emitted
// without double quotes — Poly appends a continuation containing "/"
// through its exception path verbatim (no quote stripping there), while a
// quote-free continuation takes the normal path that strips nothing left,
// so stripping up front reproduces ordinary quote removal in both cases.
// The continuation is trimmed at both ends like every other continuation
// line (only whitespace at the very end of the rewritten line is lost; for
// a well-formed quoted label that whitespace sits outside the value).
//
// Rewritten features keep their original indent and key, and continuation
// lines are neutralised with skipQualifier so Poly's indent comparisons
// still recognise the following feature line as a new feature.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// skipMarker is the placeholder location written over feature locations
// the Poly parser cannot handle. The pre-scan marks those features skip,
// and convertGenBankRecord drops marked features with a warning after
// verifying the parsed location has the marker's shape (isSkipMarker).
// The drop is per-feature, not per-shape: a genuine degenerate one-base
// join "join(1..1)" — the only real location with the same shape — is
// imported as an ordinary feature; TestGenBankJoinOneOneCoexistsWithSkipMarker
// pins the coexistence.
const skipMarker = "join(1..1)"

// skipQualifier neutralises the continuation lines of a rewritten
// feature. Being a qualifier line at the standard column, it keeps
// Poly's multi-line flag reset and the previous-line indent high, so the
// next feature line is still classified as a new feature.
const skipQualifier = "                     /adapter-rewrite=\"1\""

// splitQualifier is the neutral qualifier line inserted before an
// adjacent same-indent feature line (see scannedFeature.merged). Poly
// classifies a line as a new top-level feature only when its indent is
// strictly smaller than the previous line's; a qualifier at the standard
// column is deeper than any feature key, so the inserted line makes the
// following feature line a separate feature for Poly without altering any
// existing line. The attribute is inert: the viewer ignores unknown
// qualifiers.
const splitQualifier = "                     /pv-adapter-split=\"1\""

// labelRepair is the two-line rewrite of one /label qualifier line whose
// value contains "=". Poly splits a qualifier line on "=" and keeps only
// the segment between the first and second "=", while continuation lines
// are appended in full; the rewrite keeps the text up to the first "=" on
// the qualifier line and moves the rest of the line to one continuation
// line, so Poly reassembles the full value.
type labelRepair struct {
	first        string // rewritten qualifier line: text up to the first "="
	continuation string // continuation line "=<rest of the line>", double quotes stripped
}

// labelEqualsRepair builds the two-line rewrite for one /label qualifier
// line whose value contains "=". ok is false for every other line: other
// qualifiers, a /label without "=" in its value, and non-qualifier lines.
// The continuation keeps the qualifier line's own indent, so Poly's indent
// comparison classifies every following line exactly as it would without
// the rewrite. Double quotes are stripped from the inserted continuation:
// a moved remainder containing "/" makes Poly append the continuation
// through its exception path verbatim (a line containing "/" that does not
// start with "/"), where quotes would otherwise survive; for a remainder
// without "/" Poly strips quotes on the normal continuation path anyway,
// so pre-stripping keeps the reassembled value quote-free exactly as
// ordinary one-line qualifiers are. For a multi-line /label the existing
// continuation lines are left untouched and follow the inserted one, so
// Poly still appends everything in file order.
func labelEqualsRepair(line string) (labelRepair, bool) {
	eq := strings.Index(line, "=")
	if eq < 0 {
		return labelRepair{}, false
	}
	// Poly derives the attribute name from the text before the first "=";
	// only the exact key "label" feeds the display name.
	if strings.TrimPrefix(strings.TrimSpace(line[:eq]), "/") != "label" {
		return labelRepair{}, false
	}
	rest := line[eq+1:]
	restEq := strings.Index(rest, "=")
	if restEq < 0 {
		return labelRepair{}, false
	}
	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	return labelRepair{
		first:        line[:eq+1] + rest[:restEq],
		continuation: indent + "=" + strings.ReplaceAll(rest[restEq+1:], `"`, ""),
	}, true
}

// locationClass is the verdict of normalizeLocation.
type locationClass int

const (
	// locationOK means Poly parses the (possibly rewritten) location
	// correctly.
	locationOK locationClass = iota
	// locationUnsupported means valid GenBank syntax that Poly panics on
	// or fails the whole file on; the feature must be skipped.
	locationUnsupported
	// locationMalformed means the location is not valid GenBank; the file
	// is rejected.
	locationMalformed
)

// scannedFeature is one feature line of the pre-scan, in file order.
type scannedFeature struct {
	recordIdx    int    // index of the record the feature belongs to
	line         int    // 1-based line number of the feature's first line
	key          string // feature key token, e.g. "CDS"
	location     string // location text as written: first line plus continuations
	keyEnd       int    // byte index in the first line where the key token ends
	firstLineIdx int    // index of the first line in the input slice
	lastLineIdx  int    // index of the last continuation line (== firstLineIdx if none)
	rewritten    bool   // true when the first line was replaced
	skip         bool   // true when replaced with skipMarker (unsupported location)
	merged       bool   // true when this line continues a same-indent feature block: applyRepairs inserts a splitting qualifier before it
}

// recordScan is the pre-scan view of one completed GenBank record.
type recordScan struct {
	locusLine   int // 1-based line number of the LOCUS line
	name        string
	declaredLen int // 0 when the LOCUS line carries no "N bp"
	seqChars    int // bases counted between ORIGIN and //
}

// sanitizeResult is the output of sanitize.
type sanitizeResult struct {
	lines              []string
	records            []recordScan
	featuresPerRecord  [][]scannedFeature
	incompleteTrailing bool // a LOCUS was seen but the file ended without //
	// labelRepairs maps a line index of the pre-scan to the two-line rewrite
	// of a /label qualifier line whose value contains "=".
	labelRepairs map[int]labelRepair
}

// splitLines splits data into lines the way bufio.Scanner does: on "\n",
// with a trailing "\r" dropped and no empty final element for a trailing
// newline.
func splitLines(data string) []string {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	if data == "" {
		return nil
	}
	lines := strings.Split(data, "\n")
	if lines[len(lines)-1] == "" {
		// A trailing newline terminates the last line; it does not add an
		// extra empty one. ("a\n" -> ["a"], "a\n\n" -> ["a", ""], matching
		// bufio.Scanner.)
		lines = lines[:len(lines)-1]
	}
	return lines
}

var declaredLenRegex = regexp.MustCompile(`(\d+) bp`)

// parseDeclaredLen extracts the "N bp" length from a LOCUS line, or 0 when
// the line carries none.
func parseDeclaredLen(locusLine string) int {
	m := declaredLenRegex.FindStringSubmatch(locusLine)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// countLeadingSpaces mirrors Poly's countLeadingSpaces.
func countLeadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// sanitize pre-scans GenBank lines and applies the documented repairs. It
// mirrors Poly's parse loop closely enough that the feature order and the
// record count stay in one-to-one correspondence with what Poly returns.
func sanitize(lines []string) (*sanitizeResult, error) {
	const (
		stepMetadata = iota
		stepFeatures
		stepSequence
	)

	res := &sanitizeResult{lines: lines, labelRepairs: make(map[int]labelRepair)}
	step := stepMetadata
	started := false // a LOCUS line has been seen for the current record
	metaTag := ""
	multiLine := false // Poly's multiLineFeature
	prevLine := ""
	inFeatures := false // the FEATURES header of the current record was seen

	var curRecord recordScan
	var curFeatures []scannedFeature
	var cur *scannedFeature
	// curSawQualifier tracks whether a qualifier line was seen since the
	// current feature started. A same-indent, qualifier-free line after a
	// feature line can only be a new feature line in valid GenBank; once a
	// qualifier started, the same shape is a qualifier continuation instead.
	curSawQualifier := false

	for i, line := range lines {
		lineNum := i + 1

		if !started {
			// Poly starts a record on the first line containing "LOCUS"
			// and consumes it.
			if strings.Contains(line, "LOCUS") {
				fields := strings.Fields(line)
				if len(fields) < 2 {
					return nil, newDiagError(nil, "строка %d: неполная строка LOCUS (нет имени)",
						"line %d: incomplete LOCUS line (no name)", lineNum)
				}
				started = true
				step = stepMetadata
				metaTag = ""
				multiLine = false
				inFeatures = false
				curRecord = recordScan{
					locusLine:   lineNum,
					name:        fields[1],
					declaredLen: parseDeclaredLen(line),
				}
				curFeatures = nil
				cur = nil
			}
			prevLine = line
			continue
		}

		switch step {
		case stepMetadata:
			if line == "" {
				return nil, newDiagError(nil, "строка %d: пустая строка в мета-данных записи %q",
					"line %d: empty line in the metadata of record %q", lineNum, curRecord.name)
			}
			splitLine := strings.Split(strings.TrimSpace(line), " ")
			if metaTag == "FEATURES" {
				// Poly consumes the first line after the FEATURES header
				// as the first feature line, without an indent check.
				step = stepFeatures
				inFeatures = true
				if splitLine[0] == "ORIGIN" {
					return nil, newDiagError(nil, "раздел FEATURES записи %q пуст (строка %d)",
						"the FEATURES section of record %q is empty (line %d)", curRecord.name, lineNum)
				}
				if len(splitLine) < 2 {
					return nil, newDiagError(nil, "строка %d: у первого признака записи %q нет расположения",
						"line %d: the first feature of record %q has no location", lineNum, curRecord.name)
				}
				key := splitLine[0]
				keyEnd := countLeadingSpaces(line) + len(key)
				cur = &scannedFeature{
					recordIdx:    len(res.records),
					line:         lineNum,
					key:          key,
					location:     strings.TrimSpace(line[keyEnd:]),
					keyEnd:       keyEnd,
					firstLineIdx: i,
					lastLineIdx:  i,
				}
				curFeatures = append(curFeatures, *cur)
				multiLine = false
				curSawQualifier = false
				prevLine = line
				continue
			}
			if line[0] != ' ' {
				if splitLine[0] == "ORIGIN" && !inFeatures {
					return nil, newDiagError(nil, "в записи %q отсутствует раздел FEATURES (строка %d)",
						"record %q has no FEATURES section (line %d)", curRecord.name, lineNum)
				}
				metaTag = splitLine[0]
			}
			// Metadata continuation lines carry nothing the pre-scan needs.

		case stepFeatures:
			if strings.Contains(line, "BASE COUNT") {
				// Poly parses and skips the line; the counts are not used.
				prevLine = line
				continue
			}
			if strings.Contains(line, "ORIGIN") {
				step = stepSequence
				cur = nil
				prevLine = line
				continue
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				if cur == nil {
					return nil, newDiagError(nil, "строка %d: пустая строка в разделе FEATURES записи %q до первого признака",
						"line %d: empty line in the FEATURES section of record %q before the first feature",
						lineNum, curRecord.name)
				}
				prevLine = line
				continue
			}
			splitLine := strings.Split(trimmed, " ")
			curSpaces := countLeadingSpaces(line)
			prevSpaces := countLeadingSpaces(prevLine)
			switch {
			case curSpaces < prevSpaces || prevLine == "FEATURES":
				// A new top-level feature line.
				if len(splitLine) < 2 {
					return nil, newDiagError(nil, "строка %d: у признака %q записи %q нет расположения",
						"line %d: feature %q of record %q has no location",
						lineNum, splitLine[0], curRecord.name)
				}
				key := splitLine[0]
				keyEnd := countLeadingSpaces(line) + len(key)
				cur = &scannedFeature{
					recordIdx:    len(res.records),
					line:         lineNum,
					key:          key,
					location:     strings.TrimSpace(line[keyEnd:]),
					keyEnd:       keyEnd,
					firstLineIdx: i,
					lastLineIdx:  i,
				}
				curFeatures = append(curFeatures, *cur)
				multiLine = false
				curSawQualifier = false
			case !strings.Contains(line, "/"):
				if !strings.Contains(line, "\"") && (curSpaces > prevSpaces || multiLine) {
					// Location continuation line.
					if cur == nil {
						return nil, newDiagError(nil, "строка %d: продолжение расположения без признака в записи %q",
							"line %d: location continuation without a feature in record %q",
							lineNum, curRecord.name)
					}
					cur.location += trimmed
					cur.lastLineIdx = i
					multiLine = true
				} else if !multiLine && !curSawQualifier && cur != nil &&
					curSpaces == prevSpaces && isAdjacentFeatureLine(trimmed) {
					// A feature line at the same indent as the previous
					// feature line: Poly would append it to the previous
					// feature's attributes. Count it as a feature here; the
					// splitting qualifier is inserted in applyRepairs.
					key := splitLine[0]
					keyEnd := countLeadingSpaces(line) + len(key)
					cur = &scannedFeature{
						recordIdx:    len(res.records),
						line:         lineNum,
						key:          key,
						location:     strings.TrimSpace(line[keyEnd:]),
						keyEnd:       keyEnd,
						firstLineIdx: i,
						lastLineIdx:  i,
						merged:       true,
					}
					curFeatures = append(curFeatures, *cur)
				}
				// Otherwise a qualifier continuation: irrelevant here.
			default:
				// Qualifier line; only its state matters, except for a /label
				// line whose value contains "=", which applyRepairs rewrites.
				if trimmed[0] == '/' {
					multiLine = false
					curSawQualifier = true
					if repair, ok := labelEqualsRepair(line); ok {
						res.labelRepairs[i] = repair
					}
				}
			}

		case stepSequence:
			if len(line) < 2 {
				return nil, newDiagError(nil, "строка %d: слишком короткая строка последовательности записи %q",
					"line %d: sequence line too short for record %q", lineNum, curRecord.name)
			}
			if line[0:2] == "//" {
				res.records = append(res.records, curRecord)
				res.featuresPerRecord = append(res.featuresPerRecord, curFeatures)
				started = false
				curRecord = recordScan{}
				curFeatures = nil
				cur = nil
			} else {
				// Mirror Poly's sequenceRegex, which keeps only letters.
				for j := 0; j < len(line); j++ {
					c := line[j]
					if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
						curRecord.seqChars++
					}
				}
			}
		}
		prevLine = line
	}

	if started {
		// The file ended without the closing //: Poly silently drops the
		// incomplete record, so the pre-scan drops it too but warns.
		res.incompleteTrailing = true
	}

	// A merged feature keeps its split only when its full location (first
	// line plus continuations) is a location Poly parses. Anything else
	// falls back to the original behaviour: the line stays untouched,
	// Poly appends it to the previous feature and the empty-attribute-key
	// detection warns about the merge.
	for rIdx, feats := range res.featuresPerRecord {
		kept := feats[:0]
		for _, f := range feats {
			if f.merged {
				if _, class := normalizeLocation(f.location); class != locationOK {
					continue
				}
			}
			kept = append(kept, f)
		}
		res.featuresPerRecord[rIdx] = kept
	}

	if err := res.applyRepairs(); err != nil {
		return nil, err
	}
	return res, nil
}

// applyRepairs classifies every scanned location and rewrites the lines
// Poly needs repaired.
func (res *sanitizeResult) applyRepairs() error {
	replace := make(map[int]string)
	deleteSet := make(map[int]bool)
	insertBefore := make(map[int]string) // line index -> line to emit before it

	for rIdx, feats := range res.featuresPerRecord {
		for fIdx := range feats {
			f := &feats[fIdx]
			if f.merged {
				insertBefore[f.firstLineIdx] = splitQualifier
			}
			normalized, class := normalizeLocation(f.location)
			switch class {
			case locationMalformed:
				return newDiagError(nil, "строка %d: признак %q записи %q: некорректное расположение %q",
					"line %d: feature %q of record %q: malformed location %q",
					f.line, f.key, res.recordName(rIdx), f.location)
			case locationUnsupported:
				replace[f.firstLineIdx] = res.lines[f.firstLineIdx][:f.keyEnd] + " " + skipMarker
				f.rewritten = true
				f.skip = true
				markContinuations(f, replace, deleteSet)
			case locationOK:
				if normalized != f.location {
					replace[f.firstLineIdx] = res.lines[f.firstLineIdx][:f.keyEnd] + " " + normalized
					f.rewritten = true
					markContinuations(f, replace, deleteSet)
				}
			}
		}
	}

	out := make([]string, 0, len(res.lines)+len(insertBefore))
	for i, line := range res.lines {
		if ins, ok := insertBefore[i]; ok && !deleteSet[i] {
			out = append(out, ins)
		}
		switch {
		case deleteSet[i]:
		case replace[i] != "":
			out = append(out, replace[i])
		default:
			if repair, ok := res.labelRepairs[i]; ok {
				out = append(out, repair.first, repair.continuation)
			} else {
				out = append(out, line)
			}
		}
	}
	res.lines = out
	return nil
}

// markContinuations neutralises the continuation lines of a rewritten
// feature: the first continuation becomes skipQualifier (which resets
// Poly's multi-line state and indent), the rest are deleted.
func markContinuations(f *scannedFeature, replace map[int]string, deleteSet map[int]bool) {
	if f.lastLineIdx <= f.firstLineIdx {
		return
	}
	replace[f.firstLineIdx+1] = skipQualifier
	for i := f.firstLineIdx + 2; i <= f.lastLineIdx; i++ {
		deleteSet[i] = true
	}
}

func (res *sanitizeResult) recordName(rIdx int) string {
	if rIdx < len(res.records) {
		return res.records[rIdx].name
	}
	return "?"
}

// normalizeLocation classifies a location text as written and returns the
// text the Poly parser should receive. Whitespace inside the location is
// never meaningful in GenBank, so it is removed everywhere.
func normalizeLocation(s string) (string, locationClass) {
	t := strings.Join(strings.Fields(s), "")
	if t == "" {
		return "", locationMalformed
	}
	if !strings.ContainsAny(t, "()") {
		return normalizeSimple(t)
	}
	if t[len(t)-1] != ')' {
		return "", locationMalformed
	}
	depth := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return "", locationMalformed
			}
		}
	}
	if depth != 0 {
		return "", locationMalformed
	}
	open := strings.Index(t, "(")
	if open <= 0 {
		return "", locationMalformed
	}
	cmd, expr := t[:open], t[open+1:len(t)-1]
	switch cmd {
	case "complement":
		if strings.HasPrefix(expr, "complement(") {
			// Nested complements are not valid GenBank.
			return "", locationMalformed
		}
		inner, class := normalizeLocation(expr)
		if class != locationOK {
			return "", class
		}
		return "complement(" + inner + ")", locationOK
	case "join":
		subs, ok := splitTopLevelCommas(expr)
		if !ok || len(subs) == 0 {
			return "", locationMalformed
		}
		// Poly starts its comma scan after the first inner parenthesis and
		// never splits on the commas before it, so a plain sub-location
		// followed by a parenthesised one fails the whole file.
		if comma, paren := strings.Index(expr, ","), strings.Index(expr, "("); comma >= 0 && paren >= 0 && comma < paren {
			return "", locationUnsupported
		}
		out := make([]string, len(subs))
		worst := locationOK
		for i, sub := range subs {
			n, class := normalizeLocation(sub)
			if class == locationMalformed {
				return "", locationMalformed
			}
			if class > worst {
				worst = class
			}
			out[i] = n
		}
		if worst != locationOK {
			return "", worst
		}
		return "join(" + strings.Join(out, ",") + ")", locationOK
	default:
		// unknown(...), order(...), gap(...) and any other operator: valid
		// GenBank the Poly parser cannot represent.
		return "", locationUnsupported
	}
}

// normalizeSimple classifies a parenthesis-free location: an optional 5'
// partial marker, one or two positions and an optional 3' partial marker,
// e.g. "42", "<42", "10..50", "<10..50", "10..>50", "<10..>50".
func normalizeSimple(t string) (string, locationClass) {
	parts := strings.Split(t, "..")
	if len(parts) == 1 {
		core := parts[0]
		five := strings.HasPrefix(core, "<")
		three := strings.HasSuffix(core, ">")
		rest := core
		if five {
			rest = rest[1:]
		}
		if three && len(rest) > 0 {
			rest = rest[:len(rest)-1]
		}
		// Only the prefix < and the suffix > are GenBank partial markers;
		// a misplaced marker (">42") is malformed, matching Poly, whose
		// lone-position path does not strip any markers.
		n, ok := parsePosition(rest)
		if !ok {
			return "", locationMalformed
		}
		// Poly misreads a lone position as the empty span [n, n); the
		// faithful half-open form is the one-base range n..n. Partial
		// singles fail Poly's Atoi entirely and are expanded as well.
		switch {
		case five && three:
			return fmt.Sprintf("<%d..>%d", n, n), locationOK
		case five:
			return fmt.Sprintf("<%d..%d", n, n), locationOK
		case three:
			return fmt.Sprintf("%d..>%d", n, n), locationOK
		default:
			return fmt.Sprintf("%d..%d", n, n), locationOK
		}
	}
	if len(parts) != 2 {
		return "", locationMalformed
	}
	start, ok1 := parsePosition(strings.Trim(parts[0], "<>"))
	end, ok2 := parsePosition(strings.Trim(parts[1], "<>"))
	if !ok1 || !ok2 || start < 1 || end < start {
		return "", locationMalformed
	}
	return t, locationOK
}

// parsePosition parses a GenBank one-based position: digits only, at least 1.
func parsePosition(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	if n < 1 {
		return 0, false
	}
	return n, true
}

// splitTopLevelCommas splits a join expression on the commas outside any
// parentheses. It reports false for unbalanced input.
func splitTopLevelCommas(s string) ([]string, bool) {
	var subs []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, false
			}
		case ',':
			if depth == 0 {
				subs = append(subs, s[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, false
	}
	return append(subs, s[start:]), true
}

// isAdjacentFeatureLine reports whether a same-indent, qualifier-free line
// is a well-formed feature line: exactly a key token followed by a location
// the Poly parser handles. Such a line would otherwise be appended to the
// previous feature's attributes. Unsupported or malformed locations and
// lines with extra tokens are deliberately excluded: they keep the original
// merge-and-warn behaviour instead of changing the file's outcome.
func isAdjacentFeatureLine(trimmed string) bool {
	fields := strings.Fields(trimmed)
	if len(fields) != 2 {
		return false
	}
	_, class := normalizeLocation(fields[1])
	return class == locationOK
}
