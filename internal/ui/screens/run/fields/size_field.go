package fields

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

const customSize = "Custom…"

// sizeField picks the output size from the manifest's options or a
// custom width × height.
type sizeField struct {
	c       Ctx
	options []string
	sel     *giode.SelectElement
	w, h    *giode.NumberInputElement
	swap    *components.IconAction
	custom  bool
}

func sizeLabel(s string) string {
	if s == "match_input" {
		return "Match input image"
	}
	if w, h, ok := jobs.ParseSize(s); ok {
		return fmt.Sprintf("%d × %d  ·  %s", w, h, aspect(w, h))
	}
	return s
}

func aspect(w, h int) string {
	a, b := w, h
	for b != 0 {
		a, b = b, a%b
	}
	rw, rh := w/a, h/a
	if rw > 21 || rh > 21 {
		return fmt.Sprintf("%.2f:1", float64(w)/float64(h))
	}
	return fmt.Sprintf("%d:%d", rw, rh)
}

func newSizeField(c Ctx) Field {
	f := &sizeField{c: c}
	labels := []string{}
	for _, o := range c.In.Options {
		f.options = append(f.options, o.Value)
		labels = append(labels, sizeLabel(o.Value))
	}
	labels = append(labels, customSize)
	cur, _ := c.F.Values[c.In.ID].(string)
	idx := -1
	for i, o := range f.options {
		if o == cur {
			idx = i
		}
	}
	f.custom = idx < 0
	if f.custom {
		idx = len(labels) - 1
	}
	mult := c.In.MultipleOf
	if mult <= 0 {
		mult = 8
	}
	w, h, ok := jobs.ParseSize(cur)
	if !ok {
		w, h = 1024, 1024
	}
	f.sel = giode.Input.Select(theme.Field(), labels...).HoverColor(theme.Hover).OnChange(func(i int) {
		f.custom = i >= len(f.options)
		if f.custom {
			f.setWH()
			return
		}
		c.F.Set(c.In.ID, f.options[i])
		if w, h, ok := jobs.ParseSize(f.options[i]); ok {
			f.w.SetValue(float64(w))
			f.h.SetValue(float64(h))
		}
	})
	f.sel.SetSelected(idx)
	lo, hi := 64.0, 4096.0
	if c.In.Min != nil {
		lo = *c.In.Min
	}
	if c.In.Max != nil {
		hi = *c.In.Max
	}
	mk := func(v int) *giode.NumberInputElement {
		return giode.Input.Number(float64(v), theme.Field().With(giode.Styles{Width: -1})).Range(lo, hi).Step(float64(mult)).Decimals(0).
			OnChange(func(float64) { f.setWH() })
	}
	f.w, f.h = mk(w), mk(h)
	f.swap = components.NewIconAction("rotate", "Swap width and height", func() {
		a, b := f.w.Value(), f.h.Value()
		f.w.SetValue(b)
		f.h.SetValue(a)
		f.setWH()
	})
	return f
}

func (f *sizeField) setWH() {
	f.c.F.Set(f.c.In.ID, fmt.Sprintf("%dx%d", int(f.w.Value()), int(f.h.Value())))
}

func (f *sizeField) View() giode.Element {
	kids := []giode.Element{f.sel}
	if f.custom {
		kids = append(kids, giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			giode.Box(giode.Styles{FlexGrow: 1}, f.w),
			giode.Text("×", theme.Caption()),
			giode.Box(giode.Styles{FlexGrow: 1}, f.h),
			f.swap.View(false)))
	}
	return frame(f.c, giode.Stack(giode.Styles{Gap: theme.Gap2, Width: -1}, kids...))
}
