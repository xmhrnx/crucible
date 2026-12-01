//go:build !windows

package procattr

import "os/exec"

// Hide does nothing outside Windows.
func Hide(*exec.Cmd) {}
