package jobs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

func TestWanPlan(t *testing.T) {
	doc, err := manifest.Load("../../examples/wan-2.1-t2v.json")
	if err != nil {
		t.Fatal(err)
	}
	vals := Defaults(doc.Manifest)
	vals["prompt"] = "a leaf falling"
	clips, _, err := Plan(doc, vals)
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) != 1 {
		t.Fatalf("got %d clips", len(clips))
	}
	clip := clips[0]
	p := clip.Params
	if p.VideoFrames != 33 || p.FPS != 16 || p.Width != 832 || p.Height != 480 || p.Prompt != vals["prompt"] || p.FlowShift != 3 {
		t.Fatalf("wrong video parameters: %+v", p)
	}
	out := OutputPath(t.TempDir(), clip, Output{}, time.Now())
	if !strings.HasSuffix(out, "_txt2vid_0_0.mp4") {
		t.Fatalf("unexpected output: %q", out)
	}
	warm, err := WarmupJob(doc, vals)
	if err != nil {
		t.Fatal(err)
	}
	if warm.Params.VideoFrames != 5 || warm.Params.SampleSteps != 1 {
		t.Fatalf("warmup: %+v", warm.Params)
	}
}

func TestWanImageInput(t *testing.T) {
	m := manifest.Template("wan")
	m.Tasks = []string{"img2vid"}
	vals := Defaults(m)
	if _, err := Resolve(m, ".", vals, nil, 1); err == nil {
		t.Fatal("missing starting image accepted")
	}
	p, err := Resolve(m, ".", vals, []string{"start.png"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.InitImage != "start.png" || p.VideoFrames != engine.DefaultVideoFrames {
		t.Fatalf("wrong parameters: %+v", p)
	}
}

func TestRejectInvalidVideo(t *testing.T) {
	m := manifest.Template("wan")
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"video_frames", 0}, {"video_frames", 32}, {"video_frames", 165}, {"video_frames", 5.5},
		{"fps", 0}, {"fps", 61}, {"fps", "many"},
	} {
		vals := Defaults(m)
		vals[tc.key] = tc.value
		if _, err := Resolve(m, ".", vals, nil, 1); err == nil {
			t.Errorf("accepted %s=%v", tc.key, tc.value)
		}
	}
}

func TestFinalizeVideo(t *testing.T) {
	dir := t.TempDir()
	raw, dest := filepath.Join(dir, "raw.mp4"), filepath.Join(dir, "nested", "saved.mp4")
	if err := os.WriteFile(raw, []byte("video bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := Record{Params: engine.Params{VideoFrames: 5}}
	if err := Finalize(raw, dest, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(raw); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("raw file wasn't removed: %v", err)
	}
	if err := os.WriteFile(raw, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Finalize(raw, dest, rec); err == nil {
		t.Fatal("overwrote existing file")
	}
	buf, err := os.ReadFile(dest)
	if err != nil || string(buf) != "video bytes" {
		t.Fatalf("output changed: %q, %v", buf, err)
	}
}

func TestRunnerVideoSave(t *testing.T) {
	dir := t.TempDir()
	h, err := OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw := filepath.Join(dir, "raw.mp4")
	if err := os.WriteFile(raw, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &settings.Settings{OutputFolder: raw} // not a directory
	r := &Runner{Client: &worker.Client{}, Settings: cfg, History: h}
	submit := func() *Job {
		j := &Job{reqID: "test", Manifest: manifest.Template("wan"), Params: engine.Params{VideoFrames: 5, FPS: 16}}
		r.Current = j
		r.onEvent(worker.Event{ID: "test", Type: worker.EvResult, Paths: []string{raw}})
		return j
	}
	if j := submit(); j.Status != Failed || j.Err == "" || len(h.Entries) != 0 {
		t.Fatalf("failed save: %s %s", j.Status, j.Err)
	}
	cfg.OutputFolder = dir
	j := submit()
	if j.Status != Done || len(h.Entries) != 1 || len(j.Outputs) != 1 || h.Entries[0].Path != j.Outputs[0].Path || h.Entries[0].Record.Params.VideoFrames != 5 {
		t.Fatalf("successful save: %s %s %+v", j.Status, j.Err, h.Entries)
	}
}

func TestWanOptionalStartingFrame(t *testing.T) {
	doc, err := manifest.Load("../../examples/wan-2.2-ti2v.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		images []string
	}{
		{"text", nil},
		{"image", []string{"frame.png"}},
		{"batch", []string{"first.png", "second.png"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := Defaults(doc.Manifest)
			values["prompt"] = "Clouds moving"
			if len(tc.images) > 0 {
				mode := engine.ModeSingle
				if len(tc.images) > 1 {
					mode = engine.ModeBatch
				}
				values["init"] = ImageValue{Mode: mode, Paths: tc.images}
			}
			clips, _, err := Plan(doc, values)
			if err != nil {
				t.Fatal(err)
			}
			if len(clips) != max(1, len(tc.images)) {
				t.Fatalf("got %d clips", len(clips))
			}
			for i, clip := range clips {
				expected := ""
				if len(tc.images) > 0 {
					expected = tc.images[i]
				}
				if clip.Params.InitImage != expected || clip.Params.VideoFrames != 33 {
					t.Errorf("clip %d: unexpected starting frame %q or length %d", i, clip.Params.InitImage, clip.Params.VideoFrames)
				}
			}
		})
	}
}
