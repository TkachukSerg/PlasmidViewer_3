package seqio

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

// openerror_test.go pins the classified open diagnostics: one category per
// failure kind (unsupported extension, read, malformed), the file named by
// its base name only, the underlying cause kept for errors.Is, and the
// malformed reason bounded so the UI error dialog fits a small window.

// asOpenError asserts err is (or wraps) an *OpenError and returns it.
func asOpenError(t *testing.T, err error) *OpenError {
	t.Helper()
	var openErr *OpenError
	if !errors.As(err, &openErr) {
		t.Fatalf("error = %v (%T), want an *OpenError", err, err)
	}
	return openErr
}

// TestOpenErrorUnsupportedExtension checks the unsupported-extension
// category: the error is classified, names the file by its base name only
// (never the directory layout) and carries the supported extensions and a
// next step.
func TestOpenErrorUnsupportedExtension(t *testing.T) {
	_, err := FormatForPath("/home/neutral/secret/dir/notes.txt")
	openErr := asOpenError(t, err)
	if openErr.Category != CategoryUnsupportedExtension {
		t.Errorf("category = %d, want CategoryUnsupportedExtension", openErr.Category)
	}
	if openErr.Name != "notes.txt" {
		t.Errorf("name = %q, want the base name notes.txt", openErr.Name)
	}
	msg := err.Error()
	for _, want := range []string{"неизвестный формат", "notes.txt", ".gb", ".fasta", "выберите файл"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	for _, leak := range []string{"/home", "secret", "dir"} {
		if strings.Contains(msg, leak) {
			t.Errorf("message %q leaks the directory path (%q)", msg, leak)
		}
	}

	// An empty path yields no name instead of a bogus base.
	if _, err := FormatForPath(""); err == nil {
		t.Fatal("FormatForPath(\"\"): expected an error")
	} else if got := asOpenError(t, err).Name; got != "" {
		t.Errorf("empty path: name = %q, want it empty", got)
	}
}

// TestOpenErrorReadMissingFile checks the read category for a missing
// file: classified, base name only, the not-exist cause kept for
// errors.Is, and a next step.
func TestOpenErrorReadMissingFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no_such_file.gb")
	_, err := Open(missing)
	openErr := asOpenError(t, err)
	if openErr.Category != CategoryRead {
		t.Errorf("category = %d, want CategoryRead", openErr.Category)
	}
	if openErr.Name != "no_such_file.gb" {
		t.Errorf("name = %q, want the base name no_such_file.gb", openErr.Name)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Error("the underlying not-exist cause must stay reachable through errors.Is")
	}
	msg := err.Error()
	for _, want := range []string{"не удалось прочитать файл", "no_such_file.gb", "не найден", "проверьте"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, dir) {
		t.Errorf("message %q leaks the full directory path", msg)
	}
}

// TestOpenErrorReadNoPermission checks the read category for a permission
// failure against a real file: the permission cause stays reachable and
// the message says so without echoing the os error (which carries the full
// path). This is a POSIX integration check — see the Windows skip below;
// the OS-independent classification it exercises is pinned on every
// platform by TestOpenErrorReadPermissionSynthetic.
func TestOpenErrorReadNoPermission(t *testing.T) {
	if runtime.GOOS == "windows" {
		// os.Chmod on Windows only toggles the read-only attribute and never
		// denies reads, so a chmod-000 file still opens and parses; a real
		// denial would need NTFS ACLs, which this portable unit test does not
		// set up. Go maps ERROR_ACCESS_DENIED/EACCES/EPERM to fs.ErrPermission
		// on every platform, so the classification is covered everywhere by
		// TestOpenErrorReadPermissionSynthetic and end-to-end here on POSIX.
		t.Skip("POSIX-only integration check: chmod does not deny reads on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("a chmod-000 file is still readable by root")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "secret.gb")
	if err := os.WriteFile(p, []byte("LOCUS       pv-x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p, 0o644) // keep TempDir cleanup unobstructed

	_, err := Open(p)
	openErr := asOpenError(t, err)
	if openErr.Category != CategoryRead {
		t.Errorf("category = %d, want CategoryRead", openErr.Category)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Error("the underlying permission cause must stay reachable through errors.Is")
	}
	msg := err.Error()
	if !strings.Contains(msg, "нет прав") {
		t.Errorf("message %q lacks the permission reason", msg)
	}
	if strings.Contains(msg, dir) || strings.Contains(msg, "permission denied") {
		t.Errorf("message %q leaks the path or the raw os error", msg)
	}
}

// TestOpenErrorReadPermissionSynthetic pins the OS-independent part of the
// permission diagnostic on every platform: a read failure classified the
// way Open classifies it — category, base name and the underlying cause —
// keeps the permission cause reachable through errors.Is, renders the
// permission reason and never echoes the os error (which carries the full
// path). The cause has the shape the OS returns (a *fs.PathError around
// fs.ErrPermission); Go maps ERROR_ACCESS_DENIED/EACCES/EPERM to
// fs.ErrPermission on every platform, so this holds where the chmod-based
// integration check above runs — and on Windows, where it does not.
func TestOpenErrorReadPermissionSynthetic(t *testing.T) {
	p := filepath.Join("/secret/dir", "secret.gb") // synthetic: never touched on disk
	err := &OpenError{Category: CategoryRead, Name: baseName(p),
		Cause: &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}}
	if !errors.Is(err, fs.ErrPermission) {
		t.Error("the underlying permission cause must stay reachable through errors.Is")
	}
	msg := err.Error()
	if !strings.Contains(msg, "нет прав") {
		t.Errorf("message %q lacks the permission reason", msg)
	}
	if !strings.Contains(msg, "secret.gb") {
		t.Errorf("message %q lacks the file base name", msg)
	}
	if strings.Contains(msg, "/secret/dir") || strings.Contains(msg, "permission denied") {
		t.Errorf("message %q leaks the path or the raw os error", msg)
	}
}

// TestOpenErrorMalformed checks the malformed category: the parser's own
// useful reason is preserved verbatim inside the message, the cause stays
// reachable, and the file is named by its base name only.
func TestOpenErrorMalformed(t *testing.T) {
	_, err := Open(filepath.Join("testdata", "bad_oob.gb"))
	openErr := asOpenError(t, err)
	if openErr.Category != CategoryMalformed {
		t.Errorf("category = %d, want CategoryMalformed", openErr.Category)
	}
	if openErr.Name != "bad_oob.gb" {
		t.Errorf("name = %q, want bad_oob.gb", openErr.Name)
	}
	if openErr.Cause == nil {
		t.Error("the parser error must stay reachable as the Cause")
	}
	msg := err.Error()
	for _, want := range []string{"bad_oob.gb", "вне записи длиной 120", "проверьте содержимое файла"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "testdata") {
		t.Errorf("message %q leaks the fixture directory path", msg)
	}

	// The empty-input guard goes through the same category.
	_, err = Open("testdata/empty.fa")
	if openErr := asOpenError(t, err); openErr.Category != CategoryMalformed {
		t.Errorf("empty.fa: category = %d, want CategoryMalformed", openErr.Category)
	} else if !strings.Contains(err.Error(), "входной файл пуст") {
		t.Errorf("empty.fa: message %q lacks the empty-input reason", err.Error())
	}
}

// TestWithFileBindsName checks the name binding the UI and the CLI use on
// a Parse result: the classified error gains the file name, keeps its
// cause, and errors that are not classified (or already named) pass
// through unchanged.
func TestWithFileBindsName(t *testing.T) {
	_, raw := Parse(nil, FormatGenBank)
	named := WithFile(raw, "x.fa")
	openErr := asOpenError(t, named)
	if openErr.Name != "x.fa" {
		t.Errorf("name = %q, want x.fa", openErr.Name)
	}
	if openErr.Category != CategoryMalformed {
		t.Errorf("category = %d, want CategoryMalformed", openErr.Category)
	}
	if !strings.Contains(named.Error(), "«x.fa»") {
		t.Errorf("message %q lacks the bound name", named.Error())
	}
	if !errors.As(named, &openErr) {
		t.Error("the bound error must stay classified")
	}

	// A second binding keeps the first name; a plain error passes through.
	again := WithFile(named, "y.fa")
	if got := asOpenError(t, again).Name; got != "x.fa" {
		t.Errorf("a second WithFile must keep the existing name, got %q", got)
	}
	plain := errors.New("обычная ошибка")
	if got := WithFile(plain, "x.fa"); got != plain {
		t.Errorf("WithFile must return an unclassified error unchanged, got %v", got)
	}
}

// TestOpenErrorMalformedReasonBounded checks the dialog-fit protection: a
// parser cause that echoes a whole raw input line is collapsed to one line
// and capped, so the error message — and the dialog built from it — stays
// readable on the smallest supported window (800×600).
func TestOpenErrorMalformedReasonBounded(t *testing.T) {
	huge := strings.Repeat(" acgtacgtac gtacgtacgt", 200) // ~4800 runes of raw line echo
	err := &OpenError{Category: CategoryMalformed, Name: "big.gb", Cause: errors.New(huge)}
	msg := err.Error()
	if strings.Contains(msg, huge) {
		t.Fatal("the whole raw reason must not appear in the message")
	}
	if !strings.Contains(msg, "…") {
		t.Error("a truncated reason must be marked with an ellipsis")
	}
	if got := utf8.RuneCountInString(msg); got > maxParseReasonRunes+128 {
		t.Errorf("message length %d runes exceeds the bounded cap", got)
	}
	if strings.ContainsAny(msg, "\n\r") {
		t.Error("the message must stay on a single line")
	}

	// Embedded line breaks in a cause are collapsed, never shown raw.
	err = &OpenError{Category: CategoryMalformed, Cause: errors.New("первая\nвторая\r\nтретья")}
	msg = err.Error()
	if strings.ContainsAny(msg, "\n\r") {
		t.Errorf("message %q must not carry line breaks", msg)
	}
	for _, word := range []string{"первая", "вторая", "третья"} {
		if !strings.Contains(msg, word) {
			t.Errorf("message %q lost the word %q", msg, word)
		}
	}
}

// TestReadReasonPhrases pins the short phrases of the read category: the
// common causes get their own wording, everything else stays generic.
func TestReadReasonPhrases(t *testing.T) {
	if got := readReason(fmt.Errorf("обёртка: %w", fs.ErrNotExist)); got != "файл не найден" {
		t.Errorf("readReason(not-exist) = %q, want «файл не найден»", got)
	}
	if got := readReason(fs.ErrPermission); !strings.Contains(got, "прав") {
		t.Errorf("readReason(permission) = %q, want a permission phrase", got)
	}
	if got := readReason(errors.New("сбой устройства")); got != "ошибка ввода-вывода" {
		t.Errorf("readReason(other) = %q, want the generic I/O phrase", got)
	}
	if got := readReason(nil); got == "" {
		t.Error("readReason(nil) must still render a phrase")
	}
}
