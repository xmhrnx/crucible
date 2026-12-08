package props

import (
	"strconv"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

type numberProp struct {
	input *giode.InputElement
	last  string
	set   func(*float64)
}

// Number edits an optional number: an empty field means unset.
func Number(key, label string, issues manifest.Issues, get func() *float64, set func(*float64)) giode.Element {
	p := giode.Keyed("prop-num", key, func() *numberProp {
		p := &numberProp{}
		p.input = giode.Input.Text("unset", theme.Field()).Keyboard(giode.KeyboardNumeric).OnChange(func(s string) {
			if s == p.last {
				return
			}
			p.last = s
			s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
			if s == "" {
				p.set(nil)
				return
			}
			if v, err := strconv.ParseFloat(s, 64); err == nil {
				p.set(&v)
			}
		})
		if v := get(); v != nil {
			p.last = strconv.FormatFloat(*v, 'f', -1, 64)
			p.input.SetText(p.last)
		}
		return p
	})
	p.set = set
	return components.FieldRow(label, "", nil, p.input, issues)
}

// Int edits a whole number where 0 means unset.
func Int(key, label string, issues manifest.Issues, get func() int, set func(int)) giode.Element {
	return Number(key, label, issues, func() *float64 {
		if v := get(); v != 0 {
			f := float64(v)
			return &f
		}
		return nil
	}, func(v *float64) {
		if v == nil {
			set(0)
			return
		}
		set(int(*v))
	})
}
