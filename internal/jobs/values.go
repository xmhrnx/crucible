// Package jobs turns form values into engine jobs, runs them through the
// worker in a queue, writes outputs with embedded metadata and keeps the
// history. It has no UI code; the UI drives a Runner on its goroutine.
package jobs

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// ImageValue stores ordered input files. Audio and video fields use Paths in multi_ref mode.
type ImageValue struct {
	Mode      engine.Mode `json:"mode"`
	Paths     []string    `json:"paths,omitempty"`
	Folder    string      `json:"folder,omitempty"`
	Glob      string      `json:"glob,omitempty"`
	Recursive bool        `json:"recursive,omitempty"`
	// PerImage is what each image changes in batch mode, by image path.
	PerImage map[string]ImageOverride `json:"per_image,omitempty"`
}

// LoRAValue is one entry of a LoRA stack.
type LoRAValue struct {
	ID           string   `json:"id,omitempty"` // manifest LoRA id; empty for external files
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Strength     float64  `json:"strength"`
	Enabled      bool     `json:"enabled"`
	TriggerWords []string `json:"trigger_words,omitempty"`
}

// SeedValue is the value of a seed input.
type SeedValue struct {
	Seed int64  `json:"seed"`
	Mode string `json:"mode"` // random | fixed | increment
}

// Values maps input ids to values; the Go type depends on the input type:
// string (text, enum, size, mask), int (int), float64 (float), bool (bool),
// SeedValue (seed), ImageValue (image, audio, video), []LoRAValue (lora_stack).
type Values map[string]any

// Clone copies the map and the slices inside it.
func (v Values) Clone() Values {
	out := make(Values, len(v))
	for k, x := range v {
		switch t := x.(type) {
		case ImageValue:
			t.Paths = append([]string{}, t.Paths...)
			if t.PerImage != nil {
				per := make(map[string]ImageOverride, len(t.PerImage))
				maps.Copy(per, t.PerImage)
				t.PerImage = per
			}
			out[k] = t
		case []LoRAValue:
			out[k] = append([]LoRAValue{}, t...)
		default:
			out[k] = x
		}
	}
	return out
}

// Defaults returns the form's initial values for a manifest.
func Defaults(m *manifest.Manifest) Values {
	v := Values{}
	for _, in := range m.Inputs {
		v[in.ID] = DefaultFor(m, in)
	}
	return v
}

// DefaultFor returns one input's default value.
func DefaultFor(m *manifest.Manifest, in manifest.Input) any {
	switch in.Type {
	case manifest.TypeInt:
		if n, ok := number(in.Default); ok {
			return int(n)
		}
		if in.Min != nil {
			return int(*in.Min)
		}
		return 0
	case manifest.TypeFloat:
		if n, ok := number(in.Default); ok {
			return n
		}
		if in.Min != nil {
			return *in.Min
		}
		return 0.0
	case manifest.TypeBool:
		b, _ := in.Default.(bool)
		return b
	case manifest.TypeText, manifest.TypeMask:
		s, _ := in.Default.(string)
		return s
	case manifest.TypeEnum, manifest.TypeSize:
		if s, ok := in.Default.(string); ok && s != "" {
			return s
		}
		if len(in.Options) > 0 {
			return in.Options[0].Value
		}
		if in.Type == manifest.TypeSize {
			return "1024x1024"
		}
		return ""
	case manifest.TypeSeed:
		n, ok := number(in.Default)
		if !ok {
			n = -1
		}
		mode := "random"
		if n >= 0 {
			mode = "fixed"
		}
		return SeedValue{Seed: int64(n), Mode: mode}
	case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage:
		mode := in.DefaultMode
		if mode == "" {
			mode = engine.ModeSingle
			if len(in.Modes) > 0 {
				mode = in.Modes[0]
			}
		}
		return ImageValue{Mode: mode}
	case manifest.TypeLoRAStack:
		var out []LoRAValue
		for _, l := range m.Components.LoRAs {
			if l.EnabledByDefault && in.AllowsManifestLoRAs() {
				out = append(out, ManifestLoRA(l, l.Strength()))
			}
		}
		return out
	}
	return nil
}

// ManifestLoRA makes a stack entry from a manifest LoRA.
func ManifestLoRA(l manifest.LoRA, strength float64) LoRAValue {
	name := l.Name
	if name == "" {
		name = l.ID
	}
	return LoRAValue{ID: l.ID, Name: name, Path: l.FilePath(), Strength: strength, Enabled: true, TriggerWords: l.TriggerWords}
}

// ApplyPreset sets the preset's values over v.
func ApplyPreset(m *manifest.Manifest, v Values, p manifest.Preset) error {
	for id, raw := range p.Values {
		in, ok := findInput(m, id)
		if !ok {
			return fmt.Errorf("preset %q sets unknown input %q", p.Name, id)
		}
		data, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		val, err := decodeValue(m, in, data)
		if err != nil {
			return fmt.Errorf("preset %q, %s: %w", p.Name, id, err)
		}
		v[id] = val
	}
	return nil
}

// DecodeValues turns JSON values (from a PNG or a job file) back into
// typed values, starting from the defaults so missing inputs keep them.
func DecodeValues(m *manifest.Manifest, raw map[string]json.RawMessage) (Values, error) {
	v := Defaults(m)
	for id, data := range raw {
		in, ok := findInput(m, id)
		if !ok {
			continue
		}
		val, err := decodeValue(m, in, data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		v[id] = val
	}
	return v, nil
}

func decodeValue(m *manifest.Manifest, in manifest.Input, data []byte) (any, error) {
	switch in.Type {
	case manifest.TypeInt:
		var f float64
		err := json.Unmarshal(data, &f)
		return int(f), err
	case manifest.TypeFloat:
		var f float64
		err := json.Unmarshal(data, &f)
		return f, err
	case manifest.TypeBool:
		var b bool
		err := json.Unmarshal(data, &b)
		return b, err
	case manifest.TypeText, manifest.TypeEnum, manifest.TypeSize, manifest.TypeMask:
		var s string
		err := json.Unmarshal(data, &s)
		return s, err
	case manifest.TypeSeed:
		var s SeedValue
		if json.Unmarshal(data, &s) == nil && s.Mode != "" {
			return s, nil
		}
		var n int64
		if err := json.Unmarshal(data, &n); err != nil {
			return nil, err
		}
		return SeedValue{Seed: n, Mode: "fixed"}, nil
	case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage:
		var iv ImageValue
		err := json.Unmarshal(data, &iv)
		return iv, err
	case manifest.TypeLoRAStack:
		var list []LoRAValue
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, err
		}
		var given []map[string]json.RawMessage // which fields each entry sets
		_ = json.Unmarshal(data, &given)
		for i := range list {
			if list[i].ID == "" || list[i].Path != "" {
				if list[i].Name == "" {
					list[i].Name = list[i].Path
				}
				continue
			}
			for _, l := range m.Components.LoRAs {
				if l.ID == list[i].ID {
					enabled := list[i].Enabled
					list[i] = ManifestLoRA(l, list[i].Strength)
					if i < len(given) && given[i]["enabled"] != nil {
						list[i].Enabled = enabled
					}
				}
			}
		}
		return list, nil
	}
	return nil, fmt.Errorf("unknown input type %q", in.Type)
}

func findInput(m *manifest.Manifest, id string) (manifest.Input, bool) {
	for _, in := range m.Inputs {
		if in.ID == id {
			return in, true
		}
	}
	return manifest.Input{}, false
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	}
	return 0, false
}
