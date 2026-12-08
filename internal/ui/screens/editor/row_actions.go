package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
)

// rowActions are the move to top, up, down, to bottom and remove buttons
// of a list row, keyed by the row's pointer.
type rowActions struct {
	top, up, down, bottom, remove *components.IconAction
	move                          func(delta int)
	del                           func()
	index, count                  int
}

func actionsFor(key string) *rowActions {
	return giode.Keyed("rowactions", key, func() *rowActions {
		a := &rowActions{}
		later := func(fn func()) func() { return func() { giode.AfterLayout(fn) } }
		a.top = components.NewIconAction("arrow-up-to-line", "Move to top", later(func() { a.move(-a.index) }))
		a.up = components.NewIconAction("arrow-up", "Move up", later(func() { a.move(-1) }))
		a.down = components.NewIconAction("arrow-down", "Move down", later(func() { a.move(1) }))
		a.bottom = components.NewIconAction("arrow-down-to-line", "Move to bottom", later(func() { a.move(a.count - 1 - a.index) }))
		a.remove = components.NewIconAction("trash", "Remove", later(func() { a.del() })).Danger()
		return a
	})
}

// View lays the buttons out for row index of count; move is nil for a
// list that can't be reordered. To top and to bottom show when they'd go
// further than one place.
func (a *rowActions) View(move func(int), del func(), index, count int) giode.Element {
	a.move, a.del, a.index, a.count = move, del, index, count
	kids := []giode.Element{}
	if move != nil {
		if index > 1 {
			kids = append(kids, a.top.View(false))
		}
		if index > 0 {
			kids = append(kids, a.up.View(false))
		}
		if index < count-1 {
			kids = append(kids, a.down.View(false))
		}
		if index < count-2 {
			kids = append(kids, a.bottom.View(false))
		}
	}
	kids = append(kids, a.remove.View(false))
	return giode.Row(giode.Styles{Gap: 4, Wrap: giode.WrapNoWrap}, kids...)
}

// moveItem moves s[i] by delta places, shifting the items in between, and
// reports whether it moved.
func moveItem[T any](s []T, i, delta int) bool {
	j := i + delta
	if i < 0 || j < 0 || i >= len(s) || j >= len(s) || delta == 0 {
		return false
	}
	item := s[i]
	if j < i {
		copy(s[j+1:i+1], s[j:i])
	} else {
		copy(s[i:j], s[i+1:j+1])
	}
	s[j] = item
	return true
}
