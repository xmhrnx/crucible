package procattr

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// Hide keeps cmd's console window from appearing.
func Hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
