package ui

// Headless coverage of the slider rows of the «Вид» tab (seqScaleRow in
// content.go): the slider track must span half of the visible map pane
// width — in both split layouts and across the split threshold, capped by
// the shared column budget only when the pane is too narrow — starting
// right of the shared caption column, with the value right of the track
// at a shared fixed column width and the unused row width right of it,
// while the slider's native change behavior, the localization and the
// fixed settings pane height stay intact.

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
)

// scaleRowRounding is the slack allowed when comparing the laid-out slider
// width with half of the map pane width: the row derives the track from
// splitMapWidth applied to its own width — the same width the split
// renderer lays the map out at — so both match up to float rounding.
const scaleRowRounding = 1.0

// tenSpacesWidth is the width of ten space glyphs in logical pixels: the
// compactness budget between the longest visible caption of the three
// rows and the track start, in the unit the layout is judged by.
func tenSpacesWidth(t *testing.T) float64 {
	t.Helper()
	return float64(widget.NewLabel(strings.Repeat(" ", 10)).MinSize().Width)
}

// assertScaleRowGeometry captures the current layout and checks the row
// invariants of the shared-column contract: the track spans half of the
// map pane width (within rounding), capped by the shared caption/value
// column budget only when the pane is too narrow for that; the track
// starts right of the shared caption column at the shared gap; the value
// column sits right of the track at the shared gap and the shared fixed
// width, with the unused row width right of it; and the caption stays
// left of the track with at least that gap. The helper is used at sizes
// where the track is not undersized.
func assertScaleRowGeometry(t *testing.T, w fyne.Window, ctl *Controls, when string) {
	t.Helper()
	w.Canvas().Capture()
	row := ctl.SeqScaleRow
	rowW := float64(row.Size().Width)
	mapW := float64(ctl.Map.Size().Width)
	want := mapW * seqScaleRowMapFrac
	if available := rowW - float64(row.cols.captionW) - float64(row.cols.valueW) - 2*seqScaleRowGap; want > available {
		want = available
	}
	got := float64(ctl.SeqScale.Size().Width)
	if math.Abs(got-want) > scaleRowRounding {
		t.Fatalf("%s: slider width %.2f, want %v (±%.2f)", when, got, want, scaleRowRounding)
	}
	// The track starts right of the shared caption column.
	wantSliderX := float64(row.cols.captionW) + seqScaleRowGap
	if dx := float64(ctl.SeqScale.Position().X) - wantSliderX; math.Abs(dx) > scaleRowRounding {
		t.Fatalf("%s: track at x %.2f, want the shared caption column + gap %.2f (±%.2f)",
			when, float64(ctl.SeqScale.Position().X), wantSliderX, scaleRowRounding)
	}
	// The value column: right of the track at the shared gap, at the
	// shared fixed width; the unused row width stays right of it.
	valueX := float64(row.value.Position().X)
	sliderRight := float64(ctl.SeqScale.Position().X + ctl.SeqScale.Size().Width)
	if gap := valueX - sliderRight; math.Abs(gap-seqScaleRowGap) > 0.5 {
		t.Fatalf("%s: slider-value gap %.2f, want the shared gap %.2f",
			when, gap, seqScaleRowGap)
	}
	if valueW := float64(row.value.Size().Width); math.Abs(valueW-float64(row.cols.valueW)) > scaleRowRounding {
		t.Fatalf("%s: value column width %.2f, want the shared width %.2f (±%.2f)",
			when, valueW, row.cols.valueW, scaleRowRounding)
	}
	// The caption stays left of the track: at least the shared gap of room,
	// never overlapping it.
	labelRight := float64(row.label.Position().X + row.label.Size().Width)
	if room := float64(ctl.SeqScale.Position().X) - labelRight; room < seqScaleRowGap-0.5 {
		t.Fatalf("%s: caption right edge %.2f crowds the track at %.2f (room %.2f, want ≥ %.2f)",
			when, labelRight, ctl.SeqScale.Position().X, room, seqScaleRowGap)
	}
	if valueRight := valueX + float64(row.value.Size().Width); valueRight > rowW+0.5 {
		t.Fatalf("%s: value label overflows the row: right %.2f > row width %.2f",
			when, valueRight, rowW)
	}
}

// TestSeqScaleRowsShareColumnsRUEN pins the shared column chrome of the
// three «Вид» slider rows in both locales: all three tracks sit at the
// same x with the same width (vertically aligned, equal length) right of
// the shared caption column, all three value columns sit right of their
// track at the same fixed width with the unused row width right of them,
// the longest visible caption stays within about ten spaces of the track,
// and every caption keeps clear of its track. The geometry must
// not jitter when the value texts change — driving the sliders to their
// bounds produces the widest value texts — nor when the interface
// language switches, because the column widths come from the widest
// caption and value text across all three rows and both locales. Also
// covered at a wide window, where the dead space sits right of the value
// column instead of between caption and slider.
func TestSeqScaleRowsShareColumnsRUEN(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, demo.Record(), fyne.NewSize(800, 600))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	w.Canvas().Capture()

	rows := []*seqScaleRow{
		ctl.SeqScaleRow,
		findRowForSlider(t, ctl, ctl.RestrictionLabelOffset),
		findRowForSlider(t, ctl, ctl.RestrictionTrackOffset),
	}
	assertShared := func(when string) {
		t.Helper()
		w.Canvas().Capture()
		base := rows[0]
		for i, row := range rows {
			if dx := float64(row.slider.Position().X - base.slider.Position().X); math.Abs(dx) > 0.5 {
				t.Fatalf("%s: row %d track at x %.2f, want aligned with row 0 at %.2f (±0.5)",
					when, i, row.slider.Position().X, base.slider.Position().X)
			}
			if dw := float64(row.slider.Size().Width - base.slider.Size().Width); math.Abs(dw) > 0.5 {
				t.Fatalf("%s: row %d track width %.2f, want equal to row 0's %.2f (±0.5)",
					when, i, row.slider.Size().Width, base.slider.Size().Width)
			}
			if dx := float64(row.value.Position().X - base.value.Position().X); math.Abs(dx) > 0.5 {
				t.Fatalf("%s: row %d value column at x %.2f, want aligned with row 0 at %.2f (±0.5)",
					when, i, row.value.Position().X, base.value.Position().X)
			}
			if dw := float64(row.value.Size().Width - base.value.Size().Width); math.Abs(dw) > 0.5 {
				t.Fatalf("%s: row %d value column width %.2f, want the shared width %.2f (±0.5)",
					when, i, row.value.Size().Width, base.value.Size().Width)
			}
			if gap := float64(row.value.Position().X) - float64(row.slider.Position().X+row.slider.Size().Width); math.Abs(gap-seqScaleRowGap) > 0.5 {
				t.Fatalf("%s: row %d slider-value gap %.2f, want the shared gap %.2f",
					when, i, gap, seqScaleRowGap)
			}
			if room := float64(row.Size().Width) - float64(row.value.Position().X+row.value.Size().Width); room < -0.5 {
				t.Fatalf("%s: row %d value column overflows the row (room %.2f)",
					when, i, room)
			}
			if gap := float64(row.slider.Position().X) - float64(row.label.Position().X+row.label.Size().Width); gap < seqScaleRowGap-0.5 {
				t.Fatalf("%s: row %d caption crowds its track (room %.2f, want ≥ %.2f)",
					when, i, gap, seqScaleRowGap)
			}
		}
		// The longest visible caption of the three rows stays within about
		// ten spaces of the shared track start: no dead space between the
		// captions and the sliders.
		longest := float64(0)
		for _, r := range rows {
			if right := float64(r.label.Position().X + r.label.Size().Width); right > longest {
				longest = right
			}
		}
		if gap := float64(base.slider.Position().X) - longest; gap > tenSpacesWidth(t) {
			t.Fatalf("%s: longest caption ends at %.2f, track starts at %.2f: gap %.2f exceeds ten spaces (%.2f)",
				when, longest, base.slider.Position().X, gap, tenSpacesWidth(t))
		}
	}
	assertShared("russian, default values")

	// Widest value texts: the percent at its maximum and both pixel
	// spacings at their minimums. The texts change, the columns must not.
	ctl.SeqScale.SetValue(SeqScaleMax)
	ctl.RestrictionLabelOffset.SetValue(float64(RestrictionLabelOffsetMin))
	ctl.RestrictionTrackOffset.SetValue(float64(RestrictionTrackOffsetMin))
	for i, want := range []string{fmt.Sprintf("%d%%", SeqScaleMax),
		fmt.Sprintf("%d px", RestrictionLabelOffsetMin),
		fmt.Sprintf("%d px", RestrictionTrackOffsetMin)} {
		if got := rows[i].value.Text; got != want {
			t.Fatalf("row %d value text %q at the bounds, want %q", i, got, want)
		}
	}
	assertShared("at the bounds (widest value texts)")

	// Language switch: captions relabel in place; the column widths were
	// sized from the widest caption and value across both locales at build
	// time, so the geometry must be identical in English too.
	ctrl.SetLanguage(LanguageEnglish)
	assertShared("english, at the bounds")

	// Wide window: the unused width stays right of the value column; the
	// caption-to-track gap and the column alignment hold in both locales
	// at the wide split layout too.
	w.Resize(fyne.NewSize(1600, 900))
	assertShared("english, wide window, at the bounds")
	ctrl.SetLanguage(LanguageRussian)
	assertShared("russian, wide window, at the bounds")
}

// TestSeqScaleRowTracksHalfMapPaneWidth resizes the window across both
// split layouts and the split threshold and asserts at every size that the
// slider track is half of the map pane width with the value beside it, and
// that the settings pane height stays fixed.
func TestSeqScaleRowTracksHalfMapPaneWidth(t *testing.T) {
	w, _, ctl := newTabsWindow(t, demo.Record(), fyne.NewSize(1280, 800))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	w.Canvas().Capture()
	settingsMinH := ctl.Settings.MinSize().Height

	sizes := []struct {
		size fyne.Size
		what string
	}{
		{fyne.NewSize(1280, 800), "wide layout: details panel right of the map"},
		{fyne.NewSize(800, 600), "stacked layout: details panel below the map"},
		{fyne.NewSize(904, 600), "just below the split threshold: stacked layout"},
		{fyne.NewSize(912, 600), "just above the split threshold: wide layout"},
		{fyne.NewSize(1600, 900), "wide layout with the details panel clamped at its maximum"},
	}
	sawStacked, sawWide := false, false
	for _, tc := range sizes {
		w.Resize(tc.size)
		assertScaleRowGeometry(t, w, ctl, tc.what)
		if got := ctl.Settings.MinSize().Height; got != settingsMinH {
			t.Fatalf("%s: settings MinSize height %v changed from %v: the pane height is fixed",
				tc.what, got, settingsMinH)
		}
		rowW, mapW := float64(ctl.SeqScaleRow.Size().Width), float64(ctl.Map.Size().Width)
		switch {
		case math.Abs(rowW-mapW) <= scaleRowRounding:
			sawStacked = true
		case rowW > mapW:
			sawWide = true
		default:
			t.Fatalf("%s: the row (%.2f) is narrower than the map pane (%.2f)", tc.what, rowW, mapW)
		}
	}
	if !sawStacked || !sawWide {
		t.Fatalf("the size sweep must cover both split layouts: stacked %v, wide %v", sawStacked, sawWide)
	}
}

// TestSeqScaleRowValueFollowsSlider checks the row's own behavior: the
// percent value shows the current scale immediately right of the slider,
// the slider keeps its native change behavior (SetValue drives the
// controller and the label) and its native hit area (a tap in the middle
// of the track moves the value to the middle of the range), and the label
// is relabelled in place with the interface language while the geometry
// holds.
func TestSeqScaleRowValueFollowsSlider(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, demo.Record(), fyne.NewSize(1280, 800))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	w.Canvas().Capture()
	row := ctl.SeqScaleRow

	if got, want := row.value.Text, fmt.Sprintf("%d%%", ctrl.SeqScalePct()); got != want {
		t.Fatalf("value label %q: it must show the current scale percent (want %q)", got, want)
	}

	ctl.SeqScale.SetValue(150)
	w.Canvas().Capture()
	if ctrl.SeqScalePct() != 150 {
		t.Fatalf("slider to 150: controller %d", ctrl.SeqScalePct())
	}
	if got := row.value.Text; got != "150%" {
		t.Fatalf("value label %q after the change, want \"150%%\"", got)
	}
	assertScaleRowGeometry(t, w, ctl, "after the scale change")

	// Native hit area: a tap in the middle of the track drives the value to
	// the middle of the [SeqScaleMin, SeqScaleMax] range.
	mid := float64(SeqScaleMin+SeqScaleMax) / 2
	test.TapAt(ctl.SeqScale, fyne.NewPos(float32(ctl.SeqScale.Size().Width)/2, ctl.SeqScale.Size().Height/2))
	w.Canvas().Capture()
	if got := float64(int(ctl.SeqScale.Value)); math.Abs(got-mid) > 5 {
		t.Fatalf("tap in the track middle: value %v, want %v (±one step)", got, mid)
	}
	if got, want := row.value.Text, fmt.Sprintf("%d%%", int(ctl.SeqScale.Value)); got != want {
		t.Fatalf("value label %q after the tap, want %q", got, want)
	}

	// Localization: the label is relabelled in place with the interface
	// language and the row keeps its geometry.
	ctrl.SetLanguage(LanguageEnglish)
	w.Canvas().Capture()
	if got, want := row.label.Text, ctrl.Language().Text(TextSeqScale); got != want {
		t.Fatalf("row label %q after the language switch, want %q", got, want)
	}
	assertScaleRowGeometry(t, w, ctl, "after the language switch")
}
