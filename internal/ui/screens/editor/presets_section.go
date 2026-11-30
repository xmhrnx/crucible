package editor

import (
	"encoding/json"
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

// presetsSection edits named value sets; values are JSON keyed by input id.
func presetsSection(d *Draft, add *giode.ButtonElement) giode.Element {
	rows := []giode.Element{giode.Text("Buttons above the form that set several inputs at once.", theme.Caption())}
	for i := range d.M.Presets {
		rows = append(rows, presetRow(d, i))
	}
	return components.Section(fmt.Sprintf("Presets · %d", len(d.M.Presets)), add, rows...)
}

func presetRow(d *Draft, i int) giode.Element {
	p := &d.M.Presets[i]
	ptr := fmt.Sprintf("/presets/%d", i)
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1},
		giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignEnd, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, props.Text(d.Key(ptr+"/name"), "Name", "", d.Issues.At(ptr+"/name"),
				func() string { return p.Name }, func(v string) { p.Name = v; d.Changed() })),
			giode.Box(giode.Styles{FlexGrow: 2}, props.Text(d.Key(ptr+"/description"), "Description", "", d.Issues.At(ptr+"/description"),
				func() string { return p.Description }, func(v string) { p.Description = v; d.Changed() })),
			actionsFor(d.Key(ptr)).View(func(delta int) {
				if moveItem(d.M.Presets, i, delta) {
					d.Structural()
				}
			}, func() {
				d.M.Presets = append(d.M.Presets[:i], d.M.Presets[i+1:]...)
				d.Structural()
			}, i == 0, i == len(d.M.Presets)-1)),
		props.Mono(d.Key(ptr+"/values"), "Values (JSON)", `{"steps": 4, "cfg": 1}`, d.Issues.At(ptr+"/values"),
			func() string {
				b, _ := json.Marshal(p.Values)
				return string(b)
			},
			func(v string) {
				var vals map[string]any
				if json.Unmarshal([]byte(v), &vals) == nil {
					p.Values = vals
					d.Changed()
				}
			}),
	)
}

// addPreset adds a preset holding the current defaults of the first
// numeric inputs.
func addPreset(d *Draft) {
	vals := map[string]any{}
	for _, in := range d.M.Inputs {
		if (in.Type == manifest.TypeInt || in.Type == manifest.TypeFloat) && in.Default != nil && len(vals) < 3 {
			vals[in.ID] = in.Default
		}
	}
	d.M.Presets = append(d.M.Presets, manifest.Preset{Name: fmt.Sprintf("Preset %d", len(d.M.Presets)+1), Values: vals})
	d.Structural()
}
