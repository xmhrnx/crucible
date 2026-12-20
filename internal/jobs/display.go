package jobs

import "crucible/internal/engine"

// DisplayPhase groups the interleaved tensor reads and preparation events
// before sampling. Keep Phase and Phases intact for timing and diagnostics.
func (j *Job) DisplayPhase() string {
	if j.Warmup {
		return engine.PhaseLoad
	}
	if j.Phase == engine.PhaseEncode && len(j.Phases) > 0 && j.Phases[len(j.Phases)-1].Phase == engine.PhaseLoad {
		return engine.PhaseLoad
	}
	return j.Phase
}

// LoadingModel includes lazy weight reads after the worker accepts a model.
func (r *Runner) LoadingModel() bool {
	return r.Loading || (r.Current != nil && r.Current.DisplayPhase() == engine.PhaseLoad)
}
