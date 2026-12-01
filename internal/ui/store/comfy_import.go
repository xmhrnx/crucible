package store

import (
	"fmt"
	"path/filepath"
	"strings"

	"crucible/internal/comfy"
	"crucible/internal/library"
	"crucible/internal/manifest"
)

// ImportReport is what an imported ComfyUI workflow couldn't carry over,
// shown once after the import.
type ImportReport struct {
	Name    string
	Notes   []string
	Missing []string
}

// ImportWorkflow turns a ComfyUI workflow (JSON or a PNG ComfyUI saved)
// into a manifest in the manifest folder and selects it.
func (s *Store) ImportWorkflow(path string) (string, error) {
	g, err := comfy.Load(path)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var dirs []string
	if s.Settings.ModelsFolder != "" {
		dirs = append(dirs, s.Settings.ModelsFolder)
	}
	r, err := comfy.Convert(g, comfy.Options{Name: name, ModelsDirs: dirs})
	if err != nil {
		return "", err
	}
	dest := library.NewPath(s.ManifestDir(), r.Manifest.ID)
	if _, err := manifest.Save(dest, r.Manifest); err != nil {
		return "", err
	}
	s.RefreshEntry(dest)
	s.Select(dest)
	if len(r.Notes) > 0 || len(r.Missing) > 0 {
		s.ImportReport = &ImportReport{Name: r.Manifest.Name, Notes: r.Notes, Missing: r.Missing}
	}
	return dest, nil
}

// importFile imports a manifest or a ComfyUI workflow.
func (s *Store) importFile(p string) (string, error) {
	if comfy.IsWorkflow(p) {
		dest, err := s.ImportWorkflow(p)
		if err != nil {
			return "", fmt.Errorf("ComfyUI workflow: %w", err)
		}
		return dest, nil
	}
	return library.Import(p, s.ManifestDir())
}
