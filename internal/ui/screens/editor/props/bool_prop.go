package props

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

type boolProp struct {
	sw  *giode.SwitchElement
	set func(bool)
}

// Bool edits a flag with a labeled switch.
func Bool(key, label string, get func() bool, set func(bool)) giode.Element {
	p := giode.Keyed("prop-bool", key, func() *boolProp {
		p := &boolProp{}
		p.sw = giode.Input.Switch(label, giode.Styles{Color: theme.Text, FontSize: theme.SizeBase}).OnChange(func(v bool) { p.set(v) })
		p.sw.SetChecked(get())
		return p
	})
	p.set = set
	return p.sw
}
