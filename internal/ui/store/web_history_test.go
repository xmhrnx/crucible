package store

import (
	"testing"

	"crucible/internal/jobs"
)

type galleryFiles struct{}

func (galleryFiles) URL(path string) string { return "/files/" + path }

func TestWebHistoryPagination(t *testing.T) {
	history := &jobs.History{}
	for i, path := range []string{"first.png", "clip.mp4", "last.png"} {
		rec := jobs.Record{ManifestPath: []string{"a", "b", "a"}[i]}
		history.Entries = append(history.Entries, jobs.HistoryEntry{Path: path, Record: rec})
	}
	host := NewWebHost(&Store{Runner: &jobs.Runner{History: history}})
	for _, tc := range []struct {
		model         string
		offset, total int
		want          string
	}{
		{"", 0, 3, "last.png"},
		{"", 1, 3, "clip.mp4"},
		{"", 4, 3, ""},
		{webID("a"), 0, 2, "last.png"},
		{webID("a"), 1, 2, "first.png"},
		{webID("b"), 0, 1, "clip.mp4"},
		{webID("unknown"), 0, 0, ""},
	} {
		page := host.History(galleryFiles{}, tc.model, tc.offset, 1)
		got := ""
		if len(page.Items) > 0 {
			got = page.Items[0].ID
		}
		if len(page.Items) > 1 || got != tc.want || page.Total != tc.total {
			t.Errorf("History(%q, %d, 1) = %+v, want %q of %d", tc.model, tc.offset, page, tc.want, tc.total)
		}
	}
}
