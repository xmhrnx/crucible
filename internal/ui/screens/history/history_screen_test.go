package history

import (
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/ui/store"
)

func BenchmarkHistoryFilter(b *testing.B) {
	h := &jobs.History{Entries: make([]jobs.HistoryEntry, 10000)}
	for i := range h.Entries {
		h.Entries[i].Record.ManifestID = "model"
		h.Entries[i].Record.ManifestName = "Model"
	}
	sc := New(&store.Store{Runner: &jobs.Runner{History: h}}, nil)
	sc.focus("model")
	for b.Loop() {
		sc.syncFilter()
		if n := len(sc.entries()); n != len(h.Entries) {
			b.Fatalf("got %d entries", n)
		}
	}
}

func TestHistoryFilterTracksChanges(t *testing.T) {
	t.Parallel()
	h, err := jobs.OpenHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sc := New(&store.Store{Runner: &jobs.Runner{History: h}}, nil)
	add := func(id, path string) {
		t.Helper()
		if err := h.Add(jobs.HistoryEntry{Path: path, Record: jobs.Record{ManifestID: id, ManifestName: "Same name"}}); err != nil {
			t.Fatal(err)
		}
	}
	add("other", "a.png")
	add("wan", "b.mp4")
	sc.focus("wan")
	if err := h.Remove("a.png"); err != nil {
		t.Fatal(err)
	}
	add("wan", "c.mp4")
	sc.syncFilter()
	if got := sc.entries(); len(got) != 2 || got[0] != 1 || got[1] != 0 || sc.selectedID() != "wan" {
		t.Fatalf("want both clips newest first, got %v for %q", got, sc.selectedID())
	}
	sc.focus("")
	add("other", "d.png")
	sc.syncFilter()
	if got := sc.entries(); len(got) != 3 || got[0] != 2 {
		t.Fatalf("want all three outputs newest first, got %v", got)
	}
}
