package ui

// The restriction spacing UI tests pin the user-facing contract of the two
// «Вид» tab sliders: the controller defaults are 0 px (the current layout),
// the setters clamp to the bounded ranges and treat a repeat value as a
// no-op, the preferences are view state that survives a record replacement
// like the other view settings, the sliders drive the controller and show
// their pixel value, the map widget invalidates its cached layouts when a
// slider moves without touching selection/zoom/rotation, and the rows fit
// the 800×600 settings pane in both locales.

import (
	"fmt"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/demo"
)

// TestRestrictionOffsetDefaultsBoundsAndPersistence covers the controller
// side of the two spacing preferences: 0 px defaults, clamped setters, a
// repeated value as a no-op (no notify) and persistence over a record
// replacement like the other view settings.
func TestRestrictionOffsetDefaultsBoundsAndPersistence(t *testing.T) {
	ctrl := NewController(demo.Record())
	if ctrl.RestrictionLabelOffset() != 0 || ctrl.RestrictionTrackOffset() != 0 {
		t.Fatalf("defaults: label=%d track=%d, want both 0 px",
			ctrl.RestrictionLabelOffset(), ctrl.RestrictionTrackOffset())
	}

	// Clamping: out-of-range values land on the bounds, in-range values
	// pass through.
	ctrl.SetRestrictionLabelOffset(RestrictionLabelOffsetMin - 100)
	if ctrl.RestrictionLabelOffset() != RestrictionLabelOffsetMin {
		t.Fatalf("label offset below the minimum clamped to %d, want %d",
			ctrl.RestrictionLabelOffset(), RestrictionLabelOffsetMin)
	}
	ctrl.SetRestrictionLabelOffset(RestrictionLabelOffsetMax + 100)
	if ctrl.RestrictionLabelOffset() != RestrictionLabelOffsetMax {
		t.Fatalf("label offset above the maximum clamped to %d, want %d",
			ctrl.RestrictionLabelOffset(), RestrictionLabelOffsetMax)
	}
	ctrl.SetRestrictionTrackOffset(RestrictionTrackOffsetMin - 100)
	if ctrl.RestrictionTrackOffset() != RestrictionTrackOffsetMin {
		t.Fatalf("track offset below the minimum clamped to %d, want %d",
			ctrl.RestrictionTrackOffset(), RestrictionTrackOffsetMin)
	}
	ctrl.SetRestrictionTrackOffset(RestrictionTrackOffsetMax + 100)
	if ctrl.RestrictionTrackOffset() != RestrictionTrackOffsetMax {
		t.Fatalf("track offset above the maximum clamped to %d, want %d",
			ctrl.RestrictionTrackOffset(), RestrictionTrackOffsetMax)
	}
	ctrl.SetRestrictionLabelOffset(12)
	ctrl.SetRestrictionTrackOffset(-6)
	if ctrl.RestrictionLabelOffset() != 12 || ctrl.RestrictionTrackOffset() != -6 {
		t.Fatalf("in-range values not kept: label=%d track=%d",
			ctrl.RestrictionLabelOffset(), ctrl.RestrictionTrackOffset())
	}

	// A repeated value is a no-op: it must not notify.
	notifies := 0
	ctrl.OnChange(func() { notifies++ })
	ctrl.SetRestrictionLabelOffset(12)
	ctrl.SetRestrictionTrackOffset(-6)
	if notifies != 0 {
		t.Fatalf("setting an unchanged spacing value notified %d time(s)", notifies)
	}

	// View-state lifetime: like the other view settings the spacings
	// survive a record replacement.
	ctrl.SetRecord(demo.Record())
	if ctrl.RestrictionLabelOffset() != 12 || ctrl.RestrictionTrackOffset() != -6 {
		t.Fatalf("record switch reset the spacings: label=%d track=%d",
			ctrl.RestrictionLabelOffset(), ctrl.RestrictionTrackOffset())
	}
}

// TestRestrictionOffsetSlidersInViewTab drives the two sliders through the
// built «Вид» tab: their bounds match the controller constants — the track
// (radial arc offset) slider spanning exactly -40..+40 px — moving a
// slider updates the controller and the pixel value label, and switching
// the language relabels the rows in place without losing the values.
func TestRestrictionOffsetSlidersInViewTab(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, demo.Record(), fyne.NewSize(1024, 768))
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	w.Canvas().Capture()

	labelSlider := ctl.RestrictionLabelOffset
	trackSlider := ctl.RestrictionTrackOffset
	if labelSlider == nil || trackSlider == nil {
		t.Fatal("the «Вид» tab does not expose the two restriction spacing sliders")
	}
	if labelSlider.Min != RestrictionLabelOffsetMin || labelSlider.Max != RestrictionLabelOffsetMax {
		t.Fatalf("label slider bounds [%v,%v], want [%d,%d]",
			labelSlider.Min, labelSlider.Max, RestrictionLabelOffsetMin, RestrictionLabelOffsetMax)
	}
	if trackSlider.Min != RestrictionTrackOffsetMin || trackSlider.Max != RestrictionTrackOffsetMax {
		t.Fatalf("track slider bounds [%v,%v], want [%d,%d]",
			trackSlider.Min, trackSlider.Max, RestrictionTrackOffsetMin, RestrictionTrackOffsetMax)
	}
	// The track slider's requested range is exactly -40..+40 px; inward
	// extremes may saturate at the painted-envelope floor in the layout,
	// but the requested range itself is the full ±40.
	if trackSlider.Min != -40 || trackSlider.Max != 40 {
		t.Fatalf("track slider bounds [%v,%v], want exactly [-40,40]",
			trackSlider.Min, trackSlider.Max)
	}
	if labelSlider.Value != 0 || trackSlider.Value != 0 {
		t.Fatalf("slider defaults: label=%v track=%v, want both 0", labelSlider.Value, trackSlider.Value)
	}

	labelSlider.SetValue(20)
	if ctrl.RestrictionLabelOffset() != 20 {
		t.Fatalf("label slider at 20 did not reach the controller: %d", ctrl.RestrictionLabelOffset())
	}
	trackSlider.SetValue(float64(RestrictionTrackOffsetMin))
	if ctrl.RestrictionTrackOffset() != RestrictionTrackOffsetMin {
		t.Fatalf("track slider at %d did not reach the controller: %d",
			RestrictionTrackOffsetMin, ctrl.RestrictionTrackOffset())
	}

	// The pixel value labels follow the sliders.
	labelRow := findRowForSlider(t, ctl, labelSlider)
	trackRow := findRowForSlider(t, ctl, trackSlider)
	if got := labelRow.value.Text; got != "20 px" {
		t.Fatalf("label value %q, want %q", got, "20 px")
	}
	if got := trackRow.value.Text; got != fmt.Sprintf("%d px", RestrictionTrackOffsetMin) {
		t.Fatalf("track value %q, want %q", got, fmt.Sprintf("%d px", RestrictionTrackOffsetMin))
	}

	// Language switch: the row labels are relabeled in place, the sliders
	// keep their bounds and values, and the controller keeps the spacings.
	ctrl.SetLanguage(LanguageEnglish)
	if labelRow.label.Text != LanguageEnglish.Text(TextRestrictionLabelOffset) {
		t.Fatalf("label row not relabeled in English: %q", labelRow.label.Text)
	}
	if trackRow.label.Text != LanguageEnglish.Text(TextRestrictionTrackOffset) {
		t.Fatalf("track row not relabeled in English: %q", trackRow.label.Text)
	}
	if labelSlider.Value != 20 || trackSlider.Value != float64(RestrictionTrackOffsetMin) {
		t.Fatalf("language switch reset the sliders: label=%v track=%v",
			labelSlider.Value, trackSlider.Value)
	}
	if ctrl.RestrictionLabelOffset() != 20 || ctrl.RestrictionTrackOffset() != RestrictionTrackOffsetMin {
		t.Fatal("language switch reset the controller spacings")
	}
}

// TestRestrictionOffsetInvalidatesMapCache covers the cache invalidation
// wiring: moving either slider rebuilds the corresponding cached layout
// immediately (the cache keys carry the spacing values), while the
// selection, the view window and the rotation stay untouched — a spacing
// change is not a view reset.
func TestRestrictionOffsetInvalidatesMapCache(t *testing.T) {
	ctrl := NewController(demo.Record())
	w := test.NewApp().NewWindow("restr-gap-cache")
	content, ctl := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	ctrl.Select("A")
	ctrl.SetRotation(0.5)
	view := ctrl.View()

	m := ctl.Map
	m.circLayout()
	m.linLayout()
	if m.cache.circKey.labOff != 0 || m.cache.circKey.trkOff != 0 {
		t.Fatalf("initial ring cache keys: labOff=%v trkOff=%v, want 0", m.cache.circKey.labOff, m.cache.circKey.trkOff)
	}
	if m.cache.linKey.labOff != 0 {
		t.Fatalf("initial linear cache key: labOff=%v, want 0", m.cache.linKey.labOff)
	}

	// The label spacing rebuilds both views.
	ctrl.SetRestrictionLabelOffset(15)
	m.circLayout()
	m.linLayout()
	if m.cache.circKey.labOff != 15 || m.cache.linKey.labOff != 15 {
		t.Fatalf("label spacing did not reach the cache keys: ring=%v linear=%v",
			m.cache.circKey.labOff, m.cache.linKey.labOff)
	}

	// The track spacing rebuilds the ring only (the linear layout ignores
	// it, so its key must stay unchanged).
	ctrl.SetRestrictionTrackOffset(-6)
	m.circLayout()
	m.linLayout()
	if m.cache.circKey.trkOff != -6 {
		t.Fatalf("track spacing did not reach the ring cache key: %v", m.cache.circKey.trkOff)
	}
	if m.cache.linKey.labOff != 15 {
		t.Fatalf("the ring-only track spacing touched the linear cache key: %v", m.cache.linKey.labOff)
	}

	// The layout options — and with them the PDF/SVG export, which draws
	// through mw.circLayout() and mw.options() — carry the current spacings.
	opts := m.options()
	if opts.RestrictionLabelOffset != 15 || opts.RestrictionTrackOffset != -6 {
		t.Fatalf("options carry label=%v track=%v, want 15/-6",
			opts.RestrictionLabelOffset, opts.RestrictionTrackOffset)
	}

	// A slider change is not a view reset: selection, window and rotation
	// survive it.
	if ctrl.Selected() != "A" {
		t.Fatalf("selection reset by the spacing change: %q", ctrl.Selected())
	}
	if ctrl.Rotation() != 0.5 {
		t.Fatalf("rotation reset by the spacing change: %v", ctrl.Rotation())
	}
	if ctrl.View() != view {
		t.Fatalf("view window reset by the spacing change: %v vs %v", ctrl.View(), view)
	}
}

// TestRestrictionOffsetRowsFit800x600RUEN checks the 800×600 acceptance
// window in both locales: with the settings area open on the «Вид» tab the
// map keeps a useful height, and both new rows — the long Russian and the
// long English captions included — fit their pane without the slider, the
// value or the label overlapping or spilling out of the row.
func TestRestrictionOffsetRowsFit800x600RUEN(t *testing.T) {
	for _, lang := range []Language{LanguageRussian, LanguageEnglish} {
		name := "ru"
		if lang == LanguageEnglish {
			name = "en"
		}
		t.Run(name, func(t *testing.T) {
			ctrl := NewController(demo.Record())
			ctrl.SetLanguage(lang)
			w := test.NewApp().NewWindow("restr-gap-800x600-" + name)
			content, ctl := NewContentControls(ctrl, testFaces(t))
			// Open the area before the first layout, like opening it in a
			// real window, and select the «Вид» tab.
			ctl.Settings.Open(0)
			ctl.SettingsTabs.SelectTab(SettingsTabView)
			w.SetContent(content)
			w.Resize(fyne.NewSize(800, 600))
			w.Show()
			w.Canvas().Capture()

			if h := ctl.Map.Size().Height; h < 200 {
				t.Fatalf("map height %.1f: the open settings area must keep a useful map height", h)
			}
			for _, s := range []*widget.Slider{ctl.RestrictionLabelOffset, ctl.RestrictionTrackOffset} {
				row := findRowForSlider(t, ctl, s)
				rowSize := row.Size()
				valX := float32(row.value.Position().X + row.value.Size().Width)
				if rowSize.Width <= 0 || valX > rowSize.Width {
					t.Fatalf("row %v wide, value ends at %.1f: the row must fit its pane",
						rowSize, valX)
				}
				sx := float32(s.Position().X)
				if sx < float32(row.label.Position().X)+float32(row.label.Size().Width) ||
					sx+float32(s.Size().Width) > valX {
					t.Fatalf("slider at [%.1f,%.1f] overlaps its neighbours in a %.1f wide row",
						sx, sx+float32(s.Size().Width), rowSize.Width)
				}
			}
		})
	}
}

// findRowForSlider returns the seqScaleRow hosting the given slider inside
// the shown «Вид» pane: the two new rows use the same row widget as the
// sequence scale, and the test must inspect the real hosting row, not a
// rebuilt one.
func findRowForSlider(t *testing.T, ctl *Controls, slider *widget.Slider) *seqScaleRow {
	t.Helper()
	item := ctl.SettingsTabs.tabs.Selected()
	if item == nil {
		t.Fatal("no settings tab is shown")
	}
	scroll, ok := item.Content.(*container.Scroll)
	if !ok {
		t.Fatalf("pane content is %T, want the local scroller", item.Content)
	}
	box, ok := scroll.Content.(*fyne.Container)
	if !ok {
		t.Fatalf("pane content is %T, want the «Вид» vbox", scroll.Content)
	}
	for _, child := range box.Objects {
		if row, ok := child.(*seqScaleRow); ok && row.slider == slider {
			return row
		}
	}
	t.Fatal("no seqScaleRow in the shown pane hosts the slider")
	return nil
}
