package shell

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// ManifestItem is one manifest in the sidebar library: name, architecture
// badge and a valid/broken dot. Right-click opens its actions.
func ManifestItem(s *store.Store, e *library.Entry, menu *ManifestMenu) giode.Element {
	path := e.Doc.Path
	selected := s.Active == path
	loaded := s.Runner.Loaded != nil && s.Runner.Loaded.ManifestPath == path
	el := components.Clickable("manifest", path, func(ev giode.ClickEvent) {
		if ev.Button == giode.MouseSecondary {
			menu.Open(e, ev)
			return
		}
		s.Select(path)
		if s.Screen != store.ScreenEditor {
			s.Go(store.ScreenRun)
		} else {
			s.Editing = path
		}
	}, func(ps giode.PressState) giode.Element {
		bg := giode.Color("transparent")
		switch {
		case selected:
			bg = theme.Raised
		case ps.Hovered:
			bg = theme.Hover
		}
		dot := theme.Success
		switch {
		case !e.Valid():
			dot = theme.Danger
		case !e.Checked:
			dot = theme.Subtle
		case len(e.Issues) > 0:
			dot = theme.Warning
		}
		border := giode.Color("transparent")
		if selected {
			border = theme.Border
		}
		sub := []giode.Element{components.ArchBadge(e.Arch())}
		if loaded {
			sub = append(sub, components.Badge("loaded", theme.Success))
		}
		return giode.Row(giode.Styles{Width: -1, Gap: 10, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
			Padding: giode.SymmetricInset(10, 8), BorderRadius: theme.RadiusMD, Background: bg, BorderColor: border, BorderWidth: 1},
			components.StatusDot(dot),
			giode.Stack(giode.Styles{FlexGrow: 1, Gap: 5},
				giode.Text(e.Name(), giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: theme.Text,
					MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
				giode.Row(giode.Styles{Gap: 4}, sub...),
			),
		)
	})
	el.Label(e.Name())
	return el
}
