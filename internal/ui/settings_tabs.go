package ui

// The «Настройки» tab strip: the settings control groups live on tabs
// built on the stock container.AppTabs instead of one long scrolling
// stack. Each tab hosts exactly one group — the view scale, the sequence
// search (spec §7), the annotation search and the coordinate jump (spec
// §3), the «Слои аннотаций» toggles (spec §6), the «Рестриктазы» catalog
// toggles (spec §8) and the «Язык» interface language switch — plus the
// final «О программе» / «About» tab (about.go), a dialog trigger that
// opens the modal credit dialog instead of hosting a pane, so the area
// stays inside a fixed bounded height on short windows and a future
// control never lengthens a shared scrollbar.
//
// The tab widgets are built once and only shown/hidden by the selection,
// so switching tabs or collapsing the area never resets settings, inputs,
// results, selection, zoom, the current tab or the layer visibility.

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

// Tab labels of the «Настройки» area in the Russian interface; each
// labels one tab. They are stable identifiers, not translated names:
// the values are the Russian captions of the locale keys in locale.go
// (TextTabView …, pinned key-for-key by TestLocaleTextTablesCoverEveryKey)
// and they never change with the interface language. Tests and the smoke
// check that assert Russian wording select the Russian interface
// explicitly first — the final phase made English the startup default —
// and select tabs through these constants; the English scenarios select
// tabs through the English captions instead.
const (
	SettingsTabView     = "Вид"
	SettingsTabSearch   = "Поиск ДНК"
	SettingsTabAnnotate = "Аннотации"
	SettingsTabLayers   = "Слои"
	// SettingsTabRestriction is the Russian caption of the «Рестриктазы»
	// tab (spec §8); like the other captions it is relabelled in place
	// when the interface language changes (locale.go, content.go).
	SettingsTabRestriction = "Рестриктазы"
	SettingsTabJump        = "Переход"
	SettingsTabLanguage    = "Язык"
	// SettingsTabAbout is the Russian caption of the «О программе» tab
	// (about.go): the final tab of the strip, a dialog trigger — activating
	// it opens the modal credit dialog (the embedded DNA plasmid map image
	// and the author/license and acknowledgements text) over the window and
	// the selection returns to the previous ordinary tab, so no credit
	// information ever shows inline behind the dialog. Like the other
	// captions it is relabelled in place when the interface language
	// changes (locale.go, content.go).
	SettingsTabAbout = "О программе"
)

// settingsPaneHeight is the fixed logical height of every tab pane. The
// panes are height-capped so the whole strip keeps the same MinSize on
// every tab — the map and the details panel below do not move when a tab
// is selected — and content that genuinely varies (the annotation result
// list, a long layer list, a wrapped validation error) scrolls inside its
// own pane instead of growing the area. The value is budgeted against the
// 800×600 acceptance window: with the area open the details panel keeps
// two full detail rows and the protein strip fits at 150% scale there
// (see TestSettingsOpenSmallWindowKeepsPanelUsable and
// TestProteinStripAt800x600AcrossScaleChanges).
const settingsPaneHeight = 108.0

// SettingsTabItem is one «Настройки» tab: its label and its pane content.
type SettingsTabItem struct {
	Label   string
	Content fyne.CanvasObject
}

// SettingsTabs hosts the settings control groups as tabs. It is a thin
// wrapper over container.AppTabs so the content assembly stays readable
// and tests can drive the selection by label.
type SettingsTabs struct {
	tabs *container.AppTabs
	// onSelected, when set, is invoked with the index of the newly
	// selected tab on every selection change — user taps and programmatic
	// SelectTab/SelectIndex alike. The content wiring uses it to turn the
	// trigger tab (the final «О программе» tab, about.go) into a dialog
	// opener without the strip knowing anything about dialogs.
	onSelected func(index int)
}

// NewSettingsTabs builds the strip from the given items in order; the
// first item is the selected tab (the area opens on «Вид»). Every pane
// content is wrapped in a local vertical scroller capped at
// settingsPaneHeight, which keeps the strip height identical across tabs.
func NewSettingsTabs(items ...SettingsTabItem) *SettingsTabs {
	contents := make([]*container.TabItem, 0, len(items))
	for _, it := range items {
		scroll := container.NewVScroll(it.Content)
		scroll.SetMinSize(fyne.NewSize(0, settingsPaneHeight))
		contents = append(contents, container.NewTabItem(it.Label, scroll))
	}
	s := &SettingsTabs{tabs: container.NewAppTabs(contents...)}
	s.tabs.OnSelected = func(item *container.TabItem) {
		if s.onSelected == nil {
			return
		}
		for i, it := range contents {
			if it == item {
				s.onSelected(i)
				return
			}
		}
	}
	return s
}

// SetOnSelected registers fn as the selection hook (see the type docs);
// passing nil removes it. The hook fires on every selection change,
// including the selection changes this wrapper itself performs, so the
// callback must be re-entrant-safe for the caller.
func (s *SettingsTabs) SetOnSelected(fn func(index int)) { s.onSelected = fn }

// SelectIndex shows the pane at the given index; an unknown index is
// ignored. Like SelectTab it drives the selection hook.
func (s *SettingsTabs) SelectIndex(index int) {
	if index < 0 || index >= len(s.tabs.Items) {
		return
	}
	s.tabs.SelectIndex(index)
}

// SelectTab shows the pane with the given label; an unknown label is
// ignored. Collapsing and reopening the «Настройки» area keeps the
// selection, so the selection only changes through SelectTab/SelectIndex.
func (s *SettingsTabs) SelectTab(label string) {
	for i, item := range s.tabs.Items {
		if item.Text == label {
			s.tabs.SelectIndex(i)
			return
		}
	}
}

// SelectedTab returns the label of the shown pane.
func (s *SettingsTabs) SelectedTab() string {
	if item := s.tabs.Selected(); item != nil {
		return item.Text
	}
	return ""
}

// SetLabel relabels the tab at the given index in place: the tab object,
// its pane, its content and the selection index all survive, so
// translating the captions (the «Язык» tab, see locale.go) never resets
// the settings area or moves the shown tab. An unknown index is ignored.
func (s *SettingsTabs) SetLabel(index int, label string) {
	if index < 0 || index >= len(s.tabs.Items) {
		return
	}
	if s.tabs.Items[index].Text == label {
		return
	}
	s.tabs.Items[index].Text = label
	s.tabs.Refresh()
}

// Object returns the tab strip for the settings area.
func (s *SettingsTabs) Object() fyne.CanvasObject { return s.tabs }
