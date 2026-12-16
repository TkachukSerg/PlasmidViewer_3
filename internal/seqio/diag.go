package seqio

// diag.go is the typed bilingual representation of the app-authored
// parse diagnostics (phase 4a). Every warning and error message the
// package authors itself is built here as a pair of format strings — one
// per interface language — sharing the same arguments: the data facts
// (record and feature names, line numbers, locations, character
// positions) enter the format verbatim and are never translated.
//
// The legacy surface is preserved exactly: Warning.Text(LangRussian)
// equals the corresponding Result.Warnings entry byte for byte, and
// DiagError.Error() equals the Russian wording the plain fmt.Errorf
// calls produced, so every existing caller and test keeps seeing the
// same text. The presentation layer renders the diagnostics in the
// current interface language through Text/Render, which is how the
// record card re-localizes the warnings of an already committed record
// without re-reading the file.
//
// Third-party text is never rewritten: a wrapped cause that is not a
// DiagError — the pinned poly parser's errors, OS errors — is embedded
// verbatim in every language, so the technical detail survives while
// the app-authored labels around it follow the interface language.

import "fmt"

// Lang selects the language an app-authored diagnostic renders in. The
// seqio package knows nothing of the UI's locale type; the presentation
// layer maps its own language onto this one.
type Lang int

const (
	// LangRussian is the legacy language: Error() and Text(LangRussian)
	// render the existing Russian strings byte for byte.
	LangRussian Lang = iota
	// LangEnglish renders the app-authored wording in English; any
	// third-party cause text stays verbatim in it.
	LangEnglish
)

// Warning is one app-authored non-fatal parse warning. Its wording
// lives at the origin as a pair of format strings sharing the same
// arguments, so the display layer can re-render it in either interface
// language at any time.
type Warning struct {
	ruFormat string
	enFormat string
	args     []any
}

// newWarning builds a warning from the Russian and English format
// strings and their shared arguments. Both formats must carry the same
// verbs and describe the same data facts; the arguments enter the text
// verbatim.
func newWarning(ruFormat, enFormat string, args ...any) Warning {
	return Warning{ruFormat: ruFormat, enFormat: enFormat, args: args}
}

// Text renders the warning in the language l. Text(LangRussian) equals
// the legacy Russian warning string byte for byte.
func (w Warning) Text(l Lang) string {
	if l == LangEnglish {
		return fmt.Sprintf(w.enFormat, w.args...)
	}
	return fmt.Sprintf(w.ruFormat, w.args...)
}

// DiagError is an app-authored error message with wording in both
// interface languages: ruFormat and enFormat are printf templates
// sharing the same arguments (the data facts), and cause is the wrapped
// raw dependency error the last template verb renders. Error() returns
// the legacy Russian wording; Render(l) renders in the language l.
//
// A nested cause that is itself a *DiagError renders its own wording in
// the target language, so a wrapped chain such as «feature line:
// coordinates out of bounds» localizes level by level. Any other cause
// — raw third-party text from the poly parser or the OS — is embedded
// verbatim in every language. Unwrap keeps the whole cause chain
// reachable for errors.Is and errors.As exactly as the fmt.Errorf %w
// wrapping it replaces did.
type DiagError struct {
	ruFormat string
	enFormat string
	args     []any
	cause    error
}

// newDiagError builds an error from the Russian and English templates
// and their shared arguments. When cause is non-nil it is the last
// template argument — the %w slot of the fmt.Errorf call this replaces
// — and stays reachable through Unwrap.
func newDiagError(cause error, ruFormat, enFormat string, args ...any) *DiagError {
	return &DiagError{ruFormat: ruFormat, enFormat: enFormat, args: args, cause: cause}
}

// Error renders the legacy Russian diagnostic, byte for byte the text
// the plain fmt.Errorf call produced.
func (e *DiagError) Error() string { return e.Render(LangRussian) }

// Render renders the diagnostic in the language l: the app-authored
// wording of this level and of every nested *DiagError cause follows l,
// while a raw third-party cause is embedded verbatim.
func (e *DiagError) Render(l Lang) string {
	format := e.ruFormat
	if l == LangEnglish {
		format = e.enFormat
	}
	if e.cause != nil {
		args := make([]any, 0, len(e.args)+1)
		args = append(args, e.args...)
		args = append(args, e.causeText(l))
		return fmt.Sprintf(format, args...)
	}
	return fmt.Sprintf(format, e.args...)
}

// causeText renders the wrapped cause for embedding in a message: a
// nested *DiagError follows the target language, any other cause is raw
// third-party text and stays verbatim.
func (e *DiagError) causeText(l Lang) string {
	if d, ok := e.cause.(*DiagError); ok {
		return d.Render(l)
	}
	return e.cause.Error()
}

// Unwrap returns the wrapped raw cause, so errors.Is and errors.As keep
// working through the diagnostic (for example fs.ErrNotExist or the
// poly parser error) exactly as through the %w wrapping they replace.
func (e *DiagError) Unwrap() error { return e.cause }
