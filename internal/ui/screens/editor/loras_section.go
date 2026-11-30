package editor

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// lorasSection edits the LoRAs that ship with the manifest.
func lorasSection(s *store.Store, d *Draft, add *giode.ButtonElement) giode.Element {
	c := &d.M.Components
	rows := []giode.Element{}
	for i := range c.LoRAs {
		rows = append(rows, loraEditorRow(s, d, i))
	}
	if len(rows) == 0 {
		rows = append(rows, giode.Text("No LoRAs ship with this manifest. Users can still add LoRA files when the form allows it.", theme.Caption()))
	}
	return components.Section("LoRAs", add, rows...)
}

// addLoRA appends a LoRA picked from disk.
func addLoRA(s *store.Store, d *Draft) {
	s.PickFiles([]string{"safetensors", "gguf"}, true, func(paths []string) {
		for _, p := range paths {
			name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			d.M.Components.LoRAs = append(d.M.Components.LoRAs, manifest.LoRA{
				ID: library.Slug(name), Name: name, Path: manifest.Relativize(dirOf(d.Path), p)})
		}
		d.Structural()
	})
}

func loraEditorRow(s *store.Store, d *Draft, i int) giode.Element {
	c := &d.M.Components
	l := &c.LoRAs[i]
	ptr := fmt.Sprintf("/components/loras/%d", i)
	actions := actionsFor(d.Key(ptr)).View(func(delta int) {
		if moveItem(c.LoRAs, i, delta) {
			d.Structural()
		}
	}, func() {
		c.LoRAs = append(c.LoRAs[:i], c.LoRAs[i+1:]...)
		d.Structural()
	}, i == 0, i == len(c.LoRAs)-1)
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3, Padding: giode.UniformInset(12), Background: theme.Sunken,
		BorderRadius: theme.RadiusMD, BorderColor: theme.Border, BorderWidth: 1},
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(or(l.Name, l.ID), giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text})),
			actions),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr 120", Gap: theme.Gap3},
			props.Mono(d.Key(ptr+"/id"), "ID", "", d.Issues.At(ptr+"/id"), func() string { return l.ID }, func(v string) { l.ID = v; d.Changed() }),
			props.Text(d.Key(ptr+"/name"), "Name", "", d.Issues.At(ptr+"/name"), func() string { return l.Name }, func(v string) { l.Name = v; d.Changed() }),
			props.Number(d.Key(ptr+"/default_strength"), "Strength", d.Issues.At(ptr+"/default_strength"),
				func() *float64 { return l.DefaultStrength }, func(v *float64) { l.DefaultStrength = v; d.Changed() }),
		),
		props.Path(s, d.Key(ptr+"/path"), "File", dirOf(d.Path), d.Issues.At(ptr+"/path"),
			func() string { return l.Path }, func(v string) { l.Path = v; d.Changed() }),
		props.List(d.Key(ptr+"/trigger_words"), "Trigger words", "comma, separated", d.Issues.At(ptr+"/trigger_words"),
			func() []string { return l.TriggerWords }, func(v []string) { l.TriggerWords = v; d.Changed() }),
		props.Text(d.Key(ptr+"/notes"), "Notes", "Recommended steps, CFG…", d.Issues.At(ptr+"/notes"),
			func() string { return l.Notes }, func(v string) { l.Notes = v; d.Changed() }),
		props.Bool(d.Key(ptr+"/enabled_by_default"), "On by default", func() bool { return l.EnabledByDefault },
			func(v bool) { l.EnabledByDefault = v; d.Changed() }),
	)
}
