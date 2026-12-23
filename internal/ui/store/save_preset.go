package store

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

// SavePreset stores the form's current values as a preset of its
// manifest, replacing one of the same name, and saves the manifest file.
func (s *Store) SavePreset(f *Form, name string) {
	e := s.ActiveEntry()
	if f == nil || e == nil || e.Doc.Manifest == nil || e.Doc.Path != f.Path {
		return
	}
	m := manifest.Clone(e.Doc.Manifest)
	replaced := false
	for _, p := range m.Presets {
		replaced = replaced || p.Name == name
	}
	m.Presets = jobs.WithPreset(m.Presets, manifest.Preset{Name: name, Values: jobs.PresetValues(f.Manifest, f.Values)})
	if _, err := manifest.Save(e.Doc.Path, m); err != nil {
		s.Error(err)
		return
	}
	s.RefreshEntry(e.Doc.Path)
	if replaced {
		s.Toast(giode.ToastSuccess, "Preset “%s” updated", name)
	} else {
		s.Toast(giode.ToastSuccess, "Saved preset “%s”", name)
	}
}
