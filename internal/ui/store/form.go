package store

import (
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/maskpaint"
)

// Form is the run form's state for one manifest.
type Form struct {
	Path     string
	Manifest *manifest.Manifest
	Values   jobs.Values
	// Rev changes whenever Values are replaced from outside the fields
	// (preset, reset, restore from PNG); fields are keyed by it so they
	// rebuild from the new values.
	Rev   int
	Masks map[string]*maskpaint.Mask
	// Raw is the manifest JSON the form was built from, to notice edits.
	Raw string
}

func newForm(e *manifestEntry) *Form {
	f := &Form{Path: e.path, Manifest: e.m, Raw: e.raw, Masks: map[string]*maskpaint.Mask{}}
	f.Values = jobs.Defaults(e.m)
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

// Reset puts one field back to its default.
func (f *Form) Reset(id string) {
	if in, ok := f.Input(id); ok {
		f.Values[id] = jobs.DefaultFor(f.Manifest, in)
		f.Rev++
	}
}

// ResetAll puts every field back to its default.
func (f *Form) ResetAll() {
	f.Replace(jobs.Defaults(f.Manifest))
	f.Masks = map[string]*maskpaint.Mask{}
}

// IsDefault reports whether a field holds its default value.
func (f *Form) IsDefault(id string) bool {
	in, ok := f.Input(id)
	if !ok {
		return true
	}
	return equalish(f.Values[id], jobs.DefaultFor(f.Manifest, in))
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
		if in.Type == manifest.TypeImage {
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
