package store

import (
	"fmt"
	"path/filepath"

	"github.com/xmhrnx/giode/v2"
)

// ImportManifests copies manifest files into the manifest folder, or
// converts ComfyUI workflows, and selects the last one.
func (s *Store) ImportManifests(paths []string) {
	last := ""
	for _, p := range paths {
		dest, err := s.importFile(p)
		if err != nil {
			s.Error(fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		s.RefreshEntry(dest)
		last = dest
	}
	if last == "" {
		return
	}
	s.Select(last)
	if s.ImportReport != nil {
		return
	}
	if len(paths) == 1 {
		s.Toast(giode.ToastSuccess, "Imported %s", filepath.Base(paths[0]))
	} else {
		s.Toast(giode.ToastSuccess, "Imported %d manifests", len(paths))
	}
}

// PickManifests asks for manifest files and imports them.
func (s *Store) PickManifests() {
	s.PickFiles([]string{"json", "png"}, true, s.ImportManifests)
}
