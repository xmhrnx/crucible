package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

// generalSection edits id, name, description, architecture and tasks.
func generalSection(d *Draft) giode.Element {
	m := d.M
	var keys, labels []string
	for _, c := range engine.Capabilities() {
		keys = append(keys, c.Key)
		labels = append(labels, c.Label+"  ·  "+c.Key)
	}
	return components.Section("General", nil,
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr", Gap: theme.Gap4},
			props.Text(d.Key("/name"), "Name", "Shown in the sidebar", d.Issues.At("/name"),
				func() string { return m.Name }, func(s string) { m.Name = s; d.Changed() }),
			props.Mono(d.Key("/id"), "ID", "lowercase-with-dashes", d.Issues.At("/id"),
				func() string { return m.ID }, func(s string) { m.ID = s; d.Changed() }),
		),
		props.Text(d.Key("/description"), "Description", "One line under the name", d.Issues.At("/description"),
			func() string { return m.Description }, func(s string) { m.Description = s; d.Changed() }),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr", Gap: theme.Gap4},
			props.Select(d.Key("/architecture"), "Architecture", d.Issues.At("/architecture"), keys, labels,
				func() string { return m.Architecture }, func(s string) { m.Architecture = s; d.Structural() }),
			props.Select(d.Key("/backend"), "Backend", d.Issues.At("/backend"), []string{"sdcpp", "torch", "mlx"}, []string{"stable-diffusion.cpp", "PyTorch (ComfyUI engine)", "MLX (Apple Silicon, mflux)"},
				func() string { return or(m.Backend, "sdcpp") }, func(s string) { m.Backend = s; d.Structural() }),
		),
		components.FieldRow("Tasks", "What the model is for; edit tasks show before/after on the stage.", nil,
			props.Chips(d.Key("/tasks"), []string{"generate", "edit", "inpaint"},
				func() []string { return m.Tasks }, func(v []string) { m.Tasks = v; d.Changed() }),
			d.Issues.At("/tasks")),
	)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
