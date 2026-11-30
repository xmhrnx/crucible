package editor

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

// fixedSection edits per-job parameters that are forced and hidden.
func fixedSection(d *Draft, add *giode.ButtonElement) giode.Element {
	keys := make([]string, 0, len(d.M.Fixed))
	for k := range d.M.Fixed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	binds := make([]string, 0, len(engine.Binds))
	for _, b := range engine.Binds {
		binds = append(binds, b.Name)
	}
	rows := []giode.Element{giode.Text("Forced values the form never shows, e.g. flow_shift or cfg_scale for distilled models.", theme.Caption())}
	for _, k := range keys {
		key := k
		ptr := "/fixed/" + key
		rows = append(rows, giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignEnd, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, props.Select(d.Key(ptr+"/k"), "Parameter", d.Issues.At(ptr), binds, nil,
				func() string { return key }, func(v string) {
					val := d.M.Fixed[key]
					delete(d.M.Fixed, key)
					d.M.Fixed[v] = val
					d.Structural()
				})),
			giode.Box(giode.Styles{FlexGrow: 1}, props.Mono(d.Key(ptr+"/v"), "Value", "", nil,
				func() string { return fmt.Sprint(d.M.Fixed[key]) }, func(v string) { d.M.Fixed[key] = parseScalar(v); d.Changed() })),
			actionsFor(d.Key(ptr)).View(nil, func() { delete(d.M.Fixed, key); d.Structural() }, true, true),
		))
	}
	return components.Section("Fixed parameters", add, rows...)
}

// addFixed adds the first useful parameter not fixed yet.
func addFixed(d *Draft) {
	if d.M.Fixed == nil {
		d.M.Fixed = map[string]any{}
	}
	cap, _ := engine.Lookup(d.M.Architecture)
	for _, b := range append([]string{"flow_shift", "cfg_scale"}, cap.Binds...) {
		if _, taken := d.M.Fixed[b]; !taken && cap.HasBind(b) {
			d.M.Fixed[b] = 1.0
			d.Structural()
			return
		}
	}
}

// parseScalar reads a number or boolean, else keeps the text.
func parseScalar(s string) any {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	return s
}
