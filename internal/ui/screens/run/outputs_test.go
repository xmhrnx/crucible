package run

import (
	"testing"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
)

func TestRecentOutputs(t *testing.T) {
	t.Parallel()
	h, err := jobs.OpenHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &store.Store{Runner: &jobs.Runner{History: h}, Settings: &settings.Settings{RecentCleared: map[string]time.Time{}}}
	var recent recentOutputs
	add := func(model, path string, sec int64) {
		t.Helper()
		if err := h.Add(jobs.HistoryEntry{Path: path, Record: jobs.Record{ManifestPath: model, Created: time.Unix(sec, 0)}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(model string, paths ...string) {
		t.Helper()
		got := recent.forManifest(s, model)
		if len(got) != len(paths) {
			t.Fatalf("got %d recent results for %s, want %d", len(got), model, len(paths))
		}
		for i, path := range paths {
			if got[i].Path != path {
				t.Errorf("output %d = %q, want %q", i, got[i].Path, path)
			}
		}
	}
	add("wan", "first.mp4", 1)
	add("sd", "still.png", 2)
	check("wan", "first.mp4")
	add("wan", "second.mp4", 3)
	check("wan", "second.mp4", "first.mp4")
	s.Settings.RecentCleared["wan"] = time.Unix(1, 0)
	check("wan", "second.mp4")
	check("sd", "still.png")
	check("wan", "second.mp4")
	if err := h.Remove("second.mp4"); err != nil {
		t.Fatal(err)
	}
	check("wan")
}
