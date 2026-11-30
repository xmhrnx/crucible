// Package history is the History screen: a grid of every output, with a
// detail view to re-run, restore parameters or chain edits.
package history

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// historyTile is one output in the grid; hovering shows its model and seed.
func historyTile(s *store.Store, e jobs.HistoryEntry, open func(jobs.HistoryEntry)) giode.Element {
	img := s.Images.Thumb(e.Path, 320)
	return components.Clickable("histtile", e.Path, func(giode.ClickEvent) { open(e) }, func(ps giode.PressState) giode.Element {
		border := giode.Color(theme.Border)
		if ps.Hovered {
			border = theme.Primary
		}
		kids := []giode.Element{components.ImageFrame(img, img == nil)}
		if ps.Hovered {
			kids = append(kids, components.DeleteBadge("hist:"+e.Path, func() { s.DeleteOutput(e.Path) }))
			kids = append(kids, giode.Stack(giode.Styles{Position: giode.PositionAbsolute, Left: giode.Flush, Right: giode.Flush, Bottom: giode.Flush,
				Padding: giode.SymmetricInset(10, 8), Gap: 2, BackgroundGradient: giode.Linear(180, "#00000000", "#000000d0")},
				giode.Text(e.Record.ManifestName, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightSemiBold, Color: "#ffffff", MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
				giode.Text(fmt.Sprintf("seed %d · %s", e.Record.Seed, e.Record.Created.Format("Jan 2 15:04")), giode.Styles{FontSize: theme.SizeXS, Color: "#ffffffc0"})))
		}
		return giode.Box(giode.Styles{Width: -1, AspectRatio: 1, BorderRadius: theme.RadiusLG, Overflow: giode.OverflowHidden,
			Background: theme.Sunken, BorderColor: border, BorderWidth: 1}, kids...)
	})
}
