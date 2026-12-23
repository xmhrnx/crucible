package run

import (
	"fmt"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
)

var phaseNames = map[string]string{
	"remote":           "Remote generation",
	engine.PhaseLoad:   "Loading model",
	engine.PhaseEncode: "Encoding prompt and images",
	engine.PhaseSample: "Sampling",
	engine.PhaseDecode: "Decoding image",
}

// phaseLabel describes what the job is doing now, with counts.
func phaseLabel(j *jobs.Job) string {
	phase := j.DisplayPhase()
	name, ok := phaseNames[phase]
	if !ok {
		name = "Starting"
	}
	if phase == engine.PhaseLoad {
		return name
	}
	if phase == engine.PhaseSample || phase == "remote" && j.Total > 0 {
		name += fmt.Sprintf(" · step %d of %d", j.Step, j.Total)
	}
	if b := j.Params.BatchCount; b > 1 {
		name += fmt.Sprintf(" · image %d of %d", min(len(j.Outputs)+1, b), b)
	}
	return name
}

func phaseElapsed(j *jobs.Job) time.Duration {
	if j.DisplayPhase() == engine.PhaseLoad && !j.Started.IsZero() {
		return time.Since(j.Started)
	}
	return j.PhaseElapsed()
}

func progressDetail(j *jobs.Job) string {
	if j.DisplayPhase() == engine.PhaseLoad {
		if j.LoadTotal > 1 {
			return fmt.Sprintf("%d / %d tensors", j.LoadDone, j.LoadTotal)
		}
		if j.Manifest != nil {
			return j.Manifest.Name
		}
		return "Preparing weights"
	}
	return j.Activity
}
