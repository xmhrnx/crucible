package main

import (
	"fmt"
	"net/http"
	_ "net/http/pprof" // profiles on CRUCIBLE_PPROF
	"os"
)

// servePprof serves Go's profiler on CRUCIBLE_PPROF (e.g. 127.0.0.1:6060)
// when it is set: a development aid for finding what makes the UI slow.
func servePprof() {
	addr := os.Getenv("CRUCIBLE_PPROF")
	if addr == "" {
		return
	}
	go func() {
		if err := http.ListenAndServe(addr, nil); err != nil {
			fmt.Fprintln(os.Stderr, "pprof:", err)
		}
	}()
}
