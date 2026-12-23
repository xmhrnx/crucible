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

func TestHistorySelectionPlansOneJobPerImage(t *testing.T) {
	dir := t.TempDir()
	m := webTestManifest()
	m.Architecture = "sdxl"
	doc := &manifest.Doc{Path: "current", Manifest: m}
	s := &Store{Active: doc.Path, Entries: []*library.Entry{{Doc: doc}}, forms: map[string]*Form{}}
	f := s.ActiveForm()
	paths := []string{filepath.Join(dir, "b.png"), filepath.Join(dir, "a.png")}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f.Set("prompt", "new prompt")
	f.Set("mask", "stale.png")
	f.SetImages(jobs.ImageValue{Mode: engine.ModeSingle, Folder: "old", PerImage: map[string]jobs.ImageOverride{paths[0]: {Prompt: "stale"}}})
	if err := s.UseAsInputs(paths); err != nil {
		t.Fatal(err)
	}
	if iv := f.Images(); iv.Mode != engine.ModeBatch || !slices.Equal(iv.Paths, paths) || iv.Folder != "" || iv.PerImage != nil || f.Values["mask"] != "" {
		t.Fatalf("batch %+v", iv)
	}
	planned, _, err := jobs.Plan(doc, f.Values)
	if err != nil || len(planned) != 2 {
		t.Fatalf("planned %d jobs: %v", len(planned), err)
	}
	for i, j := range planned {
		if j.Params.Prompt != "new prompt" || j.Params.InitImage != paths[i] {
			t.Fatalf("job %d: prompt %q, input %s", i, j.Params.Prompt, j.Params.InitImage)
		}
	}
	rev := f.Rev
	f.Manifest.Inputs[1].Modes = []engine.Mode{engine.ModeSingle}
	for _, bad := range [][]string{nil, paths, {"a.png", "clip.mp4"}} {
		if err := s.UseAsInputs(bad); err == nil || f.Rev != rev || !slices.Equal(f.Images().Paths, paths) {
			t.Fatalf("unexpected change for %v", bad)
		}
	}
	f.Manifest.Inputs[1].Modes = []engine.Mode{engine.ModeMultiRef}
	f.Manifest.Inputs[1].MaxRefs = 2
	if err := s.UseAsInputs(paths); err != nil || f.Images().Mode != engine.ModeMultiRef {
		t.Fatalf("references: %v", err)
	}
	if err := s.UseAsInputs(append(paths, "extra.png")); err == nil || len(f.Images().Paths) != 2 {
		t.Fatal("silently truncated selection")
	}
}

func TestDeleteOutputsValidatesBeforeRemovingAndRewritesOnce(t *testing.T) {
	dir := t.TempDir()
	h, err := jobs.OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{Runner: &jobs.Runner{History: h}}
	add := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := h.Add(jobs.HistoryEntry{Path: p}); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b, c := add("one.png"), add("two.mp4"), add("three.png")
	before := h.Revision()
	s.LastOutput, s.Viewing = c, b
	s.Runner.Recent = []*jobs.Job{{Outputs: []jobs.Output{{Path: a}, {Path: b}, {Path: c}}}}
	for _, bad := range [][]string{{a, a}, {a, filepath.Join(dir, "history.jsonl")}, nil} {
		if err := s.DeleteOutputs(bad); err == nil {
			t.Fatal("invalid selection accepted")
		}
		if _, err := os.Stat(a); err != nil || h.Revision() != before {
			t.Fatal("partial deletion on invalid request")
		}
	}
	if err := s.DeleteOutputs([]string{b, c}); err != nil {
		t.Fatal(err)
	}
	if h.Revision() != before+1 || len(h.Entries) != 1 || s.LastOutput != a || s.Viewing != "" || len(s.Runner.Recent[0].Outputs) != 1 {
		t.Fatal("history and previews out of sync")
	}
	for _, p := range []string{b, c} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("still present %q", p)
		}
	}
	reopened, err := jobs.OpenHistory(dir)
	if err != nil || len(reopened.Entries) != 1 || reopened.Entries[0].Path != a {
		t.Fatalf("history after reopen: %v %v", reopened, err)
	}
	if err := h.Add(jobs.HistoryEntry{Path: dir}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteOutputs([]string{dir, a}); err == nil || len(h.Entries) != 1 || h.Entries[0].Path != dir {
		t.Fatal("failed deletion should remain in history")
	}
}
