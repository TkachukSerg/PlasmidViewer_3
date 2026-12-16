// Package demo provides the fixed, synthetic demo record shown by the
// application. The sequence is an arbitrary deterministic placeholder
// (seeded PRNG over ACGT); it carries no biological meaning. Feature labels
// are neutral («Участок A», …) and contain no functional designs.
package demo

import (
	"image/color"
	"math/rand"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
)

// DemoLength is the length of the demo sequence in bases.
const DemoLength = 5000

// demoSeed keeps the placeholder sequence reproducible across runs.
const demoSeed = 20240607

// palette holds the stable per-feature colours shared by the circular map,
// the linear map and the details panel.
var palette = []color.RGBA{
	{R: 126, G: 200, B: 169, A: 255}, // A green
	{R: 240, G: 196, B: 120, A: 255}, // B sand
	{R: 150, G: 190, B: 235, A: 255}, // C blue
	{R: 235, G: 150, B: 160, A: 255}, // D pink
	{R: 190, G: 170, B: 225, A: 255}, // E lilac
	{R: 140, G: 210, B: 220, A: 255}, // F cyan
	{R: 220, G: 200, B: 140, A: 255}, // G khaki
}

// Names maps feature ordinal (0 = «Участок A») to its neutral label.
var names = []string{"A", "B", "C", "D", "E", "F", "G"}

// PlaceholderSequence returns the deterministic demo sequence of n bases.
func PlaceholderSequence(n int) string {
	r := rand.New(rand.NewSource(demoSeed))
	bases := []byte{'A', 'C', 'G', 'T'}
	out := make([]byte, n)
	for i := range out {
		out[i] = bases[r.Intn(len(bases))]
	}
	return string(out)
}

// Record builds the demo record. The feature set deliberately exercises the
// map geometry: forward and reverse strands, two overlapping features on
// separate tracks, a one-base interval, an unknown-direction interval and a
// composite feature joined across the ring origin.
func Record() *dnadata.Record {
	feats := []dnadata.Feature{
		{ID: "A", Name: "Участок " + names[0], Direction: dnadata.DirectionForward,
			Intervals: []dnadata.Interval{{Start: 100, End: 900}}, Color: palette[0]},
		{ID: "B", Name: "Участок " + names[1], Direction: dnadata.DirectionReverse,
			Intervals: []dnadata.Interval{{Start: 950, End: 1600}}, Color: palette[1]},
		{ID: "C", Name: "Участок " + names[2], Direction: dnadata.DirectionForward,
			Intervals: []dnadata.Interval{{Start: 1400, End: 2300}}, Color: palette[2]},
		{ID: "D", Name: "Участок " + names[3], Direction: dnadata.DirectionForward,
			Intervals: []dnadata.Interval{{Start: 2400, End: 2401}}, Color: palette[3]},
		{ID: "E", Name: "Участок " + names[4], Direction: dnadata.DirectionForward,
			// Forward join across the ring origin; the biological 3' end is
			// the last part in file order, so the head sits on {0,300}.
			Intervals:    []dnadata.Interval{{Start: 4600, End: DemoLength}, {Start: 0, End: 300}},
			TerminalPart: 1,
			Color:        palette[4]},
		{ID: "F", Name: "Участок " + names[5], Direction: dnadata.DirectionReverse,
			Intervals: []dnadata.Interval{{Start: 3000, End: 3900}}, Color: palette[5]},
		{ID: "G", Name: "Участок " + names[6], Direction: dnadata.DirectionUnknown,
			Intervals: []dnadata.Interval{{Start: 3950, End: 4500}}, Color: palette[6]},
	}
	return &dnadata.Record{
		Name:     "Демо-запись PV-1",
		Topology: dnadata.TopologyCircular,
		Sequence: PlaceholderSequence(DemoLength),
		Features: feats,
	}
}
