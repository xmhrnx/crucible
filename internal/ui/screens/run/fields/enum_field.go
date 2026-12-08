package fields

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// enumField is a segmented control for a few short options, a dropdown
// otherwise.
type enumField struct {
	c      Ctx
	values []string
	seg    *giode.SegmentedElement
	sel    *giode.SelectElement
}

func newEnumField(c Ctx) Field {
	f := &enumField{c: c}
	labels := make([]string, len(c.In.Options))
	total := 0
	for i, o := range c.In.Options {
		f.values = append(f.values, o.Value)
		labels[i] = o.Display()
		total += len(labels[i])
	}
	cur, _ := c.F.Values[c.In.ID].(string)
	idx := 0
	for i, v := range f.values {
		if v == cur {
			idx = i
		}
	}
	choose := func(i int) {
		if i >= 0 && i < len(f.values) {
			c.F.Set(c.In.ID, f.values[i])
		}
	}
	if len(labels) <= 4 && total <= 28 {
		f.seg = giode.Input.Segmented(labels...).OnChange(choose)
		f.seg.Styles(giode.Styles{Width: -1, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
		f.seg.SetSelected(idx)
	} else {
		f.sel = giode.Input.Select(theme.Field(), labels...).OnChange(choose).HoverColor(theme.Hover)
		f.sel.SetSelected(idx)
	}
	return f
}

func (f *enumField) View() giode.Element {
	if f.seg != nil {
		return frame(f.c, f.seg)
	}
	return frame(f.c, f.sel)
}
