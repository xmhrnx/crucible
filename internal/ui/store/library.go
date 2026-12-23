package store

import (
	"slices"

	"crucible/internal/library"
	"crucible/internal/settings"
)

// Entry finds a library entry by path.
func (s *Store) Entry(path string) *library.Entry {
	if m := s.RemoteModel(path); m != nil {
		return m.Entry
	}
	for _, e := range s.Entries {
		if e.Doc.Path == path {
			return e
		}
	}
	return nil
}

// ActiveEntry is the selected manifest's entry.
func (s *Store) ActiveEntry() *library.Entry { return s.Entry(s.Active) }

// ReloadLibrary rescans the manifest folders, then checks files in the
// background.
func (s *Store) ReloadLibrary() {
	if s.scanning {
		return
	}
	s.scanning = true
	s.watchList.Store(nil)
	folders := append([]string{}, s.Settings.ManifestFolders...)
	go func() {
		entries := library.Scan(folders)
		s.App.Post(func() {
			// The scanner continues iterating over entries while the UI
			// replaces or removes elements from its copy.
			s.Entries = slices.Clone(entries)
			if s.ActiveEntry() == nil && len(entries) > 0 {
				s.Active = entries[0].Doc.Path
			}
		})
		for _, e := range entries {
			checked := library.LoadEntry(e.Doc.Path, true)
			if checked == nil {
				continue
			}
			s.App.Post(func() {
				if s.Entry(e.Doc.Path) == e {
					s.replaceEntry(checked)
				}
			})
		}
		s.App.Post(func() {
			s.scanning = false
			s.publishEntries()
		})
	}()
}

// Scanning reports whether a library scan runs.
func (s *Store) Scanning() bool { return s.scanning }

// ManifestSaved publishes the new form immediately. File and model header
// checks can take longer and stay off the UI goroutine.
func (s *Store) ManifestSaved(path string) {
	if e := library.LoadEntry(path, false); e != nil {
		s.replaceEntry(e)
	}
	if s.App != nil {
		s.RefreshEntry(path)
	}
}

// RefreshEntry re-reads and re-checks one manifest file.
func (s *Store) RefreshEntry(path string) {
	previous := s.Entry(path)
	go func() {
		e := library.LoadEntry(path, true)
		s.App.Post(func() {
			if current := s.Entry(path); current != previous && (current == nil || previous == nil || string(current.Doc.Raw) != string(previous.Doc.Raw)) {
				return
			}
			if e == nil {
				s.removeEntry(path)
				return
			}
			s.replaceEntry(e)
		})
	}()
}

func (s *Store) replaceEntry(e *library.Entry) {
	defer s.publishEntries()
	for i, old := range s.Entries {
		if old.Doc.Path == e.Doc.Path {
			s.Entries[i] = e
			return
		}
	}
	s.Entries = append(s.Entries, e)
}

// publishEntries gives the file watcher a copy of the library, so it
// needn't wake the UI to read it. Nothing is published while a scan runs.
func (s *Store) publishEntries() {
	if s.scanning {
		return
	}
	list := append([]*library.Entry(nil), s.Entries...)
	s.watchList.Store(&list)
	s.NotifyWeb()
}

func (s *Store) removeEntry(path string) {
	defer s.publishEntries()
	for i, e := range s.Entries {
		if e.Doc.Path == path {
			s.Entries = slices.Delete(s.Entries, i, i+1)
			break
		}
	}
	if s.Active == path {
		s.Active = ""
	}
}

// ManifestDir is the folder new manifests are written to.
func (s *Store) ManifestDir() string {
	if len(s.Settings.ManifestFolders) > 0 {
		return s.Settings.ManifestFolders[0]
	}
	return settings.DefaultManifestDir()
}
