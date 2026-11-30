//go:build windows

package store

import "os/exec"

// Reveal shows a file in Explorer.
func Reveal(path string) error { return exec.Command("explorer", "/select,", path).Start() }
