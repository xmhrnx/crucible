package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"crucible/internal/engine"
	"crucible/internal/worker"
)

// sdcppCommit is set with -ldflags "-X main.sdcppCommit=..." by the build.
var sdcppCommit = ""

func runWorker(args []string) int {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	backend := fs.String("backend", "sdcpp", "inference backend (sdcpp)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	out, err := protocolStdout()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	b, err := engine.Open(*backend)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	commit := sdcppCommit
	if commit == "" {
		commit = b.Version()
	}
	if err := worker.Serve(os.Stdin, out, b, commit); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, worker.ErrStillRunning) {
			hardExit()
		}
		return 1
	}
	return 0
}
