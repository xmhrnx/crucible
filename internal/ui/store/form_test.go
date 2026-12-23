package store

import (
	"encoding/json"
	"slices"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
)

func TestSamplingAcrossForms(t *testing.T) {
	for _, tt := range []struct{ name, backend, method, schedule string }{
		{"native", "sdcpp", "dpm++2m_sde_bt", "logit_normal"},
		{"torch", "torch", "res_multistep_ancestral_cfg_pp", "linear_quadratic"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := manifest.Template("sdxl")
			m.Backend = tt.backend
			m.Components.Model.Path = manifest.File("model.ckpt")
			m.Fixed = map[string]any{"sample_method": "euler_a"}
			m.Inputs = []manifest.Input{{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}}}
			doc := &manifest.Doc{Path: "model.json", Manifest: m}
			s := &Store{Active: doc.Path, Entries: []*library.Entry{{Doc: doc}}, forms: map[string]*Form{}}
			f := s.ActiveForm()
			if f.Values["sampler"] != "euler_a" || f.Values["scheduler"] != "default" {
				t.Fatalf("initial settings: %v", f.Values)
			}
			f.Set("sampler", tt.method)
			f.Set("scheduler", tt.schedule)
			planned, _, err := jobs.Plan(doc, f.Values)
			if err != nil || len(planned) != 1 {
				t.Fatalf("planning: %v", err)
			}
			if got := planned[0].Params; got.SampleMethod != tt.method || got.Scheduler != tt.schedule {
				t.Fatalf("selected values lost: %s/%s", got.SampleMethod, got.Scheduler)
			}
			record, err := jobs.NewRecord(planned[0], jobs.Output{}, tt.backend, "")
			if err != nil {
				t.Fatal(err)
			}
			restored, err := s.RecordForm(record)
			if err != nil {
				t.Fatal(err)
			}
			m.Presets = []manifest.Preset{{Name: "sampling", Values: jobs.PresetValues(f.Manifest, f.Values)}}
			if is := manifest.Semantic(m); is.HasErrors() {
				t.Fatal(is)
			}
			step := s.StepForm(doc.Path)
			if err := jobs.ApplyPreset(step.Manifest, step.Values, m.Presets[0]); err != nil {
				t.Fatal(err)
			}
			for _, form := range []*Form{step, restored} {
				if form.Values["sampler"] != tt.method || form.Values["scheduler"] != tt.schedule {
					t.Fatalf("restored %v", form.Values)
				}
				for _, id := range []string{"sampler", "scheduler"} {
					field, ok := form.Input(id)
					want := engine.SamplingChoices(tt.backend, field.Bind.First())
					if !ok || field.Advanced || !slices.EqualFunc(field.Options, want, func(o manifest.EnumOption, v string) bool { return o.Value == v }) {
						t.Errorf("incomplete %s choices", id)
					}
				}
			}
			f.ResetAll()
			if f.Values["sampler"] != "euler_a" || f.Values["scheduler"] != "default" {
				t.Fatalf("reset: %v", f.Values)
			}
			if len(m.Inputs) != 1 || m.Fixed["sample_method"] != "euler_a" {
				t.Fatal("form changed the file manifest")
			}
		})
	}
}

func TestSamplingAfterBackendSwitch(t *testing.T) {
	m := manifest.Template("sdxl")
	m.Backend = "torch"
	doc := &manifest.Doc{Path: "model.json", Manifest: m}
	s := &Store{Active: doc.Path, Entries: []*library.Entry{{Doc: doc}}, forms: map[string]*Form{}}
	f := s.ActiveForm()
	f.Set("sampler", "uni_pc")
	f.Set("scheduler", "karras")
	m.Backend = "sdcpp"
	var err error
	doc.Raw, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	updated := s.ActiveForm()
	if updated.Values["sampler"] != "dpm++2m" || updated.Values["scheduler"] != "karras" {
		t.Fatal(updated.Values)
	}
}
