package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

// safeValues turns a browser's values into the app's, with every file a
// browser upload: media and masks name uploads, LoRAs only the
// manifest's own, so no request can point the engine at another file on
// this computer.
func safeValues(m *manifest.Manifest, req webui.RunRequest) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	upload := func(id string) (string, error) {
		if req.Upload != nil {
			if p, ok := req.Upload(id); ok {
				return p, nil
			}
		}
		return "", errors.New("an uploaded file is gone; add it again")
	}
	for _, in := range m.Inputs {
		data, ok := req.Values[in.ID]
		if !ok {
			continue
		}
		switch in.Type {
		case manifest.TypeVideo, manifest.TypeAudio, manifest.TypeImage:
			var wi webImage
			if err := json.Unmarshal(data, &wi); err != nil {
				return nil, fmt.Errorf("%s: %w", in.DisplayLabel(), err)
			}
			if wi.Mode == "" {
				wi.Mode = in.DefaultMode
				if wi.Mode == "" {
					wi.Mode = engine.ModeSingle
				}
			}
			if len(in.Modes) > 0 && !slices.Contains(in.Modes, wi.Mode) {
				return nil, fmt.Errorf("%s: mode %q isn't offered", in.DisplayLabel(), wi.Mode)
			}
			iv := jobs.ImageValue{Mode: wi.Mode}
			for _, id := range wi.Uploads {
				p, err := upload(id)
				if err != nil {
					return nil, err
				}
				if !jobs.AcceptsMedia(in.Type, p) {
					return nil, fmt.Errorf("%s requires %s files", in.DisplayLabel(), in.Type)
				}
				iv.Paths = append(iv.Paths, p)
				if o, ok := wi.PerImage[id]; ok && (o.Prompt != "" || o.NegativePrompt != "") {
					if iv.PerImage == nil {
						iv.PerImage = map[string]jobs.ImageOverride{}
					}
					iv.PerImage[p] = jobs.ImageOverride{Prompt: o.Prompt, NegativePrompt: o.NegativePrompt}
				}
			}
			b, err := json.Marshal(iv)
			if err != nil {
				return nil, err
			}
			out[in.ID] = b
		case manifest.TypeMask:
			var id string
			if err := json.Unmarshal(data, &id); err != nil {
				return nil, fmt.Errorf("%s: %w", in.DisplayLabel(), err)
			}
			p := ""
			if id != "" {
				var err error
				if p, err = upload(id); err != nil {
					return nil, err
				}
			}
			if p != "" && !jobs.IsImage(p) {
				return nil, errors.New("a mask must be an image")
			}
			b, _ := json.Marshal(p)
			out[in.ID] = b
		case manifest.TypeLoRAStack:
			var list []jobs.LoRAValue
			if err := json.Unmarshal(data, &list); err != nil {
				return nil, fmt.Errorf("%s: %w", in.DisplayLabel(), err)
			}
			type entry struct {
				ID       string  `json:"id"`
				Strength float64 `json:"strength"`
				Enabled  bool    `json:"enabled"`
			}
			kept := []entry{}
			for _, l := range list {
				if l.ID != "" {
					kept = append(kept, entry{l.ID, l.Strength, l.Enabled})
				}
			}
			b, err := json.Marshal(kept)
			if err != nil {
				return nil, err
			}
			out[in.ID] = b
		default:
			out[in.ID] = data
		}
	}
	return out, nil
}

// checkRequired is the Create screen's check for empty required text.
func checkRequired(m *manifest.Manifest, v jobs.Values) error {
	var iv jobs.ImageValue
	for _, in := range m.Inputs {
		if in.Type == manifest.TypeImage && jobs.Visible(in, v) {
			iv, _ = v[in.ID].(jobs.ImageValue)
			break
		}
	}
	for _, in := range m.Inputs {
		if in.Type != manifest.TypeText || !in.Required || !jobs.Visible(in, v) {
			continue
		}
		if t, _ := v[in.ID].(string); strings.TrimSpace(t) == "" {
			if in.Bind.First() == "prompt" && jobs.UsesOwnPrompts(iv) {
				continue
			}
			return fmt.Errorf("fill in %s", in.DisplayLabel())
		}
	}
	return nil
}
