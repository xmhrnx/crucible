package editor

import (
	"fmt"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

// inputDetails edits the fields of one input that depend on its type.
func inputDetails(d *Draft, i int) giode.Element {
	in := &d.M.Inputs[i]
	ptr := fmt.Sprintf("/inputs/%d", i)
	k := func(f string) string { return d.Key(ptr + "/" + f) }
	is := func(f string) manifest.Issues { return d.Issues.At(ptr + "/" + f) }
	grid := func(cols string, kids ...giode.Element) giode.Element {
		return giode.Grid(giode.Styles{Width: -1, GridColumns: properties.GridTracks(cols), Gap: theme.Gap3}, kids...)
	}
	num := func(f, label string, v **float64) giode.Element {
		return props.Number(k(f), label, is(f), func() *float64 { return *v }, func(x *float64) { *v = x; d.Changed() })
	}
	switch in.Type {
	case manifest.TypeInt, manifest.TypeFloat:
		return grid("1fr 1fr 1fr 1fr",
			num("min", "Min", &in.Min), num("max", "Max", &in.Max),
			props.Number(k("step"), "Step", is("step"), func() *float64 { return nz(in.Step) }, func(x *float64) { in.Step = deref(x); d.Changed() }),
			defaultProp(d, i))
	case manifest.TypeText:
		return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3},
			grid("1fr 1fr", props.Text(k("placeholder"), "Placeholder", "", is("placeholder"),
				func() string { return in.Placeholder }, func(v string) { in.Placeholder = v; d.Changed() }), defaultProp(d, i)),
			props.Bool(k("multiline"), "Multi-line", func() bool { return in.Multiline }, func(v bool) { in.Multiline = v; d.Changed() }))
	case manifest.TypeEnum, manifest.TypeSize:
		return grid("2fr 1fr",
			props.List(k("options"), "Options", optionsHint(in), is("options"), func() []string { return optionValues(in.Options) },
				func(v []string) { in.Options = keepLabels(in.Options, v); d.Changed() }),
			defaultProp(d, i))
	case manifest.TypeSeed:
		return grid("2fr 1fr",
			giode.Stack(giode.Styles{Gap: 6}, giode.Text("Seed modes", theme.Label()),
				props.Chips(k("seed_modes"), []string{"random", "fixed", "increment"}, func() []string { return in.SeedModes },
					func(v []string) { in.SeedModes = v; d.Changed() })),
			defaultProp(d, i))
	case manifest.TypeImage:
		caps, _ := engine.Lookup(d.M.Architecture)
		var modes []string
		for _, m := range caps.Modes {
			modes = append(modes, string(m))
		}
		return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3},
			giode.Stack(giode.Styles{Gap: 6}, giode.Text("Modes this model can do", theme.Label()),
				props.Chips(k("modes"), modes, func() []string { return modeStrings(in.Modes) },
					func(v []string) { in.Modes = toModes(v); d.Changed() })),
			grid("1fr 1fr", props.Int(k("max_refs"), "Max reference images", is("max_refs"),
				func() int { return in.MaxRefs }, func(v int) { in.MaxRefs = v; d.Changed() })))
	case manifest.TypeMask:
		var images []string
		for _, x := range d.M.Inputs {
			if x.Type == manifest.TypeImage {
				images = append(images, x.ID)
			}
		}
		return props.Select(k("for"), "Paints on image input", is("for"), images, nil, func() string { return in.For },
			func(v string) { in.For = v; d.Changed() })
	case manifest.TypeLoRAStack:
		return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3},
			grid("1fr 1fr", num("max", "Most LoRAs", &in.Max)),
			giode.Row(giode.Styles{Gap: theme.Gap5},
				props.Bool(k("allow_manifest_loras"), "Offer manifest LoRAs", in.AllowsManifestLoRAs, func(v bool) {
					in.AllowManifestLoRAs = &v
					d.Changed()
				}),
				props.Bool(k("allow_external"), "Allow any LoRA file", func() bool { return in.AllowExternal },
					func(v bool) { in.AllowExternal = v; d.Changed() })))
	}
	return defaultProp(d, i)
}

// defaultProp edits an input's default as text, read by its type.
func defaultProp(d *Draft, i int) giode.Element {
	in := &d.M.Inputs[i]
	ptr := fmt.Sprintf("/inputs/%d/default", i)
	return props.Mono(d.Key(ptr), "Default", "", d.Issues.At(ptr),
		func() string {
			if in.Default == nil {
				return ""
			}
			return fmt.Sprint(in.Default)
		},
		func(v string) {
			switch {
			case v == "" || (strings.TrimSpace(v) == "" && in.Type != manifest.TypeText):
				// A text default may be only spaces: a negative prompt of " "
				// encodes differently from none.
				in.Default = nil
			case in.Type == manifest.TypeText || in.Type == manifest.TypeEnum || in.Type == manifest.TypeSize:
				in.Default = v
			default:
				in.Default = parseScalar(v)
			}
			d.Changed()
		})
}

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
