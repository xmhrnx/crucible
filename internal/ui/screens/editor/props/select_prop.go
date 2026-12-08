package props

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

type selectProp struct {
	sel    *giode.SelectElement
	values []string
	set    func(string)
}

// Select picks one of values; labels may be nil to show the values.
func Select(key, label string, issues manifest.Issues, values, labels []string, get func() string, set func(string)) giode.Element {
	p := giode.Keyed("prop-select", key, func() *selectProp {
		p := &selectProp{values: values}
		if labels == nil {
			labels = values
		}
		p.sel = giode.Input.Select(theme.Field(), labels...).HoverColor(theme.Hover).OnChange(func(i int) { p.set(p.values[i]) })
		cur := get()
		for i, v := range values {
			if v == cur {
				p.sel.SetSelected(i)
			}
		}
		return p
	})
	p.set = set
	if label == "" {
		return p.sel
	}
	return components.FieldRow(label, "", nil, p.sel, issues)
}
