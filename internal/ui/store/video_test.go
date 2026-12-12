package store

import (
	"testing"

	"crucible/internal/jobs"
)

func TestLatestImage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		entries []jobs.HistoryEntry
		want    string
	}{
		{"empty", nil, ""},
		{"videos only", []jobs.HistoryEntry{{Path: "a.mp4"}, {Path: "b.MP4"}}, ""},
		{"newest image", []jobs.HistoryEntry{{Path: "a.png"}, {Path: "b.png"}, {Path: "video.mp4"}}, "b.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LatestImage(tc.entries); got != tc.want {
				t.Fatalf("LatestImage() = %q, want %q", got, tc.want)
			}
		})
	}
}
