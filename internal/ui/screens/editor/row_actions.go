package editor

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
)

// rowActions are the move up, move down and remove buttons of a list row,
// keyed by the row's pointer.
type rowActions struct {
	up, down, remove *components.IconAction
	move             func(delta int)
	del              func()
}

func actionsFor(key string) *rowActions {
	return giode.Keyed("rowactions", key, func() *rowActions {
		a := &rowActions{}
		a.up = components.NewIconAction("arrow-up", "Move up", func() { giode.AfterLayout(func() { a.move(-1) }) })
		a.down = components.NewIconAction("arrow-down", "Move down", func() { giode.AfterLayout(func() { a.move(1) }) })
		a.remove = components.NewIconAction("trash", "Remove", func() { giode.AfterLayout(a.del) }).Danger()
		return a
	})
}

func (a *rowActions) View(move func(int), del func(), first, last bool) giode.Element {
	a.move, a.del = move, del
	kids := []giode.Element{}
	if move != nil {
		if !first {
			kids = append(kids, a.up.View(false))
		}
		if !last {
			kids = append(kids, a.down.View(false))
		}
	}
	kids = append(kids, a.remove.View(false))
	return giode.Row(giode.Styles{Gap: 4, Wrap: giode.WrapNoWrap}, kids...)
}

// moveItem moves s[i] by delta and reports whether it moved.
func moveItem[T any](s []T, i, delta int) bool {
	j := i + delta
	if i < 0 || j < 0 || i >= len(s) || j >= len(s) {
		return false
	}
	s[i], s[j] = s[j], s[i]
	return true
}
