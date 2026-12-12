package fit

import (
	"strings"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/hwinfo"
	"crucible/internal/manifest"
)

func dl(name string, size int64) *manifest.Download {
	return &manifest.Download{URL: "https://h.co/r/resolve/main/" + name, Size: size}
}

func minimax(dit int64, opts *engine.Options) *manifest.Manifest {
	return &manifest.Manifest{Architecture: "minimax-h3-image", EngineOptions: opts, Components: manifest.Components{
		DiffusionModel: &manifest.Component{Download: dl("dit.gguf", dit)},
		VAE:            manifest.One(manifest.Component{Download: dl("vae.safetensors", 1_170_000_000)}),
		TextEncoders:   []manifest.TextEncoder{{Role: "llm", Download: dl("te.gguf", 18_220_000_000)}},
	}}
}

func titles(r Report) string {
	var t []string
	for _, n := range r.Notes {
		t = append(t, n.Title)
	}
	return strings.Join(t, "; ")
}

func TestFit(t *testing.T) {
	manifest.SetEnv(manifest.Env{Accelerator: "cuda", ModelsDir: t.TempDir()})
	defer manifest.SetEnv(manifest.Env{})
	rtx5070 := hwinfo.Info{Accelerator: "cuda", VRAM: 12199 << 20, RAM: 32 * gb}

	// The 12 GB card with Q5_K MiniMax: the DiT doesn't fit alone.
	r := Check(minimax(13_930_000_000, nil), "", rtx5070, 1760, 2368)
	if r.Worst != Warning || !strings.Contains(titles(r), "only partly fits") {
		t.Fatalf("5070 Q5: %v (%s)", r.Worst, titles(r))
	}
	t.Logf("5070: %s", titles(r))
	mac := hwinfo.Info{Accelerator: "metal", Unified: true, RAM: 48 * gb, VRAM: hwinfo.MetalBudget(48 * gb)}
	manifest.SetEnv(manifest.Env{Accelerator: "metal", ModelsDir: t.TempDir()})
	r = Check(minimax(13_930_000_000, &engine.Options{DisableSegmentedCompute: true}), "", mac, 1024, 1024)
	if r.Worst == Error {
		t.Fatalf("48 GB mac fits the DiT alone: %s", titles(r))
	}
	t.Logf("48 GB mac: %s", titles(r))
	small := hwinfo.Info{Accelerator: "metal", Unified: true, RAM: 16 * gb, VRAM: hwinfo.MetalBudget(16 * gb)}
	r = Check(minimax(11_430_000_000, nil), "", small, 1024, 1024)
	if r.Worst != Error || !strings.Contains(titles(r), "Not enough system memory") {
		t.Fatalf("16 GB mac: %s", titles(r))
	}
	sdxl := &manifest.Manifest{Architecture: "sdxl", Components: manifest.Components{Model: &manifest.Component{Download: dl("sdxl.safetensors", 6_940_000_000)}}}
	r = Check(sdxl, "", hwinfo.Info{Accelerator: "cuda", VRAM: 24 * gb, RAM: 32 * gb}, 1024, 1024)
	if r.Worst != OK {
		t.Fatalf("sdxl 24 GB: %s", titles(r))
	}
}

func TestUnmeasuredModel(t *testing.T) {
	r := Check(manifest.Template("hunyuan-video-1.5"), t.TempDir(), hwinfo.Info{Accelerator: "cuda", VRAM: 24 * gb, RAM: 32 * gb}, 1280, 720)
	if strings.Contains(titles(r), "Fits") || !strings.Contains(titles(r), "Working memory unknown") {
		t.Fatalf("unexpected fit estimate: %s", titles(r))
	}
}
