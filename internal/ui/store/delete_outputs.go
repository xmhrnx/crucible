package store

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"crucible/internal/jobs"
)

// ValidateOutputs rejects the entire request if any path is stale or is
// a preview or upload rather than a completed output.
func (s *Store) ValidateOutputs(paths []string) error {
	want := make(map[string]bool, len(paths))
	for _, path := range paths {
		if path == "" || want[path] {
			return errors.New("invalid history selection")
		}
		want[path] = true
	}
	if len(want) == 0 {
		return errors.New("select an output first")
	}
	entries := s.Runner.History.Entries
	for i := len(entries) - 1; i >= 0; i-- {
		delete(want, entries[i].Path)
		if len(want) == 0 {
			return nil
		}
	}
	return errors.New("some outputs are no longer in history")
}

func (s *Store) DeleteOutput(path string) {
	s.Error(s.DeleteOutputs([]string{path}))
}

// DeleteOutputs keeps unreadable or locked outputs in history for retry.
func (s *Store) DeleteOutputs(paths []string) error {
	if err := s.ValidateOutputs(paths); err != nil {
		return err
	}
	removed := make(map[string]bool, len(paths))
	var first error
	for _, path := range paths {
		st, err := os.Lstat(path)
		if err == nil {
			if st.Mode().IsRegular() {
				err = os.Remove(path)
			} else {
				err = errors.New("expected a regular output file")
			}
		}
		if err != nil && !os.IsNotExist(err) {
			if first == nil {
				first = err
			}
			continue
		}
		removed[path] = true
	}
	if first != nil {
		first = fmt.Errorf("could not delete %d of %d outputs: %w", len(paths)-len(removed), len(paths), first)
	}
	if len(removed) == 0 {
		return first
	}
	r := s.Runner
	err := r.History.RemoveMany(removed)
	if removed[s.Viewing] {
		s.Viewing = ""
	}
	if removed[s.LastOutput] {
		s.LastOutput = LatestImage(r.History.Entries)
	}
	for _, j := range r.Recent {
		j.Outputs = slices.DeleteFunc(j.Outputs, func(o jobs.Output) bool { return removed[o.Path] })
	}
	s.NotifyWeb()
	return errors.Join(first, err)
}
