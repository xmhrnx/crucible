package jobs

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crucible/internal/manifest"
	"crucible/internal/settings"
)

func TestOutputsNextToTheInput(t *testing.T) {
	tmp := t.TempDir()
	session := filepath.Join(tmp, "session")
	photos := filepath.Join(tmp, "photos")
	r := &Runner{Settings: &settings.Settings{OutputFolder: filepath.Join(tmp, "out")}, TempDir: session}
	j := &Job{ID: "j1", Manifest: &manifest.Manifest{ID: "edit"}, InputName: "cat", InputImages: []string{filepath.Join(photos, "cat.jpg")}}

	if got := r.inputFolder(j); got != "" {
		t.Fatalf("setting off: %q", got)
	}
	r.Settings.SaveNextToInput = true
	if got := r.inputFolder(j); got != photos {
		t.Fatalf("setting on: %q, want %q", got, photos)
	}
	p := OutputPathIn(photos, j, Output{Seed: 7}, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	if filepath.Dir(p) != photos || !strings.Contains(filepath.Base(p), "cat") || strings.Contains(p, "2026-12-08") {
		t.Fatalf("output path %q: want a file named after the input, in its folder, without the date folder", p)
	}

	for _, in := range []string{filepath.Join(session, "web-uploads", "a.png"), filepath.Join(session, "paste.png"), filepath.Join(r.Settings.WorkflowsDir(), "saved", "a.png")} {
		j.InputImages = []string{in}
		if got := r.inputFolder(j); got != "" {
			t.Errorf("temporary input %s: outputs would go to %q and vanish with the session", in, got)
		}
	}
	j.InputImages = []string{filepath.Join(tmp, "session-other", "x.png")} // only a shared prefix
	if got := r.inputFolder(j); got == "" {
		t.Error("a folder that only starts like the temp folder was treated as temporary")
	}
	j.InputImages = nil
	if got := r.inputFolder(j); got != "" {
		t.Errorf("text to image: %q", got)
	}
}
