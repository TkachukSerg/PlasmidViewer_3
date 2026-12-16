package ui

import (
	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// Locale foundation of the bilingual (English/Russian) desktop interface.
// The locale is a typed, per-window value owned by the Controller — there
// is no package-global mutable state — and every interface string of the
// covered surfaces is looked up through Language.Text with a typed key.
//
// Phase 1 covers the main-window toolbar, the settings labels and the
// settings tab captions; phase 2 adds the dynamic viewer surfaces: the
// sequence- and annotation-search status and validation messages, the
// coordinate-jump status and validation, the annotation-layer headers,
// group captions, colour popup and swatch accessibility, the
// details-panel header (including the hidden-selection note and the
// protein-display fallback) and the map/details hover tooltips.
// Dynamic text is composed in the controller's language on every sync,
// so a language switch refreshes the shown messages and tooltips without
// touching the inputs, the results, the selection or the view.
// Phase 3 adds the file menu and its recent-files state, the record-info
// dialog, the record chooser, the open workflow's dialog framing and the
// window title.
// Phase 4a localizes the diagnostic bodies the application authors
// itself: the classified open-failure messages (seqio.OpenError.Text)
// and the parser warnings, which seqio carries as typed bilingual
// diagnostics (seqio.Warning / seqio.DiagError) so the open dialogs and
// the record-info card can render them in the interface language —
// including re-localizing the warnings of an already committed record
// after a language switch, without re-reading the file. Third-party text
// (the pinned poly parser, OS errors) is always embedded verbatim.
// The final phase made English the startup default: NewController
// starts every window in English, the language stays a per-window user
// preference with no persisted override, and Russian remains available
// through the «Язык» settings tab with live switching.

// Language is one of the two interface languages the viewer supports.
// It is user preference state like the sequence scale: it belongs to the
// window/controller and survives record replacement.
type Language int

const (
	// LanguageRussian is the legacy interface language of the
	// translation phases. It stays the zero value and the unknown-
	// language fallback of Text/seqioLang; the final phase made English
	// the startup default, so a controller built without an explicit
	// choice starts in English (NewController).
	LanguageRussian Language = iota
	// LanguageEnglish shows the covered surfaces in English; it is the
	// startup default that NewController sets on every new window.
	LanguageEnglish
)

// TextKey identifies one translatable interface string. The keys are the
// vocabulary of the localized surfaces (phases 1–3): the settings tab captions, the settings area
// title, the toolbar mode switch and fit-all button, the static labels,
// placeholders and buttons of the settings panes, the dynamic
// surfaces — the search/jump status lines and validation messages, the
// layer headers and captions, the colour popup, the details-panel header
// and the hover tooltips — and the file menu, open workflow and record
// card. Later phases extend the set for the remaining
// diagnostics.
type TextKey int

const (
	// Settings tab captions, in strip order (see content.go).
	TextTabView TextKey = iota
	TextTabSearch
	TextTabAnnotate
	TextTabLayers
	// The «Рестриктазы» tab (spec §8): the restriction-enzyme catalog
	// toggles, the Show all / Hide all buttons, the diagnostic of a
	// missing or invalid catalog and the occurrence count shown beneath
	// an active enzyme's name.
	TextTabRestriction
	TextRestrictionShowAll
	TextRestrictionHideAll
	TextRestrictionMissing
	TextRestrictionInvalid
	TextRestrictionHits
	TextTabJump
	TextTabLanguage
	// The «О программе» / «About» tab and its modal dialog (about.go): the
	// tab caption doubles as the dialog title, followed by the two credit
	// paragraphs — the author and license line and the toolkit/library
	// acknowledgements — and the dialog's dismiss button (about.go):
	// «Закрыть» in Russian, «Cancel» in English; tapping it closes only the
	// dialog, never the app.
	TextTabAbout
	TextAboutDeveloped
	TextAboutThanks
	TextAboutClose
	// The «Настройки» accordion header.
	TextSettingsTitle
	// The toolbar mode switch options and the fit-all button.
	TextModeRing
	TextModeLine
	TextFitAll
	// The toolbar ring-rotation reset button (maprotate.go): the
	// display-only view angle of the ring returns to the canonical
	// orientation. Applicable in ring mode only.
	TextResetRotation
	// The «Вид» pane.
	TextSeqScale
	TextComplement
	TextCoords
	// The protein strip presentation switches (spec §9): the one-letter
	// versus three-letter letter display and the single toggle for both
	// terminal N/C markers.
	TextProtThreeLetter
	TextProtTerminals
	// The two restriction spacing sliders of the «Вид» pane: the distance
	// from a restriction mark to its displayed enzyme-name label, and the
	// radial distance from the restriction-mark track to the outer
	// annotation tracks (ring only — the label names that in the caption).
	TextRestrictionLabelOffset
	TextRestrictionTrackOffset
	// The «Поиск ДНК» pane.
	TextSearchLabel
	TextSearchPlaceholder
	TextFind
	TextSearchBack
	TextSearchNext
	// The «Аннотации» pane.
	TextAnnSearchLabel
	TextAnnSearchPlaceholder
	// The «Переход» pane.
	TextJumpLabel
	TextJumpPlaceholder
	TextJumpGo

	// Phase 2 — dynamic viewer surfaces.
	//
	// The sequence-search status and query validation (search.go):
	// TextSearchMatches carries the count, TextSearchMatchesCurrent the
	// count with the current ordinal, TextSearchBadRune the rejected
	// query character.
	TextSearchMatches
	TextSearchMatchesCurrent
	TextSearchBadRune
	// The annotation-search status (annsearch.go).
	TextAnnMatches
	// The coordinate-jump status and input validation (jump.go).
	TextJumpTo
	TextJumpRange
	TextJumpReversed
	TextJumpUnrecognized
	TextJumpTooLarge
	TextJumpOutOfRange
	// The annotation-layer headers and the special group captions
	// (annlayers.go, controller.go); the imported feature types themselves
	// are record data and never translated.
	TextLayersHeader
	TextLayersNoData
	TextAnnGroupNoType
	TextAnnSiteGroup
	// The source-format label of the layer header (locale.go, used by
	// annlayers.go) and of the record-info card: the record-info card
	// switched from the Russian RecordFormat.String to this source in
	// phase 3.
	TextFormatDemo
	TextFormatUnknown
	// The colour popup title, the current-colour label and the swatch
	// accessibility text (annlayers.go).
	TextPaletteTitle
	TextPaletteCurrent
	TextPaletteAccessibility
	// The «Элементы» chip of one layer group, the per-item visibility
	// popup title and the chip's accessibility text (annlayers.go): the
	// compact per-group control that opens the list of individual
	// annotation items, the popup's title naming the group, and the
	// screen-reader label of the control.
	TextAnnEntriesAccessibility
	TextAnnEntriesTitle
	// The details-panel header (detailspanel.go): the hidden-selection
	// note appended to the summary and the empty-selection hint. The
	// « · » separator of the note stays outside the key.
	TextSelectionHidden
	TextSelectionNone
	// The strand direction labels shared by the details-panel header, the
	// annotation-search results and the tooltips (detailspanel.go,
	// tooltip.go).
	TextDirectionForward
	TextDirectionReverse
	TextDirectionUnknown
	// The protein-display fallback explanations (detailspanel.go).
	TextProtNoText
	TextProtUnknownDirection
	TextProtMixedStrand
	TextProtBadCodonStart
	TextProtTooLong
	TextProtUnbound
	// The site-overlap tooltip hint (tooltip.go); %s takes the count unit
	// of the language (overlapUnit).
	TextSiteOverlap

	// Phase 3 — the file menu, its recent-files state and the record-info
	// dialog chrome (recents.go, recinfo.go, open.go). Menu labels are
	// rebuilt in place on a language change; the recent entries themselves
	// are paths (input data) and stay untouched.
	TextMenuFile
	TextMenuOpen
	// The record-switch item of the file menu (recents.go, open.go):
	// switching between the records of the already-loaded source without
	// re-reading the file.
	TextMenuSelectRecord
	TextMenuRecordInfo
	TextRecentEmpty
	TextRecentClear
	TextRecordInfoTitle
	TextClose

	// The open workflow's dialogs and the record chooser (open.go). The
	// diagnostics themselves stay in seqio's language: only the titles,
	// button labels and the chooser's topology word are framed here.
	TextOpenBusyTitle
	TextOpenBusyMessage
	TextOpenNoRecords
	TextWarningsTitle
	TextChooserTitle
	TextChooserOpen
	TextChooserCancel
	// The stock file dialog's app-owned labels (open.go runOpen): the
	// title and the two buttons are the only parts of the Fyne file
	// dialog the application can relabel through its documented
	// setters; the remaining stock chrome follows Fyne's own system-
	// locale translations and stays out of the per-window locale scope
	// (documented in the README).
	TextFileDialogTitle
	TextFileDialogOpen
	TextFileDialogCancel
	TextTopologyCircular
	TextTopologyLinear

	// The export workflow (export.go): the «Файл → Экспорт…» item, its
	// chooser dialog and the save-file dialog labels. The format options
	// themselves («PDF», «SVG») are language-independent.
	TextMenuExport
	TextExportTitle
	TextExportFormat
	TextExportView
	TextExportViewCircular
	TextExportViewLinear
	TextExportViewPanel
	TextExportViewRecord
	TextFileDialogSave
	TextFileDialogSaveConfirm
	TextExportFailed
	TextExportNoPanel

	// The record-info card headings and status lines (recinfo.go).
	// Format strings carry the printf verbs; the record name, feature
	// name, type and interval numbers are input data passed through
	// verbatim.
	TextCardName
	TextCardLength
	TextCardTopology
	TextCardFormat
	TextCardAnnotations
	TextCardRecordWarnings
	TextCardFileWarnings
	TextCardSelected
	TextCardSelectedNone
	TextCardType
	TextCardTypeUnspecified
	TextCardDirection
	TextCardIntervals
	TextCardIntervalsComposite
	TextCardPartial
	TextCardPartialAnd

	// The translation card (recinfo.go): the caption over an imported
	// translation, the absent-qualifier status and the copy button.
	TextTranslationCaption
	TextTranslationNotSpecified
	TextTranslationCopy

	// The demo part of the window title (main.go via WindowTitle below).
	// A file record's title part is the record name itself — input data,
	// never translated; only the built-in demo record's caption is
	// localized.
	TextTitleDemo

	// textKeyEnd marks the end of the key set; it is not a real key.
	// Tests iterate [0, textKeyEnd) to prove both tables cover every key.
	textKeyEnd
)

// ruText and enText hold the phase-1 translations of every TextKey. The
// two tables are kept key-for-key complete: a missing entry would show an
// empty control instead of failing silently, and
// TestLocaleTextTablesCoverEveryKey pins the coverage.
var ruText = map[TextKey]string{
	TextTabView:                 "Вид",
	TextTabSearch:               "Поиск ДНК",
	TextTabAnnotate:             "Аннотации",
	TextTabLayers:               "Слои",
	TextTabRestriction:          "Рестриктазы",
	TextRestrictionShowAll:      "Показать все",
	TextRestrictionHideAll:      "Скрыть все",
	TextRestrictionMissing:      "Каталог рестриктаз не найден", // каталог рядом с приложением (restriction-enzymes.json)
	TextRestrictionInvalid:      "Каталог рестриктаз не удалось разобрать",
	TextRestrictionHits:         "Совпадений: %d",
	TextTabJump:                 "Переход",
	TextTabLanguage:             "Язык",
	TextTabAbout:                "О программе",
	TextAboutDeveloped:          "Автор — Сергей Ткачук. Программа выпущена под лицензией MIT.",
	TextAboutThanks:             "Спасибо команде Fyne за библиотеку графического интерфейса, а Тимоти Стайлзу и участникам проекта Poly — за библиотеку для работы с последовательностями ДНК.",
	TextAboutClose:              "Закрыть",
	TextSettingsTitle:           "Настройки",
	TextModeRing:                "Кольцо",
	TextModeLine:                "Линия",
	TextFitAll:                  "Вся запись",
	TextResetRotation:           "Сбросить поворот",
	TextSeqScale:                "Масштаб последовательности",
	TextComplement:              "Комплемент",
	TextCoords:                  "Координаты",
	TextProtThreeLetter:         "Трёхбуквенные коды аминокислот",
	TextProtTerminals:           "Концевые метки N/C",
	TextRestrictionLabelOffset:  "Отступ подписи рестриктаз от меток",
	TextRestrictionTrackOffset:  "Отступ дорожки рестриктаз от дуг (кольцо)",
	TextSearchLabel:             "Поиск по последовательности",
	TextSearchPlaceholder:       "Фрагмент A/C/G/T",
	TextFind:                    "Найти",
	TextSearchBack:              "Назад",
	TextSearchNext:              "Далее",
	TextAnnSearchLabel:          "Поиск по аннотациям",
	TextAnnSearchPlaceholder:    "Имя или тип аннотации",
	TextJumpLabel:               "Переход к координате",
	TextJumpPlaceholder:         "N или N–M, например 100–200",
	TextJumpGo:                  "Перейти",
	TextSearchMatches:           "Совпадений: %d",
	TextSearchMatchesCurrent:    "Совпадений: %d · %d / %d",
	TextSearchBadRune:           "допустимы только буквы A, C, G, T; найден символ %q",
	TextAnnMatches:              "Аннотаций: %d",
	TextJumpTo:                  "Переход: %d",
	TextJumpRange:               "Переход: %d–%d",
	TextJumpReversed:            "диапазон задан в обратном порядке: %d > %d",
	TextJumpUnrecognized:        "не удалось распознать координату %q: ожидается N или N–M (целые 1–%d)",
	TextJumpTooLarge:            "не удалось распознать координату %q: число слишком велико",
	TextJumpOutOfRange:          "координата %d вне записи: допустимы 1–%d",
	TextLayersHeader:            "Слои аннотаций · источник: %s",
	TextLayersNoData:            "Слои аннотаций: нет данных (источник: %s)",
	TextAnnGroupNoType:          "без типа",
	TextAnnSiteGroup:            "Сайты (из файла)",
	TextFormatDemo:              "встроенная демо-запись",
	TextFormatUnknown:           "неизвестно",
	TextPaletteTitle:            "Цвет слоя · %s",
	TextPaletteCurrent:          "Текущий: %s",
	TextPaletteAccessibility:    "Цвет слоя %s · %s",
	TextAnnEntriesAccessibility: "Элементы слоя %s",
	TextAnnEntriesTitle:         "Элементы слоя · %s",
	TextSelectionHidden:         "выбор сохранён, но скрыт",
	TextSelectionNone:           "Выделение: нет — кликните по карте",
	TextDirectionForward:        "прямая цепь",
	TextDirectionReverse:        "обратная цепь",
	TextDirectionUnknown:        "направление не указано",
	TextProtNoText:              "перевод отсутствует",
	TextProtUnknownDirection:    "направление участка не указано — порядок чтения перевода не определён",
	TextProtMixedStrand:         "составное расположение со смешанными цепями — порядок частей не определён",
	TextProtBadCodonStart:       "значение /codon_start недопустимо — смещение рамки чтения неизвестно",
	TextProtTooLong:             "перевод не согласован с координатами участка: %d букв против %d кодонов",
	TextProtUnbound:             "перевод не привязан к координатам",
	TextSiteOverlap:             "В этой точке: %d %s — повторный клик переключает выбор",

	TextMenuFile:         "Файл",
	TextMenuOpen:         "Открыть…",
	TextMenuSelectRecord: "Выбрать запись…",
	TextMenuRecordInfo:   "О записи…",
	TextRecentEmpty:      "Недавние файлы: список пуст",
	TextRecentClear:      "Очистить список",
	TextRecordInfoTitle:  "О записи",
	TextClose:            "Закрыть",

	TextOpenBusyTitle:    "Открытие файла",
	TextOpenBusyMessage:  "Дождитесь окончания текущей загрузки файла.",
	TextOpenNoRecords:    "в файле нет записей",
	TextWarningsTitle:    "Предупреждения разбора",
	TextChooserTitle:     "Файл содержит несколько записей",
	TextChooserOpen:      "Открыть",
	TextChooserCancel:    "Отмена",
	TextFileDialogTitle:  "Открыть файл",
	TextFileDialogOpen:   "Открыть",
	TextFileDialogCancel: "Отмена",
	TextTopologyCircular: "кольцевая",
	TextTopologyLinear:   "линейная",

	TextMenuExport:            "Экспорт…",
	TextExportTitle:           "Экспорт в SVG/PDF",
	TextExportFormat:          "Формат:",
	TextExportView:            "Что экспортировать:",
	TextExportViewCircular:    "Полная круговая карта",
	TextExportViewLinear:      "Полная линейная карта",
	TextExportViewPanel:       "Фрагмент панели последовательностей",
	TextExportViewRecord:      "Подробная информация о записи (без карты)",
	TextFileDialogSave:        "Сохранить экспорт",
	TextFileDialogSaveConfirm: "Сохранить",
	TextExportFailed:          "Не удалось выполнить экспорт",
	TextExportNoPanel:         "Фрагмент панели последовательностей сейчас недоступен",

	TextCardName:               "Имя: %s",
	TextCardLength:             "Длина: %d bp",
	TextCardTopology:           "Исходная топология: %s",
	TextCardFormat:             "Формат: %s",
	TextCardAnnotations:        "Аннотаций: %d",
	TextCardRecordWarnings:     "Предупреждения записи:",
	TextCardFileWarnings:       "Предупреждения файла (не привязаны к записи):",
	TextCardSelected:           "Выбранный участок: %s",
	TextCardSelectedNone:       "Выбранный участок: нет",
	TextCardType:               "Тип: %s",
	TextCardTypeUnspecified:    "Тип: не указан в источнике",
	TextCardDirection:          "Направление: %s",
	TextCardIntervals:          "Интервалы: %s",
	TextCardIntervalsComposite: "Интервалы (составной, %d части в порядке файла): %s",
	TextCardPartial:            "Неполные границы",
	TextCardPartialAnd:         "и",

	TextTranslationCaption:      "Перевод (импортирован из файла, qualifier /translation):",
	TextTranslationNotSpecified: "Перевод не указан в файле",
	TextTranslationCopy:         "Копировать трансляцию",

	TextTitleDemo: "демо-запись PV-1",
}

var enText = map[TextKey]string{
	TextTabView:                 "View",
	TextTabSearch:               "DNA search",
	TextTabAnnotate:             "Annotations",
	TextTabLayers:               "Layers",
	TextTabRestriction:          "Restriction enzymes",
	TextRestrictionShowAll:      "Show all",
	TextRestrictionHideAll:      "Hide all",
	TextRestrictionMissing:      "Restriction catalog not found", // restriction-enzymes.json beside the application
	TextRestrictionInvalid:      "Restriction catalog could not be parsed",
	TextRestrictionHits:         "Matches: %d",
	TextTabJump:                 "Jump",
	TextTabLanguage:             "Language",
	TextTabAbout:                "About",
	TextAboutDeveloped:          "Developed by Sergey Tkachuk. Released under the MIT License.",
	TextAboutThanks:             "Thanks to the Fyne team for the GUI toolkit and to Timothy Stiles and the Poly contributors for the DNA sequence library.",
	TextAboutClose:              "Cancel",
	TextSettingsTitle:           "Settings",
	TextModeRing:                "Ring",
	TextModeLine:                "Line",
	TextFitAll:                  "Whole record",
	TextResetRotation:           "Reset rotation",
	TextSeqScale:                "Sequence scale",
	TextComplement:              "Complement",
	TextCoords:                  "Coordinates",
	TextProtThreeLetter:         "Three-letter amino-acid codes",
	TextProtTerminals:           "Terminal N/C markers",
	TextRestrictionLabelOffset:  "Restriction label offset from marks",
	TextRestrictionTrackOffset:  "Restriction track offset from arcs (ring)",
	TextSearchLabel:             "Sequence search",
	TextSearchPlaceholder:       "Fragment A/C/G/T",
	TextFind:                    "Find",
	TextSearchBack:              "Back",
	TextSearchNext:              "Next",
	TextAnnSearchLabel:          "Annotation search",
	TextAnnSearchPlaceholder:    "Feature name or type",
	TextJumpLabel:               "Jump to coordinate",
	TextJumpPlaceholder:         "N or N–M, e.g. 100–200",
	TextJumpGo:                  "Go",
	TextSearchMatches:           "Matches: %d",
	TextSearchMatchesCurrent:    "Matches: %d · %d / %d",
	TextSearchBadRune:           "only the letters A, C, G, T are allowed; found the character %q",
	TextAnnMatches:              "Annotations: %d",
	TextJumpTo:                  "Jumped to: %d",
	TextJumpRange:               "Jumped to: %d–%d",
	TextJumpReversed:            "the range is reversed: %d > %d",
	TextJumpUnrecognized:        "cannot parse the coordinate %q: expected N or N–M (integers 1–%d)",
	TextJumpTooLarge:            "cannot parse the coordinate %q: the number is too large",
	TextJumpOutOfRange:          "the coordinate %d is outside the record: valid values are 1–%d",
	TextLayersHeader:            "Annotation layers · source: %s",
	TextLayersNoData:            "Annotation layers: no data (source: %s)",
	TextAnnGroupNoType:          "no type",
	TextAnnSiteGroup:            "Sites (from file)",
	TextFormatDemo:              "built-in demo record",
	TextFormatUnknown:           "unknown",
	TextPaletteTitle:            "Layer color · %s",
	TextPaletteCurrent:          "Current: %s",
	TextPaletteAccessibility:    "Layer color %s · %s",
	TextAnnEntriesAccessibility: "Layer items %s",
	TextAnnEntriesTitle:         "Layer items · %s",
	TextSelectionHidden:         "selection kept, but hidden",
	TextSelectionNone:           "Selection: none — click the map",
	TextDirectionForward:        "forward strand",
	TextDirectionReverse:        "reverse strand",
	TextDirectionUnknown:        "direction not specified",
	TextProtNoText:              "no translation",
	TextProtUnknownDirection:    "the feature direction is not specified — the translation reading order is undefined",
	TextProtMixedStrand:         "compound location with mixed strands — the order of the parts is undefined",
	TextProtBadCodonStart:       "the /codon_start value is invalid — the reading-frame offset is unknown",
	TextProtTooLong:             "the translation does not match the feature coordinates: %d letters versus %d codons",
	TextProtUnbound:             "the translation is not tied to coordinates",
	TextSiteOverlap:             "At this point: %d %s — repeated clicks cycle the selection",

	TextMenuFile:         "File",
	TextMenuOpen:         "Open…",
	TextMenuSelectRecord: "Select record…",
	TextMenuRecordInfo:   "Record info…",
	TextRecentEmpty:      "Recent files: the list is empty",
	TextRecentClear:      "Clear list",
	TextRecordInfoTitle:  "Record info",
	TextClose:            "Close",

	TextOpenBusyTitle:    "Opening file",
	TextOpenBusyMessage:  "Wait for the current file load to finish.",
	TextOpenNoRecords:    "the file contains no records",
	TextWarningsTitle:    "Parse warnings",
	TextChooserTitle:     "The file contains several records",
	TextChooserOpen:      "Open",
	TextChooserCancel:    "Cancel",
	TextFileDialogTitle:  "Open file",
	TextFileDialogOpen:   "Open",
	TextFileDialogCancel: "Cancel",
	TextTopologyCircular: "circular",
	TextTopologyLinear:   "linear",

	TextMenuExport:            "Export…",
	TextExportTitle:           "Export to SVG/PDF",
	TextExportFormat:          "Format:",
	TextExportView:            "What to export:",
	TextExportViewCircular:    "Full circular map",
	TextExportViewLinear:      "Full linear map",
	TextExportViewPanel:       "Sequence panel fragment",
	TextExportViewRecord:      "Detailed record info (no map)",
	TextFileDialogSave:        "Save export",
	TextFileDialogSaveConfirm: "Save",
	TextExportFailed:          "Export failed",
	TextExportNoPanel:         "The sequence panel fragment is not available right now",

	TextCardName:               "Name: %s",
	TextCardLength:             "Length: %d bp",
	TextCardTopology:           "Original topology: %s",
	TextCardFormat:             "Format: %s",
	TextCardAnnotations:        "Annotations: %d",
	TextCardRecordWarnings:     "Record warnings:",
	TextCardFileWarnings:       "File warnings (not tied to the record):",
	TextCardSelected:           "Selected feature: %s",
	TextCardSelectedNone:       "Selected feature: none",
	TextCardType:               "Type: %s",
	TextCardTypeUnspecified:    "Type: not specified in the source",
	TextCardDirection:          "Direction: %s",
	TextCardIntervals:          "Intervals: %s",
	TextCardIntervalsComposite: "Intervals (compound, %d parts in file order): %s",
	TextCardPartial:            "Partial bounds",
	TextCardPartialAnd:         "and",

	TextTranslationCaption:      "Translation (imported from file, qualifier /translation):",
	TextTranslationNotSpecified: "Translation not specified in the file",
	TextTranslationCopy:         "Copy translation",

	TextTitleDemo: "demo record PV-1",
}

// Text returns the interface string key in the language l. An unknown
// language falls back to Russian, like the zero value; an unknown key
// yields the empty string, which TestLocaleTextTablesCoverEveryKey rules
// out for the declared keys.
func (l Language) Text(key TextKey) string {
	if l == LanguageEnglish {
		return enText[key]
	}
	return ruText[key]
}

// modeLabel returns the interface label of the overview mode — the single
// source of the mode switch's option texts. Mode itself stays
// language-neutral; only its presentation is translated here.
func modeLabel(l Language, m Mode) string {
	if m == ModeLine {
		return l.Text(TextModeLine)
	}
	return l.Text(TextModeRing)
}

// languageOption returns the radio label of the language. Each language
// is named in its own script, so the option texts are identical in both
// languages and are never translated.
func languageOption(l Language) string {
	if l == LanguageEnglish {
		return "English"
	}
	return "Русский"
}

// seqioLang maps the interface language onto the diagnostic language the
// seqio diagnostics render their app-authored wording in. seqio owns a
// separate language type so the parser package stays independent of the
// UI; an unknown language falls back to Russian, like Language.Text.
func seqioLang(l Language) seqio.Lang {
	if l == LanguageEnglish {
		return seqio.LangEnglish
	}
	return seqio.LangRussian
}

// warningTexts renders committed parse warnings for display in the
// interface language l. The typed bilingual warnings take precedence —
// they carry the origin data and re-render in l; the legacy strings are
// the verbatim fallback for results or provenance built without typed
// data (hand-built test fixtures, external callers). The two lists come
// from the same origin and are never both populated for the same scope.
func warningTexts(l Language, typed []seqio.Warning, legacy []string) []string {
	if len(typed) == 0 {
		return legacy
	}
	out := make([]string, len(typed))
	for i, w := range typed {
		out[i] = w.Text(seqioLang(l))
	}
	return out
}

// sourceLabel renders the source-format label of the layer header and of
// the record-info card in the language l. GenBank and FASTA are the
// format's own names and never change; the demo record — which is not a
// file format and must not claim one — and the unknown-format label come
// from the locale tables.
func sourceLabel(l Language, f RecordFormat) string {
	switch f {
	case FormatGenBank:
		return "GenBank"
	case FormatFASTA:
		return "FASTA"
	case FormatDemo:
		return l.Text(TextFormatDemo)
	}
	return l.Text(TextFormatUnknown)
}

// WindowTitle composes the application window title for the displayed
// record in the language l: the application name and an em dash, then the
// record's caption. A file record's caption is the record name — input
// data, never translated; the built-in demo record has no file name, so
// its caption is the locale's demo label (TextTitleDemo).
func WindowTitle(l Language, rec *dnadata.Record, info RecordInfo) string {
	caption := rec.Name
	if info.Format == FormatDemo {
		caption = l.Text(TextTitleDemo)
	}
	return "PlasmidViewer — " + caption
}
