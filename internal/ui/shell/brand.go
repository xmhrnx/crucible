package shell

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/appinfo"
	"crucible/internal/ui/theme"
)

// Brand is the mark and app name at the top of the sidebar.
func Brand() giode.Element {
	return giode.Row(giode.Styles{Gap: 10, Align: giode.AlignCenter, Padding: giode.Inset{Top: 18, Right: 14, Bottom: 14, Left: 14}, Wrap: giode.WrapNoWrap},
		BrandMark(34),
		giode.Stack(giode.Styles{Gap: 1},
			giode.Text(appinfo.Name, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightBold, Color: theme.Text, LetterSpacing: -0.3}),
			giode.Text(appinfo.Tagline, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}),
		),
	)
}
