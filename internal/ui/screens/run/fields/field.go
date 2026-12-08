// Package fields builds the run form's controls from manifest inputs, one
// file per input type.
package fields

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
)

// Field is one control of the run form.
type Field interface {
	View() giode.Element
}

// Ctx is what a field needs: the store, the form and its input.
type Ctx struct {
	S  *store.Store
	F  *store.Form
	In manifest.Input
}

type fieldKey struct {
	path, id, typ string
	rev           int
}

// For returns the field for an input, created once per form revision so
// it rebuilds when values are replaced (preset, reset, restore).
func For(c Ctx) Field {
	k := fieldKey{c.F.Path, c.In.ID, c.In.Type, c.F.Rev}
	return giode.Keyed("field", k, func() Field { return build(c) })
}

func build(c Ctx) Field {
	switch c.In.Type {
	case manifest.TypeText:
		return newTextField(c)
	case manifest.TypeInt, manifest.TypeFloat:
		return newNumberField(c)
	case manifest.TypeBool:
		return newBoolField(c)
	case manifest.TypeEnum:
		return newEnumField(c)
	case manifest.TypeSeed:
		return newSeedField(c)
	case manifest.TypeSize:
		return newSizeField(c)
	case manifest.TypeImage:
		return newImageField(c)
	case manifest.TypeMask:
		return newMaskField(c)
	case manifest.TypeLoRAStack:
		return newLoRAStackField(c)
	}
	return unknownField{c}
}

// frame wraps a control with the label, help, reset link and issues.
func frame(c Ctx, control giode.Element, extra ...giode.Element) giode.Element {
	var trailing giode.Element
	row := extra
	if !c.F.IsDefault(c.In.ID) {
		row = append(row, components.TextLink("reset", c.F.Path+"/"+c.In.ID, "Reset", func() {
			giode.AfterLayout(func() { c.F.Reset(c.In.ID) })
		}))
	}
	if len(row) > 0 {
		trailing = giode.Row(giode.Styles{Gap: 10, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap}, row...)
	}
	return components.FieldRow(c.In.DisplayLabel(), c.In.Help, trailing, control, nil)
}
