//go:build windows

package store

import "os/exec"

// Reveal shows a file in Explorer.
func Reveal(path string) error { return exec.Command("explorer", "/select,", path).Start() }

// OpenFolder opens a folder in Explorer.
func OpenFolder(dir string) error { return exec.Command("explorer", dir).Start() }
