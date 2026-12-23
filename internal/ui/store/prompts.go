package store

import (
	"context"
	"maps"
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/files"

	"crucible/internal/engine"
	"crucible/internal/jobs"
)

// PromptsTarget is the batch image input the Prompts screen edits.
type PromptsTarget struct {
	Return  Screen
	Form    *Form
	InputID string
	// Rev changes when the prompts are replaced (import, clear), so the
	// screen's text boxes rebuild from them.
	Rev int
}

// Image returns the target input's value.
func (t PromptsTarget) Image() jobs.ImageValue {
	if t.Form == nil {
		return jobs.ImageValue{}
	}
	iv, _ := t.Form.Values[t.InputID].(jobs.ImageValue)
	return iv
}

// SetOverride changes one image's prompts.
func (t PromptsTarget) SetOverride(path string, o jobs.ImageOverride) {
	iv := t.Image()
	per := make(map[string]jobs.ImageOverride, len(iv.PerImage)+1)
	maps.Copy(per, iv.PerImage)
	if o.IsZero() {
		delete(per, path)
	} else {
		per[path] = o
	}
	iv.PerImage = per
	t.Form.Set(t.InputID, iv)
}

// OpenPrompts shows the Prompts screen for a form's batch image input.
func (s *Store) OpenPrompts(f *Form, inputID string) {
	s.Prompts = PromptsTarget{Return: s.Screen, Form: f, InputID: inputID, Rev: s.Prompts.Rev + 1}
	s.Go(ScreenPrompts)
}

// ImportPrompts reads a prompts file into a form's image input: its
// images, in batch mode, with each one's prompt.
func (s *Store) ImportPrompts(f *Form, inputID string) {
	s.PickFiles([]string{"json"}, false, func(paths []string) {
		if len(paths) > 0 {
			s.ImportPromptsFile(f, inputID, paths[0])
		}
	})
}

// ImportPromptsFile is ImportPrompts for a known file (a dropped one).
func (s *Store) ImportPromptsFile(f *Form, inputID, path string) {
	images, per, err := jobs.ReadPromptSheet(path)
	if err != nil {
		s.Error(err)
		return
	}
	iv, _ := f.Values[inputID].(jobs.ImageValue)
	iv.Mode, iv.Paths, iv.Folder, iv.PerImage = engine.ModeBatch, images, "", per
	f.Set(inputID, iv)
	f.Rev++
	if s.Prompts.Form == f {
		s.Prompts.Rev++
	}
	set := 0
	for _, o := range per {
		if strings.TrimSpace(o.Prompt) != "" {
			set++
		}
	}
	if set > 0 && set < len(images) && jobs.FormPrompt(f.Manifest, f.Values) == "" {
		s.Toast(giode.ToastWarning, "%d images from %s; %d have no prompt and will be skipped unless you write one in the form",
			len(images), filepath.Base(path), len(images)-set)
		return
	}
	s.Toast(giode.ToastSuccess, "%d images from %s, %d with their own prompt", len(images), filepath.Base(path), set)
}

// ExportPrompts saves a batch's images and their prompts as a prompts
// file, to edit outside the app or import later.
func (s *Store) ExportPrompts(iv jobs.ImageValue) {
	images, err := jobs.BatchImages(iv)
	if err != nil {
		s.Error(err)
		return
	}
	go func() {
		w, err := files.Save(context.Background(), s.App, "prompts.json")
		if err == nil && w == nil {
			return // canceled
		}
		var where string
		if err == nil {
			// Desktop save dialogs give a file; paths are written relative
			// to its folder so the images and the file can move together.
			base := ""
			if n, ok := w.(interface{ Name() string }); ok {
				where = n.Name()
				base = filepath.Dir(where)
			}
			var data []byte
			if data, err = jobs.EncodePromptSheet(base, images, iv.PerImage); err == nil {
				_, err = w.Write(data)
			}
			if cerr := w.Close(); err == nil {
				err = cerr
			}
		}
		s.App.Post(func() {
			if err != nil {
				s.Error(err)
				return
			}
			s.Toast(giode.ToastSuccess, "Saved the prompts for %d images%s", len(images), map[bool]string{true: " to " + filepath.Base(where), false: ""}[where != ""])
		})
	}()
}
