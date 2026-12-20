package jobs

import (
	"crucible/internal/manifest"
)

// PresetValues captures a form's values for a preset: everything but the
// media and mask inputs, which name files of one job. A seed is kept only
// when it is fixed, so a preset doesn't turn random seeds into one.
// Manifest LoRAs are stored by id, strength and on/off; external ones by
// path.
func PresetValues(m *manifest.Manifest, v Values) map[string]any {
	out := map[string]any{}
	for _, in := range m.Inputs {
		val, ok := v[in.ID]
		if !ok {
			continue
		}
		switch in.Type {
		case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage, manifest.TypeMask:
			continue
		case manifest.TypeSeed:
			s, ok := val.(SeedValue)
			if !ok || s.Mode != "fixed" {
				continue
			}
			out[in.ID] = map[string]any{"seed": s.Seed, "mode": s.Mode}
		case manifest.TypeLoRAStack:
			list, _ := val.([]LoRAValue)
			rows := make([]map[string]any, 0, len(list))
			for _, l := range list {
				row := map[string]any{"strength": l.Strength, "enabled": l.Enabled}
				if l.ID != "" {
					row["id"] = l.ID
				} else {
					row["name"], row["path"] = l.Name, l.Path
				}
				rows = append(rows, row)
			}
			out[in.ID] = rows
		default:
			out[in.ID] = val
		}
	}
	return out
}

// WithPreset returns the manifest's presets with p added, or replacing the
// preset of the same name.
func WithPreset(presets []manifest.Preset, p manifest.Preset) []manifest.Preset {
	out := append([]manifest.Preset(nil), presets...)
	for i := range out {
		if out[i].Name == p.Name {
			out[i] = p
			return out
		}
	}
	return append(out, p)
}
