// Package pyworker embeds the PyTorch worker's Python package so the app
// can put it into the PyTorch environment it installs, matching the app's
// own version.
package pyworker

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed crucible_torch/*.py
var files embed.FS

// Sync writes the crucible_torch package into dir, rewriting only files
// that differ.
func Sync(dir string) error {
	return fs.WalkDir(files, "crucible_torch", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		dest := filepath.Join(dir, filepath.FromSlash(path))
		if have, err := os.ReadFile(dest); err == nil && bytes.Equal(have, want) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dest, want, 0o644)
	})
}
