package store

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/manifest"
)

// NeedsTorch reports an entry with a file only the PyTorch backend loads.
func NeedsTorch(e *library.Entry) bool {
	for _, is := range e.Issues {
		if is.Fix == manifest.FixUseTorch {
			return true
		}
	}
	return false
}

// SwitchToTorch sets an entry's manifest to the PyTorch backend and saves
// it; the engine is installed the first time it runs.
func (s *Store) SwitchToTorch(e *library.Entry) {
	if e == nil || e.Doc.Manifest == nil {
		return
	}
	m := manifest.Clone(e.Doc.Manifest)
	m.Backend = "torch"
	if _, err := manifest.Save(e.Doc.Path, m); err != nil {
		s.Error(err)
		return
	}
	s.RefreshEntry(e.Doc.Path)
	s.Toast(giode.ToastSuccess, "%s now runs on the PyTorch backend", m.Name)
}
