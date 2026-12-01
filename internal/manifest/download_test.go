package manifest

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadJSON(t *testing.T) {
	var c Component
	if err := json.Unmarshal([]byte(`{"download":"https://huggingface.co/a/b/resolve/main/x%20y.gguf"}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.Download.FileName() != "x y.gguf" {
		t.Fatalf("file name %q", c.Download.FileName())
	}
	b, _ := json.Marshal(c)
	if string(b) != `{"download":"https://huggingface.co/a/b/resolve/main/x%20y.gguf"}` {
		t.Fatalf("round trip: %s", b)
	}
	c.Download.Size = 5
	b, _ = json.Marshal(c)
	if !strings.Contains(string(b), `"size":5`) {
		t.Fatalf("object form: %s", b)
	}
}

func TestSlotsVariantsAndDownloads(t *testing.T) {
	m := &Manifest{Components: Components{
		DiffusionModel: &Component{
			Download: &Download{URL: "https://h.co/r/resolve/main/model-Q8_0.gguf"},
			Variants: map[string]*Variant{"metal": {Download: &Download{URL: "https://h.co/r/resolve/main/model-Q4_K.gguf"}}},
		},
		LoRAs: []LoRA{{ID: "style", Download: &Download{URL: "https://h.co/l/resolve/main/style.safetensors"}}},
	}}
	SetEnv(Env{Accelerator: "cuda", ModelsDir: "/models"})
	s := Slots(m)
	if got := s[0].Path.Files[0]; got != filepath.Join("/models", "diffusion_models", "model-Q8_0.gguf") || s[0].Variant != "" {
		t.Fatalf("cuda: %s %q", got, s[0].Variant)
	}
	if got := s[1].Path.Files[0]; got != filepath.Join("/models", "loras", "style.safetensors") {
		t.Fatalf("lora: %s", got)
	}
	SetEnv(Env{Accelerator: "metal", ModelsDir: "/models"})
	s = Slots(m)
	if got := s[0].Path.Files[0]; !strings.HasSuffix(got, "model-Q4_K.gguf") || s[0].Variant != "metal" {
		t.Fatalf("metal: %s %q", got, s[0].Variant)
	}
	var is Issues
	checkFileRefs(&is, "/x", PathSpec{}, nil, map[string]*Variant{"tpu": {Path: File("a")}})
	if len(is) == 0 {
		t.Fatal("unknown accelerator accepted")
	}
	SetEnv(Env{})
}
