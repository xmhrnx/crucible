package store

import (
	"fmt"
	"path/filepath"
	"time"

	"crucible/internal/engine"
	"crucible/internal/fit"
	"crucible/internal/hwinfo"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

type fitCache struct {
	key    string
	report fit.Report
	at     time.Time
}

// Machine is the hardware fit warnings use: what was detected, with the
// GPU memory from Settings when set.
func (s *Store) Machine() hwinfo.Info {
	hw := s.HW
	if g := s.Settings.GPUMemoryGB; g > 0 {
		hw.VRAM = int64(g * (1 << 30))
	}
	return hw
}

// Fit estimates whether the form's model fits the machine at its size,
// rechecked at most every two seconds.
func (s *Store) Fit(f *Form) fit.Report {
	w, h := formSize(f)
	frames := 0
	for _, input := range f.Manifest.Inputs {
		if input.Bind.First() == "video_frames" {
			frames, _ = f.Values[input.ID].(int)
			break
		}
	}
	hw := s.Machine()
	key := fmt.Sprintf("%s|%dx%dx%d|%d|%s|%d", f.Path, w, h, frames, hw.VRAM, hw.Accelerator, f.Rev)
	if c, ok := s.fits[f.Path]; ok && c.key == key && time.Since(c.at) < 2*time.Second {
		return c.report
	}
	r := fit.CheckClip(f.Manifest, filepath.Dir(f.Path), hw, w, h, frames)
	if s.fits == nil {
		s.fits = map[string]fitCache{}
	}
	s.fits[f.Path] = fitCache{key, r, time.Now()}
	return r
}

// formSize is the output size the form asks for, or the architecture's
// default.
func formSize(f *Form) (int, int) {
	for _, in := range f.Manifest.Inputs {
		if in.Type != manifest.TypeSize {
			continue
		}
		if w, h, ok := jobs.ParseSize(fmt.Sprint(f.Values[in.ID])); ok {
			return w, h
		}
	}
	caps, _ := engine.Lookup(f.Manifest.Architecture)
	if w, h, ok := jobs.ParseSize(caps.DefaultSize); ok {
		return w, h
	}
	return 1024, 1024
}
