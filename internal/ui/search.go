package ui

import (
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_3/internal/seqsearch"
)

// searchUI builds the «Поиск по последовательности» controls (spec §7)
// hosted inside the «Настройки» area: a query entry, the «Найти»/«Назад»/
// «Далее» buttons and a status label with the match count and the current
// ordinal.
//
// The query runs only on submit (Enter in the entry) or the «Найти» tap —
// never on each keystroke — so typing cannot trigger a repaint per letter.
// An invalid query keeps the previous valid search state untouched and is
// reported in the status label until the next successful run; an empty
// (after trimming) query clears the search.
type searchUI struct {
	entry  *widget.Entry
	find   *widget.Button
	back   *widget.Button
	next   *widget.Button
	status *widget.Label

	ctrl *Controller
	// err is the last rejected query's message; it is shown in the status
	// label until the next successful run or record replacement.
	err error
	// rec is the record the status was last composed for; a different
	// pointer means the search was invalidated with the record swap.
	rec *dnadata.Record
}

func newSearchUI(ctrl *Controller) *searchUI {
	s := &searchUI{ctrl: ctrl, rec: ctrl.Record()}
	s.entry = widget.NewEntry()
	s.entry.OnSubmitted = s.run
	s.find = widget.NewButton("", func() { s.run(s.entry.Text) })
	s.back = widget.NewButton("", func() {
		ctrl.PrevMatch()
		s.sync()
	})
	s.next = widget.NewButton("", func() {
		ctrl.NextMatch()
		s.sync()
	})
	s.back.Importance = widget.LowImportance
	s.find.Importance = widget.LowImportance
	s.next.Importance = widget.LowImportance
	s.status = widget.NewLabel("")
	s.status.Wrapping = fyne.TextWrapOff
	// The static labels come from the locale so the pane starts in the
	// controller's language and applyText can relabel it in place.
	s.applyText(ctrl.Language())
	s.sync()
	return s
}

// applyText relabels the static controls — placeholder and the three
// buttons — in place for the language l. The dynamic status line is
// composed by sync in the controller's current language on every state
// change, so a language switch refreshes it without touching the query.
func (s *searchUI) applyText(l Language) {
	s.entry.SetPlaceHolder(l.Text(TextSearchPlaceholder))
	s.find.SetText(l.Text(TextFind))
	s.back.SetText(l.Text(TextSearchBack))
	s.next.SetText(l.Text(TextSearchNext))
}

// run submits the entry text as a query. A validation error leaves the
// previous search state — and the selection and view — untouched.
func (s *searchUI) run(text string) {
	s.err = s.ctrl.RunSearch(text)
	s.sync()
}

// sync composes the status label and the button availability from the
// controller state. It runs after every state change through the content
// listener and directly after the buttons act.
func (s *searchUI) sync() {
	if rec := s.ctrl.Record(); rec != s.rec {
		// The record was replaced: the old search is gone, old errors with
		// it.
		s.rec = rec
		s.err = nil
	}
	n := len(s.ctrl.SearchMatches())
	l := s.ctrl.Language()
	switch {
	case s.err != nil:
		s.status.SetText(searchErrorText(l, s.err))
	case s.ctrl.SearchQuery() == "":
		s.status.SetText("")
	case n == 0:
		s.status.SetText(fmt.Sprintf(l.Text(TextSearchMatches), n))
	default:
		cur, _ := s.ctrl.SearchPosition()
		s.status.SetText(fmt.Sprintf(l.Text(TextSearchMatchesCurrent), n, cur, n))
	}
	if n > 0 {
		s.back.Enable()
		s.next.Enable()
	} else {
		s.back.Disable()
		s.next.Disable()
	}
}

// searchErrorText renders a RunSearch rejection in the language l. The
// typed seqsearch cause (QueryCharError) carries the rejected character
// and the locale supplies the wording; any other error keeps its own
// message.
func searchErrorText(l Language, err error) string {
	var qce *seqsearch.QueryCharError
	if errors.As(err, &qce) {
		return fmt.Sprintf(l.Text(TextSearchBadRune), qce.Char)
	}
	return err.Error()
}
