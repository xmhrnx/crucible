package main

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"crucible/examples"
	"crucible/internal/manifest"
)

// Local templates use relative paths. Keep them separate from GPU presets,
// which promise verified download links and a fit estimate for every tier.
func writeLocalTemplates(out string) error {
	if err := writeTemplates(examples.Templates, filepath.Join(out, "local")); err != nil {
		return err
	}
	mobile, err := fs.Sub(examples.Mobile, "mobile")
	if err != nil {
		return err
	}
	return writeTemplates(mobile, filepath.Join(out, "mobile"))
}

func writeTemplates(src fs.FS, dir string) error {
	files, err := fs.ReadDir(src, ".")
	if err != nil {
		return err
	}
	for _, file := range files {
		raw, err := fs.ReadFile(src, file.Name())
		if err != nil {
			return err
		}
		m, err := manifest.Parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		dest := filepath.Join(dir, file.Name())
		doc := &manifest.Doc{Path: dest, Raw: raw, Manifest: m}
		if issues := manifest.Validate(doc, false); issues.HasErrors() {
			return fmt.Errorf("%s: %v", file.Name(), issues)
		}
		if err := writeFile(dest, raw); err != nil {
			return err
		}
	}
	return nil
}
