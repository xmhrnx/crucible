// Package workflows edits named sequences of independent Create forms.
package workflows

import (
	"crypto/rand"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
	"crucible/internal/workflow"
)

type step struct {
	workflow.Step
	form     *store.Form
	advanced bool
	problem  string
}

func (p *step) title() string {
	if p.Name != "" {
		return p.Name
	}
	if p.Kind == manifest.TypeText {
		return "Enhance prompt"
	}
	return "Choose a model"
}

func (sc *Screen) add(chat bool) {
	p := &step{Step: workflow.Step{ID: rand.Text(), Links: make(map[string]workflow.Link)}}
	sc.steps = append(sc.steps, p)
	sc.left.ScrollToBottom()
	sc.selectStep(p)
	if chat {
		p.Kind = manifest.TypeText
		if models := sc.s.TextModels(); len(models) == 1 {
			sc.choose(p, models[0].Entry.Doc.Path)
		}
	} else if e := sc.s.ActiveEntry(); e != nil && e.Doc.Manifest != nil {
		sc.choose(p, e.Doc.Path)
	}
}

func (sc *Screen) selectStep(p *step) {
	sc.selected = p
	sc.message = ""
	sc.detail.ScrollTo(0)
	sc.tabs.SetSelected(1)
}

// A new step can start with its predecessor's output. Only propose an
// unambiguous primary input, leaving end frames and other references alone.
func (sc *Screen) choose(p *step, path string) {
	f := sc.s.StepForm(path)
	if f == nil {
		return
	}
	kind := workflow.OutputKind(f.Manifest)
	if sc.s.TextModel(path) != nil {
		kind = manifest.TypeText
	}
	p.Step = workflow.Step{ID: p.ID, Path: path, Name: f.Manifest.Name, Kind: kind, Links: map[string]workflow.Link{}}
	p.form, p.problem = f, ""
	sc.results = nil
	if i := slices.Index(sc.steps, p); i > 0 {
		prev := sc.steps[i-1]
		for _, in := range f.Manifest.Inputs {
			if !workflow.CanLink(prev.Kind, in) || !jobs.Visible(in, f.Values) || in.Bind.First() == "end_image" || in.Bind.First() == "negative_prompt" {
				continue
			}
			p.Links[in.ID] = workflow.Link{From: prev.ID}
			break
		}
	}
}

func (sc *Screen) restore(p *step) {
	if p.form != nil || p.Path == "" {
		return
	}
	if sc.s.Mobile {
		p.Path = workflow.MobilePath(filepath.Dir(sc.s.Settings.WorkflowsDir()), p.Path, "manifests")
	}
	f := sc.s.StepForm(p.Path)
	if f == nil {
		return
	}
	if len(p.Values) > 0 {
		v, err := jobs.DecodeValues(f.Manifest, p.Values)
		if err != nil {
			p.problem = err.Error()
			return
		}
		if sc.s.Mobile {
			workflow.RestoreMobileFiles(filepath.Dir(sc.s.Settings.WorkflowsDir()), f.Manifest, v)
		}
		f.Replace(v)
	}
	p.form = f
	p.problem = ""
}

func (sc *Screen) duplicate(p *step) {
	dupe := *p
	dupe.ID = rand.Text()
	dupe.Links = maps.Clone(p.Links)
	if p.form != nil {
		f := *p.form
		f.Values = p.form.Values.Clone()
		dupe.form = &f
	}
	sc.steps = slices.Insert(sc.steps, slices.Index(sc.steps, p)+1, &dupe)
	sc.selectStep(&dupe)
}

func (sc *Screen) remove(p *step) {
	i := slices.Index(sc.steps, p)
	if i < 0 {
		return
	}
	sc.steps = slices.Delete(sc.steps, i, i+1)
	delete(sc.results, p.ID)
	if len(sc.steps) == 0 {
		sc.selected = nil
		return
	}
	sc.selectStep(sc.steps[min(i, len(sc.steps)-1)])
}

func (sc *Screen) move(p *step, slot int) {
	if sc.busy() {
		return
	}
	if i := slices.Index(sc.steps, p); i >= 0 {
		giode.MoveItem(sc.steps, i, slot)
		sc.message = ""
	}
}

func (sc *Screen) invalid(p *step) string {
	if p.problem != "" {
		return p.problem
	}
	if p.form == nil || sc.s.Entry(p.Path) == nil && sc.s.TextModel(p.Path) == nil {
		if p.Path != "" {
			return "Model unavailable. Reconnect or select another model."
		}
		return "Choose a model."
	}
	if e := sc.s.Entry(p.Path); e != nil && string(e.Doc.Raw) != p.form.Raw {
		return "The model changed. Reload its settings before running."
	}
	earlier := map[string]string{}
	for _, other := range sc.steps {
		if other == p {
			break
		}
		earlier[other.ID] = other.Kind
	}
	if err := p.Check(p.form.Manifest, earlier); err != nil {
		return err.Error()
	}
	for _, in := range p.form.Manifest.Inputs {
		_, linked := p.Links[in.ID]
		if !jobs.Visible(in, p.form.Values) {
			if linked {
				return fmt.Sprintf("%s is hidden. Clear the link or change this step’s settings.", in.DisplayLabel())
			}
			continue
		}
		if linked || !in.Required {
			continue
		}
		switch v := p.form.Values[in.ID].(type) {
		case string:
			if strings.TrimSpace(v) == "" && !(in.Bind.First() == "prompt" && jobs.UsesOwnPrompts(p.form.Images())) {
				return "Fill in " + in.DisplayLabel()
			}
		case jobs.ImageValue:
			if len(v.Paths) == 0 && v.Folder == "" {
				return "Add " + in.DisplayLabel()
			}
		}
	}
	return ""
}
