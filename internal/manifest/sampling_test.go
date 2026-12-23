package manifest

import (
	"bytes"
	"slices"
	"testing"

	"crucible/internal/engine"
)

func TestManifest_ForGeneration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, backend        string
		samplers, schedulers []string
	}{
		{"implicit native", "", engine.Samplers, engine.Schedulers},
		{"native", "sdcpp", engine.Samplers, engine.Schedulers},
		{"torch", "torch", slices.Concat(engine.Samplers, engine.TorchSamplers), slices.Concat(engine.Schedulers, engine.TorchSchedulers)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Manifest{Architecture: "sdxl", Backend: tt.backend, Fixed: map[string]any{"scheduler": "karras", "sample_steps": 12}, Inputs: []Input{
				{ID: "method", Type: TypeEnum, Bind: Bind{"sample_method"}, Options: []EnumOption{{Value: "heun", Label: "Heun"}}, Advanced: true, VisibleIf: map[string]any{"use": true}},
				{ID: "scheduler", Type: TypeText, Bind: Bind{"prompt"}},
				{ID: "stage", Type: TypeEnum, Bind: Bind{"stages.0.sample_method"}, Default: "euler_a"},
				{ID: "upscaler", Type: TypeEnum, Bind: Bind{"hires_upscaler"}, Options: opts("latent")},
			}}
			before, err := Encode(m)
			if err != nil {
				t.Fatal(err)
			}
			got := m.ForGeneration()
			after, err := Encode(m)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("building a form edited the source")
			}
			if len(got.Inputs) != 5 || got.Fixed["scheduler"] != nil || got.Fixed["sample_steps"] != 12 {
				t.Fatalf("unexpected generated fields or fixed parameters: %v", got.Fixed)
			}
			for _, in := range got.Inputs {
				var choices []string
				var def string
				switch in.ID {
				case "method":
					choices, def = tt.samplers, "heun"
					if len(in.VisibleIf) > 0 || in.Options[slices.Index(choices, "heun")].Display() != "Heun" {
						t.Fatal("hidden sampler or lost label")
					}
				case "scheduler_2":
					choices, def = tt.schedulers, "karras"
				case "stage":
					choices, def = tt.samplers, "euler_a"
				case "scheduler":
					if in.Type != TypeText {
						t.Fatal("existing input id reused")
					}
					continue
				case "upscaler":
					if !slices.Equal(in.Options, opts("latent")) {
						t.Fatal("unrelated enum changed")
					}
					continue
				default:
					t.Fatalf("unexpected input %q", in.ID)
				}
				if in.Advanced || in.Default != def || !slices.EqualFunc(in.Options, choices, func(o EnumOption, v string) bool { return o.Value == v }) {
					t.Errorf("unexpected %q picker: %+v", in.ID, in)
				}
			}
		})
	}
}

func TestSamplingDoesNotAddUnsupportedControls(t *testing.T) {
	t.Parallel()
	for _, backend := range []string{"mlx", "remote"} {
		t.Run(backend, func(t *testing.T) {
			m := &Manifest{Architecture: "flux-dev", Backend: backend}
			if len(m.ForGeneration().Inputs) != 0 {
				t.Fatalf("unexpected choices on %s", backend)
			}
		})
	}
}

func TestSamplingWithoutOptions(t *testing.T) {
	t.Parallel()
	m := Template("sdxl")
	m.Components.Model.Path = File("model.safetensors")
	m.Inputs = []Input{{ID: "method", Type: TypeEnum, Bind: Bind{"sample_method"}, Default: "dpm++2m"}}
	m.Presets = []Preset{{Name: "Alternative", Values: map[string]any{"method": "lms", "scheduler": "karras"}}}
	raw, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	if issues := Validate(&Doc{Manifest: m, Raw: raw}, false); issues.HasErrors() {
		t.Fatal(issues)
	}
	m.Inputs[0].Default = "unknown"
	if !Semantic(m).HasErrors() {
		t.Fatal("accepted invalid default")
	}
	m.Inputs[0].Bind = Bind{"hires_upscaler"}
	raw, err = Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidateSchema(raw).HasErrors() {
		t.Fatal("unrelated enum lost its options requirement")
	}
}
