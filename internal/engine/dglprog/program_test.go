package dglprog

import (
	"os"
	"strings"
	"testing"

	"crucible/internal/engine"
)

func load(t *testing.T) *Program {
	t.Helper()
	src, err := os.ReadFile("testdata/sd1.dgl")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVarsAndInputs(t *testing.T) {
	p := load(t)
	if p.Var("seed") != "3" || len(p.Inputs()) != 0 {
		t.Fatalf("seed %q inputs %v", p.Var("seed"), p.Inputs())
	}
	if err := p.SetVar("seed", "9"); err != nil || p.Var("seed") != "9" {
		t.Fatalf("set seed: %v", err)
	}
	if _, err := Parse("fn other() {\n}\n"); err == nil {
		t.Fatal("a program without main parsed")
	}
}

func TestStages(t *testing.T) {
	p := load(t)
	err := p.ApplyStages([]engine.Stage{{UntilStep: 10, CFGScale: 1, SampleMethod: "euler_a"}, {CFGScale: 5}})
	if err != nil {
		t.Fatal(err)
	}
	s := p.String()
	for _, want := range []string{
		"cfg(pos, neg, scale = 1.0)", "cfg(pos, neg, scale = 5.0)",
		`sample(start, sigmas[0:math::min(10, crucible_steps_1) + 1]`, `method = "euler_a"`,
		"sample(crucible_latent_3, sigmas[math::min(10, crucible_steps_1):crucible_steps_1 + 1]", "method = method",
		"latent = crucible_latent_5",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(s, "latent = sample(start, sigmas, predict = guided") {
		t.Error("the original sampling call is still there")
	}
}

func TestClipStrengths(t *testing.T) {
	p, err := Parse(strings.Join([]string{
		"fn main() {",
		`    lora_0 = load_lora("a.safetensors")`,
		`    model_0 = apply_lora(base_model, lora_0, weight = 0.8, mode = "auto")`,
		`    text_0 = apply_lora(base_text, lora_0, weight = 0.8, mode = "auto")`,
		`    lora_1 = load_lora("b.safetensors")`,
		`    text_1 = apply_lora(text_0, lora_1, weight = 1.0, mode = "auto")`,
		"}",
	}, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	clip := 0.25
	p.ApplyClipStrengths([]engine.LoRA{{Strength: 0.8, ClipStrength: &clip}, {Strength: 1}})
	s := p.String()
	if !strings.Contains(s, "text_0 = apply_lora(base_text, lora_0, weight = 0.25, mode") ||
		!strings.Contains(s, "model_0 = apply_lora(base_model, lora_0, weight = 0.8,") ||
		!strings.Contains(s, "text_1 = apply_lora(text_0, lora_1, weight = 1.0,") {
		t.Fatal(s)
	}
}

func TestDetailers(t *testing.T) {
	p := load(t)
	job := engine.Params{Prompt: "a portrait", NegativePrompt: "blurry", SampleSteps: 20, CFGScale: 7, SampleMethod: "dpm++2m", Scheduler: "karras"}
	err := p.ApplyDetailers([]engine.Detailer{
		{Enabled: true, Detector: "face.safetensors", Prompt: `detailed "face"`},
		{Enabled: false, Detector: "hand.safetensors"},
		{Enabled: true, Detector: "hand.safetensors", Dilate: -1},
	}, job)
	if err != nil {
		t.Fatal(err)
	}
	s := p.String()
	for _, want := range []string{
		`load_detector("face.safetensors")`, `load_detector("hand.safetensors")`,
		`encode_prompt(text, "detailed \"face\"", width = 512, height = 512, clip_skip = -1)`,
		`encode_prompt(text, "blurry", width = 512, height = 512, clip_skip = -1)`,
		"seed = seed + 1000", "seed = seed + 2000",
		"base = vae_to_unet_latents(vae, vae_encode(", "patch = vae_decode(vae, unet_to_vae_latents(vae, latent))",
		`scheduler = "karras"`, `method = "dpm++2m"`, "math::floor(count * 0.4)",
		"detections::box_masks(image, crucible_selected",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Count(s, "load_detector(") != 2 {
		t.Error("a disabled detailer ran")
	}
	if strings.Contains(s, "return {image = image,") {
		t.Error("the program still returns the undetailed image")
	}
}

func TestLiteralOptions(t *testing.T) {
	got := literalOptions(splitTop(`circular_x = false, concat = inpaint_condition, guidance = 3.5, ref_latents = [reference_latent_0], names = ["a", "b"], prediction = "auto"`))
	if got != `, circular_x = false, guidance = 3.5, names = ["a", "b"], prediction = "auto"` {
		t.Fatal(got)
	}
	if fromVAE("dit_to_vae_latents") != "vae_to_dit_latents" || fromVAE("unet_to_vae_latents") != "vae_to_unet_latents" {
		t.Fatal("latent conversions")
	}
}
