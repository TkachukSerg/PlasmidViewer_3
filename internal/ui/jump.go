package ui

// «Переход к координате» (spec §3): the settings-area controls that move
// the navigation marker to a one-based coordinate or range, and the input
// parser behind them. The marker is display-only like the search bands:
// it never changes the selection, the hit model or the sequence search.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/dnadata"
)

// jumpErrCause identifies why a coordinate-jump input was rejected.
type jumpErrCause int

const (
	// jumpErrReversed: the range endpoints are given in reverse order.
	jumpErrReversed jumpErrCause = iota
	// jumpErrUnrecognized: the input is neither N nor N–M.
	jumpErrUnrecognized
	// jumpErrTooLarge: an endpoint does not fit an int.
	jumpErrTooLarge
	// jumpErrOutOfRange: an endpoint lies outside [1, length].
	jumpErrOutOfRange
)

// jumpError is the typed rejection of a coordinate-jump input: the UI
// matches the cause and renders the localized wording (jumpErrorText)
// instead of matching the message text. Error keeps the legacy Russian
// message for callers that only need a string.
type jumpError struct {
	cause  jumpErrCause
	raw    string // the raw input, for the unrecognized/too-large wording
	n      int    // the rejected endpoint, for the out-of-range wording
	a, b   int    // the range endpoints, for the reversed wording
	length int    // the record length the endpoints are checked against
}

// Error returns the legacy Russian rejection message.
func (e *jumpError) Error() string {
	switch e.cause {
	case jumpErrReversed:
		return fmt.Sprintf("диапазон задан в обратном порядке: %d > %d", e.a, e.b)
	case jumpErrUnrecognized:
		return fmt.Sprintf("не удалось распознать координату %q: ожидается N или N–M (целые 1–%d)", e.raw, e.length)
	case jumpErrTooLarge:
		return fmt.Sprintf("не удалось распознать координату %q: число слишком велико", e.raw)
	case jumpErrOutOfRange:
		return fmt.Sprintf("координата %d вне записи: допустимы 1–%d", e.n, e.length)
	}
	return ""
}

// jumpErrorText renders a jump rejection in the language l from its typed
// cause; an error that is not a jump rejection keeps its own message.
func jumpErrorText(l Language, err error) string {
	var je *jumpError
	if errors.As(err, &je) {
		switch je.cause {
		case jumpErrReversed:
			return fmt.Sprintf(l.Text(TextJumpReversed), je.a, je.b)
		case jumpErrUnrecognized:
			return fmt.Sprintf(l.Text(TextJumpUnrecognized), je.raw, je.length)
		case jumpErrTooLarge:
			return fmt.Sprintf(l.Text(TextJumpTooLarge), je.raw)
		case jumpErrOutOfRange:
			return fmt.Sprintf(l.Text(TextJumpOutOfRange), je.n, je.length)
		}
	}
	return err.Error()
}

// parseJumpInput parses the jump input into a zero-based half-open
// interval. Accepted forms: a one-based inclusive coordinate N, or a range
// N–M — the dash separator is required for a range and may be a hyphen, an
// en dash or an em dash, so ranges copied from the details panel parse as
// well; whitespace around the endpoints and the separator is allowed.
// Every endpoint must be a positive integer within [1, length]; a reversed
// range or an out-of-range coordinate is rejected with a descriptive
// error. Space-separated numbers without a dash are not a range and are
// rejected as unrecognisable.
func parseJumpInput(raw string, length int) (dnadata.Interval, error) {
	// The details panel prints ranges with an en dash, so copied text
	// parses as well; normalise the dash variants to a hyphen first.
	s := strings.NewReplacer("–", "-", "—", "-").Replace(strings.TrimSpace(raw))
	if i := strings.Index(s, "-"); i >= 0 {
		a, err := parseJumpEndpoint(strings.TrimSpace(s[:i]), raw, length)
		if err != nil {
			return dnadata.Interval{}, err
		}
		b, err := parseJumpEndpoint(strings.TrimSpace(s[i+1:]), raw, length)
		if err != nil {
			return dnadata.Interval{}, err
		}
		if a > b {
			return dnadata.Interval{}, &jumpError{cause: jumpErrReversed, a: a, b: b}
		}
		return dnadata.Interval{Start: a - 1, End: b}, nil
	}
	n, err := parseJumpEndpoint(s, raw, length)
	if err != nil {
		return dnadata.Interval{}, err
	}
	return dnadata.Interval{Start: n - 1, End: n}, nil
}

// parseJumpEndpoint parses one endpoint of the jump input: it must be a
// non-empty run of ASCII digits within [1, length].
func parseJumpEndpoint(tok, raw string, length int) (int, error) {
	for _, r := range tok {
		if r < '0' || r > '9' {
			return 0, &jumpError{cause: jumpErrUnrecognized, raw: raw, length: length}
		}
	}
	n, err := strconv.Atoi(tok)
	if err != nil {
		return 0, &jumpError{cause: jumpErrTooLarge, raw: raw}
	}
	if n < 1 || n > length {
		return 0, &jumpError{cause: jumpErrOutOfRange, n: n, length: length}
	}
	return n, nil
}

// jumpUI wires the «Переход к координате» controls: the entry takes the
// coordinate or range (submitted with Enter or the «Перейти» button), the
// status line shows the confirmation or the rejection reason. Like
// searchUI, the rec pointer guards stale status across a record
// replacement.
type jumpUI struct {
	entry  *widget.Entry
	goBtn  *widget.Button
	status *widget.Label

	ctrl *Controller
	// err is the last rejected input's message; it is shown in the status
	// label until the next successful run or record replacement.
	err error
	// rec is the record the status was last composed for; a different
	// pointer means the marker was dropped with the record swap.
	rec *dnadata.Record
}

func newJumpUI(ctrl *Controller) *jumpUI {
	j := &jumpUI{ctrl: ctrl, rec: ctrl.Record()}
	j.entry = widget.NewEntry()
	j.entry.OnSubmitted = func(string) { j.run() }
	j.goBtn = widget.NewButton("", j.run)
	j.goBtn.Importance = widget.LowImportance
	j.status = widget.NewLabel("")
	// The rejection reasons are long; the status sits in a width-bounded
	// layout (see content.go) and wraps instead of overflowing the window.
	j.status.Wrapping = fyne.TextWrapWord
	// The static labels come from the locale so the pane starts in the
	// controller's language and applyText can relabel it in place.
	j.applyText(ctrl.Language())
	j.sync()
	return j
}

// applyText relabels the static controls — placeholder and the «Перейти»
// button — in place for the language l. The dynamic confirmation and the
// rejection reasons are composed by sync in the controller's current
// language on every state change.
func (j *jumpUI) applyText(l Language) {
	j.entry.SetPlaceHolder(l.Text(TextJumpPlaceholder))
	j.goBtn.SetText(l.Text(TextJumpGo))
}

// run submits the entry text to the controller. A rejection keeps the
// marker, the selection, the view and the sequence search untouched and
// shows the reason in the status line.
func (j *jumpUI) run() {
	j.err = j.ctrl.RunJump(j.entry.Text)
	j.sync()
}

// sync composes the status label from the controller state. It runs after
// every state change through the content listener and directly after the
// button acts.
func (j *jumpUI) sync() {
	if rec := j.ctrl.Record(); rec != j.rec {
		// The record was replaced: the marker is gone, stale errors with
		// it. The entry text is kept, like the sequence-search entry.
		j.rec = rec
		j.err = nil
	}
	l := j.ctrl.Language()
	switch {
	case j.err != nil:
		j.status.SetText(jumpErrorText(l, j.err))
	default:
		if iv, ok := j.ctrl.NavRange(); ok {
			if iv.Start+1 == iv.End {
				j.status.SetText(fmt.Sprintf(l.Text(TextJumpTo), iv.Start+1))
			} else {
				j.status.SetText(fmt.Sprintf(l.Text(TextJumpRange), iv.Start+1, iv.End))
			}
		} else {
			j.status.SetText("")
		}
	}
	j.status.Refresh()
}
