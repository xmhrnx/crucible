package editor

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

var typeIcons = map[string]string{
	manifest.TypeText: "pencil", manifest.TypeInt: "hash", manifest.TypeFloat: "sliders", manifest.TypeBool: "check",
	manifest.TypeEnum: "list", manifest.TypeSeed: "dice", manifest.TypeSize: "crop", manifest.TypeImage: "images",
	manifest.TypeMask: "brush", manifest.TypeLoRAStack: "layers",
}

// inputRow is one input of the form: a summary line that expands into
// its fields.
func inputRow(d *Draft, i int, open map[string]bool) giode.Element {
	in := &d.M.Inputs[i]
	ptr := fmt.Sprintf("/inputs/%d", i)
	issues := d.Issues.At(ptr)
	key := d.Key(ptr)
	expanded := open[in.ID]
	errDot := components.Hidden()
	if issues.HasErrors() {
		errDot = components.Badge(fmt.Sprintf("%d issue(s)", len(issues)), theme.Danger)
	}
	head := components.Clickable("inputhead", key, func(giode.ClickEvent) { open[in.ID] = !open[in.ID] }, func(ps giode.PressState) giode.Element {
		chev := "chevron-right"
		if expanded {
			chev = "chevron-down"
		}
		tags := []giode.Element{components.Badge(in.Type, theme.Primary)}
		if in.Advanced {
			tags = append(tags, components.Badge("advanced", theme.Subtle))
		}
		return giode.Row(giode.Styles{FlexGrow: 1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			theme.Icon(chev, 14, theme.Subtle),
			giode.Box(giode.Styles{Width: 30, Height: 30, BorderRadius: theme.RadiusMD, Background: theme.PrimarySoft, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
				theme.Icon(typeIcons[in.Type], 15, theme.Primary)),
			giode.Stack(giode.Styles{FlexGrow: 1, Gap: 3},
				giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter},
					append([]giode.Element{giode.Text(in.DisplayLabel(), giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text})}, tags...)...),
				giode.Text(in.ID+"  →  "+bindText(in.Bind), theme.Mono(11).With(giode.Styles{Color: theme.Muted}))),
			errDot)
	})
	actions := actionsFor(key).View(func(delta int) {
		if moveItem(d.M.Inputs, i, delta) {
			d.Structural()
		}
	}, func() {
		d.M.Inputs = append(d.M.Inputs[:i], d.M.Inputs[i+1:]...)
		d.Structural()
	}, i, len(d.M.Inputs))
	// The header grows into the space the actions leave; laid out on its
	// own, the clickable takes the whole row and squeezes them out.
	kids := []giode.Element{giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		giode.Box(giode.Styles{FlexGrow: 1}, head), actions)}
	if expanded {
		kids = append(kids, giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border}), inputCommon(d, i), inputDetails(d, i))
	} else if len(issues) > 0 {
		kids = append(kids, components.IssueList(issues))
	}
	border := giode.Color(theme.Border)
	if issues.HasErrors() {
		border = theme.Danger
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: border, BorderWidth: 1}, kids...)
}

func bindText(b manifest.Bind) string {
	if len(b) == 1 {
		return b[0]
	}
	return fmt.Sprint([]string(b))
}

// inputCommon edits the fields every input has.
func inputCommon(d *Draft, i int) giode.Element {
	in := &d.M.Inputs[i]
	ptr := fmt.Sprintf("/inputs/%d", i)
	k := func(f string) string { return d.Key(ptr + "/" + f) }
	is := func(f string) manifest.Issues { return d.Issues.At(ptr + "/" + f) }
	cap, _ := engine.Lookup(d.M.Architecture)
	var binds []string
	for _, b := range cap.Binds {
		if info, ok := engine.LookupBind(b); ok && containsType(info.Types, in.Type) {
			binds = append(binds, b)
		}
	}
	var bindEl giode.Element
	if in.Type == manifest.TypeSize {
		bindEl = props.Mono(k("bind"), "Binds", "", is("bind"), func() string { return "width, height" }, func(string) {})
	} else {
		bindEl = props.Select(k("bind"), "Binds", is("bind"), append(binds, keepUnknown(binds, in.Bind.First())...), nil,
			func() string { return in.Bind.First() }, func(v string) { in.Bind = manifest.Bind{v}; d.Changed() })
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3},
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr 1fr", Gap: theme.Gap3},
			props.Mono(k("id"), "ID", "", is("id"), func() string { return in.ID }, func(v string) { in.ID = v; d.Changed() }),
			props.Text(k("label"), "Label", in.DisplayLabel(), is("label"), func() string { return in.Label }, func(v string) { in.Label = v; d.Changed() }),
			bindEl),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "2fr 1fr", Gap: theme.Gap3},
			props.Text(k("help"), "Help", "Shown in a tooltip", is("help"), func() string { return in.Help }, func(v string) { in.Help = v; d.Changed() }),
			props.Text(k("group"), "Group", "", is("group"), func() string { return in.Group }, func(v string) { in.Group = v; d.Changed() })),
		giode.Row(giode.Styles{Gap: theme.Gap5},
			props.Bool(k("advanced"), "Advanced (collapsed)", func() bool { return in.Advanced }, func(v bool) { in.Advanced = v; d.Changed() }),
			props.Bool(k("required"), "Required", func() bool { return in.Required }, func(v bool) { in.Required = v; d.Changed() })),
	)
}

func containsType(list []string, t string) bool {
	for _, x := range list {
		if x == t {
			return true
		}
	}
	return false
}

// keepUnknown keeps an invalid current bind selectable so the select shows
// it (with its error) instead of silently changing it.
func keepUnknown(valid []string, cur string) []string {
	if cur == "" || containsType(valid, cur) {
		return nil
	}
	return []string{cur}
}
