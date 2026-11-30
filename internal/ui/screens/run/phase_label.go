package run

import (
	"fmt"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
)

var phaseNames = map[string]string{
	engine.PhaseLoad:   "Loading weights",
	engine.PhaseEncode: "Encoding prompt and images",
	engine.PhaseSample: "Sampling",
	engine.PhaseDecode: "Decoding image",
}

// phaseLabel describes what the job is doing now, with counts.
func phaseLabel(j *jobs.Job) string {
	if r := j.Reading; r != nil {
		return fmt.Sprintf("Reading weights from %s (%d tensors) · %s", r.File, r.Tensors, dur(time.Since(r.Since)))
	}
	name, ok := phaseNames[j.Phase]
	if !ok {
		name = "Starting"
	}
	switch j.Phase {
	case engine.PhaseLoad:
		if j.LoadTotal > 1 {
			name += fmt.Sprintf(" · %d / %d tensors", j.LoadDone, j.LoadTotal)
		}
	case engine.PhaseSample:
		name += fmt.Sprintf(" · step %d of %d", j.Step, j.Total)
	}
	if b := j.Params.BatchCount; b > 1 {
		name += fmt.Sprintf(" · image %d of %d", min(len(j.Outputs)+1, b), b)
	}
	return name
}
