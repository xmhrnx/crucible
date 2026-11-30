//go:build darwin && !ios

package store

import "os/exec"

// Reveal shows a file in Finder.
func Reveal(path string) error { return exec.Command("open", "-R", path).Start() }
