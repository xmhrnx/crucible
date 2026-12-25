package run

import (
	"slices"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/ui/store"
)

// recentOutputs shares one bounded history snapshot between the stage
// and the strip. Changing models, clearing the strip, adding an output or
// deleting one invalidates it.
type recentOutputs struct {
	path     string
	cleared  time.Time
	revision uint64
	entries  []jobs.HistoryEntry
}

func (r *recentOutputs) forManifest(s *store.Store, path string) []jobs.HistoryEntry {
	const limit = 60
	cleared := s.Settings.RecentCleared[path]
	history := s.Runner.History
	if r.path == path && r.revision == history.Revision() && r.cleared.Equal(cleared) {
		return r.entries
	}
	r.path, r.cleared, r.revision = path, cleared, history.Revision()
	clear(r.entries)
	r.entries = r.entries[:0]
	h := history.Entries
	for i := len(h) - 1; i >= 0 && len(r.entries) < limit; i-- {
		if h[i].Record.ManifestPath != path {
			continue
		}
		if !cleared.IsZero() && !h[i].Record.Created.After(cleared) {
			break // History is in time order: the rest are older
		}
		r.entries = append(r.entries, h[i])
	}
	return r.entries
}

// entryFor finds an explicitly selected output, even if it is no longer
// in the recent strip.
func entryFor(s *store.Store, path string) jobs.HistoryEntry {
	h := s.Runner.History.Entries
	for _, v := range slices.Backward(h) {
		if v.Path == path {
			return v
		}
	}
	return jobs.HistoryEntry{}
}

// beforeOf is the input image an output was made from, or "".
func beforeOf(e jobs.HistoryEntry) string {
	if len(e.Record.Params.RefImages) > 0 {
		return e.Record.Params.RefImages[0]
	}
	return e.Record.Params.InitImage
}

// A live tile is transient. It is never counted as a completed history item.
func liveJob(j *jobs.Job, path string) *jobs.Job {
	if j == nil || j.Warmup || j.ManifestPath != path {
		return nil
	}
	return j
}
