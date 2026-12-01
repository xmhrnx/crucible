package store

import (
	"os"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

// OutputFolder is where a manifest's outputs go: its own folder, or the
// default one (m may be nil).
func (s *Store) OutputFolder(m *manifest.Manifest) string {
	return jobs.OutputFolder(s.Settings.OutputFolder, m)
}

// OpenOutputFolder opens a manifest's output folder, creating it when
// nothing was saved yet.
func (s *Store) OpenOutputFolder(m *manifest.Manifest) {
	dir := s.OutputFolder(m)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.Error(err)
		return
	}
	s.Error(OpenFolder(dir))
}
