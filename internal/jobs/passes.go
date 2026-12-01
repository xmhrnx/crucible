package jobs

import (
	"fmt"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// resolvePasses copies the manifest's stages and detailers into the job,
// with each detailer's detector file resolved.
func resolvePasses(p *engine.Params, m *manifest.Manifest, base string) error {
	p.Stages = append([]engine.Stage(nil), m.Stages...)
	files := map[string]string{}
	for _, s := range manifest.Slots(m) {
		if id, ok := strings.CutPrefix(s.Role, "detector:"); ok {
			if f, _ := s.Path.Expand(base); len(f) > 0 {
				files[id] = f[0]
			}
		}
	}
	for _, d := range m.Detailers {
		file, ok := files[d.Detector]
		if !ok && (d.Enabled == nil || *d.Enabled) {
			return fmt.Errorf("detailer %q: its detector isn't in the manifest", d.Detector)
		}
		p.Detailers = append(p.Detailers, d.Engine(file))
	}
	return nil
}

// clipStrength is a manifest LoRA's text-encoder strength, when it sets one.
func clipStrength(m *manifest.Manifest, id string) *float64 {
	if id == "" {
		return nil
	}
	for _, l := range m.Components.LoRAs {
		if l.ID == id {
			return l.ClipStrength
		}
	}
	return nil
}

// setPass sets one stages.<n>.<field> or detailers.<n>.<field> bind.
func setPass(p *engine.Params, list string, i int, field string, v any, f float64, isNum bool) error {
	text, isText := v.(string)
	on, isBool := v.(bool)
	need := func(ok bool, what string) error {
		if !ok {
			return fmt.Errorf("expected %s, got %v", what, v)
		}
		return nil
	}
	if list == "stages" {
		if i >= len(p.Stages) {
			return fmt.Errorf("the manifest has no stage %d", i)
		}
		s := &p.Stages[i]
		switch field {
		case "until_step":
			s.UntilStep = int(f)
			return need(isNum, "a number")
		case "cfg_scale":
			s.CFGScale = f
			return need(isNum, "a number")
		case "sample_method":
			s.SampleMethod = text
			return need(isText, "a sampler name")
		}
		return nil
	}
	if i >= len(p.Detailers) {
		return fmt.Errorf("the manifest has no detailer %d", i)
	}
	d := &p.Detailers[i]
	switch field {
	case "enabled":
		d.Enabled = on
		return need(isBool, "true or false")
	case "prompt":
		d.Prompt = text
		return need(isText, "text")
	case "negative_prompt":
		d.NegativePrompt = text
		return need(isText, "text")
	case "sample_method":
		d.SampleMethod = text
		return need(isText, "a sampler name")
	case "scheduler":
		d.Scheduler = text
		return need(isText, "a scheduler name")
	}
	if !isNum {
		return fmt.Errorf("expected a number, got %v", v)
	}
	switch field {
	case "strength":
		d.Strength = f
	case "steps":
		d.Steps = int(f)
	case "cfg_scale":
		d.CFGScale = f
	case "confidence":
		d.Confidence = f
	case "max_objects":
		d.MaxObjects = int(f)
	case "size":
		d.Size = int(f)
	case "padding":
		d.Padding = int(f)
	case "dilate":
		d.Dilate = int(f)
	case "blur":
		d.Blur = f
	}
	return nil
}
