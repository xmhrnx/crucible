package components

import (
	"fmt"

	"github.com/xmhrnx/giode"
	"github.com/xmhrnx/giode/ui/styles/properties"

	"crucible/internal/ui/theme"
)

// MoreTile stands in for images beyond a list's visible limit.
func MoreTile(n, size int) giode.Element {
	return giode.Box(giode.Styles{Width: properties.Width(size), Height: properties.Height(size), BorderRadius: theme.RadiusMD, Background: theme.Sunken,
		BorderColor: theme.Border, BorderWidth: 1, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
		giode.Text(fmt.Sprintf("+%d more", n), giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted, FontWeight: giode.FontWeightMedium}))
}

// MaxVisibleImages is how many images a selector or gallery draws; the
// rest are counted in a MoreTile so a long batch doesn't decode hundreds
// of thumbnails.
const MaxVisibleImages = 12
