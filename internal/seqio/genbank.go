package seqio

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"strconv"
	"strings"

	polygb "github.com/bebop/poly/io/genbank"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// parseGenBank parses GenBank data with the pinned Poly parser, after the
// sanitize pre-scan repaired the locations Poly cannot handle. Feature
// order and record count stay one-to-one with the pre-scan, so every
// skipped location can be reported with its feature name and line number.
func parseGenBank(data []byte) (*Result, error) {
	san, err := sanitize(splitLines(string(data)))
	if err != nil {
		return nil, err
	}
	records, err := parseGenBankRecords(strings.Join(san.lines, "\n"))
	if err != nil {
		return nil, err
	}
	if len(records) != len(san.records) {
		return nil, newDiagError(nil,
			"внутренняя ошибка разбора GenBank: записей %d, а записей по строкам LOCUS %d",
			"internal GenBank parse error: %d records, but %d LOCUS lines",
			len(records), len(san.records))
	}
	// RecordWarnings is aligned with the records so every warning can be
	// attributed to the record it occurred in; Warnings keeps the flat
	// parse order (record warnings first, file-level warnings last), which
	// is exactly RecordWarnings followed by FileWarnings. The typed
	// bilingual warnings (RecordWarningsTyped, FileWarningsTyped) are built
	// alongside them from the same origin data, so the two forms can never
	// drift in count, order or attribution.
	res := &Result{
		RecordWarnings:      make([][]string, len(records)),
		RecordWarningsTyped: make([][]Warning, len(records)),
	}
	for rIdx, gb := range records {
		rec, warnings, err := convertGenBankRecord(gb, san, rIdx)
		if err != nil {
			return nil, err
		}
		res.Records = append(res.Records, *rec)
		res.RecordWarningsTyped[rIdx] = warnings
		res.RecordWarnings[rIdx] = legacyWarningTexts(warnings)
		res.Warnings = append(res.Warnings, res.RecordWarnings[rIdx]...)
	}
	if len(res.Records) == 0 {
		// Poly returns zero records without an error for files whose only
		// record is unterminated or which carry no LOCUS at all; the viewer
		// must never receive an empty record list.
		if san.incompleteTrailing {
			return nil, newDiagError(nil, "запись не закрыта строкой // (конец файла)",
				"the record is not closed by a // line (end of file)")
		}
		return nil, newDiagError(nil, "в файле нет разобранных записей GenBank",
			"the file contains no parsed GenBank records")
	}
	if san.incompleteTrailing {
		// The dropped trailing record belongs to no committed record: the
		// warning is file-level, not attributable to a single record.
		truncated := newWarning(
			"файл оборван: последняя запись не закрыта строкой // и пропущена",
			"file truncated: the last record is not closed by a // line and was dropped")
		res.FileWarningsTyped = append(res.FileWarningsTyped, truncated)
		text := truncated.Text(LangRussian)
		res.FileWarnings = append(res.FileWarnings, text)
		res.Warnings = append(res.Warnings, text)
	}
	return res, nil
}

// legacyWarningTexts renders the typed warnings as the legacy Russian
// strings; Warning.Text(LangRussian) is byte-identical to the text the
// plain fmt.Sprintf calls produced.
func legacyWarningTexts(warnings []Warning) []string {
	if len(warnings) == 0 {
		return nil
	}
	out := make([]string, len(warnings))
	for i, w := range warnings {
		out[i] = w.Text(LangRussian)
	}
	return out
}

// parseGenBankRecords runs Poly's ParseMulti and turns a panic into an
// error: sanitize removes the known panic triggers, so a panic here means
// an unexpected upstream defect.
func parseGenBankRecords(text string) (records []polygb.Genbank, err error) {
	defer func() {
		if r := recover(); r != nil {
			records = nil
			// The panic value is unexpected upstream text, not an error to
			// wrap: embed its %v rendering as a data argument, exactly as
			// the fmt.Errorf call did (the legacy error carried no cause).
			err = newDiagError(nil,
				"внутренняя ошибка разбора GenBank (poly v0.31.2): %s",
				"internal GenBank parse error (poly v0.31.2): %s",
				fmt.Sprintf("%v", r))
		}
	}()
	return polygb.ParseMulti(strings.NewReader(text))
}

func convertGenBankRecord(gb polygb.Genbank, san *sanitizeResult, rIdx int) (*dnadata.Record, []Warning, error) {
	scan := san.records[rIdx]
	name := gb.Meta.Locus.Name
	if name == "" {
		// parseLocus guarantees a name token; keep the pre-scan's as a
		// fallback rather than fail on a display-only field.
		name = scan.name
	}
	seq := strings.ToUpper(gb.Sequence)
	if err := validateSequence(seq, name); err != nil {
		return nil, nil, err
	}
	if scan.declaredLen > 0 && scan.declaredLen != len(seq) {
		return nil, nil, newDiagError(nil,
			"запись %q: заявленная длина %d не совпадает с фактической %d",
			"record %q: the declared length %d does not match the actual %d",
			name, scan.declaredLen, len(seq))
	}
	if scan.seqChars != len(seq) {
		return nil, nil, newDiagError(nil,
			"запись %q: внутренняя ошибка разбора последовательности (посчитано %d символов, разобрано %d)",
			"record %q: internal sequence parse error (%d characters counted, %d parsed)",
			name, scan.seqChars, len(seq))
	}
	topology := dnadata.TopologyLinear
	if gb.Meta.Locus.Circular {
		topology = dnadata.TopologyCircular
	}

	metaList := san.featuresPerRecord[rIdx]
	if len(gb.Features) != len(metaList) {
		return nil, nil, newDiagError(nil,
			"внутренняя ошибка разбора GenBank записи %q: признаков %d, а по строкам файла %d",
			"internal GenBank parse error for record %q: %d features, but %d lines in the file",
			name, len(gb.Features), len(metaList))
	}
	colorIdx := typeColorIndex(gb.Features)

	var (
		feats    []dnadata.Feature
		warnings []Warning
	)
	for i, pf := range gb.Features {
		meta := metaList[i]
		featName := featureName(pf.Attributes, pf.Type)
		if meta.skip {
			if !isSkipMarker(pf.Location) {
				return nil, nil, newDiagError(nil,
					"внутренняя ошибка разбора GenBank записи %q, строка %d: переписанное расположение не распознано",
					"internal GenBank parse error for record %q, line %d: the rewritten location is not recognized",
					name, meta.line)
			}
			warnings = append(warnings, newWarning(
				"участок %q, строка %d: расположение %q пропущено — синтаксис не поддерживается парсером poly v0.31.2",
				"feature %q, line %d: location %q skipped — syntax not supported by parser poly v0.31.2",
				featName, meta.line, meta.location))
			continue
		}
		if _, merged := pf.Attributes[""]; merged {
			warnings = append(warnings, newWarning(
				"участок %q, строка %d: соседние строки признаков объединены парсером poly v0.31.2 — часть разметки пропущена",
				"feature %q, line %d: adjacent feature lines merged by parser poly v0.31.2 — part of the annotation is missing",
				featName, meta.line))
		}
		loc, err := parseFeatureLocation(pf.Location, len(seq))
		if err != nil {
			return nil, nil, newDiagError(err,
				"участок %q, строка %d: %s", "feature %q, line %d: %s",
				featName, meta.line)
		}
		feats = append(feats, dnadata.Feature{
			ID:                strconv.Itoa(len(feats) + 1),
			Name:              featName,
			Type:              pf.Type,
			Direction:         loc.Direction,
			Intervals:         loc.Intervals,
			TerminalPart:      terminalPartOf(loc.Direction, len(loc.Intervals)),
			Color:             featurePalette[colorIdx[pf.Type]],
			FivePrimePartial:  loc.FivePrimePartial,
			ThreePrimePartial: loc.ThreePrimePartial,
			// Passive metadata: the /translation qualifier text exactly as
			// the parser supplies it; empty when the source carries none.
			Translation: pf.Attributes["translation"],
			// Passive metadata: the explicit /codon_start offset and the
			// strand-uniformity verdict of the location; both are imported
			// as-is, never inferred.
			CodonStart:  codonStartOfAttributes(pf.Attributes),
			StrandMixed: loc.StrandMixed,
		})
	}
	return &dnadata.Record{
		Name:     name,
		Topology: topology,
		Sequence: seq,
		Features: feats,
	}, warnings, nil
}

// isSkipMarker reports whether a Poly location is the placeholder written
// over a location the parser cannot handle. Only the degenerate one-base
// join "join(1..1)" produces this shape otherwise.
func isSkipMarker(loc polygb.Location) bool {
	return loc.Join && loc.Start == 0 && loc.End == 0 &&
		len(loc.SubLocations) == 1 &&
		loc.SubLocations[0].Start == 0 && loc.SubLocations[0].End == 1 &&
		loc.GbkLocationString == skipMarker
}

// featureName resolves the display name of a feature: the first non-empty
// of /label, /gene and /product, otherwise the feature type.
func featureName(attrs map[string]string, typ string) string {
	for _, key := range []string{"label", "gene", "product"} {
		if v := strings.TrimSpace(attrs[key]); v != "" {
			return v
		}
	}
	return typ
}

// featureLocation is the converted form of one Poly location.
type featureLocation struct {
	Intervals         []dnadata.Interval
	Direction         dnadata.Direction
	FivePrimePartial  bool
	ThreePrimePartial bool
	// StrandMixed marks a joined location with conflicting part strands
	// (a complemented part inside the join); see dnadata.Feature.StrandMixed.
	StrandMixed bool
}

// codonStartOfAttributes converts the imported /codon_start qualifier into
// the Feature.CodonStart metadata. GenBank defines the qualifier as 1, 2 or
// 3 and defaults to 1 when absent; any other value — including a valueless
// qualifier — is reported as CodonStartInvalid instead of being corrected or
// guessed. The key is the raw qualifier name the parser stores, exactly as
// for /translation.
func codonStartOfAttributes(attrs map[string]string) int {
	raw, ok := attrs["codon_start"]
	if !ok {
		return dnadata.CodonStartAbsent
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 || n > 3 {
		return dnadata.CodonStartInvalid
	}
	return n
}

// parseFeatureLocation converts a Poly location into half-open zero-based
// intervals and the strand direction. Join parts keep their file order,
// matching the demo record's convention for composite features. Partial
// bounds of any join part are OR-ed onto the feature. A join whose parts
// mix strands reports the direction of the join itself and flags
// StrandMixed: the file order of the parts no longer determines the
// biological reading order, so no track may assume one.
func parseFeatureLocation(loc polygb.Location, seqLen int) (featureLocation, error) {
	out := featureLocation{Direction: dnadata.DirectionForward}
	if loc.Complement {
		out.Direction = dnadata.DirectionReverse
	}
	out.FivePrimePartial = loc.FivePrimePartial
	out.ThreePrimePartial = loc.ThreePrimePartial
	if loc.Join {
		for _, sub := range loc.SubLocations {
			subLoc, err := parseFeatureLocation(sub, seqLen)
			if err != nil {
				return featureLocation{}, err
			}
			out.Intervals = append(out.Intervals, subLoc.Intervals...)
			out.FivePrimePartial = out.FivePrimePartial || subLoc.FivePrimePartial
			out.ThreePrimePartial = out.ThreePrimePartial || subLoc.ThreePrimePartial
			// A complemented part inside the join (at any depth) conflicts
			// with the join's own strand marker: the model reports one
			// direction for the whole feature, so such a location is
			// strand-mixed. An outer complement (complement(join(...)))
			// flips every part together and stays uniform.
			if sub.Complement || subLoc.StrandMixed {
				out.StrandMixed = true
			}
		}
		if len(out.Intervals) == 0 {
			return featureLocation{}, newDiagError(nil, "составное расположение без интервалов",
				"compound location without intervals")
		}
		return out, nil
	}
	iv := dnadata.Interval{Start: loc.Start, End: loc.End}
	if err := validateInterval(iv, seqLen); err != nil {
		return featureLocation{}, err
	}
	out.Intervals = []dnadata.Interval{iv}
	return out, nil
}

// validateInterval checks a half-open interval against the record length.
func validateInterval(iv dnadata.Interval, seqLen int) error {
	if iv.Start < 0 || iv.End > seqLen || iv.Start >= iv.End {
		return newDiagError(nil, "координаты %d–%d вне записи длиной %d",
			"coordinates %d–%d are outside the record of length %d", iv.Start+1, iv.End, seqLen)
	}
	return nil
}

// featurePalette is the fixed colour palette GenBank feature types are
// drawn with; typeColor maps a type name to one of these indices.
var featurePalette = []color.RGBA{
	{R: 126, G: 200, B: 169, A: 255},
	{R: 240, G: 196, B: 120, A: 255},
	{R: 150, G: 190, B: 235, A: 255},
	{R: 235, G: 150, B: 160, A: 255},
	{R: 190, G: 170, B: 225, A: 255},
	{R: 140, G: 210, B: 220, A: 255},
	{R: 220, G: 200, B: 140, A: 255},
	{R: 160, G: 220, B: 160, A: 255},
	{R: 230, G: 170, B: 200, A: 255},
	{R: 170, G: 180, B: 230, A: 255},
	{R: 210, G: 220, B: 150, A: 255},
	{R: 150, G: 170, B: 190, A: 255},
}

// terminalPartOf returns the index of the interval that carries the arrow
// head — the biological terminal part of the feature. The parts keep their
// file order, so a forward feature ends on its last part, and a feature
// under an outer complement (complement(join(...))) starts on its first
// part. A single-part feature is always its own terminal.
func terminalPartOf(d dnadata.Direction, parts int) int {
	if parts <= 1 {
		return 0
	}
	if d == dnadata.DirectionReverse {
		return 0
	}
	return parts - 1
}

// typeColorIndex maps each feature type to its palette index. The index
// comes from a deterministic hash of the type name, so a type keeps the
// same colour across records and files no matter which other types occur
// around it; a hash collision simply shares a colour.
func typeColorIndex(features []polygb.Feature) map[string]int {
	idx := make(map[string]int, len(features))
	for _, f := range features {
		if _, ok := idx[f.Type]; !ok {
			idx[f.Type] = typeColor(f.Type)
		}
	}
	return idx
}

// typeColor hashes a GenBank feature type name (FNV-1a, deterministic
// across runs) into a palette index.
func typeColor(typ string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(typ))
	return int(h.Sum32() % uint32(len(featurePalette)))
}
