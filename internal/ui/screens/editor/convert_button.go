package editor

import (
	"fmt"
	"path/filepath"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/gguf"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
)

// convertButton converts a ComfyUI-GGUF file into a copy
// stable-diffusion.cpp loads, then points the component at the copy.
type convertButton struct {
	btn     *giode.ButtonElement
	running bool
	pct     int
	run     func()
}

func convertFor(s *store.Store, key string) *convertButton {
	return giode.Keyed("convertgguf", key, func() *convertButton {
		c := &convertButton{}
		c.btn = components.NewButton(components.ButtonSecondary, "Convert for stable-diffusion.cpp", "wand", func() {
			if c.run != nil && !c.running {
				c.run()
			}
		})
		return c
	})
}

// View shows the button for a file; done receives the converted path.
func (c *convertButton) View(s *store.Store, src string, done func(path string)) giode.Element {
	c.run = func() {
		c.running, c.pct = true, 0
		dst := gguf.FixedPath(src)
		go func() {
			err := gguf.Fix(src, dst, func(n, total int64) {
				pct := int(n * 100 / max(total, 1))
				s.App.Post(func() { c.pct = pct })
			})
			s.App.Post(func() {
				c.running = false
				if err != nil {
					s.Error(fmt.Errorf("converting %s: %w", filepath.Base(src), err))
					return
				}
				done(dst)
				s.Toast(giode.ToastSuccess, "Converted to %s. Save the manifest to use it.", filepath.Base(dst))
			})
		}()
	}
	if c.running {
		c.btn.Label(fmt.Sprintf("Converting… %d%%", c.pct)).Loading(true)
	} else {
		c.btn.Label("Convert for stable-diffusion.cpp").Loading(false)
	}
	return c.btn
}

// needsConvert reports whether issues ask for a GGUF conversion.
func needsConvert(issues manifest.Issues) bool {
	for _, is := range issues {
		if is.Fix == manifest.FixComfyGGUF {
			return true
		}
	}
	return false
}

// needsTorch reports whether issues ask for the PyTorch backend.
func needsTorch(issues manifest.Issues) bool {
	for _, is := range issues {
		if is.Fix == manifest.FixUseTorch {
			return true
		}
	}
	return false
}
