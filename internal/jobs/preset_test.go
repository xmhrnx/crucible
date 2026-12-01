package jobs

import (
	"encoding/json"
	"reflect"
	"testing"

	"crucible/internal/manifest"
)

func TestPresetRoundTrip(t *testing.T) {
	one := 1.0
	m := &manifest.Manifest{
		Components: manifest.Components{LoRAs: []manifest.LoRA{{ID: "turbo", Path: "turbo.safetensors", DefaultStrength: &one}}},
		Inputs: []manifest.Input{
			{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}},
			{ID: "steps", Type: manifest.TypeInt, Bind: manifest.Bind{"sample_steps"}},
			{ID: "cfg", Type: manifest.TypeFloat, Bind: manifest.Bind{"cfg_scale"}},
			{ID: "sampler", Type: manifest.TypeEnum, Bind: manifest.Bind{"sample_method"}, Options: []manifest.EnumOption{{Value: "euler"}, {Value: "er_sde"}}},
			{ID: "hires", Type: manifest.TypeBool, Bind: manifest.Bind{"hires"}},
			{ID: "size", Type: manifest.TypeSize, Bind: manifest.Bind{"width", "height"}},
			{ID: "seed", Type: manifest.TypeSeed, Bind: manifest.Bind{"seed"}},
			{ID: "init", Type: manifest.TypeImage, Bind: manifest.Bind{"init_image"}},
			{ID: "loras", Type: manifest.TypeLoRAStack, Bind: manifest.Bind{"loras"}},
		},
	}
	v := Values{
		"prompt": " ", "steps": 12, "cfg": 3.5, "sampler": "er_sde", "hires": true, "size": "832x1216",
		"seed": SeedValue{Seed: 7, Mode: "fixed"}, "init": ImageValue{Mode: "single", Paths: []string{"a.png"}},
		"loras": []LoRAValue{
			{ID: "turbo", Name: "turbo", Path: "turbo.safetensors", Strength: 0.6, Enabled: false},
			{Name: "mine", Path: "/x/mine.safetensors", Strength: 0.9, Enabled: true},
		},
	}
	pv := PresetValues(m, v)
	if _, ok := pv["init"]; ok {
		t.Fatal("the image input went into the preset")
	}
	// As saved in the manifest and read back.
	raw, _ := json.Marshal(pv)
	var back map[string]any
	_ = json.Unmarshal(raw, &back)
	got := Values{}
	if err := ApplyPreset(m, got, manifest.Preset{Name: "p", Values: back}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"prompt", "steps", "cfg", "sampler", "hires", "size", "seed", "loras"} {
		if !reflect.DeepEqual(got[id], v[id]) {
			t.Errorf("%s: got %#v, want %#v", id, got[id], v[id])
		}
	}
	v["seed"] = SeedValue{Seed: 7, Mode: "random"}
	if _, ok := PresetValues(m, v)["seed"]; ok {
		t.Error("a random seed went into the preset")
	}
	ps := WithPreset([]manifest.Preset{{Name: "a"}, {Name: "b"}}, manifest.Preset{Name: "a", Description: "new"})
	if len(ps) != 2 || ps[0].Description != "new" {
		t.Errorf("replace: %+v", ps)
	}
	if ps = WithPreset(ps, manifest.Preset{Name: "c"}); len(ps) != 3 {
		t.Errorf("append: %+v", ps)
	}
}
