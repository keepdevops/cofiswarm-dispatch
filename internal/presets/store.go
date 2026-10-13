// Package presets stores coordinator presets (a mode plus its agent selection) for the UI:
// list, save, delete and export. Go port of the archived C++ proxy's preset routes.
//
// Each preset is one file, <dir>/<name>.json, so presets survive restarts and can be shared
// or versioned individually. dispatch passes <state>/presets, i.e. under XDG_DATA_HOME.
package presets

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Bundle is one preset: a JSON object with at least a "mode".
type Bundle = map[string]any

// Store is safe for concurrent use. The directory is the source of truth; Open loads it.
type Store struct {
	mu    sync.Mutex
	dir   string
	items map[string]Bundle
}

// Open creates dir if needed and loads every <name>.json in it. A file that is not a valid
// preset is logged and skipped rather than failing startup.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("presets: create %s: %w", dir, err)
	}
	s := &Store{dir: dir, items: map[string]Bundle{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("presets: read %s: %w", dir, err)
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			log.Printf("presets: skip %s: %v", e.Name(), err)
			continue
		}
		var b Bundle
		if err := json.Unmarshal(raw, &b); err != nil {
			log.Printf("presets: skip %s: invalid JSON: %v", e.Name(), err)
			continue
		}
		bundle, err := Normalize(b)
		if err != nil || ValidName(name) != nil {
			log.Printf("presets: skip %s: not a valid preset: %v", e.Name(), err)
			continue
		}
		s.items[name] = bundle
	}
	log.Printf("presets: loaded %d from %s", len(s.items), dir)
	return s, nil
}

// List returns a copy of all presets keyed by name.
func (s *Store) List() map[string]Bundle {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Bundle, len(s.items))
	for k, v := range s.items {
		out[k] = v
	}
	return out
}

// Get returns one preset.
func (s *Store) Get(name string) (Bundle, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.items[name]
	return b, ok
}

// Put writes <name>.json atomically (temp file + rename), then updates the in-memory set.
func (s *Store) Put(name string, b Bundle) error {
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("presets: encode %q: %w", name, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, name+".json")
	tmp, err := os.CreateTemp(s.dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("presets: write %s: %w", path, err)
	}
	_, werr := tmp.Write(append(raw, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("presets: write %s: %v %v", path, werr, cerr)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("presets: rename into %s: %w", path, err)
	}
	s.items[name] = b
	return nil
}

// Delete removes a preset; removed reports whether it existed.
func (s *Store) Delete(name string) (removed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[name]; !ok {
		return false, nil
	}
	path := filepath.Join(s.dir, name+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("presets: remove %s: %w", path, err)
	}
	delete(s.items, name)
	return true, nil
}
