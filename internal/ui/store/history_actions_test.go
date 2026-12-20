package store

import (
	"encoding/json"
	"slices"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/settings"
)

func TestHistoryActionsKeepParametersSeparate(t *testing.T) {
	cfg, err := settings.LoadMobile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{Active: "current", Settings: cfg, forms: map[string]*Form{}}
	for _, path := range []string{"current", "source"} {
		m := webTestManifest()
		m.ID = path
		m.Inputs = append(m.Inputs, manifest.Input{ID: "seed", Type: manifest.TypeSeed})
		s.Entries = append(s.Entries, &library.Entry{Doc: &manifest.Doc{Path: path, Manifest: m}})
	}
	f := s.ActiveForm()
	seed := jobs.SeedValue{Seed: 11, Mode: "fixed"}
	f.Set("prompt", "current prompt")
	f.Set("seed", seed)
	f.SetImages(jobs.ImageValue{Mode: engine.ModeBatch, Folder: "old", Paths: []string{"old.png"}})
	s.Viewing, s.Painting = "old.png", true
	if err := s.UseAsInput("result.png"); err != nil {
		t.Fatal(err)
	}
	if v := f.Images(); !slices.Equal(v.Paths, []string{"result.png"}) || v.Folder != "" || v.Mode != engine.ModeSingle || s.Painting || s.Viewing != "" {
		t.Fatalf("failed to replace input: %+v", v)
	}
	rec := jobs.Record{ManifestPath: "source", Seed: 42, Values: map[string]json.RawMessage{"prompt": json.RawMessage(`"past prompt"`)}}
	replay, err := s.RecordForm(rec)
	if err != nil {
		t.Fatal(err)
	}
	if replay.Path != "source" || replay.Values["prompt"] != "past prompt" || replay.Values["seed"] != (jobs.SeedValue{Seed: 42, Mode: "fixed"}) {
		t.Fatalf("replay: %+v", replay.Values)
	}
	if s.ActiveForm() != f || f.Values["prompt"] != "current prompt" || f.Values["seed"] != seed {
		t.Fatalf("history action changed the active form: %+v", s.ActiveForm())
	}
	if err := s.RestoreRecord(rec); err != nil {
		t.Fatal(err)
	}
	if s.Active != "source" || s.ActiveForm().Values["prompt"] != "past prompt" || s.ActiveForm().Values["seed"] != replay.Values["seed"] {
		t.Fatal("Use params did not restore the record")
	}
}
