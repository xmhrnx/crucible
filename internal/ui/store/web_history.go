package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

// History is a page of outputs, newest first.
func (h *WebHost) History(f webui.Files, model string, offset, limit int) webui.HistoryPage {
	all := h.s.Runner.History.Entries
	// Unfiltered pages can jump straight to the requested offset. When
	// filtering, hash each distinct manifest path only once per request.
	page := webui.HistoryPage{Items: []webui.HistoryItem{}}
	ids := make(map[string]string)
	start := len(all)
	if model == "" {
		page.Total = len(all)
		start -= min(max(offset, 0), start)
	}
	for i := start - 1; i >= 0; i-- {
		if model == "" && len(page.Items) >= limit {
			break
		}
		e := &all[i]
		rec := &e.Record
		id, ok := ids[rec.ManifestPath]
		if !ok {
			id = webID(rec.ManifestPath)
			ids[rec.ManifestPath] = id
		}
		if model != "" {
			if id != model {
				continue
			}
			page.Total++
			if page.Total <= offset || len(page.Items) >= limit {
				continue
			}
		}
		url := f.URL(e.Path)
		page.Items = append(page.Items, webui.HistoryItem{
			ID: strings.TrimPrefix(url, "/files/"), Image: url,
			Model: rec.ManifestName, ModelID: id, Prompt: rec.Params.Prompt, Seed: rec.Seed,
			Width: rec.Params.Width, Height: rec.Params.Height,
			Created: rec.Created.Format(time.RFC3339), Duration: float64(rec.DurationMs) / 1000,
		})
	}
	return page
}

func (h *WebHost) ValidateOutputs(paths []string) error { return h.s.ValidateOutputs(paths) }

func (h *WebHost) DeleteOutputs(paths []string) error {
	if err := h.s.DeleteOutputs(paths); err != nil {
		// Filesystem errors can contain local paths.
		return errors.New("could not delete all selected outputs, check history and try again")
	}
	return nil
}

// Settings is what made a history output, for the browser's form.
func (h *WebHost) Settings(path string) (webui.OutputSettings, error) {
	var rec *jobs.Record
	for i := range h.s.Runner.History.Entries {
		if e := &h.s.Runner.History.Entries[i]; e.Path == path {
			rec = &e.Record
			break
		}
	}
	if rec == nil {
		return webui.OutputSettings{}, errors.New("that output isn't in the history anymore")
	}
	e := h.s.Entry(rec.ManifestPath)
	if e == nil || e.Doc.Manifest == nil {
		for _, x := range h.s.Entries {
			if x.Doc.Manifest != nil && x.Doc.Manifest.ID == rec.ManifestID {
				e = x
				break
			}
		}
	}
	if e == nil || e.Doc.Manifest == nil {
		return webui.OutputSettings{}, fmt.Errorf("the model %q that made this output isn't in the library", rec.ManifestName)
	}
	m := h.s.Form(e).Manifest
	vals, err := jobs.DecodeValues(m, rec.Values)
	if err != nil {
		return webui.OutputSettings{}, err
	}
	for _, in := range m.Inputs {
		if in.Type == manifest.TypeSeed {
			vals[in.ID] = jobs.SeedValue{Seed: rec.Seed, Mode: "fixed"}
		}
	}
	raw, err := encodeWebValues(m, vals, nil)
	if err != nil {
		return webui.OutputSettings{}, err
	}
	return webui.OutputSettings{Model: webID(e.Doc.Path), Values: raw}, nil
}
