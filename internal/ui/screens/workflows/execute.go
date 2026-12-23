package workflows

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/remote"
	"crucible/internal/ui/screens/run"
	"crucible/internal/workflow"
)

// A run owns immutable copies of each form and new results. Callbacks check
// its identity so a canceled request cannot advance a subsequent run.
type execution struct {
	steps  []step
	index  int
	group  string
	cancel context.CancelFunc
}

func (sc *Screen) busy() bool { return sc.running != nil || sc.saving }

func (sc *Screen) start() {
	if sc.busy() || len(sc.steps) == 0 {
		return
	}
	ex := &execution{}
	used := map[*remote.Client]bool{}
	seen := map[string]bool{}
	for i, p := range sc.steps {
		sc.restore(p)
		why := sc.invalid(p)
		if seen[p.ID] || p.ID == "" {
			why = "Invalid step ID"
		}
		seen[p.ID] = true
		model := sc.s.RemoteModel(p.Path)
		if p.Kind == manifest.TypeText {
			model = sc.s.TextModel(p.Path)
			if model == nil {
				why = "Connect the text model in Settings first"
			}
		} else if why == "" {
			if err := run.ValidateModel(sc.s, p.form); err != nil {
				why = err.Error()
			}
		}
		if why != "" {
			sc.selectStep(p)
			sc.message = fmt.Sprintf("Step %d · %s", i+1, why)
			return
		}
		if model != nil {
			used[model.Connection()] = true
		}
		snapshot := *p
		f := *p.form
		f.Values = p.form.Values.Clone()
		snapshot.form = &f
		snapshot.Links = maps.Clone(p.Links)
		ex.steps = append(ex.steps, snapshot)
	}
	sc.s.WorkflowUses = func(c *remote.Client) bool { return used[c] }
	sc.running = ex
	sc.tabs.SetSelected(0)
	sc.results = map[string]workflow.Result{}
	sc.message = ""
	sc.next(ex)
}

func (sc *Screen) next(ex *execution) {
	if sc.running != ex {
		return
	}
	if ex.index == len(ex.steps) {
		sc.finish(nil)
		return
	}
	p := ex.steps[ex.index]
	f := *p.form
	values, err := p.Resolve(f.Manifest, f.Values, sc.results)
	if err != nil {
		sc.finish(err)
		return
	}
	f.Values = values
	advance := func(out workflow.Result, err error) {
		if sc.running != ex {
			return
		}
		if err != nil {
			sc.finish(err)
			return
		}
		ex.cancel = nil
		ex.group = ""
		sc.results[p.ID] = out
		ex.index++
		sc.next(ex)
	}
	if p.Kind == manifest.TypeText {
		m := sc.s.TextModel(p.Path)
		if m == nil {
			sc.finish(errors.New("text model disconnected"))
			return
		}
		prompt, _ := values["prompt"].(string)
		instructions, _ := values["instructions"].(string)
		ex.cancel = sc.s.Enhance(m, prompt, instructions, func(text string, err error) {
			advance(workflow.Result{Text: text}, err)
		})
		return
	}
	group, err := run.Plan(sc.s, &f)
	if err != nil {
		sc.finish(err)
		return
	}
	if len(group) == 0 {
		sc.finish(errors.New("no jobs to run"))
		return
	}
	ex.group = group[0].Group
	sc.s.Runner.EnqueueStep(group, func(paths []string, err error) {
		advance(workflow.Result{Paths: paths}, err)
	})
}

func (sc *Screen) finish(err error) {
	ex := sc.running
	if ex == nil {
		return
	}
	sc.running = nil
	sc.s.WorkflowUses = nil
	if err != nil {
		if ex.cancel != nil {
			ex.cancel()
		}
		sc.s.Runner.CancelStep(ex.group)
		sc.selectStep(sc.steps[ex.index])
		if errors.Is(err, context.Canceled) {
			sc.message = fmt.Sprintf("Stopped at step %d", ex.index+1)
		} else {
			sc.message = fmt.Sprintf("Step %d · %v", ex.index+1, err)
			sc.s.Toast(giode.ToastError, "%s", sc.message)
		}
		return
	}
	sc.selectStep(sc.steps[len(sc.steps)-1])
	sc.s.Toast(giode.ToastSuccess, "Workflow complete")
}

func (sc *Screen) status() string {
	if sc.saving {
		return "Saving…"
	}
	if ex := sc.running; ex != nil {
		label := fmt.Sprintf("Step %d of %d · %s", ex.index+1, len(ex.steps), ex.steps[ex.index].title())
		if ex.group != "" {
			if j := sc.s.Runner.Current; j != nil && j.Group == ex.group {
				label += fmt.Sprintf(" · %.0f%%", 100*j.Fraction())
			} else if sc.s.Runner.Paused {
				label += " · Queue paused"
			} else {
				label += " · Queued"
			}
		}
		return label
	}
	if len(sc.steps) > 0 && len(sc.results) == len(sc.steps) {
		return "Last run complete"
	}
	return "Run steps in order and reuse earlier results."
}

func (sc *Screen) stop() { sc.finish(context.Canceled) }
