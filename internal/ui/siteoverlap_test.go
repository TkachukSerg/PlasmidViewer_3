package ui

// The overlapping site-mark tests (spec §6) drive the deterministic pick
// cycling behind the shared site layer: coincident marks of distinct IDs
// stay discoverable through the tooltip multiplicity hint and every one of
// them stays selectable through repeated taps at the same position, in
// record order, across the ring map, the linear map and the details panel.
// A composite feature with several visible parts counts once per overlap
// target, a single-candidate mark is unaffected, and the chain breaks on
// every interruption (empty tap, position change, candidate-set change,
// record/mode/size change, external selection, pointer leaving the
// widget). The fixtures use neutral fake UI coordinates only.

import (
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// overlapUIRecord carries two site features at identical coordinates
// (siteA, siteB — one shared pick point), one far-away control (siteC) and
// one generic CDS that must not participate in the overlap.
func overlapUIRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Сайты-перекрывания",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "siteA", Name: "Сайт А", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0x14, G: 0xA0, B: 0xDC, A: 255}},
			{ID: "siteB", Name: "Сайт Б", Type: "protein_bind", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 400}},
				Color:     color.RGBA{R: 0xA0, G: 0x14, B: 0xDC, A: 255}},
			{ID: "siteC", Name: "Сайт В", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 3000, End: 3300}},
				Color:     color.RGBA{R: 0x14, G: 0xC8, B: 0x78, A: 255}},
			{ID: "cds1", Name: "CDS фикстура", Type: "CDS", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 200, End: 1200}},
				Color:     color.RGBA{R: 0xBE, G: 0x1E, B: 0x1E, A: 255}},
		},
	}
}

// compositeOverlapRecord carries a compound site feature (siteComp, two
// nearby parts) and a single-part site feature (siteX) whose mark centers
// all fall inside one shared pick point: the composite feature must count
// once for the overlap target.
func compositeOverlapRecord() *dnadata.Record {
	return &dnadata.Record{
		Name:     "Составной-сайт",
		Sequence: demo.PlaceholderSequence(5000),
		Topology: dnadata.TopologyCircular,
		Features: []dnadata.Feature{
			{ID: "siteComp", Name: "Составной сайт", Type: "misc_binding", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 100, End: 115}, {Start: 120, End: 135}},
				Color:     color.RGBA{R: 0x14, G: 0xA0, B: 0xDC, A: 255}},
			{ID: "siteX", Name: "Одночастковый сайт", Type: "protein_bind", Direction: dnadata.DirectionForward,
				Intervals: []dnadata.Interval{{Start: 105, End: 130}},
				Color:     color.RGBA{R: 0xA0, G: 0x14, B: 0xDC, A: 255}},
		},
	}
}

// markPoint returns the center of the first mark of the given feature.
func markPoint(marks []mapgeom.SiteMark, id string) mapgeom.Point {
	for _, m := range marks {
		if m.FeatureID == id {
			return mapgeom.Point{X: m.X, Y: m.Y}
		}
	}
	return mapgeom.Point{}
}

func TestSiteCycleAdvanceChainSemantics(t *testing.T) {
	var c siteCycle
	key := siteCycleKey{mode: ModeRing, w: 100, h: 100}
	pos := fyne.NewPos(50, 50)
	cands := []string{"a", "b", "c"}

	// The first tap selects the first candidate; repeated taps at the same
	// position advance and wrap around.
	if got := c.advance(key, pos, cands, ""); got != "a" {
		t.Fatalf("first tap = %q, want a", got)
	}
	if got := c.advance(key, pos, cands, "a"); got != "b" {
		t.Fatalf("second tap = %q, want b", got)
	}
	// A click a couple of pixels apart is the same gesture.
	if got := c.advance(key, fyne.NewPos(51, 49), cands, "b"); got != "c" {
		t.Fatalf("jittered tap = %q, want c", got)
	}
	if got := c.advance(key, pos, cands, "c"); got != "a" {
		t.Fatalf("wrap-around = %q, want a", got)
	}
	// An external selection breaks the chain instead of cycling away.
	if got := c.advance(key, pos, cands, "outside"); got != "a" {
		t.Fatalf("after an external selection = %q, want a (fresh)", got)
	}
	// A tap at another position starts a fresh chain.
	if got := c.advance(key, fyne.NewPos(80, 80), cands, "a"); got != "a" {
		t.Fatalf("other position = %q, want a (fresh)", got)
	}
	// A changed candidate set starts a fresh chain at the same position.
	c.reset()
	c.advance(key, pos, cands, "")
	if got := c.advance(key, pos, []string{"a", "b"}, "a"); got != "a" {
		t.Fatalf("changed candidate set = %q, want a (fresh)", got)
	}
	if got := c.advance(key, pos, []string{"a", "b"}, "a"); got != "b" {
		t.Fatalf("continued chain after the break = %q, want b", got)
	}
	// A changed record/mode/size context starts a fresh chain.
	if got := c.advance(siteCycleKey{mode: ModeLine, w: 100, h: 100}, pos, []string{"a", "b"}, "a"); got != "a" {
		t.Fatalf("changed context = %q, want a (fresh)", got)
	}
	// reset() forgets the chain.
	c.reset()
	if got := c.advance(key, pos, []string{"a", "b"}, "b"); got != "a" {
		t.Fatalf("after reset = %q, want a (fresh)", got)
	}
}

func TestSiteOverlapRingCycling(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(overlapUIRecord())
	w := test.NewApp().NewWindow("sites-overlap-ring")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	shared := markPoint(ctl.Map.circLayout().Sites, "siteA")
	control := markPoint(ctl.Map.circLayout().Sites, "siteC")
	tap := func(p mapgeom.Point) {
		ctl.Map.Tapped(&fyne.PointEvent{Position: hoverPoint(p)})
	}
	selectWant := func(want string) {
		t.Helper()
		if ctrl.Selected() != want {
			t.Fatalf("selection = %q, want %q", ctrl.Selected(), want)
		}
	}

	// Repeated taps at the shared center cycle through both features in
	// record order and wrap around.
	tap(shared)
	selectWant("siteA")
	tap(shared)
	selectWant("siteB")
	tap(shared)
	selectWant("siteA")

	// The tooltip names the hovered feature, the multiplicity and the
	// cycling; a stable hover inside the same feature keeps its wrap.
	ctl.Map.MouseIn(hoverEvent(hoverPoint(shared)))
	text := tooltipText(t, ctl.Map)
	for _, want := range []string{"Сайт А", "2 участка", "повторный клик переключает выбор"} {
		if !strings.Contains(text, want) {
			t.Fatalf("tooltip %q lacks %q", text, want)
		}
	}
	wraps := ctl.Map.tipWraps
	ctl.Map.MouseMoved(hoverEvent(hoverPoint(shared)))
	if ctl.Map.tipWraps != wraps {
		t.Fatalf("a stable hover rewrapped the tooltip: %d -> %d", wraps, ctl.Map.tipWraps)
	}
	ctl.Map.MouseOut()

	// Tapping empty space clears the selection and breaks the chain: the
	// next tap at the shared center starts fresh on the first candidate.
	tap(mapgeom.Point{X: 2, Y: 2})
	selectWant("")
	tap(shared)
	selectWant("siteA")

	// A single-candidate mark is unaffected: repeated taps keep selecting
	// it instead of cycling.
	tap(control)
	selectWant("siteC")
	tap(control)
	selectWant("siteC")
}

func TestSiteOverlapLinearCycling(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(overlapUIRecord())
	w := test.NewApp().NewWindow("sites-overlap-line")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()

	shared := markPoint(ctl.Map.linLayout().Sites, "siteA")
	tap := func(p mapgeom.Point) {
		ctl.Map.Tapped(&fyne.PointEvent{Position: hoverPoint(p)})
	}
	tap(shared)
	if ctrl.Selected() != "siteA" {
		t.Fatalf("first tap in linear mode = %q, want siteA", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteB" {
		t.Fatalf("second tap in linear mode = %q, want siteB", ctrl.Selected())
	}
	ctl.Map.MouseIn(hoverEvent(hoverPoint(shared)))
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "2 участка") ||
		!strings.Contains(text, "повторный клик переключает выбор") {
		t.Fatalf("linear tooltip %q lacks the multiplicity hint", text)
	}
	// The pointer leaving the map breaks the chain: the next tap at the
	// same position starts fresh on the first candidate.
	ctl.Map.MouseOut()
	tap(shared)
	if ctrl.Selected() != "siteA" {
		t.Fatalf("after the pointer left = %q, want siteA (fresh)", ctrl.Selected())
	}
}

func TestSiteOverlapDetailsCycling(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(overlapUIRecord())
	w := test.NewApp().NewWindow("sites-overlap-details")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	panel := ctl.Details
	shared := mapgeom.Point{}
	var found bool
	for _, row := range panel.bands[:panel.bandsDrawn] {
		if p := markPoint(row.Sites, "siteA"); p != (mapgeom.Point{}) {
			shared, found = p, true
		}
	}
	if !found {
		t.Fatal("the details panel must place the siteA mark")
	}
	tap := func(p mapgeom.Point) {
		panel.Tapped(&fyne.PointEvent{Position: hoverPoint(p)})
	}
	tap(shared)
	if ctrl.Selected() != "siteA" {
		t.Fatalf("first panel tap = %q, want siteA", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteB" {
		t.Fatalf("second panel tap = %q, want siteB", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteA" {
		t.Fatalf("third panel tap = %q, want siteA (wrap)", ctrl.Selected())
	}

	// The panel tooltip carries the same multiplicity hint.
	panel.MouseIn(hoverEvent(hoverPoint(shared)))
	text := strings.Join(panel.tipLines, " ")
	for _, want := range []string{"2 участка", "повторный клик переключает выбор"} {
		if !strings.Contains(text, want) {
			t.Fatalf("panel tooltip %q lacks %q", text, want)
		}
	}
	panel.MouseOut()

	// A miss in the panel keeps the selection (the panel never clears what
	// the user did not point at) and breaks the chain.
	tap(mapgeom.Point{X: 2, Y: 2})
	if ctrl.Selected() != "siteA" {
		t.Fatalf("a panel miss changed the selection to %q", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteA" {
		t.Fatalf("after the break = %q, want siteA (fresh)", ctrl.Selected())
	}
}

func TestSiteOverlapCompositeCountsOnce(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(compositeOverlapRecord())
	w := test.NewApp().NewWindow("sites-overlap-compound")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	// Ring: at the single-part mark's center the compound feature counts
	// once — the candidate set has exactly two entries.
	shared := markPoint(ctl.Map.circLayout().Sites, "siteX")
	cands := mapgeom.SiteMarkCandidates(ctl.Map.circLayout().Sites, shared)
	if len(cands) != 2 || cands[0] != "siteComp" || cands[1] != "siteX" {
		t.Fatalf("ring candidates = %v, want [siteComp siteX] (composite counted once)", cands)
	}
	tap := func(p mapgeom.Point) {
		ctl.Map.Tapped(&fyne.PointEvent{Position: hoverPoint(p)})
	}
	// The cycle alternates: the composite feature is never selected twice
	// in a row and every candidate at the point stays selectable.
	tap(shared)
	if ctrl.Selected() != "siteComp" {
		t.Fatalf("first tap = %q, want siteComp", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteX" {
		t.Fatalf("second tap = %q, want siteX", ctrl.Selected())
	}
	tap(shared)
	if ctrl.Selected() != "siteComp" {
		t.Fatalf("third tap = %q, want siteComp (the composite must not count twice)", ctrl.Selected())
	}

	// The details panel windows rows at a few dozen base pairs per row, so
	// at the acceptance sizes its mark centers stay far enough apart to
	// keep separate pick points: the compound parts do not share a candidate
	// there. The compressed geometry lives on the ring and the linear full
	// view — check the linear one below.

	// Linear at the full view compresses the same coordinates: the
	// compound feature still counts once and the cycle alternates.
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture()
	linShared := markPoint(ctl.Map.linLayout().Sites, "siteX")
	if c := mapgeom.SiteMarkCandidates(ctl.Map.linLayout().Sites, linShared); len(c) != 2 ||
		c[0] != "siteComp" || c[1] != "siteX" {
		t.Fatalf("linear candidates = %v, want [siteComp siteX] (composite counted once)", c)
	}
	ctl.Map.Tapped(&fyne.PointEvent{Position: hoverPoint(linShared)})
	if ctrl.Selected() != "siteComp" {
		t.Fatalf("linear first tap = %q, want siteComp", ctrl.Selected())
	}
	ctl.Map.Tapped(&fyne.PointEvent{Position: hoverPoint(linShared)})
	if ctrl.Selected() != "siteX" {
		t.Fatalf("linear second tap = %q, want siteX", ctrl.Selected())
	}
}

func TestSiteOverlapHintTextsAndFit(t *testing.T) {
	// The hint names the count with the correct Russian plural form and
	// the repeated-click cycling.
	for n, want := range map[int]string{
		2:  "В этой точке: 2 участка — повторный клик переключает выбор",
		3:  "В этой точке: 3 участка — повторный клик переключает выбор",
		5:  "В этой точке: 5 участков — повторный клик переключает выбор",
		11: "В этой точке: 11 участков — повторный клик переключает выбор",
		21: "В этой точке: 21 участок — повторный клик переключает выбор",
		22: "В этой точке: 22 участка — повторный клик переключает выбор",
	} {
		if got := siteOverlapHint(LanguageRussian, n); got != want {
			t.Fatalf("hint(%d) = %q, want %q", n, got, want)
		}
	}

	// The hint is the last tooltip line when it fits and the first line
	// the box drops when the space runs out.
	faces := testFaces(t)
	meas := faces.Measurer()
	_, lineH := meas.Measure("")
	content := []string{"Название", "101–200", "прямая цепь", siteOverlapHint(LanguageRussian, 2)}
	lines := fitTooltipLines(meas, content, 400, 1000)
	joined := strings.Join(lines, " ")
	if !strings.Contains(joined, "прямая цепь") || !strings.Contains(joined, "переключает выбор") {
		t.Fatalf("fitted lines %v must keep the direction and the hint", lines)
	}
	if last := lines[len(lines)-1]; !strings.Contains(last, "выбор") {
		t.Fatalf("the hint must come last, got %q", last)
	}
	tight := fitTooltipLines(meas, content, 400, 2*tipPadY+2*lineH+tipLineGap)
	if len(tight) != 2 || tight[1] != "прямая цепь" {
		t.Fatalf("tight box = %v, want the hint dropped with the direction last", tight)
	}
}
