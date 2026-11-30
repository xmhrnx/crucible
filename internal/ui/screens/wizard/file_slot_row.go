package wizard

import (
	"path/filepath"

	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// fileSlotRow is one file the model needs, with a Browse button.
func fileSlotRow(s *store.Store, role, label string, optional bool, path string, set func(string)) giode.Element {
	status := giode.Element(components.Badge("required", theme.Warning))
	if optional {
		status = components.Badge("optional", theme.Subtle)
	}
	name := "No file chosen"
	nameColor := giode.Color(theme.Subtle)
	if path != "" {
		name, nameColor = filepath.Base(path), theme.Text
		status = theme.Icon("check", 15, theme.Success)
	}
	browse := components.TextLink("wizbrowse", role, "Browse…", func() {
		s.PickFiles(store.ModelTypes, false, func(p []string) {
			if len(p) > 0 {
				set(p[0])
			}
		})
	})
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
		Padding: giode.SymmetricInset(12, 10), Background: theme.Sunken, BorderRadius: theme.RadiusMD},
		giode.Stack(giode.Styles{Width: 170, Gap: 2},
			giode.Text(label, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text}),
			giode.Text(role, theme.Mono(10).With(giode.Styles{Color: theme.Subtle}))),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(name, theme.Mono(12).With(giode.Styles{Color: nameColor, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}))),
		status, browse)
}
