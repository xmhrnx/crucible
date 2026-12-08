package components

import (
	"fmt"

	"gioui.org/layout"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"

	"crucible/internal/ui/theme"
)

// LazyGrid lays out many same-sized cells in rows of as many columns as
// fit, building only the rows near the viewport, so a batch of hundreds of
// images loads just the thumbnails in view. Create it once and lay it out
// with View; it fills the height it's given.
type LazyGrid struct {
	count   func() int
	key     func(i int) any
	cell    func(i int) giode.Element
	minCell float32 // narrowest a cell may get, dp
	rowH    float32 // a row's height, dp
	gap     float32
	cols    int
	list    *giode.LazyListElement
}

// NewLazyGrid makes a grid of count() cells, each at least minCell wide and
// rowHeight tall, gap apart; key identifies cell i across frames.
func NewLazyGrid(count func() int, key func(i int) any, cell func(i int) giode.Element, minCell, rowHeight, gap float32) *LazyGrid {
	g := &LazyGrid{count: count, key: key, cell: cell, minCell: minCell, rowH: rowHeight, gap: gap, cols: 1}
	g.list = giode.LazyList(g.rows, func(r int) any { return fmt.Sprint(g.cols, "|", g.key(r*g.cols)) }, g.row,
		giode.Styles{Gap: properties.Gap(gap), ScrollBar: theme.ScrollBar()})
	return g
}

func (g *LazyGrid) rows() int {
	n := g.count()
	return (n + g.cols - 1) / g.cols
}

func (g *LazyGrid) row(r int) giode.Element {
	n := g.count()
	cells := make([]giode.Element, 0, g.cols)
	for i := r * g.cols; i < min(n, (r+1)*g.cols); i++ {
		cells = append(cells, g.cell(i))
	}
	return giode.Grid(giode.Styles{Width: -1, Height: properties.Height(g.rowH), Gap: properties.Gap(g.gap),
		GridColumns: properties.GridTracks(fmt.Sprintf("repeat(%d, 1fr)", g.cols))}, cells...)
}

// View lays the grid out, fitting its columns to the width it gets.
func (g *LazyGrid) View() giode.Element {
	return giode.Raw(func(gtx layout.Context) layout.Dimensions {
		width := float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp
		cols := max(1, int((width+g.gap)/(g.minCell+g.gap)))
		if cols != g.cols {
			g.cols = cols
		}
		return g.list.Layout(gtx)
	})
}
