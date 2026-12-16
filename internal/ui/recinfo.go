package ui

// Read-only «О записи» card (spec §5): the import provenance of the
// displayed record and the selected feature's imported metadata. Nothing
// here parses anything new — every field comes from the committed record
// (dnadata.Record), its Feature metadata and the parse warnings seqio
// already attributed; fields the source does not carry are indicated as
// unavailable, never invented.

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqio"
)

// RecordFormat identifies the source of the displayed record.
type RecordFormat int

const (
	// FormatUnknown means the record's provenance was not tracked — the
	// record was committed without format information.
	FormatUnknown RecordFormat = iota
	// FormatGenBank: the record was parsed from GenBank data.
	FormatGenBank
	// FormatFASTA: the record was parsed from FASTA data.
	FormatFASTA
	// FormatDemo marks the built-in demo record, which has no file origin.
	FormatDemo
)

// RecordInfo is the import provenance of the displayed record. It is
// attached to the record at every commit point (Controller.SetRecordWithInfo)
// so it follows the record the user actually chose and never leaks across
// record switches, cancellations or failed opens.
type RecordInfo struct {
	// Format is the detected source format of the record.
	Format RecordFormat
	// RecordWarnings are the load warnings attributed to this very record
	// (skipped locations, merged feature lines): they describe parts of
	// this record the parser could not represent.
	RecordWarnings []string
	// FileWarnings are the load warnings that cannot be attributed to a
	// single record (a truncated file, …). They belong to the file the
	// record was read from, not to the record itself, and are labelled
	// with that scope wherever they are shown.
	FileWarnings []string
	// RecordWarningsTyped holds the typed bilingual warnings of this
	// record, aligned with RecordWarnings (phase 4a). The card renders
	// them in the current interface language, so switching the language
	// re-localizes the warnings of an already committed record without
	// re-reading the file. FileWarningsTyped is the file-level
	// counterpart, aligned with FileWarnings. Provenance built without
	// parse results carries only the legacy strings, which the card then
	// shows verbatim.
	RecordWarningsTyped []seqio.Warning
	FileWarningsTyped   []seqio.Warning
}

// NewRecordInfo derives the provenance of the record at index idx in a
// parse result: the detected format, the warnings attributed to that record
// and the file-level warnings shared by all records of the file. The open
// workflow and the -file startup use it so both paths attach the same
// metadata to the committed record.
func NewRecordInfo(res *seqio.Result, idx int) RecordInfo {
	info := RecordInfo{}
	switch res.Format {
	case seqio.FormatGenBank:
		info.Format = FormatGenBank
	case seqio.FormatFASTA:
		info.Format = FormatFASTA
	}
	if idx >= 0 && idx < len(res.RecordWarnings) {
		info.RecordWarnings = res.RecordWarnings[idx]
	}
	if idx >= 0 && idx < len(res.RecordWarningsTyped) {
		info.RecordWarningsTyped = res.RecordWarningsTyped[idx]
	}
	info.FileWarnings = res.FileWarnings
	info.FileWarningsTyped = res.FileWarningsTyped
	return info
}

// recordInfoDialogMaxSize caps the «О записи» dialog so a record with many
// warnings or a long selected-feature summary scrolls inside the dialog
// instead of overflowing it; the cap keeps the dialog comfortably inside an
// 800×600 window together with the dialog title and the dismiss button.
var recordInfoDialogMaxSize = fyne.NewSize(460, 380)

// recordInfoDialogMinSize keeps the dialog readable for short cards.
var recordInfoDialogMinSize = fyne.NewSize(320, 180)

// recordInfoText builds the read-only card of the current controller state
// as plain lines: the record's name, length, original topology (the record
// topology, never the display mode), source format and annotation count,
// the load warnings attached to this record — each group labelled with its
// scope — and, when a feature is selected, its imported type, strand,
// one-based inclusive intervals (every part of a compound feature, in file
// order) and partial-boundary markers. Fields the source does not carry are
// indicated as unavailable; nothing is computed beyond the model.
func recordInfoText(ctrl *Controller) string {
	l := ctrl.Language()
	t := l.Text

	rec := ctrl.Record()
	var b strings.Builder
	// line writes one translated card line with the key's printf verbs.
	line := func(key TextKey, args ...any) {
		fmt.Fprintf(&b, "%s\n", fmt.Sprintf(t(key), args...))
	}

	line(TextCardName, rec.Name)
	line(TextCardLength, rec.Length())
	line(TextCardTopology, topologyLabel(l, rec.Topology))
	line(TextCardFormat, sourceLabel(l, ctrl.RecordInfo().Format))
	line(TextCardAnnotations, len(rec.Features))

	// The warning bodies follow the interface language: the typed
	// bilingual warnings render in l (phase 4a), so the card of an
	// already committed record re-localizes after a language switch;
	// provenance without typed data falls back to the verbatim legacy
	// strings. Data facts inside the warnings (names, lines, locations)
	// stay verbatim in every language.
	info := ctrl.RecordInfo()
	if rw := warningTexts(l, info.RecordWarningsTyped, info.RecordWarnings); len(rw) > 0 {
		b.WriteString("\n" + t(TextCardRecordWarnings) + "\n")
		for _, w := range rw {
			fmt.Fprintf(&b, "• %s\n", w)
		}
	}
	if fw := warningTexts(l, info.FileWarningsTyped, info.FileWarnings); len(fw) > 0 {
		b.WriteString("\n" + t(TextCardFileWarnings) + "\n")
		for _, w := range fw {
			fmt.Fprintf(&b, "• %s\n", w)
		}
	}

	id := ctrl.Selected()
	if id == "" {
		b.WriteString("\n" + t(TextCardSelectedNone) + "\n")
		return b.String()
	}
	f, ok := ctrl.FeatureByID(id)
	if !ok {
		b.WriteString("\n" + t(TextCardSelectedNone) + "\n")
		return b.String()
	}
	b.WriteString("\n")
	line(TextCardSelected, f.Name)
	if f.Type != "" {
		line(TextCardType, f.Type)
	} else {
		b.WriteString(t(TextCardTypeUnspecified) + "\n")
	}
	line(TextCardDirection, directionName(l, f.Direction))
	if len(f.Intervals) > 1 {
		line(TextCardIntervalsComposite, len(f.Intervals), featureIntervalList(f))
	} else {
		line(TextCardIntervals, featureIntervalList(f))
	}
	if f.FivePrimePartial || f.ThreePrimePartial {
		// The «5′ <» / «3′ >» markers are the GenBank partial-boundary
		// notation, identical in both languages; only the heading and the
		// conjunction are translated.
		b.WriteString(t(TextCardPartial) + ": ")
		switch {
		case f.FivePrimePartial && f.ThreePrimePartial:
			b.WriteString("5′ < " + t(TextCardPartialAnd) + " 3′ >")
		case f.FivePrimePartial:
			b.WriteString("5′ <")
		default:
			b.WriteString("3′ >")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// translationCardState is the «О записи» card's imported-translation
// state for the current selection, decided only by the committed record:
// the translation line exists exactly when a feature is selected and its
// source type is CDS. Nothing here derives, validates or substitutes text
// — the imported qualifier is carried through exactly as the parser
// supplied it.
type translationCardState struct {
	// shown reports that the card carries a translation line.
	shown bool
	// absent reports that the selected CDS carries no imported text (the
	// qualifier is missing or whitespace-only): the card shows
	// TextTranslationNotSpecified and no copy action.
	absent bool
	// block is the card's translation label text: for imported text the
	// file-origin caption, the coordinate mapper's fallback reason when it
	// cannot tie the text to the record coordinates, and the qualifier
	// verbatim; for an absent qualifier, TextTranslationNotSpecified.
	block string
	// copyText is the exact Feature.Translation text the copy-translation
	// button (TextTranslationCopy) copies — no caption, no fallback reason, no
	// inserted wraps. It is empty when the qualifier is absent.
	copyText string
}

// translationCard resolves the imported-translation state of the current
// selection for the «О записи» card. The text is shown exactly as the
// parser supplied it — no derivation, no character substitutions, no
// sequence analysis. When the passive coordinate mapper
// (mapgeom.ProteinTrackLayout) cannot tie the text to the record
// coordinates, the block carries the same brief fallback reason the
// details panel shows — reusing the mapper result as-is, with no new
// validation — so the reason stays reachable here even when the
// panel's fallback line has scrolled away with the detail rows. The label
// states the file origin explicitly.
func translationCard(ctrl *Controller) translationCardState {
	l := ctrl.Language()
	id := ctrl.Selected()
	if id == "" {
		return translationCardState{}
	}
	f, ok := ctrl.FeatureByID(id)
	if !ok || f.Type != "CDS" {
		return translationCardState{}
	}
	if strings.TrimSpace(f.Translation) == "" {
		return translationCardState{shown: true, absent: true, block: l.Text(TextTranslationNotSpecified)}
	}
	block := l.Text(TextTranslationCaption) + "\n"
	if track := mapgeom.ProteinTrackLayout(f); track.Fallback != mapgeom.ProteinFallbackNone {
		block += proteinFallbackText(l, track.Fallback, track.TextLen, track.Slots) + "\n"
	}
	return translationCardState{shown: true, block: block + f.Translation, copyText: f.Translation}
}

// featureIntervalList renders the feature's intervals as one-based
// inclusive ranges in file order — the same coordinate language as the
// details-panel header and the annotation search.
func featureIntervalList(f dnadata.Feature) string {
	parts := make([]string, 0, len(f.Intervals))
	for _, iv := range f.Intervals {
		parts = append(parts, fmt.Sprintf("%d–%d", iv.Start+1, iv.End))
	}
	return strings.Join(parts, ", ")
}

// ShowRecordInfoDialog opens the read-only «О записи» dialog over w: a
// scrollable card of the current record and the selected feature's imported
// metadata (spec §5). The dialog blocks the window while open, so the card
// never shows a state the user changed underneath it; reopening after a
// selection, mode or record change rebuilds it from the current state.
func ShowRecordInfoDialog(ctrl *Controller, w fyne.Window) {
	NewRecordInfoDialog(ctrl, w).Show()
}

// NewRecordInfoDialog builds the «О записи» dialog without showing it, so
// tests and the smoke check can inspect its size before showing. The
// translation copy action binds to the clipboard of w, the window the
// dialog is shown over.
func NewRecordInfoDialog(ctrl *Controller, w fyne.Window) dialog.Dialog {
	l := ctrl.Language()
	return dialog.NewCustom(l.Text(TextRecordInfoTitle), l.Text(TextClose), newRecordInfoCard(ctrl, w.Clipboard()), w)
}

// newRecordInfoCard builds the card content: the main wrapping label with
// the card text plus, when the selected feature is a CDS, its
// imported-translation line — a monospaced wrapping label with the file
// origin caption, the mapper's fallback reason when applicable and the raw
// qualifier text. For a CDS with imported text the card additionally
// carries the copy-translation button (TextTranslationCopy), pinned below the scrolling text
// so a long qualifier never scrolls the action out of reach; for a CDS
// without imported text the line is the plain not-specified status and
// carries no button. The text area is capped to the dialog size so a long
// record or a long qualifier scrolls inside the dialog instead of
// overflowing it. The cap keeps the dialog comfortably inside an
// 800×600 window together with the dialog title and the dismiss button.
func newRecordInfoCard(ctrl *Controller, clip fyne.Clipboard) fyne.CanvasObject {
	label := widget.NewLabel(recordInfoText(ctrl))
	label.Wrapping = fyne.TextWrapWord
	objects := []fyne.CanvasObject{label}
	wid, hei := label.MinSize().Width, label.MinSize().Height
	var button *widget.Button
	if st := translationCard(ctrl); st.shown {
		trans := widget.NewLabel(st.block)
		trans.Wrapping = fyne.TextWrapWord
		if !st.absent {
			trans.TextStyle = fyne.TextStyle{Monospace: true}
		}
		objects = append(objects, trans)
		if w := trans.MinSize().Width; w > wid {
			wid = w
		}
		hei += trans.MinSize().Height
		if !st.absent {
			copyText := st.copyText
			button = widget.NewButton(ctrl.Language().Text(TextTranslationCopy), func() { clip.SetContent(copyText) })
			if w := button.MinSize().Width; w > wid {
				wid = w
			}
		}
	}
	content := container.NewVBox(objects...)
	scroll := container.NewVScroll(content)
	wid = clampDialogDim(wid, recordInfoDialogMinSize.Width, recordInfoDialogMaxSize.Width)
	hei = clampDialogDim(hei, recordInfoDialogMinSize.Height, recordInfoDialogMaxSize.Height)
	scroll.SetMinSize(fyne.NewSize(wid, hei))
	if button == nil {
		return scroll
	}
	return container.NewVBox(scroll, button)
}

// clampDialogDim keeps a content dimension inside [min, max] so the dialog
// stays compact for short cards and scrolls instead of overflowing for long
// ones.
func clampDialogDim(v, min, max float32) float32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
