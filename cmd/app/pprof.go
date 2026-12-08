package main

import (
	"fmt"
	"net/http"
	_ "net/http/pprof" //nolint:gosec // G108: opt-in via CRUCIBLE_PPROF, for development
	"os"
	"time"
)

// servePprof serves Go's profiler on CRUCIBLE_PPROF (e.g. 127.0.0.1:6060)
// when it is set: a development aid for finding what makes the UI slow.
func servePprof() {
	addr := os.Getenv("CRUCIBLE_PPROF")
	if addr == "" {
		return
	}
	go func() {
		srv := &http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second}
		if err := srv.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, "pprof:", err)
		}
	}()
}
