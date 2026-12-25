package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/remote"
)

// RestoreFromPNG reads the job record in an output PNG and puts its
// values into that manifest's form.
func (s *Store) RestoreFromPNG(path string) error {
	rec, err := jobs.ReadRecord(path)
	if err != nil {
		return err
	}
	// Embedded metadata is untrusted. Never let a dropped PNG select files for upload.
	if m := s.recordModel(rec.ManifestPath); m != nil {
		for _, in := range m.Entry.Doc.Manifest.Inputs {
			switch in.Type {
			case "image", "audio", "video", "mask":
				delete(rec.Values, in.ID)
			}
		}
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

// Before named sessions, history identified only the server and model.
// Resolve those records only if exactly one connected account matches.
func (s *Store) recordModel(path string) *remote.Model {
	if m := s.RemoteModel(path); m != nil || !strings.HasPrefix(path, "remote://") {
		return m
	}
	var match *remote.Model
	for _, m := range s.remoteModels {
		if m.LegacyPath == path {
			if match != nil {
				return nil
			}
			match = m
		}
	}
	return match
}

// RecordForm builds a separate form for replay. Running an old job should
// not change the model, prompt or settings the user is currently editing.
func (s *Store) RecordForm(rec jobs.Record) (*Form, error) {
	if strings.HasPrefix(rec.ManifestPath, "remote://") {
		m := s.recordModel(rec.ManifestPath)
		if m == nil {
			return nil, errors.New("connect to the matching remote model in Settings first")
		}
		rec.ManifestPath = m.Entry.Doc.Path
	}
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
	if m := s.RemoteModel(e.Doc.Path); m != nil {
		f.remoteDefaults = m.Defaults
	}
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
	return s.UseAsInputs([]string{path})
}

// UseAsInputs stages a complete selection without importing any saved settings.
func (s *Store) UseAsInputs(paths []string) error {
	if len(paths) == 0 {
		return errors.New("select an output first")
	}
	video := IsVideo(paths[0])
	for _, path := range paths {
		if path == "" {
			return errors.New("choose a file to use as input")
		}
		if IsVideo(path) != video {
			return errors.New("select images or videos separately to use as input")
		}
	}
	f := s.ActiveForm()
	if f == nil {
		return errors.New("choose a model with an image input first")
	}
	if video {
		for _, in := range f.Manifest.Inputs {
			if in.Bind.First() != "ref_videos" || !jobs.Visible(in, f.Values) {
				continue
			}
			iv, _ := f.Values[in.ID].(jobs.ImageValue)
			limit := in.MaxRefs
			if limit == 0 {
				caps, _ := engine.Lookup(f.Manifest.Architecture)
				limit = caps.MaxRefs
			}
			if limit > 0 && len(iv.Paths)+len(paths) > limit {
				return fmt.Errorf("up to %d video references", limit)
			}
			iv.Mode = engine.ModeMultiRef
			iv.Paths = append(slices.Clone(iv.Paths), paths...)
			f.Set(in.ID, iv)
			f.Rev++
			s.Viewing, s.Painting = "", false
			s.Go(ScreenRun)
			return nil
		}
		return errors.New("choose a model with a video reference input first")
	}
	in, ok := f.ImageInput()
	if !ok || !jobs.Visible(in, f.Values) {
		return fmt.Errorf("%s has no active image input", f.Manifest.Name)
	}
	iv := jobs.ImageValue{Mode: f.Images().Mode, Paths: slices.Clone(paths)}
	if len(paths) > 1 {
		switch {
		case slices.Contains(in.Modes, engine.ModeBatch):
			iv.Mode = engine.ModeBatch
		case slices.Contains(in.Modes, engine.ModeMultiRef):
			if len(paths) > max(in.MaxRefs, 1) {
				return fmt.Errorf("this model accepts up to %d reference images", max(in.MaxRefs, 1))
			}
			iv.Mode = engine.ModeMultiRef
		default:
			return errors.New("choose a model that supports batch images")
		}
	} else if iv.Mode == "" || iv.Mode == engine.ModeBatch {
		iv.Mode = engine.ModeSingle
		if len(in.Modes) > 0 && !slices.Contains(in.Modes, iv.Mode) {
			iv.Mode = in.Modes[0]
		}
	}
	f.SetImages(iv)
	delete(f.Masks, in.ID)
	if mask, ok := f.MaskInput(in.ID); ok {
		f.Set(mask.ID, "")
	}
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
