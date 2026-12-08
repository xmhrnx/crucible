package fields

import (
	"math"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/theme"
)

// numberField is an int or float input: a slider when the range is known,
// and a number box.
type numberField struct {
	c        Ctx
	isInt    bool
	min, max float64
	step     float64
	num      *giode.NumberInputElement
	slider   *giode.SliderElement
}

func newNumberField(c Ctx) Field {
	f := &numberField{c: c, isInt: c.In.Type == manifest.TypeInt, min: math.Inf(-1), max: math.Inf(1)}
	if c.In.Min != nil {
		f.min = *c.In.Min
	}
	if c.In.Max != nil {
		f.max = *c.In.Max
	}
	f.step = c.In.Step
	if f.step <= 0 {
		f.step = 1
		if !f.isInt {
			f.step = 0.01
		}
	}
	dec := 0
	if !f.isInt {
		dec = max(decimalsFor(f.step), 1)
	}
	v := f.value()
	f.num = giode.Input.Number(v, theme.Field().With(giode.Styles{Width: 144})).Decimals(dec).Range(f.min, f.max).Step(f.step).
		OnChange(func(x float64) {
			f.set(x)
			if f.slider != nil {
				f.slider.SetValue(f.frac(x))
			}
		})
	if f.ranged() {
		f.slider = giode.Input.Slider(giode.Styles{Color: theme.Primary, Background: theme.Border, BorderColor: theme.Text}).
			OnChange(func(t float32) {
				x := f.min + float64(t)*(f.max-f.min)
				x = math.Round(x/f.step) * f.step
				f.set(x)
				f.num.SetValue(x)
			})
		f.slider.SetValue(f.frac(v))
	}
	return f
}

func (f *numberField) ranged() bool {
	return !math.IsInf(f.min, 0) && !math.IsInf(f.max, 0) && f.max > f.min
}

func (f *numberField) frac(x float64) float32 {
	return float32((x - f.min) / (f.max - f.min))
}

func (f *numberField) value() float64 {
	switch v := f.c.F.Values[f.c.In.ID].(type) {
	case int:
		return float64(v)
	case float64:
		return v
	}
	return 0
}

func (f *numberField) set(x float64) {
	if f.isInt {
		f.c.F.Set(f.c.In.ID, int(math.Round(x)))
		return
	}
	f.c.F.Set(f.c.In.ID, x)
}

func (f *numberField) View() giode.Element {
	if f.slider == nil {
		return frame(f.c, f.num)
	}
	return frame(f.c, giode.Row(giode.Styles{Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
		giode.Box(giode.Styles{FlexGrow: 1}, f.slider), f.num))
}
