package fields

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

// dropZone wraps content in a target that takes files dragged from the
// file manager, highlighting while they're over it.
func dropZone(key string, onFiles func(paths []string), content func(over bool) giode.Element) giode.Element {
	t := giode.Keyed("dropzone", key, func() *dropTarget {
		d := &dropTarget{}
		d.el = giode.DropTarget(func(st giode.DropState) giode.Element { return d.content(st.Over) }).
			Accept(giode.DragAccept[giode.DroppedFiles]()).
			OnDrop(func(e giode.DropEvent) {
				if files, ok := giode.DragPayload[giode.DroppedFiles](e.Payload); ok && d.onFiles != nil {
					d.onFiles(files.Paths)
				}
			})
		return d
	})
	t.onFiles, t.content = onFiles, content
	return t.el
}

type dropTarget struct {
	el      giode.Element
	onFiles func([]string)
	content func(over bool) giode.Element
}

// dropSurface is the dashed-looking empty drop area.
func dropSurface(over bool, title, hint string) giode.Element {
	border, bg := giode.Color(theme.Border), giode.Color(theme.Sunken)
	if over {
		border, bg = theme.Primary, theme.PrimarySoft
	}
	return giode.Stack(giode.Styles{Width: -1, Height: 110, Align: giode.AlignCenter, Justify: giode.JustifyCenter, Gap: 6,
		Background: bg, BorderColor: border, BorderWidth: 1, BorderRadius: theme.RadiusLG},
		theme.Icon("upload", 20, theme.Muted),
		giode.Text(title, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: theme.Text}),
		giode.Text(hint, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}),
	)
}
