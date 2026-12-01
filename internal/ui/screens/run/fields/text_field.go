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
		// A fixed height: a field that grows keeps the scroll offset it
		// took before growing and hides its first lines.
		lines := 3
		if c.In.Bind.First() == "prompt" {
			lines = 6
		}
		f.input.Lines(lines, lines)
	}
	s, _ := c.F.Values[c.In.ID].(string)
	f.input.SetText(s)
	// Text the app puts in (a preset, a restore) opens at its start.
	f.input.SetCaret(0)
	return f
}

func (f *textField) View() giode.Element {
	var extra []giode.Element
	if s, _ := f.c.F.Values[f.c.In.ID].(string); len(s) > 0 && f.c.In.Multiline {
		extra = append(extra, giode.Text(itoa(len([]rune(s)))+" chars", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
	}
	return frame(f.c, f.input, extra...)
}
