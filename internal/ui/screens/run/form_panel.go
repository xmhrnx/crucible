package run

import (
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/run/fields"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// formPanel is the left column: the model header, presets, the fields
// generated from the manifest and the run bar.
type formPanel struct {
	s        *store.Store
	scroll   *giode.ScrollElement
	bar      *runBar
	edit     *components.IconAction
	download *downloadCard
	torch    *giode.ButtonElement
	advanced map[string]*advancedSection
	preset   *components.PromptDialog
}

func newFormPanel(s *store.Store) *formPanel {
	p := &formPanel{s: s, bar: newRunBar(s), download: newDownloadCard(s), advanced: map[string]*advancedSection{},
		preset: components.NewPromptDialog()}
	p.torch = components.NewButton(components.ButtonPrimary, "Use PyTorch", "zap", func() { s.SwitchToTorch(s.ActiveEntry()) })
	p.edit = components.NewIconAction("pencil", "Edit manifest", func() {
		s.Editing = s.Active
		s.Go(store.ScreenEditor)
	})
	p.scroll = giode.Scroll(p.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return p
}

func (p *formPanel) content() giode.Element {
	e := p.s.ActiveEntry()
	f := p.s.Form(e)
	if f == nil {
		return components.Hidden()
	}
	kids := []giode.Element{manifestHeader(e, p.edit), p.download.View(e), fitCard(p.s, f)}
	if errs := e.Issues; store.NeedsTorch(e) {
		kids = append(kids, components.Banner(components.BannerDanger, "stable-diffusion.cpp can't load this model's files",
			torchIssue(errs)+". Switch the manifest to the PyTorch backend (ComfyUI's engine), which loads them; it's installed the first time it runs.", p.torch))
	} else if errs.HasErrors() && !store.OnlyDownloadIssues(e) {
		kids = append(kids, components.Banner(components.BannerDanger, "This manifest has errors",
			"Open it in the editor to see each one next to its field."))
	} else if warns := errs.Without(manifest.FixDownload); len(warns) > 0 && e.Checked && !warns.HasErrors() {
		kids = append(kids, components.IssueList(warns))
	}
	kids = append(kids, presetBar(p.s, f, func() {
		p.preset.Ask("Save current settings as a preset", "", "Save", func(name string) { p.s.SavePreset(f, name) })
	}), p.preset.View())
	var basic, adv []giode.Element
	group := ""
	for _, in := range f.Manifest.Inputs {
		if !jobs.Visible(in, f.Values) {
			continue
		}
		el := fields.For(fields.Ctx{S: p.s, F: f, In: in}).View()
		if in.Advanced {
			adv = append(adv, el)
			continue
		}
		if in.Group != "" && in.Group != group {
			basic = append(basic, giode.Text(in.Group, theme.Overline()))
		}
		group = in.Group
		basic = append(basic, el)
	}
	kids = append(kids, giode.Stack(giode.Styles{Width: -1, Gap: 18}, basic...))
	if len(adv) > 0 {
		sec := p.advanced[f.Path]
		if sec == nil {
			sec = &advancedSection{}
			p.advanced[f.Path] = sec
		}
		kids = append(kids, giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border}),
			sec.View(f.Path, "Advanced", len(adv), func() giode.Element {
				return giode.Stack(giode.Styles{Width: -1, Gap: 18}, adv...)
			}))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap5, Padding: giode.Inset{Top: 18, Right: 18, Bottom: 24, Left: 18}}, kids...)
}

// View lays the panel out.
func (p *formPanel) View() giode.Element {
	e := p.s.ActiveEntry()
	f := p.s.Form(e)
	if f == nil {
		msg := "Pick a model in the sidebar, or create a manifest."
		if e != nil {
			msg = "This manifest doesn't parse. Fix it in the editor."
		}
		return giode.Box(giode.Styles{Width: -1, Height: -1, Background: theme.Surface},
			components.EmptyState("box", "No model selected", msg, nil))
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Background: theme.Surface},
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, p.scroll),
		giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border}),
		p.bar.View(f),
	)
}

func torchIssue(is manifest.Issues) string {
	for _, i := range is {
		if i.Fix == manifest.FixUseTorch {
			msg, _, _ := strings.Cut(i.Message, ". The PyTorch backend")
			return msg
		}
	}
	return ""
}

// hasTask reports whether the manifest lists a task.
func hasTask(m *manifest.Manifest, t string) bool {
	for _, x := range m.Tasks {
		if x == t {
			return true
		}
	}
	return false
}
