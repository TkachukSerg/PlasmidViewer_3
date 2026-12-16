package ui

// Restriction-site recognition layer (spec §8): the settings-area toggles
// for the enzyme catalog and the controller state behind the map layer.
//
// The layer is a display-only projection of the record sequence: the
// occurrences of the catalog's motifs are found by internal/rencat and
// placed on dedicated tracks/rows/lanes (mapgeom.RestrictionSite), never
// merged into the annotation layers. Toggling an enzyme hides/shows its
// occurrences on the ring, the linear overview and the details panel at
// once — one set of toggles drives all three views — and everything starts
// hidden, as the spec requires. The record, the imported features and the
// annotation-layer state are never touched, and no cut positions are ever
// computed: a match is a span, drawn as a mark on the maps and a band in
// the details panel.
//
// The catalog is external data (restriction-enzymes.json beside the
// binary): when it is missing or invalid the layer disables itself with a
// localized diagnostic and the rest of the viewer keeps working. The
// toggles are built from the loaded catalog, never assuming a fixed set of
// enzymes. Each active enzyme's toggle carries the count of its found
// occurrences of the displayed record directly beneath its name — the
// memoised logical hits, zero included — so the number never outlives the
// enzyme's visibility, the record or the language.

import (
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/rencat"
)

// restrictionPalette is the deterministic display palette for the enzyme
// marks: occurrence i of the catalog order gets palette[i mod len]. The
// palette is display-only — it never touches the record or Feature.Color —
// and a bundled catalog of ten enzymes keeps all ten marks distinguishable.
var restrictionPalette = [10]color.RGBA{
	{R: 0xE5, G: 0x39, B: 0x35, A: 255},
	{R: 0x8E, G: 0x24, B: 0xAA, A: 255},
	{R: 0x39, G: 0x49, B: 0xAB, A: 255},
	{R: 0x1E, G: 0x88, B: 0xE5, A: 255},
	{R: 0x00, G: 0xAC, B: 0xC1, A: 255},
	{R: 0x43, G: 0xA0, B: 0x47, A: 255},
	{R: 0xC0, G: 0xCA, B: 0x33, A: 255},
	{R: 0xFD, G: 0xD8, B: 0x35, A: 255},
	{R: 0xFB, G: 0x8C, B: 0x00, A: 255},
	{R: 0x6D, G: 0x4C, B: 0x41, A: 255},
}

// restrictionColor returns the display colour of the enzyme at index i in
// the catalog order.
func restrictionColor(i int) color.RGBA {
	if i < 0 {
		return restrictionPalette[0]
	}
	return restrictionPalette[i%len(restrictionPalette)]
}

// RestrictionPaletteColor returns the display colour of the enzyme at
// index i of the catalog order: the smoke check and the tests need the
// palette the marks paint in, and it stays display-only.
func RestrictionPaletteColor(i int) color.RGBA { return restrictionColor(i) }

// SetRestrictionCatalog installs the loaded enzyme catalog (or its load
// error) for the whole session: the toggles are rebuilt from it, every
// enzyme starts hidden, and a nil catalog with a nil error disables the
// layer without the error label. Call once at startup; a second call
// replaces the catalog and resets the visibility to all-hidden. The
// per-enzyme hit memo belongs to the previous catalog (the same enzyme
// name may carry a different motif) and is dropped here.
func (c *Controller) SetRestrictionCatalog(cat *rencat.Catalog, err *rencat.LoadError) {
	c.restrCat = cat
	c.restrErr = err
	c.restrShown = nil
	c.restrVer++
	c.restrSites = nil
	c.restrSitesR = nil
	c.restrHits = nil
	c.restrHitRec = nil
	c.notify()
}

// RestrictionCatalog returns the loaded catalog, nil when the layer is
// unavailable.
func (c *Controller) RestrictionCatalog() *rencat.Catalog { return c.restrCat }

// RestrictionCatalogError returns the load error that disabled the layer,
// nil when the catalog loaded.
func (c *Controller) RestrictionCatalogError() *rencat.LoadError { return c.restrErr }

// RestrictionVisible reports whether the enzyme's occurrences are shown:
// false for every enzyme until the user turns it on (the initial state)
// and for unknown names.
func (c *Controller) RestrictionVisible(name string) bool {
	v, ok := c.restrShown[name]
	return ok && v
}

// SetRestrictionVisible shows or hides one enzyme's occurrences on the
// ring, the linear overview and the details panel at once.
func (c *Controller) SetRestrictionVisible(name string, on bool) {
	if c.restrShown == nil {
		c.restrShown = map[string]bool{}
	}
	c.restrShown[name] = on
	c.restrVer++
	c.restrSites = nil
	c.restrSitesR = nil
	c.notify()
}

// SetRestrictionVisibleAll turns every enzyme of the catalog on or off —
// the «Показать все» / «Скрыть все» buttons. It is a no-op without a
// catalog.
func (c *Controller) SetRestrictionVisibleAll(on bool) {
	if c.restrCat == nil {
		return
	}
	if c.restrShown == nil {
		c.restrShown = map[string]bool{}
	}
	for _, e := range c.restrCat.Enzymes {
		c.restrShown[e.Name] = on
	}
	c.restrVer++
	c.restrSites = nil
	c.restrSitesR = nil
	c.notify()
}

// RestrictionVersion counts catalog, visibility and record changes as the
// layout and tooltip cache key.
func (c *Controller) RestrictionVersion() int { return c.restrVer }

// RestrictionSites returns the placement input of the restriction layer
// for rec: one entry per visible occurrence in catalog order, with the
// deterministic per-enzyme colour. A nil result means the layer is
// unavailable (no catalog), and the views then do not reserve the layer's
// track/row/lane at all; a non-nil result — even an empty one — reserves
// it, so toggling enzymes never shifts the other geometry. The result is
// cached per record and visibility version, the occurrences themselves are
// memoised per enzyme and record (restrEnzymeHits), and nothing mutates rec.
func (c *Controller) RestrictionSites(rec *dnadata.Record) []mapgeom.RestrictionSite {
	if c.restrCat == nil || rec == nil {
		return nil
	}
	if c.restrSitesR == rec && c.restrSitesV == c.restrVer && c.restrSites != nil {
		return c.restrSites
	}
	idx := make(map[string]int, len(c.restrCat.Enzymes))
	for i, e := range c.restrCat.Enzymes {
		idx[e.Name] = i
	}
	sites := make([]mapgeom.RestrictionSite, 0, len(c.restrCat.Enzymes))
	for _, e := range c.restrCat.Enzymes {
		if !c.RestrictionVisible(e.Name) {
			continue
		}
		// The occurrence identity is applied here, not on the memoised
		// hits: rencat.Find leaves Hit.Enzyme empty and the caller must
		// not write into the cached slice.
		for _, h := range c.restrEnzymeHits(rec, e) {
			sites = append(sites, mapgeom.RestrictionSite{
				Enzyme:  e.Name,
				Color:   restrictionColor(idx[e.Name]),
				Reverse: h.Reverse,
				Parts:   h.Parts,
			})
		}
	}
	c.restrSites = sites
	c.restrSitesR = rec
	c.restrSitesV = c.restrVer
	return sites
}

// restrEnzymeHits returns the occurrences of one enzyme in rec, finding
// them at most once per record and memoising the result: a visibility
// toggle re-composes the placement from the memo instead of rescanning the
// sequence for every enzyme, and an enzyme is never scanned while it stays
// hidden. The memo belongs to a single record — composing against another
// record replaces it — and is dropped on catalog replacement
// (SetRestrictionCatalog). The slices are read-only afterwards; the caller
// copies them into its own placement input.
func (c *Controller) restrEnzymeHits(rec *dnadata.Record, e rencat.Enzyme) []rencat.Hit {
	if c.restrHitRec != rec {
		c.restrHitRec = rec
		c.restrHits = map[string][]rencat.Hit{}
	}
	if hits, ok := c.restrHits[e.Name]; ok {
		return hits
	}
	hits := rencat.Find(rec, e.Motif)
	c.restrHits[e.Name] = hits
	return hits
}

// restrictionTooltipLines composes the hover tooltip of a restriction
// occurrence (spec §8): the enzyme name, the one-based inclusive
// coordinates of every matched part, and the match orientation.
func restrictionTooltipLines(l Language, enzyme string, parts []dnadata.Interval, reverse bool) []string {
	coords := make([]string, 0, len(parts))
	for _, p := range parts {
		coords = append(coords, fmt.Sprintf("%d–%d", p.Start+1, p.End))
	}
	dir := l.Text(TextDirectionForward)
	if reverse {
		dir = l.Text(TextDirectionReverse)
	}
	return []string{enzyme, strings.Join(coords, ", "), dir}
}

// restrictionCellLayout stacks one enzyme's toggle over its occurrence
// count: the check keeps its natural size at the top of the cell and the
// count label sits directly beneath it at the cell's left edge; a hidden
// count (an off enzyme shows no number) leaves the cell exactly the
// check. The flow arranges cells, never the check alone, so the count
// always belongs to the toggle above it.
type restrictionCellLayout struct{}

// Layout places the check at the top of the cell (its text clipped at the
// cell width for a pathological label) and the count directly below it;
// a hidden count is left unplaced and out of the cell's height.
func (restrictionCellLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	check, count := objects[0], objects[1]
	cs := check.MinSize()
	w := cs.Width
	if w > size.Width {
		w = size.Width
	}
	check.Move(fyne.Position{})
	check.Resize(fyne.NewSize(w, cs.Height))
	if !count.Visible() {
		return
	}
	count.Move(fyne.NewPos(0, cs.Height))
	ms := count.MinSize()
	cw := ms.Width
	if cw > size.Width {
		cw = size.Width
	}
	count.Resize(fyne.NewSize(cw, ms.Height))
}

// MinSize is the wider of the check and the count and their combined
// height; with the count hidden it is exactly the check.
func (restrictionCellLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	cw, ch := objects[0].MinSize().Width, objects[0].MinSize().Height
	if !objects[1].Visible() {
		return fyne.NewSize(cw, ch)
	}
	ms := objects[1].MinSize()
	w := cw
	if ms.Width > w {
		w = ms.Width
	}
	return fyne.NewSize(w, ch+ms.Height)
}

// restrictionCell is one enzyme's entry of the pane: the toggle and the
// occurrence-count label beneath it. The cells live in the flow box as
// containers laid out by restrictionCellLayout; the slice keeps the
// catalog order so Check and hitLabel find an enzyme without walking the
// widget tree by text.
type restrictionCell struct {
	check *widget.Check
	hits  *widget.Label
}

// restrictionUI is the «Рестриктазы» settings tab: the Show all / Hide all
// row and one toggle per catalog enzyme — with the occurrence count of
// the displayed record beneath the active ones — or the localized
// diagnostic when the catalog is missing or invalid. The toggles are built
// from the loaded catalog — never assuming a fixed enzyme set — and drive
// the ring, the linear overview and the details panel together.
type restrictionUI struct {
	ctrl *Controller
	// box holds the enzyme cells (the flow of check cells) or is empty
	// when the layer is unavailable.
	box *fyne.Container
	// cells holds the enzyme cells in catalog order; sync rebuilds it
	// together with the box.
	cells []*restrictionCell
	// errLabel shows the catalog diagnostic; hidden when the catalog
	// loaded.
	errLabel *widget.Label
	// showAll and hideAll are the «Показать все» / «Скрыть все» buttons.
	showAll *widget.Button
	hideAll *widget.Button
	// pane is the tab content: the button row above the toggles or the
	// diagnostic alone.
	pane fyne.CanvasObject
	// applied state: the catalog version and language the cells were
	// built for; sync rebuilds them only when either changed.
	catVer int
	lang   Language
}

func newRestrictionUI(ctrl *Controller) *restrictionUI {
	u := &restrictionUI{ctrl: ctrl, catVer: -1, lang: ctrl.Language()}
	u.showAll = widget.NewButton(ctrl.Language().Text(TextRestrictionShowAll),
		func() { ctrl.SetRestrictionVisibleAll(true) })
	u.hideAll = widget.NewButton(ctrl.Language().Text(TextRestrictionHideAll),
		func() { ctrl.SetRestrictionVisibleAll(false) })
	u.showAll.Importance = widget.LowImportance
	u.hideAll.Importance = widget.LowImportance
	u.errLabel = widget.NewLabel("")
	u.errLabel.Wrapping = fyne.TextWrapWord
	u.box = newAnnFlowBox()
	head := container.NewHBox(u.showAll, u.hideAll)
	u.pane = container.NewBorder(head, nil, nil, nil, u.box)
	// The application loads the catalog before the window content exists
	// (cmd/plasmidviewer, cmd/smokeshot), so the first sync must run at
	// construction: a loaded catalog then builds its toggles — or a missing
	// or invalid one shows its diagnostic — immediately, without waiting
	// for an unrelated controller change to notify the listeners.
	u.sync()
	return u
}

// Object returns the tab content.
func (u *restrictionUI) Object() fyne.CanvasObject { return u.pane }

// sync rebuilds the toggles and the diagnostic when the catalog or the
// language changed since the last call.
func (u *restrictionUI) sync() {
	l := u.ctrl.Language()
	if u.catVer == u.ctrl.RestrictionVersion() && u.lang == l {
		return
	}
	u.catVer = u.ctrl.RestrictionVersion()
	u.lang = l
	cat := u.ctrl.RestrictionCatalog()
	if cat == nil {
		u.box.Objects = nil
		u.cells = nil
		u.box.Refresh()
		u.showAll.Hide()
		u.hideAll.Hide()
		u.errLabel.SetText(u.catalogErrorText(l))
		u.errLabel.Show()
		return
	}
	u.showAll.Show()
	u.hideAll.Show()
	u.errLabel.Hide()
	u.box.Objects = nil
	u.cells = nil
	rec := u.ctrl.Record()
	for _, e := range cat.Enzymes {
		check := widget.NewCheck(e.Name+" ("+e.Motif+")", func(on bool) {
			u.ctrl.SetRestrictionVisible(e.Name, on)
		})
		check.Checked = u.ctrl.RestrictionVisible(e.Name)
		hits := widget.NewLabel("")
		if check.Checked {
			// The count is the memoised logical hits of the displayed
			// record — one per start position, the origin wrap counted
			// once — the very number the placement input is composed
			// from: the memo supplies it, so no second matching pass
			// runs, and an off enzyme is never scanned for a count.
			hits.SetText(fmt.Sprintf(l.Text(TextRestrictionHits), len(u.ctrl.restrEnzymeHits(rec, e))))
		} else {
			hits.Hide()
		}
		cell := &restrictionCell{check: check, hits: hits}
		u.cells = append(u.cells, cell)
		u.box.Add(container.New(restrictionCellLayout{}, check, hits))
	}
	u.box.Refresh()
}

// catalogErrorText composes the localized diagnostic of the unavailable
// layer: the kind of failure plus the loader's verbatim reason.
func (u *restrictionUI) catalogErrorText(l Language) string {
	le := u.ctrl.RestrictionCatalogError()
	if le == nil {
		return ""
	}
	kind := l.Text(TextRestrictionInvalid)
	if le.Kind == rencat.KindMissing {
		kind = l.Text(TextRestrictionMissing)
	}
	return kind + ": " + le.Reason
}

// Check returns the toggle of the named enzyme in the current pane, or nil
// when the layer is unavailable or the catalog has no such enzyme.
func (u *restrictionUI) Check(name string) *widget.Check {
	if cell := u.cell(name); cell != nil {
		return cell.check
	}
	return nil
}

// hitLabel returns the occurrence-count label of the named enzyme's cell,
// or nil when the layer is unavailable or the catalog has no such enzyme.
func (u *restrictionUI) hitLabel(name string) *widget.Label {
	if cell := u.cell(name); cell != nil {
		return cell.hits
	}
	return nil
}

// cell returns the cell of the named enzyme in catalog order, nil when the
// layer is unavailable or the catalog has no such enzyme.
func (u *restrictionUI) cell(name string) *restrictionCell {
	for _, c := range u.cells {
		if strings.HasPrefix(c.check.Text, name+" (") {
			return c
		}
	}
	return nil
}

// applyText relabels the two buttons for the language l.
func (u *restrictionUI) applyText(l Language) {
	u.showAll.SetText(l.Text(TextRestrictionShowAll))
	u.hideAll.SetText(l.Text(TextRestrictionHideAll))
}
