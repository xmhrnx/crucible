// Package run is the Create screen: the form built from the manifest's
// inputs on the left, the stage with previews, results and the mask
// painter on the right.
package run

import (
	"fmt"
	"path/filepath"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
)

// submit plans jobs from the form and queues them. now puts them at the
// front of the queue (Run); otherwise they go to the end (Queue).
func submit(s *store.Store, f *store.Form, now bool) error {
	e := s.FreshEntry(f.Path)
	if e == nil {
		return fmt.Errorf("the manifest is gone")
	}
	if issues := manifest.Validate(e.Doc, true); issues.HasErrors() {
		return fmt.Errorf("the manifest has errors; fix them in the editor first")
	}
	vals := f.Values.Clone()
	if err := writeMasks(s, f, vals); err != nil {
		return err
	}
	planned, err := jobs.Plan(e.Doc, vals)
	if err != nil {
		return err
	}
	if now && len(s.Runner.Queue) > 0 {
		s.Runner.Queue = append(planned, s.Runner.Queue...)
		s.Runner.Enqueue()
	} else {
		s.Runner.Enqueue(planned...)
	}
	s.Viewing = ""
	s.Painting = false
	return nil
}

// writeMasks rasterizes painted masks at the first input image's size
// and puts their paths into the values.
func writeMasks(s *store.Store, f *store.Form, vals jobs.Values) error {
	for _, in := range f.Manifest.Inputs {
		if in.Type != manifest.TypeMask {
			continue
		}
		m := f.Masks[in.For]
		if m.Empty() {
			vals[in.ID] = ""
			continue
		}
		iv, _ := vals[in.For].(jobs.ImageValue)
		files, _ := jobs.ExpandImages(iv)
		if len(files) == 0 {
			return fmt.Errorf("paint the mask on an input image")
		}
		size, err := jobs.ImageSize(files[0])
		if err != nil {
			return err
		}
		p := filepath.Join(s.TempDir(), fmt.Sprintf("mask-%s-%d.png", in.ID, time.Now().UnixNano()))
		if err := m.WritePNG(p, size.X, size.Y); err != nil {
			return err
		}
		vals[in.ID] = p
	}
	return nil
}

// missing returns why the form can't run yet, or "".
func missing(s *store.Store, f *store.Form) string {
	if items := s.Missing(s.Entry(f.Path)); len(items) > 0 {
		return "Download the model files first"
	}
	for _, in := range f.Manifest.Inputs {
		if !jobs.Visible(in, f.Values) {
			continue
		}
		switch in.Type {
		case manifest.TypeImage:
			iv, _ := f.Values[in.ID].(jobs.ImageValue)
			if in.Required && len(iv.Paths) == 0 && iv.Folder == "" {
				return "Add an input image"
			}
		case manifest.TypeText:
			if s, _ := f.Values[in.ID].(string); in.Required && s == "" {
				return "Fill in " + in.DisplayLabel()
			}
		}
	}
	return ""
}
