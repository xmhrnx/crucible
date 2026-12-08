package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// galleryRow is a row of the input gallery, dp.
const galleryRow = 260

// gallery keeps the input gallery's grid between frames.
type gallery struct {
	paths []string
	grid  *components.LazyGrid
}

// inputGallery shows the input images before a run: one large, or a
// scrolling grid of all of them for several, which loads only the rows in
// view.
func inputGallery(s *store.Store, paths []string) giode.Element {
	if len(paths) == 1 {
		img := s.Images.Thumb(paths[0], store.DisplaySide)
		return components.ImageFrame(img, img == nil)
	}
	g := giode.Keyed("inputgallery", "grid", func() *gallery {
		g := &gallery{}
		g.grid = components.NewLazyGrid(func() int { return len(g.paths) }, func(i int) any { return g.paths[i] },
			func(i int) giode.Element {
				img := s.Images.Thumb(g.paths[i], 768)
				return giode.Box(giode.Styles{Width: -1, Height: galleryRow, BorderRadius: theme.RadiusLG, Overflow: giode.OverflowHidden,
					Background: theme.Sunken}, components.ImageFrame(img, img == nil))
			}, 220, galleryRow, theme.Gap3)
		return g
	})
	g.paths = paths
	return giode.Box(giode.Styles{Width: -1, Height: -1}, g.grid.View())
}
