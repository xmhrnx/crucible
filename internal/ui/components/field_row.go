package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/theme"
)

// FieldRow is a form field: label, help tip and a trailing element over
// the control, with issues underneath.
func FieldRow(label, help string, trailing, control giode.Element, issues manifest.Issues) giode.Element {
	head := []giode.Element{giode.Text(label, theme.Label())}
	if help != "" {
		head = append(head, HelpTip(help))
	}
	head = append(head, Spacer())
	if trailing != nil {
		head = append(head, trailing)
	}
	return giode.Stack(giode.Styles{Gap: 6, Width: -1},
		giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter, Width: -1, Wrap: giode.WrapNoWrap, MinHeight: 18}, head...),
		control,
		IssueList(issues),
	)
}
