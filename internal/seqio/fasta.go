package seqio

import (
	"strings"

	polyfasta "github.com/bebop/poly/io/fasta"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// parseFASTA parses FASTA data with the pinned Poly parser. FASTA carries
// no features and no topology, so records are always linear and
// annotation-free; the sequence is upper-cased and validated against the
// IUPAC DNA alphabet.
func parseFASTA(data []byte) (*Result, error) {
	// Normalise line endings first: Poly's scanner splits on "\n" only and
	// would keep a trailing "\r" inside the sequence of CRLF files.
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	entries, err := polyfasta.Parse(strings.NewReader(text))
	if err != nil {
		// The poly error is third-party text: it stays verbatim in every
		// language as the wrapped cause, only the label around it follows
		// the interface language.
		return nil, newDiagError(err, "не удалось разобрать FASTA: %s", "failed to parse FASTA: %s")
	}
	if len(entries) == 0 {
		return nil, newDiagError(nil, "в файле нет записей FASTA",
			"the file contains no FASTA records")
	}
	res := &Result{Records: make([]dnadata.Record, 0, len(entries))}
	for i, entry := range entries {
		fields := strings.Fields(entry.Name)
		if len(fields) == 0 {
			return nil, newDiagError(nil,
				"запись FASTA №%d: пустое имя (строка заголовка без названия)",
				"FASTA record #%d: empty name (a header line without a title)", i+1)
		}
		seq := strings.ToUpper(entry.Sequence)
		if err := validateSequence(seq, fields[0]); err != nil {
			return nil, err
		}
		res.Records = append(res.Records, dnadata.Record{
			Name:     fields[0],
			Topology: dnadata.TopologyLinear,
			Sequence: seq,
		})
	}
	return res, nil
}
