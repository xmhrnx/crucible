// Package shell is the frame around the screens: the sidebar with
// navigation and the manifest library, and the status bar.
package shell

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// NavItem is one sidebar navigation row with an optional count badge.
func NavItem(s *store.Store, screen store.Screen, icon, label string, count int) giode.Element {
	active := s.Screen == screen
	el := components.Clickable("nav", screen, func(giode.ClickEvent) { s.Go(screen) }, func(ps giode.PressState) giode.Element {
		bg, fg, ic := giode.Color("transparent"), giode.Color(theme.Muted), giode.Color(theme.Subtle)
		switch {
		case active:
			bg, fg, ic = theme.Selected, theme.Text, theme.Primary
		case ps.Hovered:
			bg, fg = theme.Hover, theme.Text
		}
		kids := []giode.Element{
			theme.Icon(icon, 17, ic),
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(label, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: fg})),
		}
		if count > 0 {
			kids = append(kids, components.Badge(itoa(count), theme.Primary))
		}
		return giode.Row(giode.Styles{Width: -1, Gap: 10, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
			Padding: giode.SymmetricInset(10, 7), BorderRadius: theme.RadiusMD, Background: bg}, kids...)
	})
	el.Label(label)
	return el
}
