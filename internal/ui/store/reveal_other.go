//go:build !windows && !(darwin && !ios)

package store

import (
	"os/exec"
	"path/filepath"
)

// Reveal opens the folder holding a file in the file manager.
func Reveal(path string) error { return OpenFolder(filepath.Dir(path)) }

// OpenFolder opens a folder in the file manager. The file manager outlives
// the call, so there's no context to cancel it with.
func OpenFolder(dir string) error {
	return exec.Command("xdg-open", dir).Start() //nolint:noctx // detached process
}
