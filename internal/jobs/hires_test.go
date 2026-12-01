package jobs

import (
	"os"
	"path/filepath"
	"testing"

	"crucible/internal/manifest"
)

func TestResolveHiresAndSigmas(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "4x.safetensors"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{
		Architecture: "sdxl",
		Fixed:        map[string]any{"sigmas": []any{14.6, 7.8, 3.5, 0.0}, "hires_strength": 0.45},
		Inputs: []manifest.Input{
			{ID: "hires", Type: manifest.TypeBool, Bind: manifest.Bind{"hires"}},
			{ID: "scale", Type: manifest.TypeFloat, Bind: manifest.Bind{"hires_scale"}},
		},
	}
	p, err := Resolve(m, dir, Values{"hires": false, "scale": 1.5}, nil, 1)
	if err != nil || p.Hires != nil || len(p.Sigmas) != 4 {
		t.Fatalf("hires off: %+v %v", p.Hires, err)
	}
	p, err = Resolve(m, dir, Values{"hires": true, "scale": 1.5}, nil, 1)
	if err != nil || p.Hires == nil || p.Hires.Scale != 1.5 || p.Hires.Strength != 0.45 || p.Hires.Upscaler != "" {
		t.Fatalf("hires on: %+v %v", p.Hires, err)
	}
	m.Components.Upscaler = &manifest.Component{Path: manifest.File("4x.safetensors")}
	p, err = Resolve(m, dir, Values{"hires": true, "scale": 1.5}, nil, 1)
	if err != nil || p.Hires.Upscaler != "model" || filepath.Base(p.Hires.ModelPath) != "4x.safetensors" {
		t.Fatalf("upscaler model: %+v %v", p.Hires, err)
	}
	m.Components.Upscaler = nil
	m.Fixed["hires_upscaler"] = "model"
	if _, err := Resolve(m, dir, Values{"hires": true}, nil, 1); err == nil {
		t.Fatal("model upscaler without a model passed")
	}
}
