package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// componentSlot edits one component's path. Shards and folders are shown
// as a summary and edited in the JSON tab.
func componentSlot(s *store.Store, d *Draft, pointer, label, help string, get func() manifest.PathSpec, set func(manifest.PathSpec)) giode.Element {
	issues := d.AllIssues().At(pointer)
	spec := get()
	if spec.IsDir() || len(spec.Files) > 1 {
		return components.FieldRow(label, help, components.Badge("sharded", theme.Info),
			giode.Box(giode.Styles{Width: -1, Padding: giode.SymmetricInset(12, 9), Background: theme.Sunken, BorderRadius: theme.RadiusMD},
				giode.Text(spec.String()+"  ·  edit in the JSON tab", theme.Mono(12).With(giode.Styles{Color: theme.Muted}))),
			issues)
	}
	field := props.Path(s, d.Key(pointer), label, dirOf(d.Path), issues,
		func() string { return get().String() },
		func(v string) { set(manifest.File(v)); d.Changed() })
	if needsTorch(issues) {
		btn := giode.Keyed("usetorch", d.Path+pointer, func() *giode.ButtonElement {
			return components.NewButton(components.ButtonSecondary, "Use the PyTorch backend", "zap", func() {
				d.M.Backend = "torch"
				d.Structural()
				s.Toast(giode.ToastInfo, "Backend set to PyTorch. Save the manifest to use it.")
			})
		})
		return giode.Stack(giode.Styles{Width: -1, Gap: 8}, field, btn)
	}
	if !needsConvert(issues) || len(spec.Files) != 1 {
		return field
	}
	src := manifest.ResolvePath(dirOf(d.Path), spec.Files[0])
	conv := convertFor(s, d.Path+pointer).View(s, src, func(dst string) {
		set(manifest.File(manifest.Relativize(dirOf(d.Path), dst)))
		d.Structural()
	})
	return giode.Stack(giode.Styles{Width: -1, Gap: 8}, field, conv)
}
