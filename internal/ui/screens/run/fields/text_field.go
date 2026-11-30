package fields

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

type textField struct {
	c     Ctx
	input *giode.InputElement
}

func newTextField(c Ctx) Field {
	f := &textField{c: c}
	f.input = giode.Input.Text(c.In.Placeholder, theme.Field()).OnChange(func(s string) { c.F.Set(c.In.ID, s) })
	if c.In.Multiline {
		lines := 2
		if c.In.Bind.First() == "prompt" {
			lines = 4
		}
		f.input.Lines(lines, 12)
	}
	s, _ := c.F.Values[c.In.ID].(string)
	f.input.SetText(s)
	return f
}

func (f *textField) View() giode.Element {
	var extra []giode.Element
	if s, _ := f.c.F.Values[f.c.In.ID].(string); len(s) > 0 && f.c.In.Multiline {
		extra = append(extra, giode.Text(itoa(len([]rune(s)))+" chars", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
	}
	return frame(f.c, f.input, extra...)
}
