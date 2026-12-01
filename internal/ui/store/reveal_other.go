//go:build !windows && !(darwin && !ios)

package store

import (
	"os/exec"
	"path/filepath"
)

// Reveal opens the folder holding a file in the file manager.
func Reveal(path string) error { return exec.Command("xdg-open", filepath.Dir(path)).Start() }

// OpenFolder opens a folder in the file manager.
func OpenFolder(dir string) error { return exec.Command("xdg-open", dir).Start() }
