package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
)

// Controls exposes the interactive handles of the window content so tests
// and the smoke check can drive the toolbar and inspect the widgets.
type Controls struct {
	Map     *MapWidget
	Details *DetailsPanel
	// Title is the toolbar label showing the current record name; it
	// follows the controller on every record replacement.
	Title *widget.Label
	// ZoomIn shrinks the linear window (“+”), ZoomOut widens it (“−”).
	ZoomIn  *widget.Button
	ZoomOut *widget.Button
	// FitAll restores the window covering the whole record.
	FitAll *widget.Button
	// ResetRotation is the toolbar «Сбросить поворот» button: it returns
	// the display-only view angle of the ring (maprotate.go) to the
	// canonical orientation. It is only applicable in ring mode — in
	// linear mode the tap is a no-op and the toolbar stays responsive.
	ResetRotation *widget.Button
	// Settings is the collapsible «Настройки» area, hosting the settings
	// tabs; SeqScale is the «Масштаб последовательности» slider, Complement,
	// Coords, ProtThreeLetter and ProtTerms the reversible details-panel
	// switches (the «Вид» tab).
	// They are independent of the map zoom controls above.
	Settings     *widget.Accordion
	SettingsItem *widget.AccordionItem
	// SettingsTabs is the tab strip inside the settings area: «Вид»,
	// «Поиск ДНК», «Аннотации», «Слои», «Рестриктазы», «Переход», «Язык»
	// and the «О программе» trigger tab (about.go): activating it opens
	// the modal credit dialog over the window instead of showing a pane.
	// Tests and the smoke check select the tab hosting the control they
	// drive through it. The captions follow the interface language and are
	// relabelled in place.
	SettingsTabs *SettingsTabs
	// Mode is the toolbar ring/line switch and Language the «Язык» tab's
	// interface-language switch (locale.go); both relabel in place when the
	// language changes, without recreating the window or the controller.
	Mode     *widget.RadioGroup
	Language *widget.RadioGroup
	SeqScale *widget.Slider
	// SeqScaleRow is the «Масштаб последовательности» row (seqScaleRow below)
	// hosting SeqScale: caption left, slider track right of the shared
	// caption column and the percent value right of the track in the
	// fixed-width column shared by the three slider rows; the unused row
	// width stays right of the value. The row derives the slider length
	// from the shared split width rule, so tests inspect the track
	// geometry through it.
	SeqScaleRow *seqScaleRow
	// RestrictionLabelOffset and RestrictionTrackOffset are the two
	// restriction spacing sliders of the «Вид» tab, each hosted in a
	// seqScaleRow with its own pixel value label: the mark-to-label
	// distance (ring: radial, linear: horizontal) and the radial distance
	// from the restriction-mark track to the outer annotation tracks
	// (ring only). 0 px keeps the current layout exactly.
	RestrictionLabelOffset *widget.Slider
	RestrictionTrackOffset *widget.Slider
	Complement             *widget.Check
	Coords                 *widget.Check
	// ProtThreeLetter and ProtTerms are the protein strip presentation
	// switches (spec §9): the one-letter versus three-letter letter display
	// and the single toggle for both terminal N/C markers.
	ProtThreeLetter *widget.Check
	ProtTerms       *widget.Check
	// Search hosts the «Поиск по последовательности» controls (spec §7)
	// inside the settings area: SearchEntry takes the query (submitted with
	// Enter or «Найти»), SearchBack/SearchNext step through the matches,
	// SearchStatus shows the count, the current ordinal or the validation
	// error.
	SearchEntry  *widget.Entry
	SearchFind   *widget.Button
	SearchBack   *widget.Button
	SearchNext   *widget.Button
	SearchStatus *widget.Label
	// AnnSearch hosts the «Поиск по аннотациям» controls (spec §3) inside
	// the settings area: AnnSearchEntry takes the name/type query
	// (submitted with Enter or «Найти»), AnnSearchStatus shows the match
	// count, AnnSearchResults is the bounded results list with one
	// tappable row per matched feature.
	AnnSearchEntry   *widget.Entry
	AnnSearchFind    *widget.Button
	AnnSearchStatus  *widget.Label
	AnnSearchResults *annResults
	// Jump hosts the «Переход к координате» controls (spec §3): JumpEntry
	// takes the one-based coordinate or range (submitted with Enter or
	// «Перейти»), JumpStatus shows the confirmation or the rejection
	// reason.
	JumpEntry  *widget.Entry
	JumpGo     *widget.Button
	JumpStatus *widget.Label
	// AnnLayers hosts the «Слои аннотаций» toggles (spec §6, first slice)
	// inside the settings area: one check per annotation group of the
	// displayed record, hiding/showing the group on the ring map, the
	// linear map and the details panel at once.
	AnnLayers *annLayersUI
	// Restriction hosts the «Рестриктазы» toggles (spec §8) inside the
	// settings area: one check per catalog enzyme plus the «Показать
	// все» / «Скрыть все» buttons, driving the ring, the linear overview
	// and the details panel at once; or the catalog diagnostic when the
	// layer is unavailable.
	Restriction *restrictionUI
	// RestrictionShowAll and RestrictionHideAll are the «Показать все» /
	// «Скрыть все» buttons of the «Рестриктазы» tab (spec §8); they are
	// hidden while the catalog is unavailable.
	RestrictionShowAll *widget.Button
	RestrictionHideAll *widget.Button
}

// NewContent assembles the window content: a toolbar with the mode switch
// and linear zoom controls above the map/details split.
func NewContent(ctrl *Controller, faces *maprender.Faces) fyne.CanvasObject {
	c, _ := NewContentControls(ctrl, faces)
	return c
}

// NewContentControls builds the content and returns the toolbar handles.
func NewContentControls(ctrl *Controller, faces *maprender.Faces) (fyne.CanvasObject, *Controls) {
	// lang is the interface language the content is built in; the locale
	// belongs to the controller (a user preference like the sequence scale)
	// and translate below relabels the controls in place when it changes.
	lang := ctrl.Language()
	mapWidget := NewMapWidget(ctrl, faces)
	details := NewDetailsPanel(ctrl, faces)
	// Register the window's render dependencies for the export workflow
	// (export.go): the packaged faces behind the layout measurements and
	// this panel, whose current fragment the «Фрагмент панели» export
	// draws.
	ctrl.SetFaces(faces)
	ctrl.SetDetailsPanel(details)
	// The overview↔details link's drag surface: a marker drag on the linear
	// map scrolls this panel (MapWidget.Dragged). Event wiring only — the
	// panel keeps its own scroll state and the published visible range.
	mapWidget.linkDetails(details)

	// modeLabels holds the option texts currently shown by the mode radio;
	// translate replaces them when the language changes. The radio callback
	// reads the variable, so a tap is always mapped through the labels on
	// screen at that moment.
	modeLabels := [2]string{modeLabel(lang, ModeRing), modeLabel(lang, ModeLine)}
	mode := widget.NewRadioGroup(modeLabels[:], func(s string) {
		if s == modeLabels[ModeLine] {
			ctrl.SetMode(ModeLine)
		} else {
			ctrl.SetMode(ModeRing)
		}
	})
	mode.Horizontal = true
	mode.Selected = modeLabels[ctrl.Mode()]

	title := widget.NewLabel(ctrl.Record().Name)
	title.TextStyle.Bold = false

	search := newSearchUI(ctrl)
	ann := newAnnSearchUI(ctrl)
	jump := newJumpUI(ctrl)
	layers := newAnnLayersUI(ctrl)
	restr := newRestrictionUI(ctrl)

	// zoom(factor) with factor > 1 widens the window (zoom out), factor < 1
	// shrinks it (zoom in); ZoomAtBP documents the convention.
	zoom := func(factor float64) {
		v := ctrl.View()
		mid := float64(v.Start+v.End) / 2
		ctrl.SetView(mapgeom.ZoomAtBP(v, mid, factor, ctrl.Record().Length()))
	}
	zoomOut := widget.NewButton("−", func() { zoom(1.4) })
	zoomIn := widget.NewButton("+", func() { zoom(1 / 1.4) })
	fitAll := widget.NewButton(lang.Text(TextFitAll), func() {
		ctrl.SetView(mapgeom.FullView(ctrl.Record().Length()))
	})
	// resetRotation turns the ring back to the canonical orientation.
	// The rotation is a ring-only view angle: in linear mode the button
	// stays in place and tappable but the tap changes nothing.
	resetRotation := widget.NewButton(lang.Text(TextResetRotation), func() {
		if ctrl.Mode() == ModeRing {
			ctrl.SetRotation(0)
		}
	})
	zoomOut.Importance = widget.LowImportance
	zoomIn.Importance = widget.LowImportance
	fitAll.Importance = widget.LowImportance
	resetRotation.Importance = widget.LowImportance
	zoomOut.Resize(fyne.NewSize(36, 32))
	zoomIn.Resize(fyne.NewSize(36, 32))

	toolbar := container.NewHBox(title, mode, zoomOut, zoomIn, fitAll, resetRotation)

	// «Настройки»: one collapsible area hosting the settings tabs, collapsed
	// by default so the map keeps its full height. The tabs split the area
	// into the details-panel view settings («Вид»), the sequence search
	// (spec §7, «Поиск ДНК»), the annotation search (spec §3, «Аннотации»),
	// the «Слои аннотаций» layer toggles (spec §6, first slice, «Слои»),
	// the coordinate jump (spec §3, «Переход») and the «О программе»
	// trigger tab (about.go), which opens the modal credit dialog instead
	// of hosting a pane. Each pane is height-capped (see settings_tabs.go),
	// so opening the area never squeezes the map
	// and the details panel below a usable height on short windows, and
	// switching tabs keeps the strip height identical. The slider sets the
	// sequence scale in percent of the default column width; the two
	// sliders below it set the restriction spacings (the mark-to-label
	// distance and the ring track-to-arc distance, 0 px keeping the
	// current layout); the checks toggle the complement row, the
	// coordinate labels and the protein strip presentation (letter codes,
	// terminal markers). The search rows
	// take their queries on submit only. None of them touches the record
	// topology, the map window or the selection.
	scaleLabel := widget.NewLabel(lang.Text(TextSeqScale))
	scaleValue := widget.NewLabel(fmt.Sprintf("%d%%", ctrl.SeqScalePct()))
	seqScale := widget.NewSlider(SeqScaleMin, SeqScaleMax)
	seqScale.Step = 5
	seqScale.Value = float64(ctrl.SeqScalePct())
	seqScale.OnChanged = func(v float64) {
		scaleValue.SetText(fmt.Sprintf("%d%%", int(v)))
		ctrl.SetSeqScalePct(int(v))
	}
	complement := widget.NewCheck(lang.Text(TextComplement), ctrl.SetShowComplement)
	complement.Checked = ctrl.ShowComplement()
	coords := widget.NewCheck(lang.Text(TextCoords), ctrl.SetShowCoords)
	coords.Checked = ctrl.ShowCoords()
	protThree := widget.NewCheck(lang.Text(TextProtThreeLetter), ctrl.SetProtThreeLetter)
	protThree.Checked = ctrl.ProtThreeLetter()
	protTerms := widget.NewCheck(lang.Text(TextProtTerminals), ctrl.SetProtTerminals)
	protTerms.Checked = ctrl.ProtTerminals()
	// The two restriction spacing sliders of the «Вид» tab, same row shape
	// as the sequence scale: a pixel value right beside the track. Both
	// default to 0 px — the current layout — and drive the display-only
	// restriction geometry through the controller (mapwidget.go wires the
	// values into the layout options and the cache keys).
	restrLabelGapLabel := widget.NewLabel(lang.Text(TextRestrictionLabelOffset))
	restrLabelGapValue := widget.NewLabel(fmt.Sprintf("%d px", ctrl.RestrictionLabelOffset()))
	restrLabelGap := widget.NewSlider(RestrictionLabelOffsetMin, RestrictionLabelOffsetMax)
	restrLabelGap.Step = 1
	restrLabelGap.Value = float64(ctrl.RestrictionLabelOffset())
	restrLabelGap.OnChanged = func(v float64) {
		restrLabelGapValue.SetText(fmt.Sprintf("%d px", int(v)))
		ctrl.SetRestrictionLabelOffset(int(v))
	}
	restrTrackGapLabel := widget.NewLabel(lang.Text(TextRestrictionTrackOffset))
	restrTrackGapValue := widget.NewLabel(fmt.Sprintf("%d px", ctrl.RestrictionTrackOffset()))
	restrTrackGap := widget.NewSlider(RestrictionTrackOffsetMin, RestrictionTrackOffsetMax)
	restrTrackGap.Step = 1
	restrTrackGap.Value = float64(ctrl.RestrictionTrackOffset())
	restrTrackGap.OnChanged = func(v float64) {
		restrTrackGapValue.SetText(fmt.Sprintf("%d px", int(v)))
		ctrl.SetRestrictionTrackOffset(int(v))
	}
	// scaleRow keeps the slider track at half of the visible map pane width
	// starting right of the shared caption column, with the value right of
	// the track in the shared fixed-width column (see the seqScaleRow docs
	// below); the unused row width stays right of the value. Each slider
	// keeps its identity, so its bounds, step, value and change behavior
	// are exactly the ones the tests and the controller drive. One column
	// chrome is shared by the three rows: the value column fits every
	// reachable value text of the three sliders (the range bounds), so it
	// never jitters while a value changes, and the caption budget is the
	// widest caption of the three rows in both locales, so the tracks cap
	// identically on narrow panes and stay aligned otherwise.
	valueColW := widestLabel(
		fmt.Sprintf("%d%%", SeqScaleMin), fmt.Sprintf("%d%%", SeqScaleMax),
		fmt.Sprintf("%d px", RestrictionLabelOffsetMin), fmt.Sprintf("%d px", RestrictionLabelOffsetMax),
		fmt.Sprintf("%d px", RestrictionTrackOffsetMin), fmt.Sprintf("%d px", RestrictionTrackOffsetMax),
	)
	captionColW := widestLabel(
		LanguageRussian.Text(TextSeqScale), LanguageRussian.Text(TextRestrictionLabelOffset), LanguageRussian.Text(TextRestrictionTrackOffset),
		LanguageEnglish.Text(TextSeqScale), LanguageEnglish.Text(TextRestrictionLabelOffset), LanguageEnglish.Text(TextRestrictionTrackOffset),
	)
	rowCols := seqScaleRowCols{valueW: valueColW, captionW: captionColW}
	scaleRow := newSeqScaleRow(scaleLabel, seqScale, scaleValue, rowCols)
	restrLabelRow := newSeqScaleRow(restrLabelGapLabel, restrLabelGap, restrLabelGapValue, rowCols)
	restrTrackRow := newSeqScaleRow(restrTrackGapLabel, restrTrackGap, restrTrackGapValue, rowCols)
	// One row of the four view checks (complement, coordinates, the
	// three-letter codes and the N/C markers) to save vertical space; the
	// labels are sized so the row still fits the settings pane width on the
	// 800px acceptance window in both locales.
	viewBox := container.NewVBox(
		scaleRow,
		restrLabelRow,
		restrTrackRow,
		container.NewHBox(complement, coords, protThree, protTerms),
	)
	searchLabel := widget.NewLabel(lang.Text(TextSearchLabel))
	searchBox := container.NewVBox(
		container.NewBorder(nil, nil, searchLabel, nil, search.entry),
		container.NewHBox(search.find, search.back, search.next, search.status),
	)
	// The «Найти»/status row sits right below the query row — the row
	// position the sequence search gives its button row (searchBox above) —
	// and the annotation results scroll fills the pane below it and scrolls
	// locally beyond it, so a dense match set cannot grow the pane (see
	// settings_tabs.go).
	annLabel := widget.NewLabel(lang.Text(TextAnnSearchLabel))
	annBox := container.NewBorder(
		container.NewVBox(
			container.NewBorder(nil, nil, annLabel, nil, ann.entry),
			container.NewBorder(nil, nil, ann.find, nil, ann.status),
		),
		nil, nil, nil, ann.results.scroll,
	)
	// The status labels sit in Border rows so they stretch to the
	// remaining width and wrap there instead of being squeezed into a
	// narrow HBox slot; a wrapped error scrolls inside the pane instead of
	// growing the area.
	jumpLabel := widget.NewLabel(lang.Text(TextJumpLabel))
	jumpBox := container.NewVBox(
		container.NewBorder(nil, nil, jumpLabel, nil, jump.entry),
		container.NewBorder(nil, nil, jump.goBtn, nil, jump.status),
	)
	// langRadio is the «Язык» tab's control: the two interface languages,
	// each named in its own script (languageOption). Required keeps one
	// language always selected — tapping the active option is a no-op
	// instead of a deselection.
	langRadio := widget.NewRadioGroup(
		[]string{languageOption(LanguageEnglish), languageOption(LanguageRussian)},
		func(s string) {
			if s == languageOption(LanguageEnglish) {
				ctrl.SetLanguage(LanguageEnglish)
			} else {
				ctrl.SetLanguage(LanguageRussian)
			}
		})
	langRadio.Horizontal = true
	langRadio.Required = true
	langRadio.Selected = languageOption(lang)
	langBox := container.NewVBox(langRadio)
	// settingsTabItems keeps the strip order in one place: the eight
	// control groups, with the final «О программе» entry as the dialog
	// trigger (aboutTab below). Its pane is deliberately empty — the
	// credit information lives only in the modal dialog, never inline
	// behind it.
	settingsTabItems := []SettingsTabItem{
		{lang.Text(TextTabView), viewBox},
		{lang.Text(TextTabSearch), searchBox},
		{lang.Text(TextTabAnnotate), annBox},
		{lang.Text(TextTabLayers), layers.Object()},
		{lang.Text(TextTabRestriction), restr.Object()},
		{lang.Text(TextTabJump), jumpBox},
		{lang.Text(TextTabLanguage), langBox},
		{lang.Text(TextTabAbout), container.NewVBox()},
	}
	settingsTabs := NewSettingsTabs(settingsTabItems...)

	// The «О программе» tab is a trigger, not a pane: activating it opens
	// the modal credit dialog over the window (about.go) and the strip
	// returns to the previously selected ordinary tab, so the next click
	// reopens the dialog and no credit information ever shows inline.
	// lastOrdinaryTab tracks the ordinary selection; aboutDialogOpen blocks
	// a second dialog while one is open (the modal dialog covers the tab
	// strip underneath it in the real UI — the guard keeps programmatic
	// selection from stacking dialogs). The hook also fires for the restore
	// itself, which the index check below keeps out of the dialog path.
	aboutTab := len(settingsTabItems) - 1
	var lastOrdinaryTab int
	var aboutDialogOpen bool
	settingsTabs.SetOnSelected(func(index int) {
		if index != aboutTab {
			lastOrdinaryTab = index
			return
		}
		settingsTabs.SelectIndex(lastOrdinaryTab)
		if aboutDialogOpen {
			return
		}
		w := ctrl.Window()
		if w == nil {
			// No window attached: the dialog has nothing to open over
			// (headless captures) — the trigger only restores the tab.
			return
		}
		aboutDialogOpen = true
		dlg := NewAboutDialog(ctrl, w)
		dlg.SetOnClosed(func() { aboutDialogOpen = false })
		dlg.Show()
	})
	settingsItem := widget.NewAccordionItem(lang.Text(TextSettingsTitle), settingsTabs.Object())
	settings := widget.NewAccordion(settingsItem)

	// translate relabels every static control in place for the language l:
	// tab captions, the settings header, the toolbar, the pane labels and
	// buttons. Nothing is recreated — the same tab objects, panes, scroll
	// containers and widgets stay in place — so switching the language
	// preserves the active tab, the accordion state, the scale, the
	// selection, the zoom, the search inputs and results, the layer
	// visibility and the scroll. The dynamic status lines, validation
	// messages, result rows, layer captions and tooltips are composed by
	// the per-surface sync steps below and the panel redraws in the
	// controller's language on the same notification.
	appliedLang := lang
	translate := func(l Language) {
		t := l.Text
		// Tab captions, in the strip order above: relabelling a tab in place
		// keeps the selection index and the pane contents (SetLabel).
		for i, key := range [8]TextKey{TextTabView, TextTabSearch, TextTabAnnotate, TextTabLayers, TextTabRestriction, TextTabJump, TextTabLanguage, TextTabAbout} {
			settingsTabs.SetLabel(i, t(key))
		}
		settingsItem.Title = t(TextSettingsTitle)
		settings.Refresh()

		modeLabels = [2]string{modeLabel(l, ModeRing), modeLabel(l, ModeLine)}
		mode.Options = modeLabels[:]
		mode.Selected = modeLabels[ctrl.Mode()]
		mode.Refresh()

		fitAll.SetText(t(TextFitAll))
		resetRotation.SetText(t(TextResetRotation))

		scaleLabel.SetText(t(TextSeqScale))
		restrLabelGapLabel.SetText(t(TextRestrictionLabelOffset))
		restrTrackGapLabel.SetText(t(TextRestrictionTrackOffset))
		complement.Text = t(TextComplement)
		complement.Refresh()
		coords.Text = t(TextCoords)
		coords.Refresh()
		protThree.Text = t(TextProtThreeLetter)
		protThree.Refresh()
		protTerms.Text = t(TextProtTerminals)
		protTerms.Refresh()

		searchLabel.SetText(t(TextSearchLabel))
		search.applyText(l)
		annLabel.SetText(t(TextAnnSearchLabel))
		ann.applyText(l)
		jumpLabel.SetText(t(TextJumpLabel))
		jump.applyText(l)
		restr.applyText(l)

		langRadio.Selected = languageOption(l)
		langRadio.Refresh()
	}

	ctrl.OnChange(func() {
		// The locale change is applied before the mode sync below, which
		// compares against the just-replaced modeLabels.
		if l := ctrl.Language(); l != appliedLang {
			appliedLang = l
			translate(l)
		}
		if m := ctrl.Mode(); mode.Selected != modeLabels[m] {
			mode.Selected = modeLabels[m]
			mode.Refresh()
		}
		if name := ctrl.Record().Name; title.Text != name {
			title.SetText(name)
		}
		search.sync()
		ann.sync()
		jump.sync()
		layers.sync()
		restr.sync()
	})

	body := NewSplit(mapWidget, details)
	top := container.NewVBox(toolbar, settings)
	return container.NewBorder(top, nil, nil, nil, body), &Controls{
		Map:                    mapWidget,
		Details:                details,
		Title:                  title,
		Mode:                   mode,
		Language:               langRadio,
		ZoomIn:                 zoomIn,
		ZoomOut:                zoomOut,
		FitAll:                 fitAll,
		ResetRotation:          resetRotation,
		Settings:               settings,
		SettingsItem:           settingsItem,
		SettingsTabs:           settingsTabs,
		SeqScale:               seqScale,
		SeqScaleRow:            scaleRow,
		RestrictionLabelOffset: restrLabelGap,
		RestrictionTrackOffset: restrTrackGap,
		Complement:             complement,
		Coords:                 coords,
		ProtThreeLetter:        protThree,
		ProtTerms:              protTerms,
		SearchEntry:            search.entry,
		SearchFind:             search.find,
		SearchBack:             search.back,
		SearchNext:             search.next,
		SearchStatus:           search.status,
		AnnSearchEntry:         ann.entry,
		AnnSearchFind:          ann.find,
		AnnSearchStatus:        ann.status,
		AnnSearchResults:       &ann.results,
		JumpEntry:              jump.entry,
		JumpGo:                 jump.goBtn,
		JumpStatus:             jump.status,
		AnnLayers:              layers,
		Restriction:            restr,
		RestrictionShowAll:     restr.showAll,
		RestrictionHideAll:     restr.hideAll,
	}
}

// seqScaleRowGap is the horizontal gap between the caption, the slider
// track and the value column of the slider rows of the «Вид» tab.
const seqScaleRowGap = 8.0

// seqScaleRowMapFrac is the fraction of the visible map pane width that
// the slider track of a slider row spans: half of it, in both split
// layouts, so the track follows the map pane instead of filling the
// settings row.
const seqScaleRowMapFrac = 0.5

// seqScaleRowCols is the column chrome the three slider rows of the «Вид»
// tab share, computed once for all of them so the tracks line up at the
// same length and position no matter which row's caption or value
// changes:
//   - captionW is the widest caption of the three rows in both locales;
//     every track starts right of it (plus the shared gap), so the three
//     sliders stay aligned and the caption-to-track gap stays compact in
//     every locale; the track is capped by this shared budget (not by
//     the row's own caption), so all three tracks cap identically when
//     the pane is too narrow;
//   - valueW is the fixed width of the value column right of the track;
//     it fits every reachable value text of the three sliders, so the
//     column never jitters while a value changes. The unused row width
//     stays right of the column.
type seqScaleRowCols struct {
	valueW   float32
	captionW float32
}

// seqScaleRow is the slider row of the «Вид» tab — the «Масштаб
// последовательности» row and the two restriction spacing rows share it:
// the caption on the left, the slider track right of the shared caption
// column and the value in a fixed-width column right of the track; the
// unused row width stays right of the value. The slider
// track spans half of the visible map pane width: the row derives it from
// splitMapWidth, the same rule the split renderer uses, applied to the
// row's own width (the row spans the same width as the map/details split),
// so window resizing and both split layouts keep the track at half of
// Map.Size().Width without a callback into the map widget. The three rows
// share one column chrome (seqScaleRowCols), so the tracks stack at the
// same length and position, the value column stays stable while values
// change, the track is capped by the shared caption budget only when the
// pane is genuinely too narrow for half of it, and the caption never
// overlaps the track.
type seqScaleRow struct {
	widget.BaseWidget
	label  *widget.Label
	slider *widget.Slider
	value  *widget.Label
	cols   seqScaleRowCols
}

// newSeqScaleRow builds a slider row from the three controls the «Вид» tab
// owns: they keep their identity (the slider stays the controller-driven
// SeqScale handle) and only their arrangement changes. cols is the row
// chrome shared with the other two rows.
func newSeqScaleRow(label *widget.Label, slider *widget.Slider, value *widget.Label, cols seqScaleRowCols) *seqScaleRow {
	value.Alignment = fyne.TextAlignTrailing // the value column stays right-aligned at its fixed width
	r := &seqScaleRow{label: label, slider: slider, value: value, cols: cols}
	r.ExtendBaseWidget(r)
	return r
}

// widestLabel returns the widest of the given texts in logical pixels; it
// sizes the shared column chrome of the slider rows.
func widestLabel(texts ...string) float32 {
	w := float32(0)
	for _, s := range texts {
		if m := widget.NewLabel(s).MinSize().Width; m > w {
			w = m
		}
	}
	return w
}

// CreateRenderer implements fyne.Widget.
func (r *seqScaleRow) CreateRenderer() fyne.WidgetRenderer {
	return &seqScaleRowRenderer{row: r}
}

type seqScaleRowRenderer struct{ row *seqScaleRow }

func (rend *seqScaleRowRenderer) Destroy() {}

// Layout positions caption, slider and value in one vertically centered
// line: the track starts right of the shared caption column (plus the
// shared gap) and spans half of the map pane width splitMapWidth derives
// from the row's width, the value column sits right of the track at the
// shared gap and fixed width, and the unused row width stays right of the
// value. The track is capped by the shared caption budget only when the
// pane is too narrow for half of it.
func (rend *seqScaleRowRenderer) Layout(size fyne.Size) {
	labelMin := rend.row.label.MinSize()
	valueMin := rend.row.value.MinSize()
	sliderMin := rend.row.slider.MinSize()

	sliderW := splitMapWidth(size.Width) * seqScaleRowMapFrac
	if available := size.Width - rend.row.cols.captionW - rend.row.cols.valueW - 2*seqScaleRowGap; sliderW > available {
		sliderW = available
	}
	if sliderW < 0 {
		sliderW = 0
	}

	sliderX := rend.row.cols.captionW + seqScaleRowGap
	valueX := sliderX + sliderW + seqScaleRowGap
	centerY := func(h float32) float32 { return (size.Height - h) / 2 }

	rend.row.label.Move(fyne.NewPos(0, centerY(labelMin.Height)))
	rend.row.label.Resize(labelMin)
	rend.row.slider.Move(fyne.NewPos(sliderX, centerY(sliderMin.Height)))
	rend.row.slider.Resize(fyne.NewSize(sliderW, sliderMin.Height))
	rend.row.value.Move(fyne.NewPos(valueX, centerY(valueMin.Height)))
	rend.row.value.Resize(fyne.NewSize(rend.row.cols.valueW, valueMin.Height))
}

func (rend *seqScaleRowRenderer) MinSize() fyne.Size {
	sliderMin := rend.row.slider.MinSize()
	// The shared column chrome, not this row's own caption and value sizes:
	// all three rows report the same minimum, so the pane reserves the same
	// width whatever the longest caption is.
	w := rend.row.cols.captionW + sliderMin.Width + rend.row.cols.valueW + 2*seqScaleRowGap
	h := rend.row.label.MinSize().Height
	if sliderMin.Height > h {
		h = sliderMin.Height
	}
	if valueMin := rend.row.value.MinSize(); valueMin.Height > h {
		h = valueMin.Height
	}
	return fyne.NewSize(w, h)
}

func (rend *seqScaleRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{rend.row.label, rend.row.slider, rend.row.value}
}

func (rend *seqScaleRowRenderer) Refresh() {}
