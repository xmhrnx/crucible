package components

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

// ButtonKind picks a button's look.
type ButtonKind int

// Button kinds.
const (
	ButtonPrimary ButtonKind = iota
	ButtonSecondary
	ButtonOutline
	ButtonDanger
	ButtonGhost
)

// NewButton creates a styled button once; lay it out every frame.
func NewButton(kind ButtonKind, label, icon string, onClick func()) *giode.ButtonElement {
	st, color := theme.GhostButton(), giode.Color(theme.Text)
	variant := giode.VariantContained
	switch kind {
	case ButtonPrimary:
		st, color = theme.PrimaryButton(), theme.OnPrimary
	case ButtonOutline:
		st, variant = theme.OutlineButton(), giode.VariantOutlined
	case ButtonDanger:
		st, color = theme.DangerButton(), "#ffffff"
	case ButtonGhost:
		st, variant = theme.GhostButton(), giode.VariantGhost
	}
	b := giode.Button(label, st).Variant(variant).OnClick(onClick)
	if icon != "" {
		b.Icon(theme.Icon(icon, 15, color))
	}
	return b
}
