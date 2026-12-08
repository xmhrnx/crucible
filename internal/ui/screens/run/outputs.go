package run

import (
	"crucible/internal/jobs"
	"crucible/internal/ui/store"
	"slices"
)

// outputsFor returns a manifest's outputs from history, newest first.
func outputsFor(s *store.Store, path string, limit int) []jobs.HistoryEntry {
	var out []jobs.HistoryEntry
	cleared := s.Settings.RecentCleared[path]
	h := s.Runner.History.Entries
	for i := len(h) - 1; i >= 0 && len(out) < limit; i-- {
		if h[i].Record.ManifestPath != path {
			continue
		}
		if !cleared.IsZero() && !h[i].Record.Created.After(cleared) {
			break // History is in time order: the rest are older
		}
		out = append(out, h[i])
	}
	return out
}

// entryFor finds the history entry of an output path.
func entryFor(s *store.Store, path string) (jobs.HistoryEntry, bool) {
	h := s.Runner.History.Entries
	for _, v := range slices.Backward(h) {
		if v.Path == path {
			return v, true
		}
	}
	return jobs.HistoryEntry{}, false
}

// beforeOf is the input image an output was made from, or "".
func beforeOf(e jobs.HistoryEntry) string {
	if len(e.Record.Params.RefImages) > 0 {
		return e.Record.Params.RefImages[0]
	}
	return e.Record.Params.InitImage
}
