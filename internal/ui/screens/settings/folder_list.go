package settings

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// folderList shows the manifest folders with a remove action each.
func folderList(s *store.Store, onRemove func(i int)) giode.Element {
	rows := []giode.Element{}
	for i, f := range s.Settings.ManifestFolders {
		exists := store.FileExists(f)
		icon, color := "folder", giode.Color(theme.Primary)
		if !exists {
			icon, color = "alert", theme.Warning
		}
		rows = append(rows, giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
			Padding: giode.SymmetricInset(12, 8), Background: theme.Sunken, BorderRadius: theme.RadiusMD},
			theme.Icon(icon, 15, color),
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(f, theme.Mono(12).With(giode.Styles{MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}))),
			components.If(!exists, func() giode.Element { return components.Badge("missing", theme.Warning) }),
			components.TextLink("rmfolder", f, "Remove", func() { onRemove(i) }),
		))
	}
	if len(rows) == 0 {
		rows = append(rows, giode.Text("No folders. Add one to see its manifests in the sidebar.", theme.Caption()))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 6}, rows...)
}
