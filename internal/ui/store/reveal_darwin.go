//go:build darwin && !ios

package store

import "os/exec"

// Reveal shows a file in Finder.
func Reveal(path string) error { return exec.Command("open", "-R", path).Start() }

// OpenFolder opens a folder in Finder.
func OpenFolder(dir string) error { return exec.Command("open", dir).Start() }
