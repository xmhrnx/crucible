package store

import (
	"encoding/json"
	"fmt"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

func (h *WebHost) model(e *library.Entry) webui.Model {
	m := e.Doc.Manifest
	mv := webui.Model{ID: webID(e.Doc.Path), Name: m.Name, Architecture: m.Architecture, Description: m.Description}
	switch {
	case len(h.s.Missing(e)) > 0:
		mv.Problem = "Its model files aren't downloaded yet; download them in the app."
	case !OnlyDownloadIssues(e):
		mv.Problem = "The manifest has errors; fix them in the app's editor."
	}
	return mv
}

// Model is one model's form, starting from the app's current values
// without its images, which are files on this computer.
func (h *WebHost) Model(id string) (webui.ModelDetail, error) {
	e, err := h.entry(id)
	if err != nil {
		return webui.ModelDetail{}, err
	}
	m := e.Doc.Manifest
	d := webui.ModelDetail{Model: h.model(e), Fields: []webui.Field{}}
	for _, in := range m.Inputs {
		d.Fields = append(d.Fields, webField(m, in))
	}
	for _, p := range m.Presets {
		d.Presets = append(d.Presets, p.Name)
	}
	vals := jobs.Defaults(m)
	if f := h.s.Form(e); f != nil {
		vals = f.Values.Clone()
	}
	d.Values, err = encodeWebValues(m, vals, nil)
	return d, err
}

func webField(m *manifest.Manifest, in manifest.Input) webui.Field {
	f := webui.Field{
		ID: in.ID, Type: in.Type, Bind: in.Bind.First(), Label: in.DisplayLabel(), Help: in.Help,
		Advanced: in.Advanced, Required: in.Required, VisibleIf: in.VisibleIf,
		Min: in.Min, Max: in.Max, Step: in.Step, Multiline: in.Multiline, Placeholder: in.Placeholder,
		SeedModes: in.SeedModes, MaxRefs: in.MaxRefs, For: in.For, MultipleOf: in.MultipleOf,
	}
	for _, o := range in.Options {
		label := o.Display()
		if in.Type == manifest.TypeSize && o.Label == "" {
			if w, h, ok := jobs.ParseSize(o.Value); ok {
				label = fmt.Sprintf("%d × %d", w, h)
			} else if o.Value == "match_input" {
				label = "Match input image"
			}
		}
		f.Options = append(f.Options, webui.Option{Value: o.Value, Label: label})
	}
	for _, md := range in.Modes {
		f.Modes = append(f.Modes, string(md))
	}
	if in.Type == manifest.TypeVideo || in.Type == manifest.TypeAudio {
		f.Modes = []string{string(engine.ModeMultiRef)}
		if f.MaxRefs == 0 {
			caps, _ := engine.Lookup(m.Architecture)
			f.MaxRefs = caps.MaxRefs
		}
	}
	if in.Type == manifest.TypeImage && len(f.Modes) == 0 {
		f.Modes = []string{string(engine.ModeSingle)}
	}
	if in.Type == manifest.TypeLoRAStack {
		if in.AllowsManifestLoRAs() {
			for _, l := range m.Components.LoRAs {
				name := l.Name
				if name == "" {
					name = l.ID
				}
				f.LoRAs = append(f.LoRAs, webui.LoRAOption{ID: l.ID, Name: name, Strength: l.Strength(), Triggers: l.TriggerWords, Notes: l.Notes})
			}
		}
		if r := in.StrengthRange; r != nil {
			f.Strength = &webui.Range{Min: r.Min, Max: r.Max, Step: r.Step}
		}
	}
	return f
}

// encodeWebValues turns values into JSON for the browser. Images and
// masks come out empty; only keep (when non-nil) is sent.
func encodeWebValues(m *manifest.Manifest, v jobs.Values, keep map[string]bool) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, in := range m.Inputs {
		if keep != nil && !keep[in.ID] {
			continue
		}
		val := v[in.ID]
		switch in.Type {
		case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage:
			iv, _ := val.(jobs.ImageValue)
			val = map[string]any{"mode": iv.Mode, "uploads": []string{}}
		case manifest.TypeMask:
			val = ""
		case manifest.TypeLoRAStack:
			list, _ := val.([]jobs.LoRAValue)
			kept := []jobs.LoRAValue{}
			for _, l := range list {
				if l.ID != "" { // files picked in the app stay there
					l.Path = ""
					kept = append(kept, l)
				}
			}
			val = kept
		}
		b, err := json.Marshal(val)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", in.ID, err)
		}
		out[in.ID] = b
	}
	return out, nil
}

// Preset is the values a preset sets, ready for the form.
func (h *WebHost) Preset(id, name string) (map[string]json.RawMessage, error) {
	e, err := h.entry(id)
	if err != nil {
		return nil, err
	}
	m := e.Doc.Manifest
	for _, p := range m.Presets {
		if p.Name != name {
			continue
		}
		v := jobs.Defaults(m)
		if err := jobs.ApplyPreset(m, v, p); err != nil {
			return nil, err
		}
		keep := map[string]bool{}
		for k := range p.Values {
			keep[k] = true
		}
		return encodeWebValues(m, v, keep)
	}
	return nil, fmt.Errorf("no preset %q", name)
}
