package editor

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// issuesPanel lists every issue with the field it belongs to.
type issuesPanel struct {
	scroll *giode.ScrollElement
	draft  *Draft
}

func newIssuesPanel() *issuesPanel {
	p := &issuesPanel{}
	p.scroll = giode.Scroll(p.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return p
}

func (p *issuesPanel) content() giode.Element {
	rows := []giode.Element{}
	for _, is := range p.draft.AllIssues().Sorted() {
		path := is.Path
		if path == "" {
			path = "/"
		}
		rows = append(rows, giode.Stack(giode.Styles{Width: -1, Gap: 4, Padding: giode.SymmetricInset(0, 6)},
			giode.Text(path, theme.Mono(11).With(giode.Styles{Color: theme.Subtle})),
			components.IssueLine(is)))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 2}, rows...)
}

func (p *issuesPanel) View(d *Draft) giode.Element {
	p.draft = d
	errs, warns := d.AllIssues().Count()
	var body giode.Element = p.scroll
	if errs+warns == 0 {
		body = giode.Stack(giode.Styles{Width: -1, Gap: 8, Align: giode.AlignCenter, Padding: giode.Inset{Top: 24}},
			theme.Icon("check", 22, theme.Success),
			giode.Text("Valid", giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
			giode.Text("Schema and rules pass. Files are checked on save.", giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, TextAlign: giode.TextAlignCenter}))
	}
	return giode.Stack(giode.Styles{Width: 300, Height: -1, Gap: theme.Gap3, Padding: giode.UniformInset(16), Background: theme.Surface,
		BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1},
		giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter},
			giode.Text("Validation", theme.Overline()), components.Spacer(),
			components.If(errs > 0, func() giode.Element { return components.Badge(fmt.Sprintf("%d errors", errs), theme.Danger) }),
			components.If(warns > 0, func() giode.Element { return components.Badge(fmt.Sprintf("%d warnings", warns), theme.Warning) })),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, body))
}
