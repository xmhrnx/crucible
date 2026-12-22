//go:build !ios

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"crucible/internal/appinfo"
	"crucible/internal/engine/sdcpp"
	"crucible/internal/worker"
)

// Replace the --worker process so the UI, CLI and installation probe keep
// the same pipes, PID and cancellation behavior. Resolve the engine here
// while the executable still lives in the app bundle.
func signedWorker(image []byte) func([]string) int {
	return func(args []string) int {
		if err := execWorker(image, args); err != nil {
			fmt.Fprintln(os.Stderr, "error starting native worker:", err)
		}
		return 1
	}
}

func execWorker(image []byte, args []string) error {
	dir, err := sdcpp.LibraryDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	path, err := worker.CacheExecutable(filepath.Join(cache, appinfo.Name, "workers"), image)
	if err != nil {
		return err
	}
	if err := os.Setenv("CRUCIBLE_SDCPP_DIR", dir); err != nil {
		return err
	}
	return unix.Exec(path, append([]string{path}, args...), os.Environ())
}
