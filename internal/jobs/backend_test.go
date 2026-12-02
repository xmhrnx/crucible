package jobs

import (
	"testing"

	"crucible/internal/manifest"
)

func TestBackendOf(t *testing.T) {
	mk := func(backend, path string) *Job {
		return &Job{Manifest: &manifest.Manifest{Backend: backend,
			Components: manifest.Components{DiffusionModel: &manifest.Component{Path: manifest.File(path)}}}}
	}
	cases := []struct{ backend, path, want string }{
		{"", "a.gguf", "sdcpp"},
		{"sdcpp", "a.safetensors", "sdcpp"},
		{"torch", "a.safetensors", "torch"},
		{"torch", "a.GGUF", "torch-gguf"},
		{"mlx", "./flux-dev-4bit", "mlx"},
	}
	for _, c := range cases {
		if got := BackendOf(mk(c.backend, c.path)); got != c.want {
			t.Errorf("%s %s: got %s, want %s", c.backend, c.path, got, c.want)
		}
	}
}

func TestFamily(t *testing.T) {
	if family("torch-gguf") != family("torch") || family("mlx") == family("torch") || family("mlx") == family("sdcpp") {
		t.Error("torch and torch-gguf are one engine; mlx and sdcpp are their own")
	}
}

func TestLoadSpecDropsDuplicateVision(t *testing.T) {
	dir := t.TempDir()
	m := &manifest.Manifest{Architecture: "minimax-h3-image", Components: manifest.Components{
		TextEncoders: []manifest.TextEncoder{
			{Role: "llm", Path: manifest.File(dir + "/te.gguf")},
			{Role: "llm_vision", Path: manifest.File(dir + "/te.gguf")},
		}}}
	spec, err := LoadSpec(m, dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := spec.Files["llm_vision"]; ok {
		t.Fatalf("llm_vision kept: %v", spec.Files)
	}
}
