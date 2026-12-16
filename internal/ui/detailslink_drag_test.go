package ui

import (
	"math"
	"testing"

	"fyne.io/fyne/v2"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/demo"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/maprender"
)

// Drag-interaction tests of the overview↔details link (second slice): a
// drag that starts on the rendered teal marker scrolls the details panel in
// coordinate space, while every other drag keeps the ordinary linear pan.
// Events are built in the shape the GLFW driver delivers them, so the press
// point is recovered the way production does, and the marker footprint comes
// from the same layout the renderer draws from.

// dragEvent builds one Dragged event in the shape the GLFW driver delivers
// it (fyne v2.8.4, internal/driver/glfw/window.go processMouseMoved):
// Position is the post-delta, object-relative pointer point and Dragged the
// displacement accumulated since the press, so Position minus Dragged
// recovers the press point. The FIRST event of a gesture already carries
// the whole displacement since the press, so pos is the post-move point and
// Position minus Dragged is the press; LATER events of the same gesture
// carry only the per-event displacement, so their Position minus Dragged is
// the previous pointer point, not a press. Tests that drive several events
// of one gesture must therefore keep Dragged accumulating per-event deltas
// (see TestMarkerDragOffStripKeepsMarkerMode) or cancel the gesture
// (see TestMarkerDragResetsOnRecordAndModeChange).
func dragEvent(pos fyne.Position, d fyne.Delta) *fyne.DragEvent {
	return &fyne.DragEvent{
		PointEvent: fyne.PointEvent{Position: pos},
		Dragged:    d,
	}
}

// markerPress returns an object-relative point on the rendered marker band:
// the middle of the band's painted height (the band spans from
// AxisY-detailsBandH to AxisY-1) at the given x.
func markerPress(lin *mapgeom.LinearLayout, x float64) fyne.Position {
	return fyne.NewPos(float32(x), float32(lin.AxisY)-2)
}

// draggedBases converts a horizontal pointer displacement in logical pixels
// to bases through the map window of the layout: the same conversion the
// drag applies to the cumulative displacement.
func draggedBases(lin *mapgeom.LinearLayout, dx float32) int {
	span := float64(lin.ViewEnd - lin.ViewStart)
	plotW := float64(lin.Plot.X1 - lin.Plot.X0)
	return int(math.Round(float64(dx) * span / plotW))
}

// wantMarkerTop is the panel top a marker drag must land on: the requested
// top snapped to the nearest row boundary of the current column grid and
// clamped to the record. It restates the contract of
// DetailsPanel.MarkerScrollTo from the published metrics (chars per line,
// record length) instead of copying its expression.
func wantMarkerTop(top, chars, length int) int {
	snapped := int(math.Round(float64(top)/float64(chars))) * chars
	if snapped < 0 {
		snapped = 0
	}
	if maxTop := length - chars; snapped > maxTop {
		snapped = maxTop
	}
	return snapped
}

// lineWindowWithMarker is a linear window whose first paint has published
// the details range, plus the rendered marker band of that range.
func lineWindowWithMarker(t *testing.T, name string, size fyne.Size) (*Controller, *Controls, fyne.Window, *mapgeom.LinearLayout) {
	t.Helper()
	ctrl, ctl, w := newDetailsLinkWindow(t, name, size)
	ctrl.SetMode(ModeLine)
	w.Canvas().Capture() // republish in linear mode
	lin := ctl.Map.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("%s: expected one rendered marker band, got %d", name, len(lin.Details))
	}
	return ctrl, ctl, w, lin
}

// rowDisplacement is a horizontal displacement of one full panel row plus a
// few pixels, in logical pixels: large enough that the first event of a
// gesture always crosses a row boundary.
func rowDisplacement(lin *mapgeom.LinearLayout, chars int) float32 {
	span := float64(lin.ViewEnd - lin.ViewStart)
	plotW := float64(lin.Plot.X1 - lin.Plot.X0)
	return float32(plotW*float64(chars)/span) + 10
}

// TestMarkerDragScrollsDetailsFromMarker covers the drag start inside the
// marker footprint: the very first event (which already carries the whole
// displacement) moves the panel by the converted, row-snapped delta, the map
// window, the selection and the jump state stay intact, and the repainted
// marker and published range follow the new scroll.
func TestMarkerDragScrollsDetailsFromMarker(t *testing.T) {
	ctrl, ctl, w, lin := lineWindowWithMarker(t, "marker-drag-scroll", fyne.NewSize(1280, 800))
	chars := ctl.Details.charsPerLine
	top0 := ctl.Details.TopBP()
	view0, sel0 := ctrl.View(), ctrl.Selected()
	dx := rowDisplacement(lin, chars)
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)

	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx, press.Y), fyne.NewDelta(dx, 0)))
	ctl.Map.DragEnd()
	w.Canvas().Capture() // the next frame republishes the range

	want := wantMarkerTop(top0+draggedBases(lin, dx), chars, ctrl.Record().Length())
	if want == top0 {
		t.Fatalf("test displacement does not cross a row: dx=%v top0=%d", dx, top0)
	}
	if got := ctl.Details.TopBP(); got != want {
		t.Fatalf("panel top after marker drag: %d, want %d", got, want)
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("marker drag moved the map window: %+v, want %+v", v, view0)
	}
	if s := ctrl.Selected(); s != sel0 {
		t.Fatalf("marker drag changed the selection: %q, want %q", s, sel0)
	}
	iv := assertPublishedRange(t, ctrl, ctl, "after marker drag")
	if iv.Start != want {
		t.Fatalf("published range start: %d, want %d", iv.Start, want)
	}
	// The repainted marker starts at the new panel top, not at the old one.
	lin = ctl.Map.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("marker vanished after the drag: %d bands", len(lin.Details))
	}
	if got, wantX := lin.Details[0].X0, lin.BPToX(float64(want)); math.Abs(got-wantX) > 0.51 {
		t.Fatalf("marker band start: %.2f, want %.2f", got, wantX)
	}
	if n := countPixels(mapImage(ctl.Map), detailsMapColor); n == 0 {
		t.Fatal("the marker is not painted after the drag")
	}
}

// TestMarkerDragFirstEventSemantics pins the captured gesture convention:
// the press point is Position minus Dragged, because the GLFW driver's
// first event already carries the displacement. An event whose Position
// sits on the marker but whose recovered press point does not is an
// ordinary pan, not a marker drag.
func TestMarkerDragFirstEventSemantics(t *testing.T) {
	ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-drag-first", fyne.NewSize(1280, 800))
	top0 := ctl.Details.TopBP()
	// A window that is not the full view: panning on the full view is a
	// no-op, and the pan assertion below must be able to move it.
	ctrl.SetView(mapgeom.View{Start: 100, End: 400})
	lin = ctl.Map.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("marker band missing after the zoom: %d bands", len(lin.Details))
	}
	view0 := ctrl.View()
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)

	// Position on the marker, but a displacement that moves the recovered
	// press point (Position - Dragged) left of the band: the gesture must
	// stay a pan.
	dx := float32((band.X1-band.X0)/2) + 4
	ctl.Map.Dragged(dragEvent(press, fyne.NewDelta(dx, 0)))
	ctl.Map.DragEnd()
	if v := ctrl.View(); v == view0 {
		t.Fatal("press recovered off the marker did not pan")
	}
	if got := ctl.Details.TopBP(); got != top0 {
		t.Fatalf("pan gesture scrolled the panel: top %d, want %d", got, top0)
	}
}

// TestMarkerDragOutsideMarkerPans covers the drags started outside the
// marker footprint: above the strip, on the axis line and beside the band
// all keep the ordinary pan and never touch the panel scroll.
func TestMarkerDragOutsideMarkerPans(t *testing.T) {
	bandX := func(lin *mapgeom.LinearLayout) float64 {
		b := lin.Details[0]
		return (b.X0 + b.X1) / 2
	}
	for _, tc := range []struct {
		name  string
		press func(lin *mapgeom.LinearLayout) fyne.Position
	}{
		{
			name: "above-the-strip",
			press: func(lin *mapgeom.LinearLayout) fyne.Position {
				return fyne.NewPos(float32(bandX(lin)), float32(lin.AxisY-maprender.DetailsTickH)-2)
			},
		},
		{
			name: "on-the-axis",
			press: func(lin *mapgeom.LinearLayout) fyne.Position {
				return fyne.NewPos(float32(bandX(lin)), float32(lin.AxisY))
			},
		},
		{
			name: "beside-the-band",
			press: func(lin *mapgeom.LinearLayout) fyne.Position {
				b := lin.Details[0]
				return fyne.NewPos(float32(b.X0)-4, float32(lin.AxisY)-2)
			},
		},
	} {
		ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-drag-"+tc.name, fyne.NewSize(1280, 800))
		top0 := ctl.Details.TopBP()
		// A window that is not the full view: panning on the full view is a
		// no-op, and the pan assertion below must be able to move it.
		ctrl.SetView(mapgeom.View{Start: 100, End: 600})
		lin = ctl.Map.linLayout()
		if len(lin.Details) != 1 {
			t.Fatalf("%s: marker band missing after the zoom", tc.name)
		}
		view0 := ctrl.View()
		press := tc.press(lin)
		dx := float32(30)
		ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx, press.Y), fyne.NewDelta(dx, 0)))
		ctl.Map.DragEnd()
		if v := ctrl.View(); v == view0 {
			t.Fatalf("%s: drag outside the marker did not pan", tc.name)
		}
		if got := ctl.Details.TopBP(); got != top0 {
			t.Fatalf("%s: pan gesture scrolled the panel: top %d, want %d", tc.name, got, top0)
		}
	}
}

// TestMarkerDragRowSnapAndClamp covers the conversion contract: the target
// snaps to the nearest row boundary of the current column grid and clamps
// to the record, in both directions.
func TestMarkerDragRowSnapAndClamp(t *testing.T) {
	ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-drag-snap", fyne.NewSize(1280, 800))
	chars := ctl.Details.charsPerLine
	length := ctrl.Record().Length()
	span := float64(lin.ViewEnd - lin.ViewStart)
	plotW := float64(lin.Plot.X1 - lin.Plot.X0)
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)

	// Row snap: a displacement of half a row plus an odd pixel remainder
	// must land on the nearest row boundary, not between rows.
	halfRow := float32(plotW * (float64(chars) / 2) / span)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+halfRow+1, press.Y), fyne.NewDelta(halfRow+1, 0)))
	ctl.Map.DragEnd()
	want := wantMarkerTop(draggedBases(lin, halfRow+1), chars, length)
	if got := ctl.Details.TopBP(); got != want {
		t.Fatalf("row snap: top %d, want %d (chars %d)", got, want, chars)
	}
	if got := ctl.Details.TopBP() % chars; got != 0 {
		t.Fatalf("top %d is not on a row boundary (chars %d)", ctl.Details.TopBP(), chars)
	}

	// Clamp right: an enormous right displacement pins the panel at its
	// last full row.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+100000, press.Y), fyne.NewDelta(100000, 0)))
	ctl.Map.DragEnd()
	if got, want := ctl.Details.TopBP(), length-chars; got != want {
		t.Fatalf("right clamp: top %d, want %d", got, want)
	}

	// Clamp left: from the clamped end, an enormous left displacement pins
	// the panel at the record start. The band moved with the scroll, so the
	// press is taken from the repainted layout.
	lin = ctl.Map.linLayout()
	band = lin.Details[0]
	press = markerPress(lin, (band.X0+band.X1)/2)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X-100000, press.Y), fyne.NewDelta(-100000, 0)))
	ctl.Map.DragEnd()
	if got := ctl.Details.TopBP(); got != 0 {
		t.Fatalf("left clamp: top %d, want 0", got)
	}
}

// TestMarkerDragClippedMarkerEdge covers a marker clipped at a plot edge
// (the published range runs past the visible window): the cut edge stays
// grabbable and the drag scrolls the panel while the window stays put.
func TestMarkerDragClippedMarkerEdge(t *testing.T) {
	ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-drag-clipped", fyne.NewSize(1280, 800))
	chars := ctl.Details.charsPerLine
	iv, _ := ctrl.DetailsRange()
	// A window that ends inside the published range: the band is cut at the
	// right plot edge.
	ctrl.SetView(mapgeom.View{Start: 0, End: iv.Start + 80})
	lin = ctl.Map.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("clipped marker missing: %d bands", len(lin.Details))
	}
	band := lin.Details[0]
	if math.Abs(band.X1-lin.Plot.X1) > 0.51 {
		t.Fatalf("marker is not clipped at the plot edge: X1 %.2f, plot edge %.2f", band.X1, lin.Plot.X1)
	}
	view0 := ctrl.View()

	// Press on the cut edge itself, inside the clipped footprint.
	press := fyne.NewPos(float32(lin.Plot.X1)-2, float32(lin.AxisY)-2)
	dx := float32(1000)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx, press.Y), fyne.NewDelta(dx, 0)))
	ctl.Map.DragEnd()

	want := wantMarkerTop(draggedBases(lin, dx), chars, ctrl.Record().Length())
	if got := ctl.Details.TopBP(); got != want {
		t.Fatalf("clipped-edge drag: top %d, want %d", got, want)
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("clipped-edge drag moved the window: %+v, want %+v", v, view0)
	}
}

// TestMarkerDragOffStripKeepsMarkerMode covers a drag that wanders off the
// marker strip mid-gesture: the mode was captured once, so the panel keeps
// moving by the cumulative displacement instead of switching to a pan.
func TestMarkerDragOffStripKeepsMarkerMode(t *testing.T) {
	ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-drag-offstrip", fyne.NewSize(1280, 800))
	chars := ctl.Details.charsPerLine
	top0 := ctl.Details.TopBP()
	view0 := ctrl.View()
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)
	dx := rowDisplacement(lin, chars)

	// First event on the strip, second event far above it.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx/2, press.Y), fyne.NewDelta(dx/2, 0)))
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx, 4), fyne.NewDelta(dx/2, -float32(press.Y-4))))
	ctl.Map.DragEnd()

	want := wantMarkerTop(top0+draggedBases(lin, dx), chars, ctrl.Record().Length())
	if got := ctl.Details.TopBP(); got != want {
		t.Fatalf("off-strip continuation: top %d, want %d", got, want)
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("off-strip continuation switched to pan: %+v, want %+v", v, view0)
	}
}

// TestMarkerDragResetsOnRecordAndModeChange covers the gesture lifecycle:
// DragEnd ends it, and a record or mode change drops it because its anchor
// and footprint belonged to the previous record or mode; the leftover
// events of the cancelled drag stay suppressed until DragEnd instead of
// being read as a new press, and the next real drag after DragEnd still
// works. The ring then reads drags as rotation (maprotate.go), never as
// panel scroll or window pan; the leftover event here stays suppressed.
func TestMarkerDragResetsOnRecordAndModeChange(t *testing.T) {
	ctrl, ctl, w, lin := lineWindowWithMarker(t, "marker-drag-reset", fyne.NewSize(1280, 800))
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)

	// An in-flight marker gesture, then DragEnd: the gesture ends and the
	// next drag captures afresh.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+10, press.Y), fyne.NewDelta(10, 0)))
	if ctl.Map.gesture == nil || !ctl.Map.gesture.marker {
		t.Fatal("no marker gesture captured")
	}
	ctl.Map.DragEnd()
	if ctl.Map.gesture != nil {
		t.Fatal("DragEnd did not end the gesture")
	}

	// A record change mid-gesture drops it: the anchor belonged to the old
	// record. The demo record is circular, so the natural mode follows to
	// the ring and the range is cleared with it.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+10, press.Y), fyne.NewDelta(10, 0)))
	ctrl.SetRecord(demo.Record())
	if ctl.Map.gesture != nil {
		t.Fatal("record change did not drop the gesture")
	}

	// Back to linear with a fresh published range and a non-full window: a
	// leftover event of the cancelled drag must not move either surface.
	ctrl.SetMode(ModeLine)
	ctrl.SetView(mapgeom.View{Start: 0, End: 400})
	w.Canvas().Capture()
	lin = ctl.Map.linLayout()
	if len(lin.Details) != 1 {
		t.Fatalf("marker band missing after the record change: %d bands", len(lin.Details))
	}
	topBefore := ctl.Details.TopBP()
	viewBefore := ctrl.View()
	band = lin.Details[0]
	onMarker := markerPress(lin, (band.X0+band.X1)/2)
	// One leftover event whose recovered press sits on the new marker:
	// read as a press it would recapture a marker gesture and scroll the
	// panel. One whose recovered press sits off the strip (high above the
	// axis): read as a press it would recapture a pan and move the non-full
	// window. Both must stay suppressed until DragEnd.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(onMarker.X+40, onMarker.Y), fyne.NewDelta(40, 0)))
	ctl.Map.Dragged(dragEvent(fyne.NewPos(60, 4), fyne.NewDelta(40, 0)))
	if ctl.Map.gesture != nil {
		t.Fatal("leftover event of the cancelled drag recaptured a gesture")
	}
	if got := ctl.Details.TopBP(); got != topBefore {
		t.Fatalf("leftover event scrolled the panel: top %d, want %d", got, topBefore)
	}
	if v := ctrl.View(); v != viewBefore {
		t.Fatalf("leftover event moved the window: %+v, want %+v", v, viewBefore)
	}
	ctl.Map.DragEnd() // lifts the suppression

	// The next real drag after DragEnd still works: a fresh marker gesture
	// on the new record scrolls the panel.
	dr := rowDisplacement(lin, ctl.Details.charsPerLine)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(onMarker.X+dr, onMarker.Y), fyne.NewDelta(dr, 0)))
	ctl.Map.DragEnd()
	if got, want := ctl.Details.TopBP(), wantMarkerTop(topBefore+draggedBases(lin, dr), ctl.Details.charsPerLine, ctrl.Record().Length()); got != want {
		t.Fatalf("drag after the cancelled one: top %d, want %d", got, want)
	}

	// A mode change mid-gesture drops it too.
	w.Canvas().Capture()
	lin = ctl.Map.linLayout()
	band = lin.Details[0]
	press = markerPress(lin, (band.X0+band.X1)/2)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+10, press.Y), fyne.NewDelta(10, 0)))
	if ctl.Map.gesture == nil || !ctl.Map.gesture.marker {
		t.Fatal("no marker gesture captured on the new record")
	}
	topBefore = ctl.Details.TopBP()
	viewBefore = ctrl.View()
	ctrl.SetMode(ModeRing)
	if ctl.Map.gesture != nil {
		t.Fatal("mode change did not drop the gesture")
	}

	// The leftover ring event stays suppressed: no rotation, no scroll, no
	// window change.
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+40, press.Y), fyne.NewDelta(40, 0)))
	ctl.Map.DragEnd()
	if got := ctl.Details.TopBP(); got != topBefore {
		t.Fatalf("ring drag scrolled the panel: top %d, want %d", got, topBefore)
	}
	if v := ctrl.View(); v != viewBefore {
		t.Fatalf("ring drag moved the view: %+v, want %+v", v, viewBefore)
	}
}

// TestMarkerTapStaysPassive covers the click semantics around the marker:
// a plain tap on the marker strip is an ordinary map tap (the marker is not
// a hit-test surface) and never scrolls the panel.
func TestMarkerTapStaysPassive(t *testing.T) {
	ctrl, ctl, _, lin := lineWindowWithMarker(t, "marker-tap-passive", fyne.NewSize(1280, 800))
	ctrl.Select("C")
	top0 := ctl.Details.TopBP()
	view0 := ctrl.View()
	band := lin.Details[0]

	ctl.Map.Tapped(&fyne.PointEvent{Position: markerPress(lin, (band.X0+band.X1)/2)})
	if got := ctrl.Selected(); got != "" {
		t.Fatalf("tap on the marker strip: selection %q, want cleared", got)
	}
	if got := ctl.Details.TopBP(); got != top0 {
		t.Fatalf("tap scrolled the panel: top %d, want %d", got, top0)
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("tap moved the view: %+v, want %+v", v, view0)
	}
}

// TestMarkerDragPreservesSearchAndJump covers the state preservation: with
// a selection, a running sequence search and a jump marker in place, a
// marker drag scrolls only the panel.
func TestMarkerDragPreservesSearchAndJump(t *testing.T) {
	ctrl, ctl, w, lin := lineWindowWithMarker(t, "marker-drag-state", fyne.NewSize(1280, 800))
	ctrl.Select("C")
	if err := ctrl.RunSearch("ATG"); err != nil {
		t.Fatalf("sequence search: %v", err)
	}
	if err := ctrl.RunJump("4200-4260"); err != nil {
		t.Fatalf("jump: %v", err)
	}
	view0, sel0 := ctrl.View(), ctrl.Selected()
	q0, m0 := ctrl.SearchQuery(), len(ctrl.SearchMatches())
	cur0, curOK0 := ctrl.SearchCurrent()
	nav0, navOK0 := ctrl.NavRange()
	top0 := ctl.Details.TopBP()

	dx := rowDisplacement(lin, ctl.Details.charsPerLine)
	band := lin.Details[0]
	press := markerPress(lin, (band.X0+band.X1)/2)
	ctl.Map.Dragged(dragEvent(fyne.NewPos(press.X+dx, press.Y), fyne.NewDelta(dx, 0)))
	ctl.Map.DragEnd()
	w.Canvas().Capture() // the next frame republishes the range

	if got := ctl.Details.TopBP(); got == top0 {
		t.Fatal("marker drag did not scroll the panel")
	}
	if v := ctrl.View(); v != view0 {
		t.Fatalf("marker drag moved the window: %+v, want %+v", v, view0)
	}
	if s := ctrl.Selected(); s != sel0 {
		t.Fatalf("marker drag changed the selection: %q, want %q", s, sel0)
	}
	if q, m := ctrl.SearchQuery(), len(ctrl.SearchMatches()); q != q0 || m != m0 {
		t.Fatalf("marker drag changed the search: %q/%d, want %q/%d", q, m, q0, m0)
	}
	if cur, ok := ctrl.SearchCurrent(); cur.Start != cur0.Start || len(cur.Parts) != len(cur0.Parts) || ok != curOK0 {
		t.Fatal("marker drag changed the current search match")
	}
	if nav, ok := ctrl.NavRange(); nav != nav0 || ok != navOK0 {
		t.Fatalf("marker drag changed the jump marker: %+v/%v, want %+v/%v", nav, ok, nav0, navOK0)
	}
	assertPublishedRange(t, ctrl, ctl, "after marker drag with search and jump")
}
