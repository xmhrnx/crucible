package jobs

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// HistoryEntry is one output in the history grid.
type HistoryEntry struct {
	Path   string `json:"path"`
	Record Record `json:"record"`
}

// History is the list of outputs, newest last, stored as JSON lines.
type History struct {
	mu       sync.Mutex
	path     string
	revision uint64
	Entries  []HistoryEntry
}

// OpenHistory reads the history file in dir, dropping outputs whose file
// is gone.
func OpenHistory(dir string) (*History, error) {
	return openHistory(dir, false)
}

// OpenMobileHistory restores paths relative to the current app container.
// iOS can change its absolute path when the app is updated.
func OpenMobileHistory(dir string) (*History, error) {
	return openHistory(dir, true)
}

func (e *HistoryEntry) relocate(dir string) {
	// Remote models have a stable URI instead of a file in manifests.
	if strings.HasPrefix(e.Record.ManifestPath, "remote://") {
		const marker = "/outputs/"
		path := filepath.ToSlash(e.Path)
		if i := strings.LastIndex(path, marker); i >= 0 {
			if rel := filepath.FromSlash(path[i+len(marker):]); filepath.IsLocal(rel) {
				e.Path = filepath.Join(dir, "outputs", rel)
			}
		}
		return
	}
	manifests := filepath.Dir(e.Record.ManifestPath)
	if filepath.Base(manifests) != "manifests" {
		return
	}
	outputs := filepath.Join(filepath.Dir(manifests), "outputs")
	rel, err := filepath.Rel(outputs, e.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return
	}
	e.Record.ManifestPath = filepath.Join(dir, "manifests", filepath.Base(e.Record.ManifestPath))
	e.Path = filepath.Join(dir, "outputs", rel)
}

func openHistory(dir string, mobile bool) (*History, error) {
	h := &History{path: filepath.Join(dir, "history.jsonl")}
	f, err := os.Open(h.path)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		var e HistoryEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if mobile {
			e.relocate(dir)
		}
		if _, err := os.Stat(e.Path); err == nil {
			h.Entries = append(h.Entries, e)
		}
	}
	return h, sc.Err()
}

// Revision changes whenever Entries is modified after opening. Like Entries,
// read it on the runner's goroutine.
func (h *History) Revision() uint64 { return h.revision }

// Add appends an entry and writes it to disk.
func (h *History) Add(e HistoryEntry) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Entries = append(h.Entries, e)
	h.revision++
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(e); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Remove deletes an entry from the list and rewrites the file.
func (h *History) Remove(path string) error {
	return h.RemoveMany(map[string]bool{path: true})
}

// RemoveMany rewrites history once, regardless of the number of selected files.
func (h *History) RemoveMany(paths map[string]bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	kept := 0
	for i := range h.Entries {
		if paths[h.Entries[i].Path] {
			continue
		}
		if i != kept {
			h.Entries[kept] = h.Entries[i]
		}
		kept++
	}
	if kept == len(h.Entries) {
		return nil
	}
	clear(h.Entries[kept:])
	h.Entries = h.Entries[:kept]
	h.revision++
	return h.rewrite()
}

// rewrite replaces the file with the current entries through a temporary
// file, so a crash mid-write can't lose the whole history.
func (h *History) rewrite() error {
	f, err := os.CreateTemp(filepath.Dir(h.path), ".history-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	enc := json.NewEncoder(f)
	for i := range h.Entries {
		if err := enc.Encode(&h.Entries[i]); err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, h.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
