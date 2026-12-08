package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// manifestHeader names the active model with its badges and an edit
// shortcut.
func manifestHeader(e *library.Entry, edit *components.IconAction) giode.Element {
	m := e.Doc.Manifest
	badges := []giode.Element{components.ArchBadge(m.Architecture)}
	for _, t := range m.Tasks {
		badges = append(badges, components.Badge(t, theme.Muted))
	}
	kids := []giode.Element{
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Gap: theme.Gap2, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(m.Name, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightSemiBold,
				Color: theme.Text, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis})),
			edit.View(false)),
		giode.Row(giode.Styles{Gap: 5}, badges...),
	}
	if m.Description != "" {
		kids = append(kids, giode.Text(m.Description, giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted}))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 8}, kids...)
}
