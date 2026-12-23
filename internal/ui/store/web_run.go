package store

import (
	"errors"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

// webImage is an image value from a browser: uploads instead of paths.
type webImage struct {
	Mode     engine.Mode `json:"mode"`
	Uploads  []string    `json:"uploads"`
	PerImage map[string]struct {
		Prompt         string `json:"prompt"`
		NegativePrompt string `json:"negative_prompt"`
	} `json:"per_image"`
}

// Run plans jobs from a browser's form and queues them.
func (h *WebHost) Run(req webui.RunRequest) (webui.RunResult, error) {
	s := h.s
	e, err := h.entry(req.Model)
	if err != nil {
		return webui.RunResult{}, err
	}
	if e = s.FreshEntry(e.Doc.Path); e == nil {
		return webui.RunResult{}, errors.New("the manifest is gone")
	}
	if len(s.Missing(e)) > 0 {
		return webui.RunResult{}, errors.New("download the model files in the app first")
	}
	if manifest.Validate(e.Doc, true).HasErrors() {
		return webui.RunResult{}, errors.New("the manifest has errors; fix them in the app's editor first")
	}
	m := h.s.Form(e).Manifest
	raw, err := safeValues(m, req)
	if err != nil {
		return webui.RunResult{}, err
	}
	vals, err := jobs.DecodeValues(m, raw)
	if err != nil {
		return webui.RunResult{}, err
	}
	if err := checkRequired(m, vals); err != nil {
		return webui.RunResult{}, err
	}
	planned, skipped, err := jobs.Plan(e.Doc, vals)
	if err != nil {
		return webui.RunResult{}, err
	}
	r := s.Runner
	if req.Now && len(r.Queue) > 0 {
		r.Queue = append(planned, r.Queue...)
		r.Enqueue()
	} else {
		r.Enqueue(planned...)
	}
	res := webui.RunResult{Skipped: len(skipped)}
	for _, j := range planned {
		res.Jobs = append(res.Jobs, j.ID)
	}
	return res, nil
}

// Cancel stops the running job or drops a queued one.
func (h *WebHost) Cancel(jobID string) error {
	r := h.s.Runner
	if r.Current != nil && r.Current.ID == jobID {
		r.Cancel()
		return nil
	}
	for _, j := range r.Queue {
		if j.ID == jobID {
			r.Remove(jobID)
			return nil
		}
	}
	return errors.New("that job has already finished")
}
