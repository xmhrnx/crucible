package mobile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
)

func (m *models) pick(arch string) {
	s := m.s
	s.PickFiles(store.ModelTypes, false, func(paths []string) {
		if len(paths) == 0 {
			return
		}
		path, err := importCheckpoint(paths[0], arch, s.ManifestDir(), s.Settings.ModelsFolder)
		if err != nil {
			s.Error(err)
			return
		}
		s.RefreshEntry(path)
		s.Select(path)
		s.Go(store.ScreenRun)
	})
}

// source is the private copy made by PickFiles. Keep the weights and
// manifest together across app container moves by recording a relative path.
func importCheckpoint(source, arch, dir, models string) (string, error) {
	m := manifest.Template(arch)
	if m == nil || m.Components.Model == nil {
		return "", fmt.Errorf("unsupported checkpoint architecture %q", arch)
	}
	m.Name = strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	path := library.NewPath(dir, arch+"-local")
	m.ID = strings.TrimSuffix(filepath.Base(path), ".json")
	// Most checkpoints include the full VAE, which takes a phone longer than
	// sampling does.
	decoder, err := tinyDecoder(arch)
	if err != nil {
		return "", err
	}
	m.Components.PreviewDecoder = decoder
	if err := os.MkdirAll(models, 0700); err != nil {
		return "", err
	}
	dst, err := os.MkdirTemp(models, arch+"-")
	if err != nil {
		return "", err
	}
	file := filepath.Join(dst, filepath.Base(source))
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return "", err
	}
	m.Components.Model.Path = manifest.File(rel)
	if err := os.Rename(source, file); err != nil {
		return "", err
	}
	if _, err := manifest.Save(path, m); err != nil {
		os.Remove(file)
		return "", err
	}
	return path, nil
}
