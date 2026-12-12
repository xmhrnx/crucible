package editor

import (
	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func optionsHint(in *manifest.Input) string {
	if in.Type == manifest.TypeSize {
		return "match_input, 1024x1024, …"
	}
	return "euler, euler_a, …"
}

func optionValues(o []manifest.EnumOption) []string {
	out := make([]string, len(o))
	for i, x := range o {
		out[i] = x.Value
	}
	return out
}

// keepLabels rebuilds options from values, keeping labels of values that
// stayed.
func keepLabels(old []manifest.EnumOption, values []string) []manifest.EnumOption {
	labels := map[string]string{}
	for _, o := range old {
		labels[o.Value] = o.Label
	}
	out := make([]manifest.EnumOption, len(values))
	for i, v := range values {
		out[i] = manifest.EnumOption{Value: v, Label: labels[v]}
	}
	return out
}

func modeStrings(m []engine.Mode) []string {
	out := make([]string, len(m))
	for i, x := range m {
		out[i] = string(x)
	}
	return out
}

func toModes(s []string) []engine.Mode {
	out := make([]engine.Mode, len(s))
	for i, x := range s {
		out[i] = engine.Mode(x)
	}
	return out
}

func nz(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}

func deref(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
