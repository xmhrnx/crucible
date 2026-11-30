package fields

import (
	"fmt"
	"math/rand"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// seedField is a seed number with a dice, a lock and the seed mode.
type seedField struct {
	c     Ctx
	modes []string
	num   *giode.NumberInputElement
	dice  *components.IconAction
	lock  *components.IconAction
	mode  *giode.SegmentedElement
}

var modeLabels = map[string]string{"random": "Random", "fixed": "Fixed", "increment": "Increment"}

func newSeedField(c Ctx) Field {
	f := &seedField{c: c, modes: c.In.SeedModes}
	if len(f.modes) == 0 {
		f.modes = []string{"random", "fixed", "increment"}
	}
	sv := f.value()
	f.num = giode.Input.Number(float64(max(sv.Seed, 0)), theme.Field().With(giode.Styles{Width: -1})).Decimals(0).Range(0, 4294967295).Step(1).
		OnChange(func(x float64) {
			v := f.value()
			v.Seed = int64(x)
			if v.Mode == "random" && f.has("fixed") {
				v.Mode = "fixed"
			}
			f.set(v)
		})
	f.dice = components.NewIconAction("dice", "New random seed", func() {
		v := f.value()
		v.Seed = rand.Int63n(1 << 32)
		if v.Mode == "random" && f.has("fixed") {
			v.Mode = "fixed"
		}
		f.num.SetValue(float64(v.Seed))
		f.set(v)
	})
	f.lock = components.NewIconAction("unlock", "Lock this seed", func() {
		v := f.value()
		if v.Mode == "random" && f.has("fixed") {
			v.Mode = "fixed"
			if v.Seed < 0 {
				v.Seed = rand.Int63n(1 << 32)
				f.num.SetValue(float64(v.Seed))
			}
		} else if f.has("random") {
			v.Mode = "random"
		}
		f.set(v)
	})
	if len(f.modes) > 1 {
		labels := make([]string, len(f.modes))
		for i, m := range f.modes {
			labels[i] = modeLabels[m]
		}
		f.mode = giode.Input.Segmented(labels...).OnChange(func(i int) {
			v := f.value()
			v.Mode = f.modes[i]
			if v.Mode != "random" && v.Seed < 0 {
				v.Seed = rand.Int63n(1 << 32)
				f.num.SetValue(float64(v.Seed))
			}
			f.set(v)
		})
		f.mode.Styles(giode.Styles{Width: -1, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	}
	return f
}

func (f *seedField) has(mode string) bool {
	for _, m := range f.modes {
		if m == mode {
			return true
		}
	}
	return false
}

func (f *seedField) value() jobs.SeedValue {
	v, _ := f.c.F.Values[f.c.In.ID].(jobs.SeedValue)
	if v.Mode == "" {
		v.Mode = "random"
	}
	return v
}

func (f *seedField) set(v jobs.SeedValue) { f.c.F.Set(f.c.In.ID, v) }

func (f *seedField) lastSeed() (int64, bool) {
	for _, j := range f.c.S.Runner.Recent {
		if j.ManifestPath == f.c.F.Path && len(j.Outputs) > 0 {
			return j.Outputs[0].Seed, true
		}
	}
	return 0, false
}

func (f *seedField) View() giode.Element {
	v := f.value()
	locked := v.Mode != "random"
	if locked {
		f.lock.SetIcon("lock")
		f.lock.SetTip("Seed is kept; click to randomize every run")
	} else {
		f.lock.SetIcon("unlock")
		f.lock.SetTip("Lock this seed")
	}
	if f.mode != nil {
		for i, m := range f.modes {
			if m == v.Mode && f.mode.Selected() != i {
				f.mode.SetSelected(i)
			}
		}
	}
	var numEl giode.Element = f.num
	if !locked {
		numEl = giode.Box(giode.Styles{Width: -1, Padding: giode.SymmetricInset(12, 9), Background: theme.Sunken, BorderRadius: theme.RadiusMD,
			BorderColor: theme.Border, BorderWidth: 1},
			giode.Text("Random each run", giode.Styles{FontSize: theme.SizeBase, Color: theme.Muted}))
	}
	rows := []giode.Element{
		giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			giode.Box(giode.Styles{FlexGrow: 1}, numEl), f.dice.View(false), f.lock.View(locked)),
	}
	if f.mode != nil {
		rows = append(rows, f.mode)
	}
	var extra []giode.Element
	if last, ok := f.lastSeed(); ok {
		extra = append(extra, components.TextLink("lastseed", f.c.F.Path, fmt.Sprintf("Last: %d", last), func() {
			v := f.value()
			v.Seed = last
			if f.has("fixed") {
				v.Mode = "fixed"
			}
			f.num.SetValue(float64(last))
			f.set(v)
		}))
	}
	return frame(f.c, giode.Stack(giode.Styles{Gap: theme.Gap2, Width: -1}, rows...), extra...)
}
