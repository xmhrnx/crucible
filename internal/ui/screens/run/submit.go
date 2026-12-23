// Package run is the Create screen: the form built from the manifest's
// inputs on the left, the stage with previews, results and the mask
// painter on the right.
package run

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
)

// submit plans jobs from the form and queues them. now puts them at the
// front of the queue (Run); otherwise they go to the end (Queue).
func submit(s *store.Store, f *store.Form, now bool) error {
	planned, err := Plan(s, f)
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

// ValidateModel checks availability before a sequence starts and again
// when the step reaches the queue, in case the manifest changed.
func ValidateModel(s *store.Store, f *store.Form) error {
	if s.Mobile {
		if why := mobileRestriction(f); why != "" {
			return errors.New(why)
		}
	}
	e := s.FreshEntry(f.Path)
	if e == nil || e.Doc.Manifest == nil {
		return errors.New("the manifest is gone")
	}
	model := s.RemoteModel(f.Path)
	if f.IsRemote() && model == nil {
		return errors.New("reconnect to the remote model first")
	}
	if model != nil && model.Problem != "" {
		return errors.New(model.Problem)
	}
	if model == nil && manifest.Validate(e.Doc, true).HasErrors() {
		return errors.New("the manifest has errors; fix them in the editor first")
	}
	if f.Workflow && string(e.Doc.Raw) != f.Raw {
		return errors.New("the model has changed. Select it again before running")
	}
	return nil
}

// Plan uses the same manifest, mask and mobile rules for Create and Workflows.
func Plan(s *store.Store, f *store.Form) ([]*jobs.Job, error) {
	if err := ValidateModel(s, f); err != nil {
		return nil, err
	}
	e := s.Entry(f.Path)
	model := s.RemoteModel(f.Path)
	if f.Workflow {
		if why := missing(s, f); why != "" {
			return nil, errors.New(why)
		}
	}
	vals := f.Values.Clone()
	if !f.Workflow {
		if err := writeMasks(s, f, vals); err != nil {
			return nil, err
		}
	}
	var planned []*jobs.Job
	var skipped []string
	var err error
	if model != nil {
		planned, skipped, err = jobs.PlanRemote(e.Doc, vals, model)
	} else {
		planned, skipped, err = jobs.Plan(e.Doc, vals)
	}
	if err != nil {
		return nil, err
	}
	if s.Mobile {
		// Desktop manifests may contain absolute destination paths. Always
		// keep mobile results inside the app's persistent outputs directory.
		for _, j := range planned {
			m := *j.Manifest
			m.Output = nil
			j.Manifest = &m
		}
	}
	if len(skipped) > 0 {
		s.Toast(giode.ToastWarning, "Skipped %d image%s without a prompt: %s", len(skipped), plural(len(skipped)), fileList(skipped, 3))
	}
	return planned, nil
}

// fileList names up to n files, and how many more there are.
func fileList(paths []string, n int) string {
	names := make([]string, 0, n)
	for _, p := range paths[:min(n, len(paths))] {
		names = append(names, filepath.Base(p))
	}
	out := strings.Join(names, ", ")
	if len(paths) > n {
		out += fmt.Sprintf(" and %d more", len(paths)-n)
	}
	return out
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
			return errors.New("paint the mask on an input image")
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
	if m := s.RemoteModel(f.Path); m != nil {
		if m.Problem != "" {
			return m.Problem
		}
	} else if items := s.Missing(s.Entry(f.Path)); len(items) > 0 {
		return "Download the model files first"
	}
	for _, in := range f.Manifest.Inputs {
		if !jobs.Visible(in, f.Values) {
			continue
		}
		switch in.Type {
		case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage:
			iv, _ := f.Values[in.ID].(jobs.ImageValue)
			if in.Required && len(iv.Paths) == 0 && iv.Folder == "" {
				return "Add " + in.DisplayLabel()
			}
		case manifest.TypeText:
			if s, _ := f.Values[in.ID].(string); in.Required && s == "" {
				// Batch images with their own prompts run without the
				// form's; the ones without are skipped.
				if in.Bind.First() == "prompt" && jobs.UsesOwnPrompts(f.Images()) {
					continue
				}
				return "Fill in " + in.DisplayLabel()
			}
		}
	}
	return ""
}
