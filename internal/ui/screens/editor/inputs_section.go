package editor

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// inputsSection lists the run form's inputs in order.
func inputsSection(d *Draft, open map[string]bool, add giode.Element) giode.Element {
	rows := []giode.Element{giode.Text("The run form shows these in this order. Expand one to edit it.", theme.Caption())}
	for i := range d.M.Inputs {
		rows = append(rows, inputRow(d, i, open))
	}
	return components.Section(fmt.Sprintf("Form inputs · %d", len(d.M.Inputs)), add, rows...)
}

// newInput makes an input of a type with a free id and a sensible bind.
func newInput(d *Draft, typ string) manifest.Input {
	cap, _ := engine.Lookup(d.M.Architecture)
	in := manifest.Input{Type: typ}
	for _, b := range cap.Binds {
		info, _ := engine.LookupBind(b)
		if containsType(info.Types, typ) && !bound(d.M, b) {
			in.Bind = manifest.Bind{b}
			break
		}
	}
	if typ == manifest.TypeSize {
		in.Bind = manifest.Bind{"width", "height"}
		in.Options = []manifest.EnumOption{{Value: "1024x1024"}}
	}
	if typ == manifest.TypeEnum {
		in.Options = []manifest.EnumOption{{Value: "euler"}}
	}
	base := typ
	if b := in.Bind.First(); b != "" && typ != manifest.TypeSize {
		base = b
	}
	in.ID = base
	for n := 2; idTaken(d.M, in.ID); n++ {
		in.ID = fmt.Sprintf("%s_%d", base, n)
	}
	if typ == manifest.TypeMask {
		for _, x := range d.M.Inputs {
			if x.Type == manifest.TypeImage {
				in.For = x.ID
			}
		}
	}
	return in
}

func bound(m *manifest.Manifest, b string) bool {
	for _, in := range m.Inputs {
		for _, x := range in.Bind {
			if x == b {
				return true
			}
		}
	}
	return false
}

func idTaken(m *manifest.Manifest, id string) bool {
	for _, in := range m.Inputs {
		if in.ID == id {
			return true
		}
	}
	return false
}
