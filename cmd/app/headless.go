package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

// headless drives a Runner without a window: worker callbacks are posted
// to a channel that the caller's loop drains, so the runner stays on one
// goroutine as it does in the UI.
type headless struct {
	runner  *jobs.Runner
	tasks   chan func()
	started time.Time
	ready   time.Duration
}

func newHeadless(backend, outDir string) (*headless, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	h := &headless{tasks: make(chan func(), 256), started: time.Now()}
	cfg := settings.Defaults()
	cfg.Backend = backend
	if outDir != "" {
		cfg.OutputFolder = outDir
	}
	tmp, err := os.MkdirTemp("", "crucible-cli-")
	if err != nil {
		return nil, err
	}
	hist, err := jobs.OpenHistory(filepath.Join(tmp, "history"))
	if err != nil {
		return nil, err
	}
	client := worker.NewClient(exe, []string{"--worker", "--backend", backend}, func(fn func()) { h.tasks <- fn })
	h.runner = jobs.NewRunner(client, cfg, hist, tmp)
	h.runner.OnError = func(err error) { fmt.Fprintln(os.Stderr, "error:", err) }
	return h, nil
}

// until runs posted callbacks until done reports true.
func (h *headless) until(done func() bool) {
	for !done() {
		fn := <-h.tasks
		fn()
		if h.ready == 0 && h.runner.State == jobs.WorkerReady {
			h.ready = time.Since(h.started)
		}
	}
}

// start launches the worker and waits for it, reporting why it couldn't
// start (e.g. stable-diffusion.cpp's library is missing).
func (h *headless) start() error {
	h.runner.StartWorker()
	h.until(func() bool { return h.runner.State != jobs.WorkerStarting })
	if h.runner.State == jobs.WorkerReady {
		return nil
	}
	why := h.runner.Client.Causes()
	if len(why) == 0 {
		for _, l := range h.runner.Client.Logs.Tail(3) {
			why = append(why, l.Msg)
		}
	}
	return fmt.Errorf("the engine worker didn't start:\n  %s", strings.Join(why, "\n  "))
}

// close stops the worker.
func (h *headless) close() {
	h.runner.Client.Shutdown()
	os.RemoveAll(h.runner.TempDir)
}
