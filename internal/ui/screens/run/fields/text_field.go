package fields

import (
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"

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
	s, _ := f.c.F.Values[f.c.In.ID].(string)
	if len(s) > 0 && f.c.In.Multiline {
		extra = append(extra, giode.Text(itoa(len([]rune(s)))+" chars", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
	}
	control := giode.Element(f.input)
	if note := f.ownPromptsNote(s); note != nil {
		control = giode.Stack(giode.Styles{Width: -1, Gap: 6}, f.input, note)
	}
	return frame(f.c, control, extra...)
}

// ownPromptsNote explains the prompt box when batch images have their own
// prompts: it's optional then, and images without one are skipped.
func (f *textField) ownPromptsNote(value string) giode.Element {
	if f.c.In.Bind.First() != "prompt" || !jobs.UsesOwnPrompts(f.c.F.Images()) {
		return nil
	}
	if strings.TrimSpace(value) != "" {
		return giode.Text("Used for the batch images that have no prompt of their own.", theme.Caption())
	}
	return giode.Text("Optional: the batch images have their own prompts. Images without one are skipped; write a prompt here to run them with it.",
		giode.Styles{FontSize: theme.SizeSM, Color: theme.Warning})
}
