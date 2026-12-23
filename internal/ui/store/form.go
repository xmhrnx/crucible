package store

import (
	"slices"

	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/ui/maskpaint"
)

// Form is the run form's state for one manifest.
type Form struct {
	Workflow       bool
	Path           string
	Manifest       *manifest.Manifest
	Values         jobs.Values
	remoteDefaults jobs.Values
	// Rev changes whenever Values are replaced from outside the fields
	// (preset, reset, restore from PNG); fields are keyed by it so they
	// rebuild from the new values.
	Rev   int
	Masks map[string]*maskpaint.Mask
	// Raw is the manifest JSON the form was built from, to notice edits.
	Raw string
}

func newForm(e *manifestEntry) *Form {
	f := &Form{Path: e.path, Manifest: e.m.ForGeneration(), Raw: e.raw, Masks: map[string]*maskpaint.Mask{}}
	f.Values = jobs.Defaults(f.Manifest)
	return f
}

type manifestEntry struct {
	path string
	m    *manifest.Manifest
	raw  string
}

// Input returns the manifest input with an id.
func (f *Form) Input(id string) (manifest.Input, bool) {
	for _, in := range f.Manifest.Inputs {
		if in.ID == id {
			return in, true
		}
	}
	return manifest.Input{}, false
}

// Set changes one value (from a field, no rebuild).
func (f *Form) Set(id string, v any) { f.Values[id] = v }

// Replace swaps every value and rebuilds the fields.
func (f *Form) Replace(v jobs.Values) {
	f.Values = v
	f.Rev++
}

func (f *Form) IsRemote() bool { return f.remoteDefaults != nil }
func (f *Form) defaultValue(in manifest.Input) any {
	if f.IsRemote() {
		return f.remoteDefaults[in.ID]
	}
	return jobs.DefaultFor(f.Manifest, in)
}

// Reset puts one field back to its default.
func (f *Form) Reset(id string) {
	if in, ok := f.Input(id); ok {
		if f.IsRemote() {
			f.Values[id] = f.remoteDefaults.Clone()[id]
		} else {
			f.Values[id] = f.defaultValue(in)
		}
		f.Rev++
	}
}

// ResetAll puts every field back to its default.
func (f *Form) ResetAll() {
	if f.IsRemote() {
		f.Replace(f.remoteDefaults.Clone())
	} else {
		f.Replace(jobs.Defaults(f.Manifest))
	}
	f.Masks = map[string]*maskpaint.Mask{}
}

// IsDefault reports whether a field holds its default value.
func (f *Form) IsDefault(id string) bool {
	in, ok := f.Input(id)
	if !ok {
		return true
	}
	return equalish(f.Values[id], f.defaultValue(in))
}

// Mask returns the mask for an image input, creating it.
func (f *Form) Mask(imageID string) *maskpaint.Mask {
	m := f.Masks[imageID]
	if m == nil {
		m = &maskpaint.Mask{Feather: 0.01}
		f.Masks[imageID] = m
	}
	return m
}

// ImageInput returns the form's first image input, if any.
func (f *Form) ImageInput() (manifest.Input, bool) {
	for _, in := range f.Manifest.Inputs {
		if in.Type == manifest.TypeImage && in.Bind.First() != "end_image" {
			return in, true
		}
	}
	return manifest.Input{}, false
}

// MaskInput returns the mask input painting on an image input.
func (f *Form) MaskInput(imageID string) (manifest.Input, bool) {
	for _, in := range f.Manifest.Inputs {
		if in.Type == manifest.TypeMask && in.For == imageID {
			return in, true
		}
	}
	return manifest.Input{}, false
}

// Images returns the image input's current value.
func (f *Form) Images() jobs.ImageValue {
	in, ok := f.ImageInput()
	if !ok {
		return jobs.ImageValue{}
	}
	iv, _ := f.Values[in.ID].(jobs.ImageValue)
	return iv
}

// SetImages changes the image input's value.
func (f *Form) SetImages(iv jobs.ImageValue) {
	if in, ok := f.ImageInput(); ok {
		f.Values[in.ID] = iv
	}
}

// Form returns the run form for a library entry, rebuilding it when the
// manifest changed on disk.
func (s *Store) Form(e *library.Entry) *Form {
	if e == nil || e.Doc.Manifest == nil {
		return nil
	}
	f := s.forms[e.Doc.Path]
	if f == nil || f.Raw != string(e.Doc.Raw) {
		f = newForm(&manifestEntry{path: e.Doc.Path, m: e.Doc.Manifest, raw: string(e.Doc.Raw)})
		if m := s.RemoteModel(e.Doc.Path); m != nil {
			f.remoteDefaults = m.Defaults
			f.Values = m.Defaults.Clone()
		}
		if old := s.forms[e.Doc.Path]; old != nil {
			carry(old, f)
		}
		s.forms[e.Doc.Path] = f
	}
	return f
}

// carry keeps values of inputs that still exist with the same type when a
// manifest is edited.
func carry(old, f *Form) {
	for _, in := range f.Manifest.Inputs {
		if oi, ok := old.Input(in.ID); ok && oi.Type == in.Type {
			if in.Type == manifest.TypeEnum {
				selected, _ := old.Values[in.ID].(string)
				if !slices.Equal(oi.Bind, in.Bind) || old.IsDefault(in.ID) || !slices.ContainsFunc(in.Options, func(o manifest.EnumOption) bool { return o.Value == selected }) {
					continue
				}
			}
			f.Values[in.ID] = old.Values[in.ID]
		}
	}
	f.Masks = old.Masks
	f.Rev = old.Rev + 1
}

// ActiveForm is the selected manifest's form.
func (s *Store) ActiveForm() *Form { return s.Form(s.ActiveEntry()) }

// StepForm is separate from Create, including when two steps use one model.
func (s *Store) StepForm(path string) *Form {
	e := s.Entry(path)
	model := s.RemoteModel(path)
	if chat := s.TextModel(path); chat != nil {
		model, e = chat, chat.Entry
	}
	if e == nil || e.Doc.Manifest == nil {
		return nil
	}
	f := newForm(&manifestEntry{path: path, m: e.Doc.Manifest, raw: string(e.Doc.Raw)})
	f.Workflow = true
	if model != nil {
		f.remoteDefaults = model.Defaults
		f.Values = model.Defaults.Clone()
	}
	return f
}
