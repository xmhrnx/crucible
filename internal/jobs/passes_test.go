package jobs

import (
	"os"
	"path/filepath"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func TestResolvePasses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "face.pt"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	clip := 0.3
	m := &manifest.Manifest{
		Architecture: "sdxl",
		Components: manifest.Components{
			Detectors: []manifest.Detector{{ID: "face", Path: "face.pt"}},
			LoRAs:     []manifest.LoRA{{ID: "style", Path: "style.safetensors", ClipStrength: &clip}},
		},
		Stages:    []engine.Stage{{UntilStep: 12, CFGScale: 1}, {CFGScale: 4}},
		Detailers: []manifest.Detailer{{Detector: "face", Strength: 0.35}},
		Fixed:     map[string]any{"stages.1.sample_method": "dpm++2m"},
		Inputs: []manifest.Input{
			{ID: "detail", Type: manifest.TypeBool, Bind: manifest.Bind{"detailers.0.enabled"}},
			{ID: "until", Type: manifest.TypeInt, Bind: manifest.Bind{"stages.0.until_step"}},
			{ID: "loras", Type: manifest.TypeLoRAStack, Bind: manifest.Bind{"loras"}},
		},
	}
	vals := Values{"detail": false, "until": 15.0, "loras": []LoRAValue{{ID: "style", Path: "style.safetensors", Strength: 0.8, Enabled: true}}}
	p, err := Resolve(m, dir, vals, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Stages) != 2 || p.Stages[0].UntilStep != 15 || p.Stages[1].SampleMethod != "dpm++2m" {
		t.Fatalf("stages %+v", p.Stages)
	}
	if len(p.Detailers) != 1 || p.Detailers[0].Enabled || filepath.Base(p.Detailers[0].Detector) != "face.pt" || p.Detailers[0].Strength != 0.35 {
		t.Fatalf("detailers %+v", p.Detailers)
	}
	if len(p.LoRAs) != 1 || p.LoRAs[0].ClipStrength == nil || *p.LoRAs[0].ClipStrength != 0.3 {
		t.Fatalf("loras %+v", p.LoRAs)
	}
	if !p.NeedsProgram() {
		t.Fatal("stages and a separate clip strength need a program")
	}
	if m.Stages[0].UntilStep != 12 {
		t.Fatal("resolving changed the manifest's stages")
	}
}
