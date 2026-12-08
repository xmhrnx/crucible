package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// jsonTab is the raw JSON of the draft, validated as you type.
type jsonTab struct {
	input *giode.InputElement
	draft *Draft
	shown string
}

func newJSONTab() *jsonTab {
	t := &jsonTab{}
	t.input = giode.Input.Text("", theme.Field().With(theme.Mono(12)).With(giode.Styles{Height: -1, Background: theme.Sunken})).
		Multiline(true).OnChange(func(s string) {
		if t.draft != nil {
			t.shown = s
			t.draft.SetJSON(s)
		}
	})
	return t
}

func (t *jsonTab) View(d *Draft) giode.Element {
	if d != t.draft || d.JSON != t.shown {
		t.draft, t.shown = d, d.JSON
		t.input.SetText(d.JSON)
	}
	return giode.Box(giode.Styles{Width: -1, Height: -1}, t.input)
}
