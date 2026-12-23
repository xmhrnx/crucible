package queue

import "crucible/internal/jobs"

// Clear only the session view of finished jobs. Remote clients still need
// to retrieve results from Recent, and Create uses it for the last seed.
func (sc *Screen) clearQueue() {
	r := sc.s.Runner
	if len(r.Recent) > 0 {
		sc.clearedThrough = r.Recent[0].ID
	}
	if len(r.Queue) > 0 {
		r.ClearQueue()
	}
}

// Recent is newest first. Once the marker falls out of the visible
// window, all the rows in that window are newer than the last clear.
func (sc *Screen) finished() []*jobs.Job {
	recent := sc.s.Runner.Recent
	recent = recent[:min(len(recent), 20)]
	for i, j := range recent {
		if j.ID == sc.clearedThrough {
			return recent[:i]
		}
	}
	return recent
}
