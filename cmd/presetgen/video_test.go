package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"crucible/internal/fit"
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

func TestVideoTiers(t *testing.T) {
	out := t.TempDir()
	videos, err := writeVideos(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range videos {
		base, err := manifest.Load(filepath.Join(out, v.File))
		if err != nil {
			t.Fatal(err)
		}
		if len(v.Presets) != len(Tiers) {
			t.Fatalf("%s: got %d tiers", v.ID, len(v.Presets))
		}
		for _, tier := range Tiers {
			t.Run(v.ID+"/"+tier.ID, func(t *testing.T) {
				p := v.Presets[tier.ID]
				if p.File != "video/"+v.ID+"/"+tier.ID+".json" || p.Download != v.Download ||
					p.Summary == "" || p.Summary != verdictText[p.Verdict] || len(p.Notes) == 0 {
					t.Fatalf("incomplete preset: %+v", p)
				}
				doc, err := manifest.Load(filepath.Join(out, p.File))
				if err != nil {
					t.Fatal(err)
				}
				m := doc.Manifest
				if m.ID != v.ID+"-"+tier.ID || !reflect.DeepEqual(m.Components, base.Manifest.Components) ||
					!slices.Equal(m.Tasks, base.Manifest.Tasks) {
					t.Fatal("wrong preset identity, components or tasks")
				}
				var inputs []string
				if !slices.Contains(m.Tasks, "txt2vid") {
					inputs = []string{"start.png"}
				}
				job, err := jobs.Resolve(m, out, jobs.Defaults(m), inputs, 1)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(p.Options, fmt.Sprintf("%d frames", job.VideoFrames)) ||
					p.Size != fmt.Sprintf("%dx%d", job.Width, job.Height) {
					t.Fatalf("website defaults differ from the clip: %v, %s", p.Options, p.Size)
				}
				r := fit.CheckClip(m, out, tier.Info(), job.Width, job.Height, job.VideoFrames)
				if r.Unknown != 0 || verdict(r) != p.Verdict {
					t.Errorf("fit mismatch: %+v", r)
				}
				if tier.ID == "nvidia-96gb" && (p.Verdict != "fits" || job.VideoFrames != 33 || m.EngineOptions.KeepTextEncoderOnCPU) {
					t.Error("large GPU should fit the full clip")
				}
				if tier.ID == "nvidia-8gb" && (p.Verdict == "fits" || job.VideoFrames >= 33 || !m.EngineOptions.KeepTextEncoderOnCPU) {
					t.Error("small GPU should use a shorter clip and CPU encoding")
				}
			})
		}
	}
}
