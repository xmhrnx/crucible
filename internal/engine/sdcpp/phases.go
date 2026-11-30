package sdcpp

import (
	"time"

	"crucible/internal/engine"
)

// phases turns sd.cpp's progress events into the app's phases and
// timings. A generation reports "loading" (tensors), "preparing" (text
// encoding), "sampling" (steps), then "preparing" and "vae_decode".
type phases struct {
	t        *engine.Timings
	cb       engine.Callbacks
	cur      string
	since    time.Time
	lastStep time.Time
}

func newPhases(start time.Time, t *engine.Timings, cb engine.Callbacks) *phases {
	return &phases{t: t, cb: cb, since: start}
}

func (p *phases) enter(phase string) {
	if phase == p.cur {
		return
	}
	now := time.Now()
	d := now.Sub(p.since)
	switch p.cur {
	case engine.PhaseLoad:
		p.t.Load += d
	case engine.PhaseEncode:
		p.t.TextEncode += d
	case engine.PhaseDecode:
		p.t.VAEDecode += d
	}
	p.cur, p.since = phase, now
	if phase != "" && phase != engine.PhaseSample && p.cb.Progress != nil {
		p.cb.Progress(0, 0, phase)
	}
}

func (p *phases) event(stage, detail, unit string, done, total int64) {
	switch stage {
	case "loading":
		p.enter(engine.PhaseLoad)
		if p.cb.Loading != nil {
			p.cb.Loading(detail, done, total)
		}
	case "preparing", "executing":
		// Also reported between sampling steps and before decoding;
		// only before sampling does it mean text encoding.
		if p.cur == "" || p.cur == engine.PhaseLoad {
			p.enter(engine.PhaseEncode)
		}
	case "vae_decode":
		p.enter(engine.PhaseDecode)
	case "sampling":
		now := time.Now()
		if p.cur != engine.PhaseSample {
			p.enter(engine.PhaseSample)
			p.lastStep = now
		}
		if done > 0 {
			p.t.Steps = append(p.t.Steps, now.Sub(p.lastStep))
			p.lastStep = now
		}
		if p.cb.Progress != nil {
			p.cb.Progress(int(done), int(total), engine.PhaseSample)
		}
		if total > 0 && done >= total {
			p.enter(engine.PhaseDecode)
		}
	}
}

// finish closes the running phase at the end of a generation.
func (p *phases) finish() { p.enter("") }
