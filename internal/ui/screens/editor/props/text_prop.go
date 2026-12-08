// Package props has the editor's small property controls: each edits one
// field of the manifest and shows that field's issues under it.
package props

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

type textProp struct {
	input *giode.InputElement
	last  string
	set   func(string)
}

// changed forwards real edits only: inputs report their initial text once.
func (p *textProp) changed(s string) {
	if s == p.last {
		return
	}
	p.last = s
	p.set(s)
}

// Text edits a string. key must change when the draft is rebuilt.
func Text(key, label, placeholder string, issues manifest.Issues, get func() string, set func(string)) giode.Element {
	p := giode.Keyed("prop-text", key, func() *textProp {
		p := &textProp{}
		p.input = giode.Input.Text(placeholder, theme.Field()).OnChange(p.changed)
		p.last = get()
		p.input.SetText(p.last)
		return p
	})
	p.set = set
	return components.FieldRow(label, "", nil, p.input, issues)
}

// Mono is Text in a monospaced font, for paths and patterns.
func Mono(key, label, placeholder string, issues manifest.Issues, get func() string, set func(string)) giode.Element {
	p := giode.Keyed("prop-mono", key, func() *textProp {
		p := &textProp{}
		p.input = giode.Input.Text(placeholder, theme.Field().With(theme.Mono(12))).OnChange(p.changed)
		p.last = get()
		p.input.SetText(p.last)
		return p
	})
	p.set = set
	return components.FieldRow(label, "", nil, p.input, issues)
}
