package store

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"crucible/internal/engine"
	"crucible/internal/jobs"
)

// RestoreFromPNG reads the job record in an output PNG and puts its
// values into that manifest's form.
func (s *Store) RestoreFromPNG(path string) error {
	rec, err := jobs.ReadRecord(path)
	if err != nil {
		return err
	}
	return s.RestoreRecord(rec)
}

// RestoreRecord uses the saved parameters directly, including those of
// videos, which have a history record but no embedded PNG metadata.
func (s *Store) RestoreRecord(rec jobs.Record) error {
	f, err := s.RecordForm(rec)
	if err != nil {
		return err
	}
	s.Select(f.Path)
	s.ActiveForm().Replace(f.Values)
	s.Go(ScreenRun)
	return nil
}

// RecordForm builds a separate form for replay. Running an old job should
// not change the model, prompt or settings the user is currently editing.
func (s *Store) RecordForm(rec jobs.Record) (*Form, error) {
	e := s.Entry(rec.ManifestPath)
	if e == nil {
		for _, x := range s.Entries {
			if x.Doc.Manifest != nil && x.Doc.Manifest.ID == rec.ManifestID {
				e = x
				break
			}
		}
	}
	if e == nil {
		return nil, fmt.Errorf("the manifest %q that made this output isn't in the library", rec.ManifestID)
	}
	if e.Doc.Manifest == nil {
		return nil, fmt.Errorf("cannot restore parameters: invalid manifest %q", e.Doc.Path)
	}
	f := newForm(&manifestEntry{path: e.Doc.Path, m: e.Doc.Manifest, raw: string(e.Doc.Raw)})
	vals, err := jobs.DecodeValues(f.Manifest, rec.Values)
	if err != nil {
		return nil, err
	}
	for _, in := range f.Manifest.Inputs {
		if in.Type == "seed" {
			vals[in.ID] = jobs.SeedValue{Seed: rec.Seed, Mode: "fixed"}
		}
	}
	f.Values = vals
	return f, nil
}

// UseAsInput replaces the active image or appends a video reference. The file may come from a
// different model or a manifest that no longer exists.
func (s *Store) UseAsInput(path string) error {
	f := s.ActiveForm()
	if f == nil {
		return fmt.Errorf("choose a model with an image input first")
	}
	if IsVideo(path) {
		for _, in := range f.Manifest.Inputs {
			if in.Bind.First() != "ref_videos" {
				continue
			}
			iv, _ := f.Values[in.ID].(jobs.ImageValue)
			if in.MaxRefs > 0 && len(iv.Paths) >= in.MaxRefs {
				return fmt.Errorf("up to %d video references", in.MaxRefs)
			}
			iv.Mode = engine.ModeMultiRef
			iv.Paths = append(slices.Clone(iv.Paths), path)
			f.Set(in.ID, iv)
			f.Rev++
			s.Viewing, s.Painting = "", false
			s.Go(ScreenRun)
			return nil
		}
		return fmt.Errorf("choose a model with a video reference input first")
	}
	in, ok := f.ImageInput()
	if !ok {
		return fmt.Errorf("%s has no image input", f.Manifest.Name)
	}
	if path == "" {
		return fmt.Errorf("choose an image to use as input")
	}
	iv := f.Images()
	iv.Paths, iv.Folder, iv.PerImage = []string{path}, "", nil
	if iv.Mode == "" || iv.Mode == engine.ModeBatch {
		iv.Mode = engine.ModeSingle
		if len(in.Modes) > 0 && !slices.Contains(in.Modes, iv.Mode) {
			iv.Mode = in.Modes[0]
		}
	}
	f.SetImages(iv)
	delete(f.Masks, in.ID)
	f.Rev++
	s.Viewing, s.Painting = "", false
	s.Go(ScreenRun)
	return nil
}

// RecordJSON pretty-prints a record for display.
func RecordJSON(rec jobs.Record) string {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// DeleteOutput removes an output's file and its history entry.
func (s *Store) DeleteOutput(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		s.Error(err)
		return
	}
	if err := s.Runner.History.Remove(path); err != nil {
		s.Error(err)
	}
	if s.Viewing == path {
		s.Viewing = ""
	}
	if s.LastOutput == path {
		s.LastOutput = LatestImage(s.Runner.History.Entries)
	}
}
