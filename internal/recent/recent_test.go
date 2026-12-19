package recent

// recent_test.go pins the recent-list contract: newest-first order, the
// MaxEntries cap, deduplication by normalized absolute path, relative
// paths normalized at add time, Clear, and restore/sanitize from the
// store. The store is always a fake — the tests never touch real
// application preferences.

import (
	"path/filepath"
	"reflect"
	"testing"
)

// memStore is the injected fake Store: it keeps the last saved list and
// counts the saves.
type memStore struct {
	paths []string
	saves int
}

func (s *memStore) Load() []string {
	out := make([]string, len(s.paths))
	copy(out, s.paths)
	return out
}

func (s *memStore) Save(paths []string) {
	s.saves++
	s.paths = nil
	s.paths = append(s.paths, paths...)
}

// path returns a distinct fake file path inside dir. The paths are built
// with filepath.Join so they are native absolute paths (drive-lettered on
// Windows), which Normalize keeps byte-for-byte: the expectations below
// hold unchanged on every platform.
func path(dir string, i int) string {
	return filepath.Join(dir, "f"+string(rune('a'+i))+".gb")
}

// TestAddOrderCapAndDedup checks the core list rules: newest first, the
// cap of MaxEntries, deduplication that moves an entry to the front, and
// persistence of every change.
func TestAddOrderCapAndDedup(t *testing.T) {
	dir := t.TempDir()
	store := &memStore{}
	l := NewList(store)

	// Cap: ten distinct adds keep only the eight newest, newest first.
	for i := 0; i < 10; i++ {
		if !l.Add(path(dir, i)) {
			t.Fatalf("add %d must change the list", i)
		}
	}
	got := l.Entries()
	if len(got) != MaxEntries {
		t.Fatalf("entries = %d, want the cap of %d", len(got), MaxEntries)
	}
	want := []string{path(dir, 9), path(dir, 8), path(dir, 7), path(dir, 6), path(dir, 5), path(dir, 4), path(dir, 3), path(dir, 2)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v, want %v (newest first, oldest dropped)", got, want)
	}
	if !reflect.DeepEqual(store.paths, want) {
		t.Fatalf("stored = %v, want the capped list", store.paths)
	}

	// Dedup: re-adding an older entry moves it to the front without
	// growing the list.
	if !l.Add(path(dir, 2)) {
		t.Fatal("re-adding an older entry must change the order")
	}
	got = l.Entries()
	want = []string{path(dir, 2), path(dir, 9), path(dir, 8), path(dir, 7), path(dir, 6), path(dir, 5), path(dir, 4), path(dir, 3)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries after re-add = %v, want %v", got, want)
	}
	for _, p := range got[1:] {
		if p == path(dir, 2) {
			t.Fatal("path(2) must appear exactly once")
		}
	}

	// Adding the current newest again is a no-op: no save, no change.
	saves := store.saves
	if l.Add(path(dir, 2)) {
		t.Fatal("re-adding the newest entry must report no change")
	}
	if store.saves != saves {
		t.Fatal("a no-op add must not persist")
	}
}

// TestAddNormalizesRelativePath checks that a relative path becomes the
// absolute clean path against the working directory — the normalization a
// successful open applies — and that an unnormalizable empty path is
// ignored.
func TestAddNormalizesRelativePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	store := &memStore{}
	l := NewList(store)

	if !l.Add("sub/../plasmid.gb") {
		t.Fatal("a relative path must be accepted after normalization")
	}
	want := filepath.Join(dir, "plasmid.gb")
	if got := l.Entries(); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("entries = %v, want the absolute normalized %q", got, want)
	}
	// The same file via its absolute path is the same entry: it must not
	// duplicate (and being already the newest, it stays a no-op).
	if l.Add(want) {
		t.Fatal("the same file via its absolute path must not duplicate")
	}

	if l.Add("") {
		t.Fatal("an empty path must be ignored")
	}
	if got := l.Entries(); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("an ignored add must not change the list: %v", got)
	}
}

// TestClear checks that Clear empties the list, persists the empty state
// and keeps the list usable afterwards.
func TestClear(t *testing.T) {
	dir := t.TempDir()
	store := &memStore{}
	l := NewList(store)
	l.Add(path(dir, 0))
	l.Add(path(dir, 1))

	l.Clear()
	if got := l.Entries(); len(got) != 0 {
		t.Fatalf("entries after clear = %v, want empty", got)
	}
	if len(store.paths) != 0 {
		t.Fatalf("stored after clear = %v, want empty", store.paths)
	}
	if !l.Add(path(dir, 0)) {
		t.Fatal("the list must stay usable after clear")
	}
}

// TestNewListRestoresAndSanitizes checks the restore path: a stored list
// is normalized, deduplicated and capped like any add, invalid entries
// are dropped, and a malformed store starts empty.
func TestNewListRestoresAndSanitizes(t *testing.T) {
	dir := t.TempDir()
	// Stored lists are newest first, like every Add persists.
	stored := make([]string, 0, 12)
	for i := 9; i >= 0; i-- {
		stored = append(stored, path(dir, i))
	}
	stored = append(stored, path(dir, 9), "") // duplicate and invalid entry
	store := &memStore{paths: stored}

	l := NewList(store)
	got := l.Entries()
	if len(got) != MaxEntries {
		t.Fatalf("restored entries = %d, want the cap of %d", len(got), MaxEntries)
	}
	want := []string{path(dir, 9), path(dir, 8), path(dir, 7), path(dir, 6), path(dir, 5), path(dir, 4), path(dir, 3), path(dir, 2)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored = %v, want %v", got, want)
	}

	ok := filepath.Join(dir, "ok.gb")
	broken := NewList(&memStore{paths: []string{ok, ""}})
	if got := broken.Entries(); !reflect.DeepEqual(got, []string{ok}) {
		t.Fatalf("invalid entries must be dropped: %v", got)
	}
}

// memKV is the fake KeyValue backing the default store.
type memKV struct{ values map[string]string }

func (m memKV) Get(key, fallback string) string {
	if v, ok := m.values[key]; ok {
		return v
	}
	return fallback
}
func (m memKV) Set(key, value string) { m.values[key] = value }

// TestStoreRoundTrip checks the JSON persistence of the default store:
// paths with separators, quotes and non-ASCII characters round-trip
// exactly, and malformed or absent data starts empty.
func TestStoreRoundTrip(t *testing.T) {
	kv := memKV{values: map[string]string{}}
	store := NewStore(kv, "recentFiles")

	paths := []string{
		"/home/юзер/мои файлы/плазмида #1.gb",
		"/tmp/quote\"and\\slash.gb",
		"/tmp/line\nbreak.fasta",
	}
	store.Save(paths)
	got := store.Load()
	if !reflect.DeepEqual(got, paths) {
		t.Fatalf("round trip = %q, want %q", got, paths)
	}

	store.Save(nil)
	if got := store.Load(); len(got) != 0 {
		t.Fatalf("after saving nil the list must load empty, got %v", got)
	}

	broken := NewStore(memKV{values: map[string]string{"recentFiles": "{не json"}}, "recentFiles")
	if got := broken.Load(); len(got) != 0 {
		t.Fatalf("malformed stored data must load empty, got %v", got)
	}
}
