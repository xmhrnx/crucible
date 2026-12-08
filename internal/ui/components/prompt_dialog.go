package components

import (
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// PromptDialog asks for one line of text.
type PromptDialog struct {
	open     bool
	title    string
	onSubmit func(string)
	field    *giode.InputElement
	dialog   *giode.DialogElement
	ok       *giode.ButtonElement
	cancel   *giode.ButtonElement
}

// NewPromptDialog builds the dialog.
func NewPromptDialog() *PromptDialog {
	d := &PromptDialog{}
	submit := func() {
		text := strings.TrimSpace(d.field.Text())
		if text == "" {
			return
		}
		d.open = false
		if d.onSubmit != nil {
			d.onSubmit(text)
		}
	}
	d.field = giode.Input.Text("", theme.Field()).Submit(func(string) { submit() })
	d.ok = NewButton(ButtonPrimary, "Save", "", submit)
	d.cancel = NewButton(ButtonSecondary, "Cancel", "", func() { d.open = false })
	d.dialog = giode.Dialog(&d.open, d.content, giode.Styles{Background: theme.Surface, BorderRadius: theme.RadiusXL,
		BorderColor: theme.Border, BorderWidth: 1, Width: 420})
	return d
}

// Ask shows the dialog with an initial value.
func (d *PromptDialog) Ask(title, value, okLabel string, submit func(string)) {
	d.title, d.onSubmit = title, submit
	d.field.SetText(value)
	d.field.SelectAll()
	d.field.Focus()
	d.ok.Label(okLabel)
	d.open = true
}

func (d *PromptDialog) content() giode.Element {
	return giode.Stack(giode.Styles{Gap: theme.Gap4, Width: -1},
		giode.Text(d.title, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
		d.field,
		giode.Row(giode.Styles{Gap: theme.Gap2, Justify: giode.JustifyEnd, Width: -1}, d.cancel, d.ok),
	)
}

// View lays the dialog out (it takes no space).
func (d *PromptDialog) View() giode.Element { return d.dialog }
