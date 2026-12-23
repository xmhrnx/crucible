package workflows

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/workflow"
)

func (sc *Screen) reload() {
	docs, err := workflow.List(sc.s.Settings.WorkflowsDir())
	sc.saved = docs
	sc.loaded = true
	if err != nil {
		sc.s.Error(err)
	}
}

func (sc *Screen) load(doc workflow.Document) {
	sc.id = doc.ID
	sc.name.SetText(doc.Name)
	sc.steps = nil
	sc.message = ""
	sc.selected = nil
	sc.results = nil
	for _, v := range doc.Steps {
		p := &step{Step: v}
		p.Links = maps.Clone(v.Links)
		if p.Links == nil {
			p.Links = map[string]workflow.Link{}
		}
		sc.restore(p)
		sc.steps = append(sc.steps, p)
	}
	if len(sc.steps) > 0 {
		sc.selectStep(sc.steps[0])
	}
	sc.tabs.SetSelected(0)
	sc.left.ScrollTo(0)
	sc.baseline = sc.state()
}

func (sc *Screen) state() []byte {
	// Only compare when switching workflows. Editing even a long batch
	// should incur no serialization on the frame path.
	type entry struct {
		Step   workflow.Step
		Values jobs.Values
	}
	list := []entry{}
	for _, p := range sc.steps {
		row := entry{Step: p.Step}
		if p.form != nil {
			row.Values = p.form.Values
		}
		list = append(list, row)
	}
	b, _ := json.Marshal([]any{sc.name.Text(), list})
	return b
}

func (sc *Screen) switchTo(doc workflow.Document) {
	if sc.busy() {
		return
	}
	if !bytes.Equal(sc.baseline, sc.state()) {
		sc.confirm.Ask("Discard unsaved changes?", "Save first to keep your changes to this workflow.", "Discard", func() { sc.load(doc) })
		return
	}
	sc.load(doc)
}

func (sc *Screen) deleteWorkflow() {
	id := sc.id
	if id == "" || sc.busy() {
		return
	}
	sc.confirm.Ask("Delete workflow?", "This removes the saved steps and their private input copies. Generated files stay in History.", "Delete", func() {
		if err := workflow.Delete(sc.s.Settings.WorkflowsDir(), id); err != nil {
			sc.s.Error(err)
			return
		}
		sc.reload()
		sc.load(workflow.Document{})
	})
}

func (sc *Screen) save() {
	if sc.busy() {
		return
	}
	name := strings.TrimSpace(sc.name.Text())
	if name == "" {
		sc.message = "Enter a workflow name."
		return
	}
	for _, d := range sc.saved {
		if d.ID != sc.id && strings.EqualFold(name, d.Name) {
			sc.message = "A workflow with this name already exists."
			return
		}
	}
	doc := workflow.Document{ID: sc.id, Name: name}
	if doc.ID == "" {
		doc.ID = rand.Text()
	}
	values := make([]jobs.Values, len(sc.steps))
	masks := make([][]string, len(sc.steps))
	for i, p := range sc.steps {
		if p.Path == "" {
			sc.message = "Choose a model for each step before saving."
			return
		}
		step := p.Step
		step.Links = maps.Clone(step.Links)
		if p.form != nil {
			values[i] = p.form.Values.Clone()
			for _, in := range p.form.Manifest.Inputs {
				if in.Type == manifest.TypeMask {
					masks[i] = append(masks[i], in.ID)
				}
			}
		}
		doc.Steps = append(doc.Steps, step)
	}
	sc.saving = true
	sc.message = ""
	index := slices.Index(sc.steps, sc.selected)
	dir, temp := sc.s.Settings.WorkflowsDir(), sc.s.TempDir()
	go func() {
		err := write(dir, temp, &doc, values, masks)
		sc.s.Runner.Client.Post(func() {
			sc.saving = false
			if err != nil {
				sc.message = err.Error()
				return
			}
			sc.reload()
			out := sc.results
			sc.load(doc)
			sc.results = out
			if index >= 0 {
				sc.selected = sc.steps[index]
			}
			sc.s.Toast(giode.ToastSuccess, "Saved %s", doc.Name)
		})
	}()
}

func write(dir, temp string, doc *workflow.Document, values []jobs.Values, masks [][]string) error {
	if len(doc.Steps) == 0 {
		return errors.New("add a step before saving")
	}
	for i, v := range values {
		if v == nil {
			continue
		}
		if err := workflow.PinInputs(dir, doc.ID, temp, v, masks[i]); err != nil {
			return err
		}
		raw := make(map[string]json.RawMessage, len(v))
		for k, value := range v {
			b, err := json.Marshal(value)
			if err != nil {
				return err
			}
			raw[k] = b
		}
		doc.Steps[i].Values = raw
	}
	return workflow.Save(dir, *doc)
}
