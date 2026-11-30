package components

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

// IconAction is a quiet square icon button with a tooltip. Create it once
// (or with giode.Keyed) and call View every frame.
type IconAction struct {
	icon    string
	btn     *giode.IconButtonElement
	tip     *giode.TooltipElement
	active  bool
	danger  bool
	onClick func()
}

// NewIconAction makes an icon button that runs onClick.
func NewIconAction(icon, tip string, onClick func()) *IconAction {
	a := &IconAction{icon: icon, onClick: onClick}
	a.btn = giode.IconButton(theme.Icon(icon, 16, theme.Muted), giode.Styles{
		Background: theme.Hover, BorderRadius: theme.RadiusMD, Padding: giode.UniformInset(7),
	}).Variant(giode.IconButtonGhost).OnClick(func() {
		if a.onClick != nil {
			a.onClick()
		}
	})
	a.btn.Label(tip)
	a.tip = giode.Tooltip(a.btn, tip)
	return a
}

// Danger tints the icon red.
func (a *IconAction) Danger() *IconAction { a.danger = true; return a }

// SetIcon swaps the icon.
func (a *IconAction) SetIcon(icon string) { a.icon = icon }

// SetTip swaps the tooltip text.
func (a *IconAction) SetTip(tip string) {
	a.tip.SetContent(tip)
	a.btn.Label(tip)
}

// OnClick replaces the handler.
func (a *IconAction) OnClick(fn func()) *IconAction { a.onClick = fn; return a }

// View lays the button out; active highlights it.
func (a *IconAction) View(active bool) giode.Element {
	color := theme.Muted
	switch {
	case active:
		color = theme.Primary
	case a.danger:
		color = theme.Danger
	}
	a.btn.Icon(theme.Icon(a.icon, 16, color))
	if active {
		a.btn.Styles(giode.Styles{Background: theme.PrimarySoft, BorderRadius: theme.RadiusMD, Padding: giode.UniformInset(7)}).Variant(giode.IconButtonContained)
	} else {
		a.btn.Styles(giode.Styles{Background: theme.Hover, BorderRadius: theme.RadiusMD, Padding: giode.UniformInset(7)}).Variant(giode.IconButtonGhost)
	}
	return a.tip
}
