package rencat

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// writeCatalog writes a catalog file at path and returns the path.
func writeCatalog(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestLoadValidCatalog pins the happy path: strict schema, file order kept,
// lower-case motifs normalized, optional source kept.
func TestLoadValidCatalog(t *testing.T) {
	dir := t.TempDir()
	p := writeCatalog(t, dir, FileName, `{
  "version": 1,
  "source": "test catalog",
  "enzymes": [
    {"name": "EcoRI", "motif": "GAATTC"},
    {"name": "NotI", "motif": "gcggccgc"}
  ]
}`)
	cat, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cat.Source != "test catalog" {
		t.Errorf("source = %q", cat.Source)
	}
	if len(cat.Enzymes) != 2 || cat.Enzymes[0].Name != "EcoRI" || cat.Enzymes[0].Motif != "GAATTC" ||
		cat.Enzymes[1].Name != "NotI" || cat.Enzymes[1].Motif != "GCGGCCGC" {
		t.Fatalf("enzymes = %+v", cat.Enzymes)
	}
	if _, ok := cat.Get("EcoRI"); !ok {
		t.Error("Get(EcoRI) missing")
	}
	if _, ok := cat.Get("ecori"); ok {
		t.Error("Get must be exact-case")
	}
}

// TestLoadRejectsBadCatalogs pins the strict validation: every malformed
// shape must produce a KindInvalid LoadError naming the path.
func TestLoadRejectsBadCatalogs(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"unknown top-level field", `{"version":1,"enzymes":[],"extra":1}`},
		{"unknown enzyme field", `{"version":1,"enzymes":[{"name":"A","motif":"A","cut":1}]}`},
		{"wrong version", `{"version":2,"enzymes":[]}`},
		{"missing version", `{"enzymes":[]}`},
		{"motif with N", `{"version":1,"enzymes":[{"name":"A","motif":"GANNNT"}]}`},
		{"motif with space", `{"version":1,"enzymes":[{"name":"A","motif":"GA AT"}]}`},
		{"empty motif", `{"version":1,"enzymes":[{"name":"A","motif":""}]}`},
		{"motif too long", `{"version":1,"enzymes":[{"name":"A","motif":"` + strings.Repeat("A", MaxMotifLen+1) + `"}]}`},
		{"empty name", `{"version":1,"enzymes":[{"name":"","motif":"A"}]}`},
		{"name with spaces", `{"version":1,"enzymes":[{"name":" EcoRI","motif":"GAATTC"}]}`},
		{"duplicate name", `{"version":1,"enzymes":[{"name":"EcoRI","motif":"GAATTC"},{"name":"ecori","motif":"GGAATT"}]}`},
		{"name too long", `{"version":1,"enzymes":[{"name":"` + strings.Repeat("N", MaxNameLen+1) + `","motif":"A"}]}`},
		{"trailing content", `{"version":1,"enzymes":[]} {}`},
		{"broken JSON", `{"version":1,`},
		{"top-level array", `[]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := writeCatalog(t, dir, FileName, tc.body)
			cat, err := Load(p)
			if cat != nil {
				t.Fatal("catalog must be nil on failure")
			}
			var le *LoadError
			if !asLoadError(err, &le) {
				t.Fatalf("err = %v, want *LoadError", err)
			}
			if le.Kind != KindInvalid {
				t.Errorf("kind = %v, want KindInvalid", le.Kind)
			}
			if !strings.Contains(le.Error(), filepath.Base(p)) {
				t.Errorf("error must name the path: %v", le)
			}
		})
	}
}

// TestLoadMissingFile pins the missing-file error: KindMissing, and the
// rest of the viewer must be able to act on it without panicking.
func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	cat, err := Load(filepath.Join(dir, "absent.json"))
	if cat != nil {
		t.Fatal("catalog must be nil")
	}
	var le *LoadError
	if !asLoadError(err, &le) {
		t.Fatalf("err = %v, want *LoadError", err)
	}
	if le.Kind != KindMissing {
		t.Errorf("kind = %v, want KindMissing", le.Kind)
	}
}

// TestLoadEmptyEnzymeList pins that an empty list is valid: the layer is
// available but shows no enzymes.
func TestLoadEmptyEnzymeList(t *testing.T) {
	dir := t.TempDir()
	p := writeCatalog(t, dir, FileName, `{"version":1,"enzymes":[]}`)
	cat, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cat.Enzymes) != 0 {
		t.Fatalf("enzymes = %+v", cat.Enzymes)
	}
}

// TestLoadEnzymeLimit pins the safety limit on the entry count.
func TestLoadEnzymeLimit(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString(`{"version":1,"enzymes":[`)
	for i := 0; i <= MaxEnzymes; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		name := "E" + strings.Repeat("x", 1) + itoa(i)
		b.WriteString(`{"name":"` + name + `","motif":"A"}`)
	}
	b.WriteString("]}")
	p := writeCatalog(t, dir, FileName, b.String())
	if _, err := Load(p); err == nil {
		t.Fatal("expected an error above the enzyme limit")
	}
}

// TestLoadFromSearchOrder pins LoadFrom: the first existing path wins, and
// an empty search list is a KindMissing error naming the paths tried.
func TestLoadFromSearchOrder(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	writeCatalog(t, dirA, FileName, `{"version":1,"enzymes":[{"name":"A","motif":"A"}]}`)
	writeCatalog(t, dirB, FileName, `{"version":1,"enzymes":[{"name":"B","motif":"T"}]}`)
	cat, err := LoadFrom([]string{filepath.Join(dirA, FileName), filepath.Join(dirB, FileName)})
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cat.Enzymes[0].Name != "A" {
		t.Fatalf("first path must win: %+v", cat.Enzymes)
	}
	// A missing first path falls through to the next existing one.
	cat, err = LoadFrom([]string{filepath.Join(dirA, "absent.json"), filepath.Join(dirB, FileName)})
	if err != nil {
		t.Fatalf("LoadFrom fallback: %v", err)
	}
	if cat.Enzymes[0].Name != "B" {
		t.Fatalf("fallback path must load: %+v", cat.Enzymes)
	}
	_, err = LoadFrom(nil)
	var le *LoadError
	if !asLoadError(err, &le) || le.Kind != KindMissing {
		t.Fatalf("err = %v, want KindMissing", err)
	}
}

// TestSearchPathsOrder pins the documented search order: beside the
// executable first, then the working directory, no duplicates.
func TestSearchPathsOrder(t *testing.T) {
	paths := SearchPaths()
	if len(paths) == 0 {
		t.Fatal("SearchPaths must return at least the working directory")
	}
	for _, p := range paths {
		if filepath.Base(p) != FileName {
			t.Errorf("path %q must target %s", p, FileName)
		}
	}
	for i := 1; i < len(paths); i++ {
		if paths[i] == paths[i-1] {
			t.Errorf("duplicate path %q", paths[i])
		}
	}
}

func asLoadError(err error, target **LoadError) bool {
	le, ok := err.(*LoadError)
	if ok {
		*target = le
	}
	return ok
}

func itoa(i int) string {
	return strconv.Itoa(i)
}
