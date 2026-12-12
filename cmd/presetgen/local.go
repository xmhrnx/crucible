package main

import (
	"fmt"
	"path/filepath"

	"crucible/examples"
	"crucible/internal/manifest"
)

// Local templates use relative paths. Keep them separate from GPU presets,
// which promise verified download links and a fit estimate for every tier.
func writeLocalTemplates(out string) error {
	files, err := examples.Templates.ReadDir(".")
	if err != nil {
		return err
	}
	for _, file := range files {
		raw, err := examples.Templates.ReadFile(file.Name())
		if err != nil {
			return err
		}
		m, err := manifest.Parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		dest := filepath.Join(out, "local", file.Name())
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
