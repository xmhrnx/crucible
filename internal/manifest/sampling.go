package manifest

import (
	"fmt"
	"maps"
	"slices"

	"crucible/internal/engine"
)

// ForGeneration builds the form shared by Create, workflows and the web
// server. Keep the source manifest intact for the editor and file watcher.
// Hosted models supply their own fields, and mflux owns its sampling loop.
func (m *Manifest) ForGeneration() *Manifest {
	if m == nil || (!m.UsesSDCpp() && m.Backend != "torch") {
		return m
	}
	caps, ok := engine.Lookup(m.Architecture)
	if !ok {
		return m
	}
	run := *m
	run.Fixed = maps.Clone(m.Fixed)
	run.Inputs = make([]Input, len(m.Inputs), len(m.Inputs)+2)
	copy(run.Inputs, m.Inputs)
	run.addSamplingInput(caps, "sample_method", "sampler", "Sampler")
	run.addSamplingInput(caps, "scheduler", "scheduler", "Scheduler")
	for i := range run.Inputs {
		in := &run.Inputs[i]
		if in.Type != TypeEnum {
			continue
		}
		bind := in.Bind.First()
		choices := engine.SamplingChoices(m.Backend, bind)
		if len(choices) == 0 {
			continue
		}
		// A legacy shortlist may define an implicit default and display
		// labels. It never limits the backend's choices.
		in.Default = in.SamplingDefault(choices)
		options := opts(choices...)
		for _, old := range in.Options {
			if old.Label != "" {
				if j := slices.Index(choices, old.Value); j >= 0 {
					options[j].Label = old.Label
				}
			}
		}
		in.Options = options
		in.Advanced = false
		if bind == "sample_method" || bind == "scheduler" {
			in.VisibleIf = nil
			if recommended, ok := caps.Fixed[bind]; ok {
				in.Help = fmt.Sprintf("%s was distilled for %v. Other choices may reduce quality.", caps.Label, recommended)
			}
		}
	}
	return &run
}

// SamplingDefault preserves the first option of older manifests that omit
// a default, even if the backend lists its choices in another order.
func (in Input) SamplingDefault(choices []string) string {
	if def, ok := in.Default.(string); ok && def != "" {
		return def
	}
	if len(in.Options) > 0 && slices.Contains(choices, in.Options[0].Value) {
		return in.Options[0].Value
	}
	if len(choices) == 0 {
		return ""
	}
	return choices[0]
}

func (m *Manifest) addSamplingInput(caps engine.Capability, bind, id, label string) {
	if !caps.HasBind(bind) {
		return
	}
	at := len(m.Inputs)
	for i, in := range m.Inputs {
		switch in.Bind.First() {
		case bind:
			return
		case "sample_method":
			at = i + 1
		case "scheduler":
			at = i
		case "width", "seed":
			if at == len(m.Inputs) {
				at = i
			}
		}
	}
	base := id
	for n := 2; slices.ContainsFunc(m.Inputs, func(in Input) bool { return in.ID == id }); n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	// Many published manifests fix Euler or a distilled schedule. Keep
	// those settings as the initial selections, allowing per-run changes.
	def := m.Fixed[bind]
	if def == nil {
		def = caps.Fixed[bind]
	}
	delete(m.Fixed, bind)
	in := Input{ID: id, Type: TypeEnum, Bind: Bind{bind}, Label: label, Default: def}
	m.Inputs = slices.Insert(m.Inputs, at, in)
}
