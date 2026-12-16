package ui

// «Поиск по аннотациям» (spec §3): the settings-area controls that filter
// the imported annotation metadata by name or type and turn a result into
// a map selection with a details-panel scroll. Separate from the sequence
// search (spec §7): the two never share state, and neither touches the
// other.

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// matchAnnotations returns the features of rec whose name or type contains
// query as a case-insensitive substring, in record order. An empty query
// after trimming matches nothing. The match is metadata-only: it never
// inspects the sequence or the geometry.
func matchAnnotations(rec *dnadata.Record, query string) []dnadata.Feature {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []dnadata.Feature
	for _, f := range rec.Features {
		if strings.Contains(strings.ToLower(f.Name), q) || strings.Contains(strings.ToLower(f.Type), q) {
			out = append(out, f)
		}
	}
	return out
}

// sameAnnResults reports whether two result sets would rebuild the same
// rows; the list is only rebuilt when they differ, so unrelated state
// changes do not recreate the widgets.
func sameAnnResults(a, b []dnadata.Feature) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].Type != b[i].Type {
			return false
		}
	}
	return true
}

// annResults is the stable handle of the results area: a bounded vertical
// scroller whose rows are rebuilt on every search. Tests drive the rows
// through it.
type annResults struct {
	scroll *container.Scroll
	box    *fyne.Container
}

func (a *annResults) rows() []*resultRow {
	out := make([]*resultRow, 0, len(a.box.Objects))
	for _, o := range a.box.Objects {
		if r, ok := o.(*resultRow); ok {
			out = append(out, r)
		}
	}
	return out
}

// annSearchUI builds the «Поиск по аннотациям» controls: a query entry,
// the «Найти» button, the bounded results list and a status label with the
// match count. Like searchUI the query runs only on submit, and the rec
// pointer guards stale results across a record replacement.
type annSearchUI struct {
	entry   *widget.Entry
	find    *widget.Button
	status  *widget.Label
	results annResults

	ctrl *Controller
	// built is the result set the list rows were last rebuilt for.
	built []dnadata.Feature
	// builtLang is the language those row labels were composed in; a
	// switch under an unchanged result set relabels the rows in place.
	builtLang Language
	// rec is the record the results were last composed for; a different
	// pointer means the search was invalidated with the record swap.
	rec *dnadata.Record
}

func newAnnSearchUI(ctrl *Controller) *annSearchUI {
	a := &annSearchUI{ctrl: ctrl, rec: ctrl.Record()}
	a.entry = widget.NewEntry()
	a.entry.OnSubmitted = func(string) { a.run() }
	a.find = widget.NewButton("", func() { a.run() })
	a.find.Importance = widget.LowImportance
	a.status = widget.NewLabel("")
	// Width-bounded like the jump status (see content.go): the count label
	// is short, but wrapping keeps it readable if the settings area ever
	// narrows below it.
	a.status.Wrapping = fyne.TextWrapWord
	box := container.NewVBox()
	// The results area is height-capped by its «Аннотации» tab pane (see
	// settings_tabs.go) and fills the pane below the query and «Найти»/
	// status rows (composed in content.go); the list scrolls locally beyond
	// it, so a dense match set cannot grow the settings area.
	a.results.scroll = container.NewVScroll(box)
	a.results.box = box
	// The static labels come from the locale so the pane starts in the
	// controller's language and applyText can relabel it in place.
	a.applyText(ctrl.Language())
	return a
}

// applyText relabels the static controls — placeholder and the «Найти»
// button — in place for the language l. The status count and the result
// row labels are composed by sync in the controller's current language on
// every state change.
func (a *annSearchUI) applyText(l Language) {
	a.entry.SetPlaceHolder(l.Text(TextAnnSearchPlaceholder))
	a.find.SetText(l.Text(TextFind))
}

// run submits the entry text to the controller; the content listener
// rebuilds the list through sync on the resulting notification.
func (a *annSearchUI) run() {
	a.ctrl.RunAnnotationSearch(a.entry.Text)
}

// sync rebuilds the results list and the status label from the controller
// state. It runs after every state change through the content listener;
// the rows are only recreated when the result set actually changed.
func (a *annSearchUI) sync() {
	if rec := a.ctrl.Record(); rec != a.rec {
		// The record was replaced: stale results are dropped. The entry
		// text is kept, like the sequence-search entry.
		a.rec = rec
	}
	feats := a.ctrl.AnnotationResults()
	l := a.ctrl.Language()
	switch {
	case !sameAnnResults(a.built, feats):
		a.built, a.builtLang = feats, l
		rows := make([]fyne.CanvasObject, 0, len(feats))
		for _, f := range feats {
			f := f
			rows = append(rows, newResultRow(f, l, func() { a.ctrl.SelectReveal(f.ID) }))
		}
		a.results.box.Objects = rows
		a.results.box.Refresh()
	case l != a.builtLang:
		// The language changed under an unchanged result set: relabel the
		// existing rows in place — the feature name and coordinates are
		// record data, the strand direction is interface text. The rows and
		// the selection are not recreated.
		a.builtLang = l
		for i, row := range a.results.rows() {
			if i < len(feats) {
				row.label.SetText(annotationSummary(l, feats[i]))
			}
		}
	}
	switch {
	case a.ctrl.AnnotationQuery() == "":
		a.status.SetText("")
	default:
		a.status.SetText(fmt.Sprintf(l.Text(TextAnnMatches), len(feats)))
	}
	a.status.Refresh()
}

// resultRow is one annotation-search result: a tappable wrapping label
// showing the feature name, the one-based inclusive coordinates of every
// part and the strand — the same summary the details-panel header shows.
// Tapping it selects the feature like a map click and re-scrolls the
// details panel to it, even when it is already the selection.
type resultRow struct {
	widget.BaseWidget
	label *widget.Label
	onTap func()
}

func newResultRow(f dnadata.Feature, l Language, onTap func()) *resultRow {
	r := &resultRow{onTap: onTap}
	r.label = widget.NewLabel(annotationSummary(l, f))
	r.label.Wrapping = fyne.TextWrapWord
	r.ExtendBaseWidget(r)
	return r
}

// Tapped makes the row selectable like a map click; the controller's
// SelectReveal re-selects every time, so every tap re-scrolls the details
// panel to the feature.
func (r *resultRow) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

func (r *resultRow) CreateRenderer() fyne.WidgetRenderer {
	return &resultRowRenderer{owner: r}
}

type resultRowRenderer struct{ owner *resultRow }

func (rr *resultRowRenderer) Layout(size fyne.Size) { rr.owner.label.Resize(size) }

func (rr *resultRowRenderer) MinSize() fyne.Size { return rr.owner.label.MinSize() }

func (rr *resultRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{rr.owner.label}
}

func (rr *resultRowRenderer) Refresh() { rr.owner.label.Refresh() }

func (rr *resultRowRenderer) Destroy() {}
