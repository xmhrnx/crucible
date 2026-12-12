package jobs

import (
	"strings"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// warmupSide is the warm-up's image size: small enough to take moments,
// large enough for every model's size rules.
const warmupSide = 256

// WarmupJob loads a manifest's model ahead of the first real job: it is
// the job the form would run (same model files, engine options, LoRAs and
// first input image, so the next job finds them loaded), cut down to one
// step at a small size, and its output is thrown away. A load request
// alone isn't enough: stable-diffusion.cpp reads each part's weights the
// first time it runs and keeps them resident, and the Python engines load
// lazily too. Nothing in the form is required for it.
func WarmupJob(doc *manifest.Doc, v Values) (*Job, error) {
	m := manifest.Clone(doc.Manifest)
	for i := range m.Inputs {
		m.Inputs[i].Required = false
	}
	vals := v.Clone()
	for _, in := range m.Inputs {
		if in.Type != manifest.TypeImage {
			continue
		}
		iv, _ := vals[in.ID].(ImageValue)
		if iv.Mode == engine.ModeBatch {
			files, _ := ExpandImages(iv)
			iv = ImageValue{Mode: engine.ModeSingle, Paths: files[:min(1, len(files))]}
			vals[in.ID] = iv
		}
	}
	planned, _, err := Plan(&manifest.Doc{Path: doc.Path, Manifest: m}, vals)
	if err != nil {
		return nil, err
	}
	j := planned[0]
	p := &j.Params
	if strings.TrimSpace(p.Prompt) == "" {
		p.Prompt = "a photo"
	}
	p.SampleSteps, p.BatchCount = 1, 1
	if p.VideoFrames > 0 {
		p.VideoFrames = 5
	}
	p.Sigmas = nil
	if _, preset := engine.SigmaPresets[p.Scheduler]; preset {
		p.Scheduler = ""
	}
	p.Width, p.Height = warmupSide, warmupSide
	p.Hires, p.Stages, p.Detailers = nil, nil, nil
	j.Warmup = true
	j.InputName = "load"
	j.Group, j.GroupIndex, j.GroupSize = "", 0, 1
	return j, nil
}
