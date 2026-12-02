package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crucible/internal/engine"
)

func TestMLXChecks(t *testing.T) {
	m := Template("flux-dev")
	m.ID = "t"
	m.Backend = "mlx"
	m.Components = Components{}
	is := Semantic(m)
	if !strings.Contains(fmt.Sprint(is), "mlx_model") {
		t.Errorf("no model and no mlx_model should be an error, got:\n%v", is)
	}

	m.EngineOptions.MLXModel = "dev"
	m.EngineOptions.Quantize = 7
	m.Stages = []engine.Stage{{CFGScale: 2}}
	is = Semantic(m)
	if s := fmt.Sprint(is); !strings.Contains(s, "quantize") || !strings.Contains(s, "stages") {
		t.Errorf("quantize 7 and stages should be errors, got:\n%v", is)
	}

	m.EngineOptions.Quantize = 4
	m.Stages = nil
	if is := Semantic(m); is.HasErrors() {
		t.Errorf("a named mflux model should validate:\n%v", is)
	}

	m.Architecture = "sdxl"
	if is := Semantic(m); !strings.Contains(fmt.Sprint(is), "MLX backend runs") {
		t.Errorf("sdxl on mlx should be an error, got:\n%v", is)
	}
}

func TestMLXModelFolder(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "flux-dev-4bit")
	m := Template("flux-dev")
	m.ID, m.Backend = "t", "mlx"
	m.Components = Components{Model: &Component{Path: File("./flux-dev-4bit")}}
	for _, sub := range []string{"transformer", "text_encoder", "vae"} {
		if err := os.MkdirAll(filepath.Join(folder, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if sub != "vae" {
			if err := os.WriteFile(filepath.Join(folder, sub, "0.safetensors"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if is := CheckFiles(m, dir); !strings.Contains(fmt.Sprint(is), "files in vae/") {
		t.Errorf("an empty vae/ should be an error, got:\n%v", is)
	}
	if err := os.WriteFile(filepath.Join(folder, "vae", "0.safetensors"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if is := CheckFiles(m, dir); is.HasErrors() {
		t.Errorf("a complete model folder should pass:\n%v", is)
	}
	file := filepath.Join(dir, "model.safetensors")
	if err := os.WriteFile(file, make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Components.Model.Path = File("./model.safetensors")
	if is := CheckFiles(m, dir); !strings.Contains(fmt.Sprint(is), "model folder") {
		t.Errorf("a single file should be an error, got:\n%v", is)
	}
}

// Files only the other backends use stay in the manifest but aren't
// checked on MLX.
func TestMLXIgnoresOtherComponents(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "qwen")
	for _, sub := range []string{"transformer", "text_encoder", "vae"} {
		if err := os.MkdirAll(filepath.Join(folder, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, sub, "0.safetensors"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := Template("qwen-image")
	m.ID, m.Backend = "t", "mlx"
	m.EngineOptions.MLXModel = "qwen-image-2.1"
	m.Components.Model = &Component{Path: File("./qwen")}
	m.Components.DiffusionModel = nil
	m.Components.VAE = One(Component{Path: File("./missing-vae.safetensors")})
	m.Components.TextEncoders = []TextEncoder{{Role: "llm", Path: File("./missing-te.gguf")}}
	if is := append(Semantic(m), CheckFiles(m, dir)...); len(is) > 0 {
		t.Errorf("an MLX manifest shouldn't report the other backends' files:\n%v", is)
	}
	m.Backend = "sdcpp"
	if is := CheckFiles(m, dir); !strings.Contains(fmt.Sprint(is), "missing-vae") {
		t.Errorf("on stable-diffusion.cpp the VAE is checked again, got:\n%v", is)
	}
}

// A diffusion model the editor moved into components.model is read back
// as the diffusion model.
func TestModelPathOnDiTIsDiffusionModel(t *testing.T) {
	raw := []byte(`{"schema_version":1,"id":"q","name":"q","architecture":"qwen-image-edit","tasks":["edit"],
		"components":{"model":{"path":"./qwen-image-2.1-Q8_0.gguf"}},"inputs":[]}`)
	m, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.Components.Model != nil || m.Components.DiffusionModel == nil || m.Components.DiffusionModel.Path.String() != "./qwen-image-2.1-Q8_0.gguf" {
		t.Errorf("got model %v, diffusion_model %v", m.Components.Model, m.Components.DiffusionModel)
	}
	sd := []byte(`{"schema_version":1,"id":"s","name":"s","architecture":"sdxl","tasks":["generate"],
		"components":{"model":{"path":"./sdxl.safetensors"}},"inputs":[]}`)
	if m, _ := Parse(sd); m.Components.Model == nil {
		t.Error("an SDXL checkpoint must stay a checkpoint")
	}
}
