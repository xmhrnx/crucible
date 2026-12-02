// Package pyworker embeds the Python worker packages (crucible_torch for
// the PyTorch backend, crucible_mlx for the MLX one) so the app can put them
// into the environments it installs, matching the app's own version.
package pyworker

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed crucible_torch/*.py crucible_mlx/*.py
var files embed.FS

// Sync writes the crucible_torch package into dir, rewriting only files
// that differ.
func Sync(dir string) error { return syncPackage(dir, "crucible_torch") }

// SyncMLX writes the crucible_mlx package into dir.
func SyncMLX(dir string) error { return syncPackage(dir, "crucible_mlx") }

func syncPackage(dir, pkg string) error {
	return fs.WalkDir(files, pkg, func(path string, d fs.DirEntry, err error) error {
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
