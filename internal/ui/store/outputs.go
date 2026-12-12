package store

import (
	"encoding/json"
	"fmt"
	"os"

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
		return fmt.Errorf("the manifest %q that made this output isn't in the library", rec.ManifestID)
	}
	f := s.Form(e)
	if f == nil {
		return fmt.Errorf("cannot restore parameters: invalid manifest %q", e.Doc.Path)
	}
	vals, err := jobs.DecodeValues(f.Manifest, rec.Values)
	if err != nil {
		return err
	}
	for _, in := range f.Manifest.Inputs {
		if in.Type == "seed" {
			vals[in.ID] = jobs.SeedValue{Seed: rec.Seed, Mode: "fixed"}
		}
	}
	f.Replace(vals)
	s.Select(e.Doc.Path)
	s.Screen = ScreenRun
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
