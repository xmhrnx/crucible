package run

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// inputGallery shows the input images before a run: one large, or a
// grid for several references.
func inputGallery(s *store.Store, paths []string) giode.Element {
	if len(paths) == 1 {
		img := s.Images.Thumb(paths[0], store.DisplaySide)
		return components.ImageFrame(img, img == nil)
	}
	cells := make([]giode.Element, 0, min(len(paths), components.MaxVisibleImages)+1)
	for i, p := range paths {
		if i == components.MaxVisibleImages {
			cells = append(cells, giode.Box(giode.Styles{Height: 260, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
				components.MoreTile(len(paths)-i, 160)))
			break
		}
		img := s.Images.Thumb(p, 768)
		cells = append(cells, giode.Box(giode.Styles{Height: 260, BorderRadius: theme.RadiusLG, Overflow: giode.OverflowHidden, Background: theme.Sunken},
			components.ImageFrame(img, img == nil)))
	}
	return giode.Grid(giode.Styles{Width: -1, GridColumns: "repeat(auto-fill, minmax(220, 1fr))", Gap: theme.Gap3}, cells...)
}
