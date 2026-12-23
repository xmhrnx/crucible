package jobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func batchManifest(withPrompt bool) *manifest.Manifest {
	m := &manifest.Manifest{Name: "t", Architecture: "flux-kontext", Inputs: []manifest.Input{
		{ID: "image", Type: manifest.TypeImage, Bind: manifest.Bind{"ref_images"}, Modes: []engine.Mode{engine.ModeSingle, engine.ModeBatch}},
		{ID: "neg", Type: manifest.TypeText, Bind: manifest.Bind{"negative_prompt"}},
		{ID: "steps", Type: manifest.TypeInt, Bind: manifest.Bind{"sample_steps"}},
		{ID: "seed", Type: manifest.TypeSeed, Bind: manifest.Bind{"seed"}},
	}}
	if withPrompt {
		m.Inputs = append(m.Inputs, manifest.Input{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}})
	} else {
		m.Fixed = map[string]any{"prompt": "fixed prompt"}
	}
	return m
}

func images(t *testing.T, names ...string) (string, []string) {
	dir := t.TempDir()
	var out []string
	for _, n := range names {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return dir, out
}

func TestPerImagePrompts(t *testing.T) {
	_, imgs := images(t, "a.png", "b.png", "c.png")
	for _, withPrompt := range []bool{true, false} {
		m := batchManifest(withPrompt)
		v := Defaults(m)
		v["prompt"] = "form prompt"
		v["steps"] = 20
		v["seed"] = SeedValue{Seed: 5, Mode: "increment"}
		v["image"] = ImageValue{Mode: engine.ModeBatch, Paths: imgs, PerImage: map[string]ImageOverride{
			imgs[0]: {Prompt: "make it night", NegativePrompt: "blur"},
			imgs[2]: {Values: map[string]json.RawMessage{"steps": json.RawMessage("8")}},
		}}
		js, _, err := Plan(&manifest.Doc{Path: "/x/t.json", Manifest: m}, v)
		if err != nil {
			t.Fatal(err)
		}
		if len(js) != 3 {
			t.Fatalf("%d jobs", len(js))
		}
		base := "form prompt"
		if !withPrompt {
			base = "fixed prompt"
		}
		want := []struct {
			prompt, neg string
			steps       int
		}{{"make it night", "blur", 20}, {base, "", 20}, {base, "", 8}}
		for i, j := range js {
			if j.Params.Prompt != want[i].prompt || j.Params.NegativePrompt != want[i].neg || j.Params.SampleSteps != want[i].steps {
				t.Errorf("prompt input %v, job %d: %q / %q / %d, want %+v", withPrompt, i, j.Params.Prompt, j.Params.NegativePrompt, j.Params.SampleSteps, want[i])
			}
			iv := j.Values["image"].(ImageValue)
			if iv.PerImage != nil || len(iv.Paths) != 1 || iv.Paths[0] != imgs[i] {
				t.Errorf("job %d should keep only its own input, got %+v", i, iv)
			}
		}
		if withPrompt && js[0].Values["prompt"] != "make it night" {
			t.Errorf("the job's values should carry its own prompt, got %v", js[0].Values["prompt"])
		}
		if js[0].Params.Seed != 5 || js[1].Params.Seed != 6 {
			t.Errorf("seeds %d %d", js[0].Params.Seed, js[1].Params.Seed)
		}
	}
	m := batchManifest(true)
	v := Defaults(m)
	v["image"] = ImageValue{Mode: engine.ModeBatch, Paths: imgs[:1], PerImage: map[string]ImageOverride{
		imgs[0]: {Values: map[string]json.RawMessage{"nope": json.RawMessage("1")}}}}
	if _, _, err := Plan(&manifest.Doc{Path: "/x/t.json", Manifest: m}, v); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("an unknown input id should fail, got %v", err)
	}
}

func TestPromptSheetRoundTrip(t *testing.T) {
	dir, imgs := images(t, "a.png", "b.jpg")
	sheet := filepath.Join(dir, "prompts.json")
	per := map[string]ImageOverride{imgs[0]: {Prompt: "first"}, imgs[1]: {Prompt: "second", Values: map[string]json.RawMessage{"steps": json.RawMessage("8")}}}
	if err := WritePromptSheet(sheet, imgs, per); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(sheet)
	if !strings.Contains(string(raw), `"image": "./a.png"`) {
		t.Errorf("paths should be relative to the file:\n%s", raw)
	}
	paths, back, err := ReadPromptSheet(sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != imgs[0] || back[imgs[1]].Prompt != "second" || string(back[imgs[1]].Values["steps"]) != "8" {
		t.Errorf("read back %v %+v", paths, back)
	}

	// A bare array written by hand, with a missing image.
	os.WriteFile(sheet, []byte(`[{"image": "a.png", "prompt": "x"}, {"image": "gone.png"}]`), 0o644)
	if _, _, err := ReadPromptSheet(sheet); err == nil || !strings.Contains(err.Error(), "gone.png") {
		t.Errorf("a missing image should be reported, got %v", err)
	}
	os.WriteFile(sheet, []byte(`[{"image": "a.png", "prompt": "x"}]`), 0o644)
	if paths, back, err := ReadPromptSheet(sheet); err != nil || len(paths) != 1 || back[paths[0]].Prompt != "x" {
		t.Errorf("bare array: %v %v %v", paths, back, err)
	}
}

// With images that have their own prompts and an empty form prompt, the
// images without one are skipped; the form's prompt, when written, runs
// them.
func TestPerImagePromptsSkipEmpty(t *testing.T) {
	_, imgs := images(t, "a.png", "b.png", "c.png")
	m := batchManifest(true)
	for i := range m.Inputs {
		if m.Inputs[i].ID == "prompt" {
			m.Inputs[i].Required = true
		}
	}
	doc := &manifest.Doc{Path: "/x/t.json", Manifest: m}
	v := Defaults(m)
	v["image"] = ImageValue{Mode: engine.ModeBatch, Paths: imgs, PerImage: map[string]ImageOverride{
		imgs[0]: {Prompt: "night"},
		imgs[2]: {Prompt: "snow"},
		imgs[1]: {Values: map[string]json.RawMessage{"steps": json.RawMessage("8")}}, // no prompt
	}}
	js, skipped, err := Plan(doc, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(js) != 2 || len(skipped) != 1 || skipped[0] != imgs[1] || js[0].Params.Prompt != "night" || js[1].Params.Prompt != "snow" {
		t.Fatalf("jobs %d, skipped %v", len(js), skipped)
	}
	if js[0].GroupSize != 2 || js[1].GroupIndex != 1 {
		t.Errorf("group %d/%d", js[1].GroupIndex, js[1].GroupSize)
	}

	v["prompt"] = "form prompt"
	js, skipped, err = Plan(doc, v)
	if err != nil || len(js) != 3 || len(skipped) != 0 || js[1].Params.Prompt != "form prompt" {
		t.Fatalf("with the form's prompt: %d jobs, skipped %v, %v", len(js), skipped, err)
	}

	v["prompt"] = ""
	iv := v["image"].(ImageValue)
	iv.Paths = imgs[1:2]
	v["image"] = iv
	if _, _, err := Plan(doc, v); err == nil {
		t.Error("an empty form prompt and no prompt anywhere should still be an error")
	}
}

func TestBatchRecordKeepsOnlyResolvedFile(t *testing.T) {
	dir, paths := images(t, "a.png", "b.png")
	m := batchManifest(true)
	v := Defaults(m)
	v["prompt"] = "shared"
	v["image"] = ImageValue{Mode: engine.ModeBatch, Folder: dir, Glob: "*.png", Recursive: true}
	js, _, err := Plan(&manifest.Doc{Path: filepath.Join(dir, "model.json"), Manifest: m}, v)
	if err != nil || len(js) != len(paths) {
		t.Fatalf("planned %d jobs: %v", len(js), err)
	}
	for i, j := range js {
		rec, err := NewRecord(j, Output{}, "torch", "")
		if err != nil {
			t.Fatal(err)
		}
		var iv ImageValue
		if err := json.Unmarshal(rec.Values["image"], &iv); err != nil {
			t.Fatal(err)
		}
		if len(iv.Paths) != 1 || iv.Paths[0] != paths[i] || iv.Folder != "" || iv.Recursive || iv.Glob != "" {
			t.Fatalf("record %d would restore other inputs: %+v", i, iv)
		}
	}
	if v["image"].(ImageValue).Folder != dir {
		t.Fatal("planning mutated the original form")
	}
}
