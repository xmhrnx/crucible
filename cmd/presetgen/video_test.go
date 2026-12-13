package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

func TestVideoManifests(t *testing.T) {
	out := t.TempDir()
	videos, err := writeVideos(out)
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("../../site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	_, picker, found := strings.Cut(string(page), `<section id="presets"`)
	picker, _, _ = strings.Cut(picker, "</section>")
	if !found || !strings.Contains(picker, `data-type="image"`) || !strings.Contains(picker, `data-type="video"`) {
		t.Fatal("missing image/video switch in preset picker")
	}
	if len(videos) != 5 || strings.Count(picker, `href="presets/video/`) != len(videos) {
		t.Fatal("video catalog and website links differ")
	}
	for _, video := range videos {
		t.Run(video.ID, func(t *testing.T) {
			if !strings.Contains(picker, `href="presets/`+video.File+`" download`) {
				t.Errorf("missing link to %s", video.File)
			}
			doc, err := manifest.Load(filepath.Join(out, video.File))
			if err != nil {
				t.Fatal(err)
			}
			if video.Size == "" || !slices.Equal(video.Options, []string{"33 frames", "16 fps"}) {
				t.Errorf("missing clip defaults for %s: %s %v", video.ID, video.Size, video.Options)
			}
			m := doc.Manifest
			if issues := manifest.Validate(doc, false); issues.HasErrors() {
				t.Fatal(issues)
			}
			var total int64
			for _, s := range manifest.Slots(m) {
				d := s.Download
				if d == nil || !strings.HasPrefix(d.URL, "https://huggingface.co/Comfy-Org/") || !strings.Contains(d.URL, "/resolve/") || d.Size <= 0 || len(d.SHA256) != 64 {
					t.Fatalf("missing or incomplete download for %s", s.Role)
				}
				total += d.Size
			}
			if total != video.Download {
				t.Errorf("download total %d, want %d", video.Download, total)
			}
			// Text-only models use no starting frame. Image-only models
			// require one. TI2V supports both paths.
			values := jobs.Defaults(m)
			_, err = jobs.Resolve(m, out, values, nil, 1)
			if (err == nil) != slices.Contains(m.Tasks, "txt2vid") {
				t.Errorf("unexpected text-to-video result: %v", err)
			}
			if slices.Contains(m.Tasks, "img2vid") {
				p, err := jobs.Resolve(m, out, values, []string{"start.png"}, 1)
				if err != nil || p.InitImage != "start.png" {
					t.Errorf("starting frame: %q, %v", p.InitImage, err)
				}
			}
		})
	}
}
