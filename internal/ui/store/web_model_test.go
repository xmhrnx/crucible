package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

func TestWebSampling(t *testing.T) {
	dir := t.TempDir()
	m := manifest.Template("sdxl")
	m.Components.Model.Path = manifest.File("model.ckpt")
	if err := os.WriteFile(filepath.Join(dir, "model.ckpt"), make([]byte, 2048), 0600); err != nil {
		t.Fatal(err)
	}
	m.Fixed = map[string]any{"sample_method": "euler"}
	m.Inputs = []manifest.Input{{ID: "noise", Label: "Schedule", Type: manifest.TypeEnum, Bind: manifest.Bind{"scheduler"}, Advanced: true, Options: []manifest.EnumOption{{Value: "simple"}}}}
	m.Presets = []manifest.Preset{{Name: "alternate", Values: map[string]any{"sampler": "heun", "noise": "karras"}}}
	doc := &manifest.Doc{Manifest: m, Path: filepath.Join(dir, "model.json")}
	var err error
	doc.Raw, err = manifest.Save(doc.Path, m)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{Entries: []*library.Entry{{Doc: doc}}, forms: map[string]*Form{}, Runner: &jobs.Runner{Paused: true, State: jobs.WorkerReady}}
	h := NewWebHost(s)
	id := webID(doc.Path)
	d, err := h.Model(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Fields) != 2 || string(d.Values["sampler"]) != `"euler"` || string(d.Values["noise"]) != `"simple"` {
		t.Fatal("wrong sampling defaults")
	}
	for _, field := range d.Fields {
		want := engine.SamplingChoices(m.Backend, field.Bind)
		if field.Advanced || !slices.EqualFunc(field.Options, want, func(o webui.Option, v string) bool { return o.Value == v }) {
			t.Errorf("incomplete %s choices", field.ID)
		}
	}
	v, err := h.Preset(id, "alternate")
	if err != nil || string(v["sampler"]) != `"heun"` || string(v["noise"]) != `"karras"` {
		t.Fatalf("preset: %s, %v", v, err)
	}
	v["sampler"] = json.RawMessage(`"lms"`)
	if _, err := h.Run(webui.RunRequest{Model: id, Values: v}); err != nil {
		t.Fatal(err)
	}
	if len(s.Runner.Queue) != 1 {
		t.Fatal("job was not queued")
	}
	if got := s.Runner.Queue[0].Params; got.SampleMethod != "lms" || got.Scheduler != "karras" {
		t.Fatalf("job lost selections: %s, %s", got.SampleMethod, got.Scheduler)
	}
}
