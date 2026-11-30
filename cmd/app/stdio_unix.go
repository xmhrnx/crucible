//go:build !windows

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// hardExit ends the process at once, without exit handlers.
func hardExit() { _ = unix.Kill(os.Getpid(), unix.SIGKILL) }

// protocolStdout keeps the real stdout for the worker protocol and points
// file descriptor 1 at stderr, so anything the C library prints lands in
// the log instead of corrupting the JSON stream.
func protocolStdout() (*os.File, error) {
	fd, err := unix.Dup(1)
	if err != nil {
		return nil, err
	}
	if err := unix.Dup2(2, 1); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "protocol"), nil
}
