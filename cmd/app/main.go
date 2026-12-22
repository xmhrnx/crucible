//go:build !android && !ios

// Command app is the desktop app for running AI models locally. The same binary is the UI (no
// arguments), the engine worker (--worker) and a command-line tool (run,
// validate, bench).
package main

import (
	"crucible/internal/selfupdate"
	"fmt"
	"os"

	_ "crucible/internal/engine/sdcpp" // stable-diffusion.cpp
	"crucible/internal/ui"
)

func main() {
	if len(os.Args) > 1 {
		if code, handled := cli(os.Args[1:]); handled {
			os.Exit(code)
		}
	}
	servePprof()
	selfupdate.Updates.SetEnabled(true)
	defer selfupdate.Updates.Stop()
	if err := ui.Launch(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
