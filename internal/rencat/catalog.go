// Package rencat holds the restriction-site recognition layer data: the
// externally editable enzyme catalog and the recognition-site search over
// a DNA record (spec §8). It is pure data — no rendering, no UI, no
// localization — and it never modifies the record: the search only reads
// the sequence.
//
// The catalog is a JSON file delivered beside the binary (see SearchPaths).
// There is no hardcoded fallback: a missing or malformed catalog disables
// the layer with an actionable error, and the rest of the viewer stays
// intact.
package rencat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the documented catalog file name, looked up beside the
// executable and then in the working directory (source and dev runs).
const FileName = "restriction-enzymes.json"

// Limits keep a hostile or broken catalog from costing unbounded memory or
// CPU. They are documented so catalog authors can tell what is rejected.
const (
	// MaxEnzymes caps the number of catalog entries.
	MaxEnzymes = 200
	// MaxNameLen caps one enzyme name, in characters.
	MaxNameLen = 64
	// MinMotifLen and MaxMotifLen bound the recognition-motif length.
	MinMotifLen = 1
	MaxMotifLen = 32
	// MaxFileBytes caps the catalog file size at load time.
	MaxFileBytes = 1 << 20
)

// catalogVersion is the only schema version this loader accepts.
const catalogVersion = 1

// Enzyme is one validated catalog entry: a display name and its
// recognition motif in the supported alphabet A/C/G/T (upper case after
// validation). The motif is a plain sequence — the layer searches for it
// and for its reverse complement; cut positions are never computed.
type Enzyme struct {
	Name  string
	Motif string
}

// Catalog is a validated, immutable enzyme catalog. Enzyme order is the
// file order and is stable for every consumer (UI list, hit order).
type Catalog struct {
	// Source is the optional free-form provenance note of the file.
	Source string
	// Enzymes keeps the file order.
	Enzymes []Enzyme
}

// Get returns the enzyme with the exact name, if present.
func (c *Catalog) Get(name string) (Enzyme, bool) {
	if c == nil {
		return Enzyme{}, false
	}
	for _, e := range c.Enzymes {
		if e.Name == name {
			return e, true
		}
	}
	return Enzyme{}, false
}

// ErrorKind distinguishes the actionable load failures: the file is absent
// (KindMissing) or present but unusable (KindInvalid). Both disable only
// the restriction layer.
type ErrorKind int

const (
	// KindMissing means no catalog file was found at any search path.
	KindMissing ErrorKind = iota
	// KindInvalid means a file was found but could not be read, parsed or
	// validated.
	KindInvalid
)

// LoadError reports why a catalog could not be loaded. Reason carries the
// concrete detail (file path, parse error, validation message); the UI
// localizes the kind and appends the reason as-is.
type LoadError struct {
	Path   string
	Kind   ErrorKind
	Reason string
}

func (e *LoadError) Error() string {
	return fmt.Sprintf("restriction catalog %s: %s", e.Path, e.Reason)
}

// catalogFile is the strict on-disk schema. Unknown fields are rejected
// (DisallowUnknownFields): a catalog is data, and a typo must not pass
// silently as an ignored setting.
type catalogFile struct {
	Version int     `json:"version"`
	Source  string  `json:"source"`
	Enzymes []entry `json:"enzymes"`
}

type entry struct {
	Name  string `json:"name"`
	Motif string `json:"motif"`
}

// Load reads and strictly validates the catalog at path. The returned
// catalog is nil together with a *LoadError on failure; callers must treat
// that as "layer unavailable", never as an empty catalog.
func Load(path string) (*Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &LoadError{Path: path, Kind: KindMissing, Reason: err.Error()}
		}
		return nil, &LoadError{Path: path, Kind: KindInvalid, Reason: err.Error()}
	}
	if len(data) > MaxFileBytes {
		return nil, &LoadError{Path: path, Kind: KindInvalid,
			Reason: fmt.Sprintf("file larger than %d bytes", MaxFileBytes)}
	}
	return parseCatalog(path, data)
}

// LoadFrom loads the first existing path of the documented search order
// and validates it. When no path exists the error is a KindMissing
// LoadError naming every path tried.
func LoadFrom(paths []string) (*Catalog, error) {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return Load(p)
		}
	}
	return nil, &LoadError{
		Path:   strings.Join(paths, ", "),
		Kind:   KindMissing,
		Reason: "no catalog file found",
	}
}

// SearchPaths returns the documented catalog search order: beside the
// executable (packaged binaries, where the working directory is unrelated)
// and then in the working directory (source and dev runs, e.g. `go run`
// from the repository root). Duplicates are collapsed; a failed
// os.Executable simply drops the first entry.
func SearchPaths() []string {
	var paths []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			dir = filepath.Dir(resolved)
		}
		paths = append(paths, filepath.Join(dir, FileName))
	}
	if wd, err := os.Getwd(); err == nil {
		if p := filepath.Join(wd, FileName); !containsPath(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths
}

func containsPath(paths []string, p string) bool {
	for _, q := range paths {
		if q == p {
			return true
		}
	}
	return false
}

// parseCatalog validates the raw bytes of a catalog file. It is the single
// validation point for every loader entry; Load and LoadFrom share it.
func parseCatalog(path string, data []byte) (*Catalog, error) {
	var f catalogFile
	dec := json.NewDecoder(bytes.NewReader(data))
	// Strict schema: unknown fields are errors, and trailing content after
	// the top-level object is rejected.
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, &LoadError{Path: path, Kind: KindInvalid, Reason: fmt.Sprintf("invalid JSON: %v", err)}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, &LoadError{Path: path, Kind: KindInvalid, Reason: "trailing content after the catalog object"}
	}
	if f.Version != catalogVersion {
		return nil, &LoadError{Path: path, Kind: KindInvalid,
			Reason: fmt.Sprintf("unsupported schema version %d (expected %d)", f.Version, catalogVersion)}
	}
	if len(f.Enzymes) > MaxEnzymes {
		return nil, &LoadError{Path: path, Kind: KindInvalid,
			Reason: fmt.Sprintf("%d enzymes exceeds the limit of %d", len(f.Enzymes), MaxEnzymes)}
	}
	cat := &Catalog{Source: f.Source, Enzymes: make([]Enzyme, 0, len(f.Enzymes))}
	seen := make(map[string]bool, len(f.Enzymes))
	for i, e := range f.Enzymes {
		name := e.Name
		if name == "" || strings.TrimSpace(name) != name {
			return nil, &LoadError{Path: path, Kind: KindInvalid,
				Reason: fmt.Sprintf("enzyme %d: name must be non-empty without surrounding spaces", i)}
		}
		if len(name) > MaxNameLen {
			return nil, &LoadError{Path: path, Kind: KindInvalid,
				Reason: fmt.Sprintf("enzyme %d: name longer than %d characters", i, MaxNameLen)}
		}
		if hasControl(name) {
			return nil, &LoadError{Path: path, Kind: KindInvalid,
				Reason: fmt.Sprintf("enzyme %d: name contains control characters", i)}
		}
		if seen[strings.ToLower(name)] {
			return nil, &LoadError{Path: path, Kind: KindInvalid,
				Reason: fmt.Sprintf("duplicate enzyme name %q", name)}
		}
		seen[strings.ToLower(name)] = true
		motif, err := validMotif(e.Motif)
		if err != nil {
			return nil, &LoadError{Path: path, Kind: KindInvalid,
				Reason: fmt.Sprintf("enzyme %q: %v", name, err)}
		}
		cat.Enzymes = append(cat.Enzymes, Enzyme{Name: name, Motif: motif})
	}
	return cat, nil
}

// validMotif normalizes a motif to upper case and checks it against the
// supported alphabet A/C/G/T and the length limits. Degenerate bases (N,
// ambiguity codes) are not part of the supported alphabet: the layer would
// have to guess their meaning, so they are rejected.
func validMotif(m string) (string, error) {
	if m == "" {
		return "", fmt.Errorf("motif is empty")
	}
	if len(m) < MinMotifLen || len(m) > MaxMotifLen {
		return "", fmt.Errorf("motif length %d outside %d..%d", len(m), MinMotifLen, MaxMotifLen)
	}
	out := make([]byte, 0, len(m))
	for i := 0; i < len(m); i++ {
		switch m[i] {
		case 'A', 'C', 'G', 'T', 'a', 'c', 'g', 't':
			out = append(out, byte(upperByte(m[i])))
		default:
			return "", fmt.Errorf("motif contains %q: the supported alphabet is A, C, G, T only", string(m[i]))
		}
	}
	return string(out), nil
}

func upperByte(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}
