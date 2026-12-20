package editor

import (
	"slices"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func TestSamplingOptions(t *testing.T) {
	for _, tc := range []struct {
		bind        string
		base, extra []string
	}{
		{"sample_method", engine.Samplers, engine.TorchSamplers},
		{"stages.0.sample_method", engine.Samplers, engine.TorchSamplers},
		{"scheduler", engine.Schedulers, engine.TorchSchedulers},
		{"detailers.1.scheduler", engine.Schedulers, engine.TorchSchedulers},
	} {
		if !slices.Equal(engine.SamplingChoices("", tc.bind), tc.base) ||
			!slices.Equal(engine.SamplingChoices("torch", tc.bind), slices.Concat(tc.base, tc.extra)) {
			t.Errorf("incomplete options for %s", tc.bind)
		}
	}
	in := manifest.Input{Type: manifest.TypeEnum, Options: []manifest.EnumOption{{Value: "euler", Label: "Euler"}}}
	setBind(&in, "", "sample_method")
	if !slices.Equal(optionValues(in.Options), engine.Samplers) || in.Options[slices.Index(engine.Samplers, "euler")].Label != "Euler" {
		t.Fatal("selecting all replaced custom labels")
	}
	setSamplingOptions(&in, []string{"euler"})
	setSamplingDefault(&in, "euler_a")
	if len(in.Options) != 2 || in.Default != "euler_a" {
		t.Fatal("default missing from options")
	}
	setBind(&in, "", "scheduler")
	if in.Default != nil || !slices.Equal(optionValues(in.Options), engine.Schedulers) {
		t.Fatal("stale sampler after changing bind")
	}
}

func TestSamplingPickerLayout(t *testing.T) {
	sc := testEditor(t)
	layoutEditor(sc, editorWidth)
	d := sc.cur
	d.M.Inputs = []manifest.Input{{ID: "sampler", Label: "Sampler", Type: manifest.TypeEnum, Bind: manifest.Bind{"sample_method"}, Options: []manifest.EnumOption{{Value: "euler"}}, Default: "euler"}}
	d.Structural()
	d.openInputs()[0] = true
	sc.form.sections.Choose(inputs)
	for _, n := range layoutEditor(sc, editorWidth) {
		if n.Label == "Select all" {
			return
		}
	}
	t.Fatal("sampler picker missing")
}
