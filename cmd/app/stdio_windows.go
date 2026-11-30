//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// hardExit ends the process at once; TerminateProcess skips DLL exit code.
func hardExit() { _ = windows.TerminateProcess(windows.CurrentProcess(), 1) }

// protocolStdout keeps the real stdout for the worker protocol and points
// the process's standard output at stderr, so anything the C library
// prints lands in the log instead of corrupting the JSON stream.
func protocolStdout() (*os.File, error) {
	out := os.Stdout
	if err := windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(os.Stderr.Fd())); err != nil {
		return nil, err
	}
	os.Stdout = os.Stderr
	return out, nil
}
