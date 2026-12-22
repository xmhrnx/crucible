//go:build ignore

// Built with worker.go and stdio_unix.go by scripts/build-macos.sh.
// This executable only speaks the worker protocol. It has no UI or updater.
package main

import "os"

func main() {
	os.Exit(runWorker(os.Args[1:]))
}
