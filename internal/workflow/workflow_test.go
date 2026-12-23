package workflow

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

func TestSources(t *testing.T) {
	m := &manifest.Manifest{Inputs: []manifest.Input{
		{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}},
		{ID: "refs", Type: manifest.TypeImage, Modes: []engine.Mode{engine.ModeMultiRef, engine.ModeBatch}, MaxRefs: 2},
		{ID: "end", Type: manifest.TypeImage, Bind: manifest.Bind{"end_image"}},
		{ID: "video", Type: manifest.TypeVideo, MaxRefs: 1},
	}}
	earlier := map[string]string{"a": "image", "b": "image", "c": "text", "d": "video"}
	outputs := map[string]Result{
		"a": {Paths: []string{"2.png", "1.png"}}, "b": {Paths: []string{"b.png", "b2.png"}},
		"c": {Text: "enhanced"}, "d": {Paths: []string{"clip.mp4"}},
	}
	s := Step{Links: map[string]Link{"refs": {From: "a", Mode: engine.ModeMultiRef}, "end": {From: "b"}, "prompt": {From: "c"}, "video": {From: "d"}}}
	if err := s.Check(m, earlier); err != nil {
		t.Fatal(err)
	}
	base := jobs.Defaults(m)
	base["prompt"] = "manual"
	v, err := s.Resolve(m, base, outputs)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v["refs"].(jobs.ImageValue).Paths, outputs["a"].Paths) || v["prompt"] != "enhanced" || v["video"].(jobs.ImageValue).Paths[0] != "clip.mp4" || !slices.Equal(v["end"].(jobs.ImageValue).Paths, []string{"b.png"}) {
		t.Fatalf("%+v", v)
	}
	v["refs"].(jobs.ImageValue).Paths[0] = "changed"
	if outputs["a"].Paths[0] != "2.png" || base["prompt"] != "manual" {
		t.Fatal("mutable input aliased")
	}
	outputs["a"] = Result{Paths: []string{"a.png", "b.png", "c.png"}}
	if _, err := s.Resolve(m, base, outputs); err == nil {
		t.Fatal("silently dropped references")
	}
	s.Links["refs"] = Link{From: "a", Mode: engine.ModeBatch}
	if v, err = s.Resolve(m, base, outputs); err != nil || len(v["refs"].(jobs.ImageValue).Paths) != 3 {
		t.Fatal("batch lost outputs", err)
	}
	s.Links["refs"] = Link{From: "d"}
	if s.Check(m, earlier) == nil {
		t.Fatal("linked a video as an image")
	}
	if _, err = s.Resolve(m, base, outputs); err == nil {
		t.Fatal("accepted incompatible file")
	}
	delete(outputs, "c")
	delete(s.Links, "refs")
	if _, err = s.Resolve(m, base, outputs); err == nil {
		t.Fatal("fell back to manual prompt on missing result")
	}
}

func TestSavedInputs(t *testing.T) {
	dir, temp := t.TempDir(), t.TempDir()
	path := filepath.Join(temp, "photo.png")
	if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	const id = "test_workflow"
	vals := jobs.Values{"prompt": path, "image": jobs.ImageValue{Paths: []string{path}, PerImage: map[string]jobs.ImageOverride{path: {Prompt: "photo"}}}, "mask": path}
	if err := PinInputs(dir, id, temp, vals, []string{"mask"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	iv := vals["image"].(jobs.ImageValue)
	for _, file := range []string{iv.Paths[0], vals["mask"].(string)} {
		if b, err := os.ReadFile(file); err != nil || string(b) != "contents" {
			t.Fatalf("lost input %v", err)
		}
	}
	if vals["prompt"] != path || iv.PerImage[iv.Paths[0]].Prompt != "photo" {
		t.Fatal("lost manual or per-image prompt")
	}
	if err := Save(dir, Document{ID: id, Name: "draft"}); err != nil {
		t.Fatal(err)
	}
	if err := Delete(dir, id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(iv.Paths[0]); !os.IsNotExist(err) {
		t.Fatal("private input not cleaned up")
	}
	if err := Delete(dir, "../escape"); err == nil {
		t.Fatal("accepted invalid id")
	}
}

func TestMovedMobileContainer(t *testing.T) {
	before := filepath.Join(t.TempDir(), "workflows", "workflow1", "file", "a.png")
	dir := t.TempDir()
	after := filepath.Join(dir, "workflows", "workflow1", "file", "a.png")
	m := &manifest.Manifest{Inputs: []manifest.Input{{ID: "image", Type: manifest.TypeImage}, {ID: "prompt", Type: manifest.TypeText}, {ID: "mask", Type: manifest.TypeMask}}}
	v := jobs.Values{"image": jobs.ImageValue{Paths: []string{before}, PerImage: map[string]jobs.ImageOverride{before: {Prompt: "one"}}}, "prompt": before, "mask": before}
	RestoreMobileFiles(dir, m, v)
	iv := v["image"].(jobs.ImageValue)
	if iv.Paths[0] != after || iv.PerImage[after].Prompt != "one" || v["mask"] != after || v["prompt"] != before {
		t.Fatal(v)
	}
	if p := MobilePath(dir, "remote://remote-1234", "manifests"); p != "remote://remote-1234" {
		t.Fatal(p)
	}
}

func TestLocalVideoPlan(t *testing.T) {
	doc, err := manifest.Load("../../examples/wan-2.2-ti2v.json")
	if err != nil {
		t.Fatal(err)
	}
	if OutputKind(doc.Manifest) != manifest.TypeVideo {
		t.Fatal("expected a video model")
	}
	step := Step{Links: map[string]Link{"init": {From: "edit", Mode: engine.ModeBatch}, "prompt": {From: "enhance"}}}
	outputs := map[string]Result{"edit": {Paths: []string{"first.png", "second.png"}}, "enhance": {Text: "dolly shot"}}
	values := jobs.Defaults(doc.Manifest)
	values["video_frames"] = 17
	values["seed"] = jobs.SeedValue{Seed: 410, Mode: "increment"}
	v, err := step.Resolve(doc.Manifest, values, outputs)
	if err != nil {
		t.Fatal(err)
	}
	batch, _, err := jobs.Plan(doc, v)
	if err != nil || len(batch) != 2 {
		t.Fatalf("batch: %v %d", err, len(batch))
	}
	for i, j := range batch {
		if j.Params.InitImage != outputs["edit"].Paths[i] || j.Params.Prompt != "dolly shot" || j.Params.VideoFrames != 17 || j.Params.Seed != 410+int64(i) {
			t.Fatalf("job %d lost an input or setting", i)
		}
	}
}
