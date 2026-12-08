package fields

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

type boolField struct {
	c  Ctx
	sw *giode.SwitchElement
}

func newBoolField(c Ctx) Field {
	f := &boolField{c: c}
	f.sw = giode.Input.Switch(c.In.DisplayLabel(), giode.Styles{Color: theme.Text, FontSize: theme.SizeBase}).
		OnChange(func(on bool) { c.F.Set(c.In.ID, on) })
	b, _ := c.F.Values[c.In.ID].(bool)
	f.sw.SetChecked(b)
	return f
}

func (f *boolField) View() giode.Element { return f.sw }
