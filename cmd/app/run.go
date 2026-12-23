package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

// jobFile is the --job JSON: input id → value, as the form stores them
// (the "values" of an output's metadata work as is).
type jobFile struct {
	Values map[string]json.RawMessage `json:"values"`
}

type runFlags struct {
	manifest, job, input, prompts, out string
	runs                               int
}

func parseRunFlags(name string, args []string) (runFlags, error) {
	var f runFlags
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&f.manifest, "manifest", "", "manifest file")
	fs.StringVar(&f.job, "job", "", "job JSON with input values")
	fs.StringVar(&f.input, "input", "", "folder of input images (batch mode)")
	fs.StringVar(&f.prompts, "prompts", "", "per-image prompts JSON (batch mode): {\"images\": [{\"image\": \"a.png\", \"prompt\": \"…\"}, …]}")
	fs.StringVar(&f.out, "out", "", "output folder (default: the app's)")
	fs.IntVar(&f.runs, "runs", 3, "bench: number of runs")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if f.manifest == "" {
		return f, errors.New("--manifest is required")
	}
	return f, nil
}

// plan loads the manifest and job and returns the jobs to run.
func plan(f runFlags) ([]*jobs.Job, error) {
	doc, err := manifest.Load(f.manifest)
	if err != nil {
		return nil, err
	}
	if issues := manifest.Validate(doc, true); issues.HasErrors() {
		for _, is := range issues.Sorted() {
			fmt.Fprintln(os.Stderr, is)
		}
		return nil, errors.New("the manifest has errors")
	}
	var jf jobFile
	if f.job != "" {
		data, err := os.ReadFile(f.job)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &jf); err != nil {
			return nil, fmt.Errorf("%s: %w", f.job, err)
		}
	}
	vals, err := jobs.DecodeValues(doc.Manifest.ForGeneration(), jf.Values)
	if err != nil {
		return nil, err
	}
	if f.input != "" || f.prompts != "" {
		iv := jobs.ImageValue{Mode: engine.ModeBatch, Folder: f.input, Glob: "*"}
		if f.prompts != "" {
			paths, per, err := jobs.ReadPromptSheet(f.prompts)
			if err != nil {
				return nil, err
			}
			if f.input == "" {
				iv.Folder, iv.Paths = "", paths
			}
			iv.PerImage = per
		}
		for _, in := range doc.Manifest.Inputs {
			if in.Type == manifest.TypeImage {
				vals[in.ID] = iv
				break
			}
		}
	}
	planned, skipped, err := jobs.Plan(doc, vals)
	for _, p := range skipped {
		fmt.Fprintf(os.Stderr, "skipped %s: no prompt for it and none in the form\n", p)
	}
	return planned, err
}

func runJob(args []string) int {
	f, err := parseRunFlags("run", args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		return 2
	}
	planned, err := plan(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		return 1
	}
	h, err := newHeadless(f.out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		return 1
	}
	defer h.close()
	if err := h.start(jobs.BackendOf(planned[0])); err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		return 1
	}
	failed := 0
	h.runner.OnOutput = func(j *jobs.Job, e jobs.HistoryEntry) { fmt.Println(e.Path) }
	h.runner.Enqueue(planned...)
	h.until(func() bool {
		if h.runner.State == jobs.WorkerCrashed {
			return true
		}
		return h.runner.Current == nil && len(h.runner.Queue) == 0 && len(h.runner.Recent) == len(planned)
	})
	for _, j := range h.runner.Recent {
		if j.Status != jobs.Done {
			failed++
			fmt.Fprintf(os.Stderr, "%s: %s %s\n", j.InputName, j.Status, j.Err)
		}
	}
	if h.runner.State == jobs.WorkerCrashed {
		fmt.Fprintln(os.Stderr, "run: worker crashed:", h.runner.CrashMsg)
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}
