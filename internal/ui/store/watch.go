package store

import (
	"bytes"
	"os"
	"time"

	"crucible/internal/library"
)

// watchInterval is how often manifests and their model files are looked at.
const watchInterval = 2 * time.Second

// WatchFiles re-checks a library entry when its manifest changes on disk
// or one of its model files appears, disappears or changes, so files put
// in place (or a manifest edited elsewhere) count without a rescan. It
// only stats files; an entry is reloaded when something changed.
func (s *Store) WatchFiles() {
	go func() {
		prints := map[string]string{}
		for range time.Tick(watchInterval) {
			entries := make(chan []*library.Entry, 1)
			s.App.Post(func() {
				if s.scanning {
					entries <- nil
					return
				}
				entries <- append([]*library.Entry(nil), s.Entries...)
			})
			seen := map[string]bool{}
			for _, e := range <-entries {
				path := e.Doc.Path
				seen[path] = true
				fp := library.Fingerprint(e)
				prev, known := prints[path]
				prints[path] = fp
				if known && prev != fp {
					s.App.Post(func() { s.RefreshEntry(path) })
				}
			}
			for p := range prints {
				if !seen[p] {
					delete(prints, p)
				}
			}
		}
	}()
}

// FreshEntry returns an entry as its manifest is on disk now: when the
// file changed since it was loaded, it is reloaded (and re-checked) on the
// spot, so a job never runs an outdated copy.
func (s *Store) FreshEntry(path string) *library.Entry {
	e := s.Entry(path)
	if e == nil {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Equal(raw, e.Doc.Raw) {
		return e
	}
	if fresh := library.LoadEntry(path, true); fresh != nil {
		s.replaceEntry(fresh)
		return fresh
	}
	return e
}
