package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// BannerKind picks a banner's colors.
type BannerKind int

// Banner kinds.
const (
	BannerInfo BannerKind = iota
	BannerWarning
	BannerDanger
	BannerSuccess
)

func (k BannerKind) colors() (fg, bg giode.Color, icon string) {
	switch k {
	case BannerWarning:
		return theme.Warning, theme.WarningSoft, "alert"
	case BannerDanger:
		return theme.Danger, theme.DangerSoft, "alert"
	case BannerSuccess:
		return theme.Success, theme.SuccessSoft, "check"
	}
	return theme.Info, theme.InfoSoft, "info"
}

// Banner is a tinted notice with a title, a body and actions.
func Banner(kind BannerKind, title, body string, actions ...giode.Element) giode.Element {
	fg, bg, icon := kind.colors()
	text := []giode.Element{giode.Text(title, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text})}
	if body != "" {
		text = append(text, giode.Text(body, giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted}))
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
		Padding: giode.SymmetricInset(14, 10), Background: bg, BorderRadius: theme.RadiusLG,
		BorderColor: giode.Mix(fg, bg, 0.35), BorderWidth: 1},
		theme.Icon(icon, 18, fg),
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 2}, text...),
		giode.Row(giode.Styles{Gap: theme.Gap2, Wrap: giode.WrapNoWrap}, actions...),
	)
}
