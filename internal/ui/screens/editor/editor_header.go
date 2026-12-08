package editor

import (
	"path/filepath"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// editorHeader shows the manifest's name and file, the view switch and
// the save actions.
func editorHeader(d *Draft, tabs *giode.SegmentedElement, actions ...giode.Element) giode.Element {
	name := filepath.Base(d.Path)
	if d.M != nil && d.M.Name != "" {
		name = d.M.Name
	}
	state := components.Badge("saved", theme.Success)
	if d.Dirty() {
		state = components.Badge("unsaved", theme.Warning)
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
		Padding: giode.Inset{Top: 20, Right: 24, Bottom: 14, Left: 24}},
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 4},
			giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter}, giode.Text(name, theme.Title()), state),
			giode.Text(d.Path, theme.Mono(11).With(giode.Styles{Color: theme.Subtle, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}))),
		tabs,
		giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap}, actions...),
	)
}
