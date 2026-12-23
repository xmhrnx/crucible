// Package workflow defines ordered generation steps. Links address stable
// step IDs rather than row numbers, so a move cannot silently retarget an input.
package workflow

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

type Document struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Steps []Step `json:"steps"`
}

type Step struct {
	ID     string                     `json:"id"`
	Path   string                     `json:"model_path"`
	Name   string                     `json:"model_name"`
	Kind   string                     `json:"output"`
	Values map[string]json.RawMessage `json:"values"`
	Links  map[string]Link            `json:"links,omitempty"`
}

type Link struct {
	From string `json:"from"`
	// An empty mode takes the first output, otherwise take all as a
	// batch of separate jobs or an ordered reference list.
	Mode engine.Mode `json:"mode,omitempty"`
}

type Result struct {
	Text  string
	Paths []string
}

func OutputKind(m *manifest.Manifest) string {
	switch m.Architecture {
	case "ComfyUI", "Replicate", "fal":
		return "media"
	}
	if caps, ok := engine.Lookup(m.Architecture); ok && caps.Video {
		return manifest.TypeVideo
	}
	for _, t := range m.Tasks {
		if strings.HasSuffix(t, "2vid") {
			return manifest.TypeVideo
		}
	}
	return manifest.TypeImage
}

func CanLink(kind string, in manifest.Input) bool {
	switch in.Type {
	case manifest.TypeImage, manifest.TypeVideo:
		return kind == in.Type || kind == "media"
	case manifest.TypeText:
		return kind == manifest.TypeText && (in.Bind.First() == "prompt" || in.Bind.First() == "negative_prompt")
	}
	return false
}

func Supports(in manifest.Input, mode engine.Mode) bool {
	if in.Type == manifest.TypeVideo {
		return mode == engine.ModeMultiRef
	}
	return in.Type == manifest.TypeImage && slices.Contains(in.Modes, mode)
}

// Check links before submitting any potentially billable work.
func (s Step) Check(m *manifest.Manifest, earlier map[string]string) error {
	for id, link := range s.Links {
		i := slices.IndexFunc(m.Inputs, func(in manifest.Input) bool { return in.ID == id })
		if i < 0 {
			return fmt.Errorf("input %q no longer exists", id)
		}
		in := m.Inputs[i]
		if !CanLink(earlier[link.From], in) {
			return fmt.Errorf("choose a compatible earlier step for %s", in.DisplayLabel())
		}
		if link.Mode != "" && (link.Mode != engine.ModeBatch && link.Mode != engine.ModeMultiRef || !Supports(in, link.Mode)) {
			return fmt.Errorf("unsupported input mode for %s", in.DisplayLabel())
		}
	}
	return nil
}

// Resolve starts with a fresh copy for each run. A missing, empty or
// incompatible output must never fall back to a previous run's input.
func (s Step) Resolve(m *manifest.Manifest, values jobs.Values, results map[string]Result) (jobs.Values, error) {
	v := values.Clone()
	for _, in := range m.Inputs {
		link, ok := s.Links[in.ID]
		if !ok {
			continue
		}
		result := results[link.From]
		if in.Type == manifest.TypeText {
			if strings.TrimSpace(result.Text) == "" {
				return nil, fmt.Errorf("no prompt for %s", in.DisplayLabel())
			}
			v[in.ID] = result.Text
			continue
		}
		files := result.Paths
		if len(files) == 0 {
			return nil, fmt.Errorf("no output for %s", in.DisplayLabel())
		}
		mode := link.Mode
		if mode == "" {
			files = files[:1]
			mode = engine.ModeSingle
			if in.Type == manifest.TypeVideo {
				mode = engine.ModeMultiRef
			} else if len(in.Modes) > 0 && !slices.Contains(in.Modes, mode) {
				mode = in.Modes[0]
			}
		}
		limit := in.MaxRefs
		if in.Type == manifest.TypeImage {
			limit = max(1, limit)
		}
		if mode == engine.ModeMultiRef && limit > 0 && len(files) > limit {
			return nil, fmt.Errorf("%s accepts up to %d references, received %d", in.DisplayLabel(), limit, len(files))
		}
		for _, p := range files {
			if !jobs.AcceptsMedia(in.Type, p) {
				return nil, fmt.Errorf("%s needs %s output", in.DisplayLabel(), in.Type)
			}
		}
		v[in.ID] = jobs.ImageValue{Mode: mode, Paths: slices.Clone(files)}
	}
	for _, in := range m.Inputs {
		if _, ok := s.Links[in.ID]; ok && !jobs.Visible(in, v) {
			return nil, fmt.Errorf("%s is hidden by this step’s settings", in.DisplayLabel())
		}
	}
	return v, nil
}
