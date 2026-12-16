package ui

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

// The hover tests drive the tooltip through the same entry points the real
// drivers use: the desktop.Hoverable methods for the logic, and
// test.MoveMouse for the event routing through the test driver. The
// tooltip must show the feature name, one-based inclusive coordinates and
// direction for every hit target — including unlabelled features and any
// part of a compound feature — without selecting, changing the mode or
// scrolling the details panel, and it must never stay stale across
// state changes.

func hoverEvent(pos fyne.Position) *desktop.MouseEvent {
	return &desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: pos}}
}

func hoverPoint(p mapgeom.Point) fyne.Position {
	return fyne.NewPos(float32(math.Round(p.X)), float32(math.Round(p.Y)))
}

// assertTooltipInside checks the visible tooltip box stays within the map
// widget, the headless stand-in for the viewport.
func assertTooltipInside(t *testing.T, m *MapWidget) {
	t.Helper()
	if !m.tip.Visible() {
		return
	}
	sz := m.Size()
	pos, size := m.tip.Position(), m.tip.Size()
	if pos.X < 0 || pos.Y < 0 ||
		float64(pos.X)+float64(size.Width) > float64(sz.Width) ||
		float64(pos.Y)+float64(size.Height) > float64(sz.Height) {
		t.Fatalf("tooltip at %v size %v leaves the map %v", pos, size, sz)
	}
}

// tooltipText returns the tooltip's display lines joined for substring
// assertions (the wrap may split a line, but never reorders content).
func tooltipText(t *testing.T, m *MapWidget) string {
	t.Helper()
	return strings.Join(m.tipLines, " ")
}

// TestHoverRingShowsTooltipWithoutSelectingOrScrolling checks the core
// contract on the ring: hovering a feature's band shows name, one-based
// inclusive coordinates and direction, leaves the selection empty and
// never scrolls the details panel.
func TestHoverRingShowsTooltipWithoutSelectingOrScrolling(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("hover-ring")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	topBefore := ctl.Details.TopBP()
	loBefore, hiBefore := ctl.Details.VisibleRange()

	// Feature C covers 1400..2300 zero-based: 1401–2300 one-based.
	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "C")
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))

	if ctl.Map.tipID != "C" {
		t.Fatalf("hovering C's band: tooltip feature = %q, want C", ctl.Map.tipID)
	}
	if !ctl.Map.tip.Visible() {
		t.Fatal("the tooltip must be visible while hovering a feature")
	}
	text := tooltipText(t, ctl.Map)
	for _, want := range []string{"Участок C", "1401–2300", "прямая цепь"} {
		if !strings.Contains(text, want) {
			t.Fatalf("tooltip %q lacks %q", text, want)
		}
	}
	if ctrl.Selected() != "" {
		t.Fatalf("hover selected %q; hovering must not select", ctrl.Selected())
	}
	if ctl.Details.TopBP() != topBefore {
		t.Fatalf("hover scrolled the details panel: TopBP %d -> %d", topBefore, ctl.Details.TopBP())
	}
	if lo, hi := ctl.Details.VisibleRange(); lo != loBefore || hi != hiBefore {
		t.Fatalf("hover changed the visible range [%d,%d) -> [%d,%d)", loBefore, hiBefore, lo, hi)
	}
	assertTooltipInside(t, ctl.Map)
}

// TestHoverCompoundFeatureTooltipCoversAllParts checks that any part of a
// compound feature (the ring-origin join «Участок E») shows the whole
// feature with every one-based part in the tooltip.
func TestHoverCompoundFeatureTooltipCoversAllParts(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	w := test.NewApp().NewWindow("hover-join")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	l := mapgeom.LayoutCircular(ctrl.Record(), "", mapgeom.Options{
		Width: float64(ctl.Map.Size().Width), Height: float64(ctl.Map.Size().Height),
		Measure: faces.Measurer(),
	})
	var parts []mapgeom.Point
	for _, a := range l.Arcs {
		if a.FeatureID == "E" {
			parts = append(parts, mapgeom.PointAt(l.Center,
				(a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2))
		}
	}
	if len(parts) != 2 {
		t.Fatalf("fixture: expected 2 arcs for the join feature E, got %d", len(parts))
	}
	for i, p := range parts {
		ctl.Map.MouseMoved(hoverEvent(hoverPoint(p)))
		if ctl.Map.tipID != "E" {
			t.Fatalf("part %d: tooltip feature = %q, want E", i, ctl.Map.tipID)
		}
		text := tooltipText(t, ctl.Map)
		for _, want := range []string{"Участок E", "4601–5000", "1–300", "прямая цепь"} {
			if !strings.Contains(text, want) {
				t.Fatalf("part %d: tooltip %q lacks %q", i, text, want)
			}
		}
		assertTooltipInside(t, ctl.Map)
	}
	if ctrl.Selected() != "" {
		t.Fatalf("hover selected %q; hovering must not select", ctrl.Selected())
	}
}

// TestHoverUnlabelledFeatureStillTooltips checks that a feature whose
// label was dropped for lack of space still answers hover with the same
// tooltip on any part of its band.
func TestHoverUnlabelledFeatureStillTooltips(t *testing.T) {
	rec := crowdedRecord()
	faces := testFaces(t)
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("hover-unlabelled")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	size := ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	// Find a feature drawn as an arc but without any label.
	target, targetArc := "", mapgeom.Arc{}
	found := false
	for _, a := range l.Arcs {
		labelled := false
		for _, lab := range l.Labels {
			if lab.FeatureID == a.FeatureID {
				labelled = true
				break
			}
		}
		if !labelled {
			target, targetArc, found = a.FeatureID, a, true
			break
		}
	}
	if !found {
		t.Fatal("fixture: the crowded record must drop some callout labels")
	}
	feat, ok := rec.FeatureByID(target)
	if !ok {
		t.Fatalf("fixture: feature %q missing", target)
	}
	p := mapgeom.PointAt(l.Center, (targetArc.BodyStartAngle+targetArc.BodyEndAngle)/2,
		(targetArc.R0+targetArc.R1)/2)
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))

	if ctl.Map.tipID != target {
		t.Fatalf("hovering unlabelled %q: tooltip feature = %q", target, ctl.Map.tipID)
	}
	want := fmt.Sprintf("%d–%d", feat.Intervals[0].Start+1, feat.Intervals[0].End)
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, want) {
		t.Fatalf("tooltip %q lacks the coordinates %q", text, want)
	}
	if ctrl.Selected() != "" {
		t.Fatalf("hover selected %q; hovering must not select", ctrl.Selected())
	}
	assertTooltipInside(t, ctl.Map)
}

// TestHoverLinearTooltipUpdatesAndClears checks the line mode: moving
// between arrows updates the tooltip, empty space and leaving the widget
// clear it, and nothing selects.
func TestHoverLinearTooltipUpdatesAndClears(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	ctrl.SetMode(ModeLine)
	w := test.NewApp().NewWindow("hover-line")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	l := mapgeom.LayoutLinear(ctrl.Record(), "", ctrl.View(), mapgeom.Options{
		Width: float64(ctl.Map.Size().Width), Height: float64(ctl.Map.Size().Height),
		Measure: faces.Measurer(),
	})
	mid := func(id string) mapgeom.Point {
		for _, a := range l.Arrows {
			if a.FeatureID == id {
				return mapgeom.Point{X: (a.BodyX0 + a.BodyX1) / 2, Y: (a.Y0 + a.Y1) / 2}
			}
		}
		t.Fatalf("fixture: no arrow for %q", id)
		return mapgeom.Point{}
	}

	ctl.Map.MouseIn(hoverEvent(hoverPoint(mid("A"))))
	if ctl.Map.tipID != "A" {
		t.Fatalf("hovering A: tooltip feature = %q, want A", ctl.Map.tipID)
	}
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "101–900") ||
		!strings.Contains(text, "прямая цепь") {
		t.Fatalf("tooltip %q lacks A's coordinates/direction", text)
	}

	// B is reverse-strand: the tooltip must switch content and wording.
	ctl.Map.MouseMoved(hoverEvent(hoverPoint(mid("B"))))
	if ctl.Map.tipID != "B" {
		t.Fatalf("hovering B: tooltip feature = %q, want B", ctl.Map.tipID)
	}
	if text := tooltipText(t, ctl.Map); !strings.Contains(text, "951–1600") ||
		!strings.Contains(text, "обратная цепь") {
		t.Fatalf("tooltip %q lacks B's coordinates/direction", text)
	}

	// Empty space clears; the top-left corner is outside the plot area.
	ctl.Map.MouseMoved(hoverEvent(fyne.NewPos(3, 3)))
	if ctl.Map.tip.Visible() || ctl.Map.tipID != "" {
		t.Fatalf("hover over empty space must clear the tooltip (tipID %q)", ctl.Map.tipID)
	}

	ctl.Map.MouseMoved(hoverEvent(hoverPoint(mid("A"))))
	if !ctl.Map.tip.Visible() {
		t.Fatal("the tooltip must come back over a feature")
	}
	ctl.Map.MouseOut()
	if ctl.Map.tip.Visible() || ctl.Map.tipID != "" {
		t.Fatal("leaving the map must clear the tooltip")
	}
	if ctrl.Selected() != "" {
		t.Fatalf("hover selected %q; hovering must not select", ctrl.Selected())
	}
	assertTooltipInside(t, ctl.Map)
}

// TestHoverStateChangesNeverLeaveStaleTooltip checks the anti-stale
// contract: after a mode switch or a record replacement the tooltip must
// match the layout under the last pointer position — never the feature
// hovered before the change.
func TestHoverStateChangesNeverLeaveStaleTooltip(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("hover-stale")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "C")
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))
	if ctl.Map.tipID != "C" || !ctl.Map.tip.Visible() {
		t.Fatalf("setup: hovering C must show its tooltip (tipID %q)", ctl.Map.tipID)
	}

	// Mode switch: the same pointer position now hits the line layout.
	ctrl.SetMode(ModeLine)
	assertTooltipMatchesHit(t, ctl.Map)

	// Record replacement: everything under the pointer changes identity.
	other := &dnadata.Record{
		Name: "Другая", Topology: dnadata.TopologyLinear,
		Sequence: strings.Repeat("A", 400),
		Features: []dnadata.Feature{{ID: "X", Name: "Участок X",
			Direction: dnadata.DirectionReverse, Intervals: []dnadata.Interval{{Start: 50, End: 150}},
			Color: ctrl.Record().Features[0].Color}},
	}
	ctrl.SetRecord(other)
	assertTooltipMatchesHit(t, ctl.Map)

	ctl.Map.MouseOut()
	if ctl.Map.tip.Visible() || ctl.Map.tipID != "" {
		t.Fatal("MouseOut must clear the tooltip")
	}
}

// assertTooltipMatchesHit checks the tooltip either stays hidden (the last
// pointer position hits nothing in the current layout) or shows exactly
// the feature the current layout puts under that position.
func assertTooltipMatchesHit(t *testing.T, m *MapWidget) {
	t.Helper()
	sz := m.Size()
	inside := m.hoverPos.X >= 0 && m.hoverPos.Y >= 0 &&
		float64(m.hoverPos.X) < float64(sz.Width) && float64(m.hoverPos.Y) < float64(sz.Height)
	if !inside {
		if m.tip.Visible() {
			t.Fatalf("stale tooltip %q left over while the pointer left the widget", m.tipID)
		}
		return
	}
	id, ok := m.hitAt(m.hoverPos)
	if !ok {
		if m.tip.Visible() {
			t.Fatalf("stale tooltip %q left over while the pointer hits nothing", m.tipID)
		}
		return
	}
	if m.tipID != id {
		t.Fatalf("stale tooltip %q while the pointer hits %q", m.tipID, id)
	}
	if !m.tip.Visible() {
		t.Fatalf("the tooltip for %q must stay visible after the state change", id)
	}
	f, _ := m.ctrl.FeatureByID(id)
	for _, want := range featureTooltipLines(LanguageRussian, f) {
		if !strings.Contains(tooltipText(t, m), want) {
			t.Fatalf("tooltip %q lacks the fresh line %q", tooltipText(t, m), want)
		}
	}
	assertTooltipInside(t, m)
}

// TestHoverResizeKeepsTooltipInside checks both acceptance sizes with a
// very long feature name: the tooltip wraps and stays inside the widget
// through a 1280×800 → 800×600 resize while hovering.
func TestHoverResizeKeepsTooltipInside(t *testing.T) {
	faces := testFaces(t)
	long := strings.Repeat("длинное-имя-", 20)
	rec := &dnadata.Record{
		Name: "Длинное", Topology: dnadata.TopologyCircular,
		Sequence: strings.Repeat("A", 2000),
		Features: []dnadata.Feature{{ID: "L", Name: long,
			Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 100, End: 1200}},
			Color: demo.Record().Features[0].Color}},
	}
	ctrl := NewController(rec)
	w := test.NewApp().NewWindow("hover-resize")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	size := ctl.Map.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var p mapgeom.Point
	found := false
	for _, a := range l.Arcs {
		if a.FeatureID == "L" {
			// A point on the right half of the ring: the tooltip must flip
			// or clamp to stay inside instead of overflowing the edge.
			p = mapgeom.PointAt(l.Center, 0.2, (a.R0+a.R1)/2)
			found = true
		}
	}
	if !found {
		t.Fatal("fixture: no arc for feature L")
	}
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))
	if !ctl.Map.tip.Visible() {
		t.Fatal("hovering the long-name feature must show its tooltip")
	}
	if float64(ctl.Map.tip.Size().Width) > float64(size.Width) {
		t.Fatalf("tooltip width %v exceeds the map width %v", ctl.Map.tip.Size().Width, size.Width)
	}
	assertTooltipInside(t, ctl.Map)

	// Resize while hovering: the layout hook must keep the tooltip valid.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	size2 := ctl.Map.Size()
	if size2.Width == size.Width && size2.Height == size.Height {
		t.Fatalf("map size unchanged after resize: %v", size2)
	}
	assertTooltipMatchesHit(t, ctl.Map)

	// Hover again at the new size, near the right edge.
	l2 := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size2.Width), Height: float64(size2.Height), Measure: faces.Measurer(),
	})
	found = false
	for _, a := range l2.Arcs {
		if a.FeatureID == "L" {
			p = mapgeom.PointAt(l2.Center, 0.0, (a.R0+a.R1)/2)
			found = true
		}
	}
	if !found {
		t.Fatal("fixture: no arc for feature L at the new size")
	}
	ctl.Map.MouseMoved(hoverEvent(hoverPoint(p)))
	if !ctl.Map.tip.Visible() {
		t.Fatal("the tooltip must be visible after the re-hover at 800x600")
	}
	assertTooltipInside(t, ctl.Map)
}

// TestHoverThenTapStillSelects checks that hover state does not interfere
// with tapping: the tap under the pointer still selects the feature.
func TestHoverThenTapStillSelects(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("hover-tap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()

	p := ringBodyMid(t, ctrl.Record(), faces, ctl.Map.Size(), "D")
	ctl.Map.MouseIn(hoverEvent(hoverPoint(p)))
	if ctrl.Selected() != "" {
		t.Fatalf("hover selected %q", ctrl.Selected())
	}
	test.TapAt(ctl.Map, hoverPoint(p))
	if ctrl.Selected() != "D" {
		t.Fatalf("tap after hover selected %q, want D", ctrl.Selected())
	}
}

// TestHoverRoutesThroughTestDriver drives test.MoveMouse over a window
// whose content is the map itself, proving the desktop.Hoverable wiring:
// the test driver finds the widget, delivers MouseIn/MouseMoved and the
// tooltip follows; moving off any feature clears it.
func TestHoverRoutesThroughTestDriver(t *testing.T) {
	faces := testFaces(t)
	ctrl := newRussianController(demo.Record())
	m := NewMapWidget(ctrl, faces)
	w := test.NewApp().NewWindow("hover-route")
	w.SetContent(m)
	w.Resize(fyne.NewSize(1000, 700))
	w.Show()
	w.Canvas().Capture()

	p := ringBodyMid(t, ctrl.Record(), faces, m.Size(), "F")
	test.MoveMouse(w.Canvas(), hoverPoint(p))
	if m.tipID != "F" || !m.tip.Visible() {
		t.Fatalf("MoveMouse over F: tipID %q visible %v", m.tipID, m.tip.Visible())
	}
	if text := tooltipText(t, m); !strings.Contains(text, "3001–3900") ||
		!strings.Contains(text, "обратная цепь") {
		t.Fatalf("tooltip %q lacks F's coordinates/direction", text)
	}
	if ctrl.Selected() != "" {
		t.Fatalf("MoveMouse selected %q", ctrl.Selected())
	}

	test.MoveMouse(w.Canvas(), fyne.NewPos(3, 3))
	if m.tip.Visible() || m.tipID != "" {
		t.Fatal("MoveMouse over empty space must clear the tooltip")
	}
	assertTooltipInside(t, m)
}

// TestFeatureTooltipLinesFormat pins the tooltip content format: name, then
// one-based inclusive coordinates in interval order, then the strand label.
func TestFeatureTooltipLinesFormat(t *testing.T) {
	single := dnadata.Feature{Name: "Один", Direction: dnadata.DirectionForward,
		Intervals: []dnadata.Interval{{Start: 100, End: 200}}}
	if got, want := strings.Join(featureTooltipLines(LanguageRussian, single), "|"), "Один|101–200|прямая цепь"; got != want {
		t.Fatalf("single = %q, want %q", got, want)
	}
	compound := dnadata.Feature{Name: "Составной", Direction: dnadata.DirectionReverse,
		Intervals: []dnadata.Interval{{Start: 100, End: 200}, {Start: 5, End: 10}}}
	if got, want := strings.Join(featureTooltipLines(LanguageRussian, compound), "|"),
		"Составной|101–200, 6–10|обратная цепь"; got != want {
		t.Fatalf("compound = %q, want %q", got, want)
	}
	unknown := dnadata.Feature{Name: "Неизвестный",
		Intervals: []dnadata.Interval{{Start: 0, End: 1}}}
	if got, want := strings.Join(featureTooltipLines(LanguageRussian, unknown), "|"),
		"Неизвестный|1–1|направление не указано"; got != want {
		t.Fatalf("unknown = %q, want %q", got, want)
	}
}

// TestFitTooltipLinesWrapsAndCaps checks that fitting wraps every line
// within maxW without losing content (including hard-broken tokens) and
// that a too-small maxH caps the box to the lines that fit while keeping
// the name first and the direction last.
func TestFitTooltipLinesWrapsAndCaps(t *testing.T) {
	faces := testFaces(t)
	meas := faces.Measurer()
	// Wide enough for the direction label on one line, narrow enough to
	// wrap the oversized name and the coordinate list.
	const maxW = 200.0
	name := strings.Repeat("супердлинноесловобезпробелов-", 3) + " и ещё слова"
	coords := strings.Repeat("1234–5678, ", 40) + "1–2"
	dir := "прямая цепь"
	content := []string{name, coords, dir}
	_, lineH := meas.Measure("")

	lines := fitTooltipLines(meas, content, maxW, 1000)
	if len(lines) < 3 {
		t.Fatalf("the long name must wrap, got %d line(s)", len(lines))
	}
	var rebuilt strings.Builder
	for _, l := range lines {
		if w, _ := meas.Measure(l); w > maxW+0.5 {
			// Only a single rune wider than maxW may exceed: breakWord
			// always starts a line even when one rune does not fit.
			if rw, _ := meas.Measure(string([]rune(l)[0])); rw <= maxW {
				t.Fatalf("line %q measures %v > %v", l, w, maxW)
			}
		}
		rebuilt.WriteString(strings.ReplaceAll(l, " ", ""))
	}
	if lines[len(lines)-1] != dir {
		t.Fatalf("the direction must stay the last line, got %q", lines[len(lines)-1])
	}
	if !strings.HasPrefix(rebuilt.String(), strings.ReplaceAll(name, " ", "")) {
		t.Fatalf("wrap lost the name: %q", rebuilt.String())
	}
	if !strings.HasSuffix(rebuilt.String(), strings.ReplaceAll(coords+dir, " ", "")) {
		t.Fatalf("wrap lost coordinates or direction: %q", rebuilt.String())
	}

	// Two lines fit: name fragment plus direction, coordinates dropped.
	two := fitTooltipLines(meas, content, maxW, 2*tipPadY+2*lineH+tipLineGap)
	if len(two) != 2 || two[1] != dir {
		t.Fatalf("capped box = %v, want [name fragment, direction]", two)
	}
	// One line fits: the direction alone.
	one := fitTooltipLines(meas, content, maxW, 2*tipPadY+lineH)
	if len(one) != 1 || one[0] != dir {
		t.Fatalf("capped box = %v, want [direction]", one)
	}
}

// TestHoverCacheKeysAreIndependent is the regression for the shared-key
// cache bug: warming both mode layouts and then changing the record at
// equal length, the selection or the size in one mode must not hand the
// other mode a stale layout when switching back.
func TestHoverCacheKeysAreIndependent(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("cache-keys")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	m := ctl.Map

	// Warm both layouts while the demo record is loaded.
	m.circLayout()
	m.linLayout()

	// Same-length replacement record with different feature identity.
	other := &dnadata.Record{
		Name: "Равной длины", Topology: dnadata.TopologyCircular,
		Sequence: strings.Repeat("A", 5000),
		Features: []dnadata.Feature{{ID: "Z", Name: "Участок Z",
			Direction: dnadata.DirectionForward, Intervals: []dnadata.Interval{{Start: 0, End: 5000}},
			Color: demo.Record().Features[0].Color}},
	}
	ctrl.SetRecord(other)
	// Only the circular layout is rebuilt for the new record...
	if got := m.circLayout(); len(got.Arcs) == 0 || got.Arcs[0].FeatureID != "Z" {
		t.Fatalf("circular layout of the new record: %+v", got.Arcs)
	}
	// ...so the linear layout must still rebuild to the new record.
	wantLin := mapgeom.LayoutLinear(other, "", ctrl.View(), mapgeom.Options{
		Width: float64(m.Size().Width), Height: float64(m.Size().Height), Measure: faces.Measurer(),
	})
	if gotLin := m.linLayout(); !sameArrowIDs(gotLin, wantLin) {
		t.Fatal("stale linear layout after a record swap that warmed only the ring cache")
	}

	// Selection change, warm the linear layout, require a fresh ring.
	ctrl.Select("Z")
	_ = m.linLayout()
	if got := m.circLayout(); got.Selected != "Z" {
		t.Fatalf("stale circular layout after a selection change: Selected = %q", got.Selected)
	}

	// Size change, warm the linear layout, require a fresh ring size.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	_ = m.linLayout()
	wantCirc := mapgeom.LayoutCircular(other, "Z", mapgeom.Options{
		Width: float64(m.Size().Width), Height: float64(m.Size().Height), Measure: faces.Measurer(),
	})
	if got := m.circLayout(); got.Width != wantCirc.Width || got.Height != wantCirc.Height {
		t.Fatalf("stale circular layout after resize: %v×%v, want %v×%v",
			got.Width, got.Height, wantCirc.Width, wantCirc.Height)
	}
}

func sameArrowIDs(got, want *mapgeom.LinearLayout) bool {
	if len(got.Arrows) != len(want.Arrows) {
		return false
	}
	for i := range got.Arrows {
		if got.Arrows[i].FeatureID != want.Arrows[i].FeatureID {
			return false
		}
	}
	return true
}

// TestHoverCapsLongContentInsideWidget checks that an exceptionally long
// name plus a long compound interval list keeps the tooltip box inside the
// widget at 800×600: coordinates drop with an ellipsis while the name and
// the strand stay readable.
func TestHoverCapsLongContentInsideWidget(t *testing.T) {
	faces := testFaces(t)
	// 400 coordinate fragments plus a very long name overflow the line
	// budget of an 800×600 map: the fixture for the height cap.
	ivs := make([]dnadata.Interval, 0, 400)
	for i := 0; i < 400; i++ {
		ivs = append(ivs, dnadata.Interval{Start: i * 5, End: i*5 + 4})
	}
	name := strings.Repeat("длинное-имя-", 30)
	rec := &dnadata.Record{
		Name: "Кап", Topology: dnadata.TopologyCircular,
		Sequence: strings.Repeat("A", 4000),
		Features: []dnadata.Feature{{ID: "L", Name: name,
			Direction: dnadata.DirectionReverse, Intervals: ivs,
			Color: demo.Record().Features[0].Color}},
	}
	ctrl := newRussianController(rec)
	w := test.NewApp().NewWindow("caps")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()
	m := ctl.Map

	size := m.Size()
	l := mapgeom.LayoutCircular(rec, "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	var p mapgeom.Point
	found := false
	for _, a := range l.Arcs {
		if a.FeatureID == "L" {
			p = mapgeom.PointAt(l.Center, 0.2, (a.R0+a.R1)/2)
			found = true
		}
	}
	if !found {
		t.Fatal("fixture: no arc for feature L")
	}
	m.MouseIn(hoverEvent(hoverPoint(p)))
	if !m.tip.Visible() {
		t.Fatal("the tooltip must be visible")
	}
	tw, th := float64(m.tip.Size().Width), float64(m.tip.Size().Height)
	if th > float64(size.Height)-2*tipMargin+0.5 {
		t.Fatalf("tooltip height %v exceeds the widget height %v", th, size.Height)
	}
	if tw > float64(size.Width)-2*tipMargin+0.5 {
		t.Fatalf("tooltip width %v exceeds the widget width %v", tw, size.Width)
	}
	text := tooltipText(t, m)
	first := wrapTooltipLine(faces.Measurer(), name, float64(size.Width)-2*(tipMargin+tipPadX))[0]
	if !strings.HasPrefix(text, first) {
		t.Fatalf("tooltip %q must start with the name fragment %q", text, first)
	}
	if !strings.Contains(text, "обратная цепь") {
		t.Fatalf("the direction must stay accessible, tooltip %q", text)
	}
	if !strings.Contains(text, "…") {
		t.Fatalf("dropped coordinate fragments must be marked, tooltip %q", text)
	}
	assertTooltipInside(t, m)
}

// TestHoverStableMoveDoesNotRewrap checks that pointer moves inside the
// same feature of the same record and size reuse the wrapped tooltip
// lines, while a size change rebuilds them for the new width.
func TestHoverStableMoveDoesNotRewrap(t *testing.T) {
	faces := testFaces(t)
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("rewrap")
	content, ctl := NewContentControls(ctrl, faces)
	w.SetContent(content)
	w.Resize(fyne.NewSize(1280, 800))
	w.Show()
	w.Canvas().Capture()
	m := ctl.Map

	l := mapgeom.LayoutCircular(ctrl.Record(), "", mapgeom.Options{
		Width: float64(m.Size().Width), Height: float64(m.Size().Height), Measure: faces.Measurer(),
	})
	var band []mapgeom.Arc
	for _, a := range l.Arcs {
		if a.FeatureID == "C" {
			band = append(band, a)
		}
	}
	if len(band) != 1 {
		t.Fatalf("fixture: expected one arc for C, got %d", len(band))
	}
	mid := mapgeom.PointAt(l.Center, (band[0].BodyStartAngle+band[0].BodyEndAngle)/2, (band[0].R0+band[0].R1)/2)
	m.MouseIn(hoverEvent(hoverPoint(mid)))
	if m.tipID != "C" || m.tipWraps != 1 {
		t.Fatalf("first hover: tipID %q wraps %d", m.tipID, m.tipWraps)
	}

	// Move inside the same feature: no rewrap, tooltip still correct.
	other := mapgeom.PointAt(l.Center, band[0].BodyStartAngle+0.15*(band[0].BodyEndAngle-band[0].BodyStartAngle), (band[0].R0+band[0].R1)/2)
	m.MouseMoved(hoverEvent(hoverPoint(other)))
	if m.tipWraps != 1 {
		t.Fatalf("a stable move inside the feature rewrapped: %d", m.tipWraps)
	}
	if m.tipID != "C" || !m.tip.Visible() {
		t.Fatalf("stable move lost the tooltip: tipID %q", m.tipID)
	}

	// A size change rebuilds the wrap for the new width.
	w.Resize(fyne.NewSize(800, 600))
	w.Canvas().Capture()
	size := m.Size()
	l2 := mapgeom.LayoutCircular(ctrl.Record(), "", mapgeom.Options{
		Width: float64(size.Width), Height: float64(size.Height), Measure: faces.Measurer(),
	})
	for _, a := range l2.Arcs {
		if a.FeatureID == "C" {
			m.MouseIn(hoverEvent(hoverPoint(mapgeom.PointAt(l2.Center, (a.BodyStartAngle+a.BodyEndAngle)/2, (a.R0+a.R1)/2))))
		}
	}
	if m.tipWraps <= 1 {
		t.Fatalf("a resize must rewrap for the new width, wraps = %d", m.tipWraps)
	}
	if m.tipID != "C" {
		t.Fatalf("after resize tipID = %q", m.tipID)
	}
}

// crowdedRecord builds a circular record whose many small callout labels
// collide, so the layout drops most of them: the hover fixture for
// unlabelled features.
func crowdedRecord() *dnadata.Record {
	rec := &dnadata.Record{
		Name: "Тесно", Topology: dnadata.TopologyCircular,
		Sequence: strings.Repeat("A", 12000),
	}
	for i := 0; i < 40; i++ {
		rec.Features = append(rec.Features, dnadata.Feature{
			ID: fmt.Sprintf("f%d", i), Name: fmt.Sprintf("Участок %d", i),
			Direction: dnadata.DirectionForward,
			Intervals: []dnadata.Interval{{Start: i * 100, End: i*100 + 100}},
			Color:     demo.Record().Features[0].Color,
		})
	}
	return rec
}
