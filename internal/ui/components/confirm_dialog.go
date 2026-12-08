package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// ConfirmDialog asks a yes/no question. Create once; call Ask to show it.
type ConfirmDialog struct {
	open      bool
	title     string
	body      string
	onConfirm func()
	dialog    *giode.DialogElement
	ok        *giode.ButtonElement
	cancel    *giode.ButtonElement
}

// NewConfirmDialog builds the dialog.
func NewConfirmDialog() *ConfirmDialog {
	d := &ConfirmDialog{}
	d.ok = NewButton(ButtonDanger, "Confirm", "", func() {
		d.open = false
		if d.onConfirm != nil {
			d.onConfirm()
		}
	})
	d.cancel = NewButton(ButtonSecondary, "Cancel", "", func() { d.open = false })
	d.dialog = giode.Dialog(&d.open, d.content, giode.Styles{Background: theme.Surface, BorderRadius: theme.RadiusXL,
		BorderColor: theme.Border, BorderWidth: 1, Width: 420})
	return d
}

// Ask shows the dialog; confirm runs when the user agrees.
func (d *ConfirmDialog) Ask(title, body, confirmLabel string, confirm func()) {
	d.title, d.body, d.onConfirm = title, body, confirm
	d.ok.Label(confirmLabel)
	d.open = true
}

func (d *ConfirmDialog) content() giode.Element {
	return giode.Stack(giode.Styles{Gap: theme.Gap4, Width: -1},
		giode.Text(d.title, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
		giode.Text(d.body, giode.Styles{FontSize: theme.SizeBase, Color: theme.Muted}),
		giode.Row(giode.Styles{Gap: theme.Gap2, Justify: giode.JustifyEnd, Width: -1}, d.cancel, d.ok),
	)
}

// View lays the dialog out (it takes no space).
func (d *ConfirmDialog) View() giode.Element { return d.dialog }
