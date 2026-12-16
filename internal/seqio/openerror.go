package seqio

// openerror.go is the shared classification of local-file open failures.
// Every presentation layer — the UI open workflow and the -file startup —
// renders the diagnostic from the same typed error, so the wording cannot
// drift between the two paths. Error() renders the legacy Russian message
// byte for byte; Text(l) renders the same diagnostic in another interface
// language (phase 4a): the app-authored framing, the read reasons and the
// app-authored cause chain (DiagError) follow l, while a raw third-party
// cause — a poly parser or OS error — is embedded verbatim, preserving its
// technical detail. The message names the file by its base name only
// (never the directory layout), states the failure category — unsupported
// extension, read failure, malformed content — and adds a one-line next
// step. The underlying cause stays reachable through Unwrap for errors.Is
// and logs, and is never echoed into the message when it could leak a full
// path or raw file content.

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// Category classifies a local-file open failure for presentation.
type Category int

const (
	// CategoryUnsupportedExtension means the file extension is not one of
	// the supported formats (.gb, .gbk, .fa, .fasta, .fna).
	CategoryUnsupportedExtension Category = iota
	// CategoryRead means the file could not be read: missing, no
	// permission, or an input/output failure.
	CategoryRead
	// CategoryMalformed means the file content could not be parsed.
	CategoryMalformed
)

// OpenError is a classified local-file open failure. Error renders the
// user-facing Russian message and Text renders it in another interface
// language; the Cause is never echoed raw into either message — read
// causes carry the full filesystem path and parser causes can echo raw
// file lines — but Unwrap keeps it for errors.Is and logs, and only the
// app-authored DiagError chain is rendered into the message (see
// diagReason).
type OpenError struct {
	// Category is the failure class driving the user-facing message.
	Category Category
	// Name is the file's base name as shown in the message; empty when the
	// failure is not tied to a named file (for example a Parse result).
	Name string
	// Cause is the underlying error — the os error for reads, the parser
	// error for malformed content — or nil when there is none.
	Cause error
}

// Error returns the Russian user-facing diagnostic: the category's reason,
// the file's base name when known, and a one-line next step. It stays a
// single line and bounded in length so the error dialog fits the smallest
// supported window (800×600). It is the LangRussian rendering of Text.
func (e *OpenError) Error() string { return e.Text(LangRussian) }

// Text renders the user-facing diagnostic in the language l, with the
// same single-line, bounded shape as Error: the category's reason, the
// file's base name when known and a one-line next step, all app-authored
// labels in l. Text(LangRussian) equals Error() byte for byte. The reason
// part follows diagReason: the app-authored cause chain renders in l, a
// raw third-party cause stays verbatim.
func (e *OpenError) Text(l Lang) string {
	name := ""
	if e.Name != "" {
		name = " «" + e.Name + "»"
	}
	switch e.Category {
	case CategoryUnsupportedExtension:
		if l == LangEnglish {
			return "unknown file format" + name +
				": supported extensions are .gb, .gbk, .fa, .fasta, .fna — choose a file with one of these extensions"
		}
		return "неизвестный формат файла" + name +
			": поддерживаются .gb, .gbk, .fa, .fasta, .fna — выберите файл с одним из этих расширений"
	case CategoryRead:
		if l == LangEnglish {
			return "failed to read file" + name + ": " + readReasonL(e.Cause, l) +
				" — check that the file exists and is readable"
		}
		return "не удалось прочитать файл" + name + ": " + readReasonL(e.Cause, l) +
			" — проверьте, что файл существует и доступен для чтения"
	case CategoryMalformed:
		if l == LangEnglish {
			return "file" + name + " could not be parsed: " + parseReasonL(e.Cause, l) +
				" — check the file content"
		}
		return "файл" + name + " не разобран: " + parseReasonL(e.Cause, l) +
			" — проверьте содержимое файла"
	}
	if l == LangEnglish {
		return "failed to open file" + name
	}
	return "не удалось открыть файл" + name
}

// Unwrap returns the underlying cause, so errors.Is/As keep working
// through the classified error (for example fs.ErrNotExist).
func (e *OpenError) Unwrap() error { return e.Cause }

// WithFile returns err with the file's base name attached, so a classified
// failure raised without a path — a Parse result — names the file once the
// caller knows it. An error that is not an *OpenError, or that already
// carries a name, is returned unchanged; the cause is always preserved.
func WithFile(err error, name string) error {
	var openErr *OpenError
	if errors.As(err, &openErr) && openErr.Name == "" {
		return &OpenError{Category: openErr.Category, Name: name, Cause: openErr.Cause}
	}
	return err
}

// readReason maps a read failure to the short Russian phrase shown for
// CategoryRead. Only the common causes get their own phrase; the full os
// error — which carries the filesystem path — stays in the Cause.
func readReason(cause error) string {
	switch {
	case errors.Is(cause, fs.ErrNotExist):
		return "файл не найден"
	case errors.Is(cause, fs.ErrPermission):
		return "нет прав на чтение файла"
	}
	return "ошибка ввода-вывода"
}

// readReasonL maps a read failure to the short phrase shown for
// CategoryRead in the language l; the Russian wording stays the legacy
// readReason one.
func readReasonL(cause error, l Lang) string {
	if l == LangEnglish {
		switch {
		case errors.Is(cause, fs.ErrNotExist):
			return "file not found"
		case errors.Is(cause, fs.ErrPermission):
			return "no permission to read the file"
		}
		return "input/output error"
	}
	return readReason(cause)
}

// diagReason renders the cause of a classified failure for embedding in
// a message: an app-authored diagnostic (a top-level DiagError, which is
// what the parser raises) renders its wording in the language l, nested
// causes included, while any other cause is raw third-party text (poly
// parser, OS error) and stays verbatim so its technical detail survives
// in every language.
func diagReason(cause error, l Lang) string {
	if d, ok := cause.(*DiagError); ok {
		return d.Render(l)
	}
	return cause.Error()
}

// maxParseReasonRunes caps the parse reason embedded in a CategoryMalformed
// message. Upstream parser errors can echo a whole raw input line; an
// uncapped reason would grow the error dialog past the smallest supported
// window (800×600). The useful part of a reason — the line number and the
// defect itself — comes first and stays within the cap.
const maxParseReasonRunes = 200

// parseReason renders the parser's own wording as the reason part of a
// malformed-file message: collapsed to a single line and capped so the
// dialog stays readable, without ever exposing the whole file content.
// It is the LangRussian rendering of parseReasonL.
func parseReason(cause error) string { return parseReasonL(cause, LangRussian) }

// parseReasonL renders the reason part of a malformed-file message in
// the language l (see parseReason and diagReason): the single-line
// collapse and the length cap apply in every language, so the error
// dialog keeps fitting the smallest supported window.
func parseReasonL(cause error, l Lang) string {
	if cause == nil {
		if l == LangEnglish {
			return "unknown reason"
		}
		return "неизвестная причина"
	}
	reason := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(diagReason(cause, l))
	if runes := []rune(reason); len(runes) > maxParseReasonRunes {
		reason = string(runes[:maxParseReasonRunes]) + "…"
	}
	return reason
}

// baseName returns the last path element for user-facing diagnostics —
// messages name the file, never its directory. An empty path yields an
// empty name.
func baseName(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
