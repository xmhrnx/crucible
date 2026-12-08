package components

import "github.com/xmhrnx/giode/v2"

type clickable struct {
	render  func(giode.PressState) giode.Element
	onClick func(giode.ClickEvent)
	el      *giode.PressableElement
}

// Clickable makes any content clickable with hover and press feedback.
// The pressable is kept by (scope, key), and render and onClick are
// refreshed every frame, so they may capture per-frame values.
func Clickable(scope, key any, onClick func(giode.ClickEvent), render func(giode.PressState) giode.Element) *giode.PressableElement {
	c := giode.Keyed(scope, key, func() *clickable {
		c := &clickable{}
		c.el = giode.Pressable(func(s giode.PressState) giode.Element { return c.render(s) }).
			OnClick(func(e giode.ClickEvent) {
				if c.onClick != nil {
					c.onClick(e)
				}
			})
		return c
	})
	c.render, c.onClick = render, onClick
	return c.el
}
