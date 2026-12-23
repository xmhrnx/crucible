package fields

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/jobs"
)

func jobsImageTypes() []string { return []string{"png", "jpg", "jpeg", "webp"} }

func (f *imageField) value() jobs.ImageValue {
	v, _ := f.c.F.Values[f.c.In.ID].(jobs.ImageValue)
	if v.Mode == "" {
		v.Mode = f.modes[0]
	}
	return v
}

func (f *imageField) set(v jobs.ImageValue) {
	f.c.F.Set(f.c.In.ID, v)
	f.c.S.Viewing = ""
}

func (f *imageField) syncMode() {
	if f.mode == nil {
		return
	}
	for i, m := range f.modes {
		if m == f.value().Mode {
			f.mode.SetSelected(i)
		}
	}
}

func (f *imageField) limit() int { return f.limitFor(f.value().Mode) }

func (f *imageField) limitFor(m engine.Mode) int {
	switch m {
	case engine.ModeSingle:
		return 1
	case engine.ModeMultiRef:
		return max(f.c.In.MaxRefs, 1)
	}
	return 1 << 20
}

// addPaths adds images, replacing in single mode and capping multi_ref.
func (f *imageField) addPaths(paths []string) {
	v := f.value()
	var ok []string
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".json") && f.has(engine.ModeBatch) {
			f.c.S.ImportPromptsFile(f.c.F, f.c.In.ID, p)
			return
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			if !f.has(engine.ModeBatch) {
				f.c.S.Toast(giode.ToastWarning, "This input does not accept folders")
				continue
			}
			v.Mode, v.Folder = engine.ModeBatch, p
			continue
		}
		if jobs.IsImage(p) {
			ok = append(ok, p)
		} else {
			f.c.S.Toast(giode.ToastWarning, "%s isn't a PNG, JPEG or WebP image", filepath.Base(p))
		}
	}
	if len(ok) == 0 && v.Folder == f.value().Folder {
		return
	}
	if len(ok) > 1 && v.Mode == engine.ModeSingle {
		for _, m := range f.modes {
			if m == engine.ModeMultiRef || m == engine.ModeBatch {
				v.Mode = m
				break
			}
		}
	}
	if v.Mode == engine.ModeSingle {
		v.Paths = nil
	}
	if n := f.limitFor(v.Mode); v.Mode == engine.ModeMultiRef && len(v.Paths)+len(ok) > n {
		ok = ok[:max(0, n-len(v.Paths))]
		f.c.S.Toast(giode.ToastWarning, "Reference limit reached. Use Replace to change an image.")
		if len(ok) == 0 {
			return
		}
	}
	v.Paths = append(v.Paths, ok...)
	if n := f.limitFor(v.Mode); len(v.Paths) > n {
		v.Paths = v.Paths[len(v.Paths)-n:]
	}
	f.set(v)
	f.syncMode()
}

func (f *imageField) chooseReplacement(index int) {
	// The system picker returns asynchronously. Ignore its result if the
	// form or reference order has changed while it was open.
	before, rev := slices.Clone(f.value().Paths), f.c.F.Rev
	f.c.S.PickFiles(jobsImageTypes(), false, func(paths []string) {
		if len(paths) == 1 && rev == f.c.F.Rev && slices.Equal(before, f.value().Paths) {
			f.replaceReference(index, paths[0])
		}
	})
}

func (f *imageField) replaceReference(index int, path string) {
	v := f.value()
	if v.Mode != engine.ModeMultiRef || index < 0 || index >= len(v.Paths) || path == "" {
		return
	}
	if !jobs.IsImage(path) {
		f.c.S.Toast(giode.ToastWarning, "Choose a PNG, JPEG or WebP image")
		return
	}
	v.Paths = slices.Clone(v.Paths)
	v.Paths[index] = path
	f.set(v)
}

func (f *imageField) remove(i int) {
	giode.AfterLayout(func() {
		v := f.value()
		if i < len(v.Paths) {
			v.Paths = slices.Delete(slices.Clone(v.Paths), i, i+1)
			f.set(v)
		}
	})
}

func (f *imageField) has(m engine.Mode) bool {
	return slices.Contains(f.modes, m)
}
