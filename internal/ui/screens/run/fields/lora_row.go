package fields

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// loraRow is one LoRA in the stack: on/off, name, move up and down,
// strength slider and value, trigger words and remove.
type loraRow struct {
	stack  *loraStackField
	index  int
	toggle *giode.SwitchElement
	slider *giode.SliderElement
	num    *giode.NumberInputElement
	remove *components.IconAction
	up     *components.IconAction
	down   *components.IconAction
	rng    manifest.NumericRange
}

func newLoRARow(stack *loraStackField, index int) *loraRow {
	r := &loraRow{stack: stack, index: index, rng: stack.strengthRange()}
	l := stack.list()[index]
	r.toggle = giode.Input.Switch("").OnChange(func(on bool) { r.update(func(l *jobs.LoRAValue) { l.Enabled = on }) })
	r.toggle.SetChecked(l.Enabled)
	r.slider = giode.Input.Slider(giode.Styles{Color: theme.Primary, Background: theme.Border, BorderColor: theme.Text}).
		OnChange(func(t float32) {
			v := r.rng.Min + float64(t)*(r.rng.Max-r.rng.Min)
			v = math.Round(v/r.rng.Step) * r.rng.Step
			r.num.SetValue(v)
			r.update(func(l *jobs.LoRAValue) { l.Strength = v })
		})
	r.slider.SetValue(r.frac(l.Strength))
	r.num = giode.Input.Number(l.Strength, theme.Field().With(giode.Styles{Width: 140, FontSize: theme.SizeSM})).Decimals(2).Range(r.rng.Min, r.rng.Max).Step(r.rng.Step).
		OnChange(func(v float64) {
			r.slider.SetValue(r.frac(v))
			r.update(func(l *jobs.LoRAValue) { l.Strength = v })
		})
	r.remove = components.NewIconAction("x", "Remove from stack", func() { stack.removeAt(r.index) })
	r.up = components.NewIconAction("arrow-up", "Move up", func() { stack.move(r.index, -1) })
	r.down = components.NewIconAction("arrow-down", "Move down", func() { stack.move(r.index, 1) })
	return r
}

func (r *loraRow) frac(v float64) float32 {
	return float32((v - r.rng.Min) / (r.rng.Max - r.rng.Min))
}

func (r *loraRow) update(fn func(l *jobs.LoRAValue)) {
	list := r.stack.list()
	if r.index < len(list) {
		fn(&list[r.index])
		r.stack.setList(list)
	}
}

func (r *loraRow) View() giode.Element {
	list := r.stack.list()
	if r.index >= len(list) {
		return components.Hidden()
	}
	l := list[r.index]
	nameColor := giode.Color(theme.Text)
	if !l.Enabled {
		nameColor = theme.Subtle
	}
	source := "manifest"
	if l.ID == "" {
		source = "file"
	}
	kids := []giode.Element{
		giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			r.toggle,
			giode.Stack(giode.Styles{FlexGrow: 1, Gap: 2},
				giode.Text(l.Name, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: nameColor, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
				giode.Text(source, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})),
			components.If(r.index > 0, func() giode.Element { return r.up.View(false) }),
			components.If(r.index < len(list)-1, func() giode.Element { return r.down.View(false) }),
			r.remove.View(false)),
		giode.Row(giode.Styles{Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			giode.Box(giode.Styles{FlexGrow: 1}, r.slider), r.num),
	}
	if len(l.TriggerWords) > 0 {
		chips := []giode.Element{giode.Text("Triggers", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})}
		for _, w := range l.TriggerWords {
			chips = append(chips, components.Clickable("trigger", fmt.Sprint(r.stack.c.F.Path, r.index, w), func(giode.ClickEvent) {
				r.stack.insertTrigger(w)
			}, func(ps giode.PressState) giode.Element {
				bg := giode.Color(theme.PrimarySoft)
				if ps.Hovered {
					bg = theme.Selected
				}
				return giode.Row(giode.Styles{Gap: 4, Align: giode.AlignCenter, Padding: giode.SymmetricInset(8, 3), BorderRadius: 99, Background: bg},
					theme.Icon("plus", 10, theme.Primary),
					giode.Text(w, giode.Styles{FontSize: theme.SizeXS, Color: theme.Primary, FontWeight: giode.FontWeightMedium}))
			}))
		}
		kids = append(kids, giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter, Width: -1}, chips...))
	}
	if note := r.stack.note(l.ID); note != "" {
		kids = append(kids, giode.Text(strings.TrimSpace(note), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted}))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap2, Padding: giode.UniformInset(10), Background: theme.Sunken,
		BorderRadius: theme.RadiusMD, BorderColor: theme.Border, BorderWidth: 1}, kids...)
}
