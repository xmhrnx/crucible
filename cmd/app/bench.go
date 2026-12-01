package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"crucible/internal/jobs"
)

// bench runs the same job several times and prints where the time goes.
func bench(args []string) int {
	f, err := parseRunFlags("bench", args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		return 2
	}
	h, err := newHeadless(os.TempDir())
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		return 1
	}
	defer h.close()
	first, err := plan(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		return 1
	}
	if err := h.start(jobs.BackendOf(first[0])); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		return 1
	}
	var done []*jobs.Job
	for i := 0; i < f.runs; i++ {
		planned, err := plan(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, "bench:", err)
			return 1
		}
		h.runner.Enqueue(planned[0])
		h.until(func() bool {
			return h.runner.Current == nil && len(h.runner.Queue) == 0 || h.runner.State == jobs.WorkerCrashed
		})
		j := h.runner.Recent[0]
		if j.Status != jobs.Done || j.Timings == nil {
			fmt.Fprintf(os.Stderr, "bench: run %d %s: %s\n", i+1, j.Status, j.Err)
			return 1
		}
		done = append(done, j)
		for _, o := range j.Outputs {
			os.Remove(o.Path)
		}
	}
	report(h, done)
	return 0
}

func report(h *headless, runs []*jobs.Job) {
	var steps, encode, decode, total []time.Duration
	var peak uint64
	for _, j := range runs {
		t := j.Timings
		steps = append(steps, t.Steps...)
		encode = append(encode, t.TextEncode)
		decode = append(decode, t.VAEDecode)
		total = append(total, t.Total)
		peak = max(peak, t.PeakMemory)
	}
	// sd.cpp loads weights lazily, inside the first generation.
	load := runs[0].Timings.Load
	if h.runner.Loaded != nil {
		load += h.runner.Loaded.LoadTime
	}
	fmt.Printf("backend        %s · %s\n", h.runner.Backend, h.runner.Device)
	fmt.Printf("runs           %d\n", len(runs))
	fmt.Printf("process start  %s\n", ms(h.ready))
	fmt.Printf("model load     %s (first run only)\n", ms(load))
	fmt.Printf("text encoding  mean %s\n", ms(mean(encode)))
	fmt.Printf("sampling step  mean %s · p95 %s · %d steps\n", ms(mean(steps)), ms(p95(steps)), len(steps))
	fmt.Printf("VAE decode     mean %s\n", ms(mean(decode)))
	fmt.Printf("total per run  mean %s · p95 %s\n", ms(mean(total)), ms(p95(total)))
	if peak > 0 {
		fmt.Printf("peak memory    %.2f GB\n", float64(peak)/(1<<30))
	} else {
		fmt.Printf("peak memory    not reported by this backend\n")
	}
}

func mean(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	var s time.Duration
	for _, x := range d {
		s += x
	}
	return s / time.Duration(len(d))
}

func p95(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := append([]time.Duration{}, d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[min(len(s)-1, len(s)*95/100)]
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }
