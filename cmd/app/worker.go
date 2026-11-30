package main

import (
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
	backend := fs.String("backend", "auto", "backend: auto, sdcpp or demo")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	b, err := engine.Open(*backend)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := worker.Serve(os.Stdin, os.Stdout, b, sdcppCommit); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
