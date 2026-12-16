// Package recent keeps the «Файл → Недавние файлы» list: at most
// MaxEntries successfully opened local file paths, newest first,
// deduplicated by their normalized absolute path. The list persists
// between runs through an injected Store, so tests run against a fake and
// never touch the real application preferences.
//
// Only explicit local paths belong here: callers derive the path from a
// local file URI (see internal/ui) and Normalize never accepts anything
// else. The list is used from the UI thread only.
package recent

import (
	"encoding/json"
	"path/filepath"
)

// MaxEntries caps the recent list: the oldest entry beyond the cap is
// dropped on every add.
const MaxEntries = 8

// Store persists the recent list between runs. Load returns the stored
// paths (possibly empty or malformed); Save replaces the whole list.
type Store interface {
	Load() []string
	Save(paths []string)
}

// KeyValue is the minimal string map the default store needs; fyne's
// Preferences satisfies it through the small adapter in the app entry
// point.
type KeyValue interface {
	Get(key, fallback string) string
	Set(key, value string)
}

// jsonStore keeps the list as a JSON array under a single KeyValue key,
// so paths with separators or quotes round-trip exactly.
type jsonStore struct {
	kv  KeyValue
	key string
}

// NewStore returns a Store persisting through kv under key.
func NewStore(kv KeyValue, key string) Store {
	return &jsonStore{kv: kv, key: key}
}

// Load decodes the stored list. Absent or malformed data yields an empty
// list: a corrupted preference must never crash the start-up.
func (s *jsonStore) Load() []string {
	var paths []string
	if err := json.Unmarshal([]byte(s.kv.Get(s.key, "")), &paths); err != nil {
		return nil
	}
	return paths
}

// Save replaces the stored list. The marshal of []string cannot fail for
// plain strings; on the impossible error the stored value stays as it was.
func (s *jsonStore) Save(paths []string) {
	data, err := json.Marshal(paths)
	if err != nil {
		return
	}
	s.kv.Set(s.key, string(data))
}

// List is the in-memory recent list: newest first, at most MaxEntries
// entries, deduplicated by normalized absolute path.
type List struct {
	store Store
	paths []string
}

// NewList loads the stored list and sanitizes it like any add: entries
// are normalized, invalid ones dropped, duplicates removed and the cap
// enforced.
func NewList(store Store) *List {
	return &List{store: store, paths: sanitize(store.Load())}
}

// Entries returns the current paths, newest first; the result is a copy
// the caller may mutate.
func (l *List) Entries() []string {
	out := make([]string, len(l.paths))
	copy(out, l.paths)
	return out
}

// Add records a successfully opened file: the path is normalized to the
// absolute clean form (no symlink resolution), deduplicated, moved to the
// front and capped at MaxEntries, and the change is persisted. It reports
// whether the list changed. Paths that cannot be normalized are ignored —
// callers only pass a path after a successful open, where normalizing a
// relative -file argument against the working directory is safe.
func (l *List) Add(path string) bool {
	norm, ok := Normalize(path)
	if !ok {
		return false
	}
	for i, p := range l.paths {
		if p != norm {
			continue
		}
		if i == 0 {
			return false // already the newest entry: nothing changes
		}
		l.paths = append(l.paths[:i], l.paths[i+1:]...)
		break
	}
	l.paths = append([]string{norm}, l.paths...)
	if len(l.paths) > MaxEntries {
		l.paths = l.paths[:MaxEntries]
	}
	l.store.Save(l.paths)
	return true
}

// Clear empties the list and persists the empty state.
func (l *List) Clear() {
	l.paths = nil
	l.store.Save(nil)
}

// Normalize converts path into the platform-local absolute clean form
// used as the list identity: a relative path becomes absolute against the
// current working directory, and the result is cleaned without resolving
// symlinks (a symlinked copy of a file is a distinct entry on purpose —
// the viewer never claims to canonicalize paths). It reports ok=false
// for paths that cannot be normalized.
func Normalize(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", false
		}
		path = abs
	}
	return filepath.Clean(path), true
}

// sanitize normalizes, deduplicates and caps a loaded list, dropping
// entries that cannot be normalized.
func sanitize(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		norm, ok := Normalize(p)
		if !ok || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
		if len(out) == MaxEntries {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
