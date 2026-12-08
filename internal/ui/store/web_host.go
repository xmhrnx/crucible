package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

// WebHost answers the web server from the store. The server calls every
// method on the UI goroutine.
type WebHost struct{ s *Store }

// NewWebHost wraps the store for the web server.
func NewWebHost(s *Store) *WebHost { return &WebHost{s: s} }

var _ webui.Host = (*WebHost)(nil)

// webID names a manifest for browsers without giving its path away.
func webID(path string) string {
	h := sha256.Sum256([]byte(path))
	return hex.EncodeToString(h[:6])
}

func (h *WebHost) entry(id string) (*library.Entry, error) {
	for _, e := range h.s.Entries {
		if e.Doc.Manifest != nil && webID(e.Doc.Path) == id {
			return e, nil
		}
	}
	return nil, errors.New("that model isn't in the library anymore")
}

// State is the queue, the engine and the model list.
func (h *WebHost) State(f webui.Files) webui.State {
	s, r := h.s, h.s.Runner
	st := webui.State{
		Version: jobs.AppVersion,
		Paused:  r.Paused,
		Engine: webui.Engine{
			State:   [...]string{"stopped", "starting", "ready", "crashed"}[r.State],
			Backend: r.Backend, Device: r.Device, Loading: r.Loading,
			Notice: r.Notice, Crash: r.CrashMsg,
		},
		Queue:  []webui.JobView{},
		Recent: []webui.JobView{},
		Models: []webui.Model{},
	}
	if r.Loaded != nil {
		st.Engine.Loaded = r.Loaded.Name
	}
	if r.Current != nil && !r.Current.Warmup {
		v := jobView(f, r.Current)
		st.Current = &v
	}
	for _, j := range r.Queue[:min(len(r.Queue), 200)] {
		if !j.Warmup {
			st.Queue = append(st.Queue, jobView(f, j))
		}
	}
	for _, j := range r.Recent {
		if len(st.Recent) == 30 {
			break
		}
		if !j.Warmup {
			st.Recent = append(st.Recent, jobView(f, j))
		}
	}
	for _, e := range s.Entries {
		if e.Doc.Manifest != nil {
			st.Models = append(st.Models, h.model(e))
		}
	}
	if s.Active != "" {
		st.Active = webID(s.Active)
	}
	return st
}

func jobView(f webui.Files, j *jobs.Job) webui.JobView {
	v := webui.JobView{
		ID: j.ID, Model: j.Manifest.Name, ModelID: webID(j.ManifestPath),
		Status: j.Status.String(), Phase: j.Phase, Activity: j.Activity,
		Step: j.Step, Total: j.Total, Fraction: j.Fraction(), ETA: j.ETA().Seconds(),
		Prompt: j.Params.Prompt, Input: j.InputName, Error: j.Err,
		GroupIndex: j.GroupIndex, GroupSize: j.GroupSize, Cancelling: j.Cancelling,
	}
	if j.Status == jobs.Running && !j.Started.IsZero() {
		v.Elapsed = time.Since(j.Started).Seconds()
	} else if !j.Finished.IsZero() && !j.Started.IsZero() {
		v.Elapsed = j.Finished.Sub(j.Started).Seconds()
	}
	if j.Status == jobs.Running {
		v.Preview = f.URL(j.Preview)
	}
	for _, o := range j.Outputs {
		v.Outputs = append(v.Outputs, f.URL(o.Path))
	}
	return v
}

func (h *WebHost) model(e *library.Entry) webui.Model {
	m := e.Doc.Manifest
	mv := webui.Model{ID: webID(e.Doc.Path), Name: m.Name, Architecture: m.Architecture, Description: m.Description}
	switch {
	case len(h.s.Missing(e)) > 0:
		mv.Problem = "Its model files aren't downloaded yet; download them in the app."
	case !OnlyDownloadIssues(e):
		mv.Problem = "The manifest has errors; fix them in the app's editor."
	}
	return mv
}

// Model is one model's form, starting from the app's current values
// without its images, which are files on this computer.
func (h *WebHost) Model(id string) (webui.ModelDetail, error) {
	e, err := h.entry(id)
	if err != nil {
		return webui.ModelDetail{}, err
	}
	m := e.Doc.Manifest
	d := webui.ModelDetail{Model: h.model(e), Fields: []webui.Field{}}
	for _, in := range m.Inputs {
		d.Fields = append(d.Fields, webField(m, in))
	}
	for _, p := range m.Presets {
		d.Presets = append(d.Presets, p.Name)
	}
	vals := jobs.Defaults(m)
	if f := h.s.Form(e); f != nil {
		vals = f.Values.Clone()
	}
	d.Values, err = encodeWebValues(m, vals, nil)
	return d, err
}

func webField(m *manifest.Manifest, in manifest.Input) webui.Field {
	f := webui.Field{
		ID: in.ID, Type: in.Type, Bind: in.Bind.First(), Label: in.DisplayLabel(), Help: in.Help,
		Advanced: in.Advanced, Required: in.Required, VisibleIf: in.VisibleIf,
		Min: in.Min, Max: in.Max, Step: in.Step, Multiline: in.Multiline, Placeholder: in.Placeholder,
		SeedModes: in.SeedModes, MaxRefs: in.MaxRefs, For: in.For, MultipleOf: in.MultipleOf,
	}
	for _, o := range in.Options {
		label := o.Display()
		if in.Type == manifest.TypeSize && o.Label == "" {
			if w, h, ok := jobs.ParseSize(o.Value); ok {
				label = fmt.Sprintf("%d × %d", w, h)
			} else if o.Value == "match_input" {
				label = "Match input image"
			}
		}
		f.Options = append(f.Options, webui.Option{Value: o.Value, Label: label})
	}
	for _, md := range in.Modes {
		f.Modes = append(f.Modes, string(md))
	}
	if in.Type == manifest.TypeImage && len(f.Modes) == 0 {
		f.Modes = []string{string(engine.ModeSingle)}
	}
	if in.Type == manifest.TypeLoRAStack {
		if in.AllowsManifestLoRAs() {
			for _, l := range m.Components.LoRAs {
				name := l.Name
				if name == "" {
					name = l.ID
				}
				f.LoRAs = append(f.LoRAs, webui.LoRAOption{ID: l.ID, Name: name, Strength: l.Strength(), Triggers: l.TriggerWords, Notes: l.Notes})
			}
		}
		if r := in.StrengthRange; r != nil {
			f.Strength = &webui.Range{Min: r.Min, Max: r.Max, Step: r.Step}
		}
	}
	return f
}

// encodeWebValues turns values into JSON for the browser. Images and
// masks come out empty; only keep (when non-nil) is sent.
func encodeWebValues(m *manifest.Manifest, v jobs.Values, keep map[string]bool) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, in := range m.Inputs {
		if keep != nil && !keep[in.ID] {
			continue
		}
		val := v[in.ID]
		switch in.Type {
		case manifest.TypeImage:
			iv, _ := val.(jobs.ImageValue)
			val = map[string]any{"mode": iv.Mode, "uploads": []string{}}
		case manifest.TypeMask:
			val = ""
		case manifest.TypeLoRAStack:
			list, _ := val.([]jobs.LoRAValue)
			kept := []jobs.LoRAValue{}
			for _, l := range list {
				if l.ID != "" { // files picked in the app stay there
					l.Path = ""
					kept = append(kept, l)
				}
			}
			val = kept
		}
		b, err := json.Marshal(val)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", in.ID, err)
		}
		out[in.ID] = b
	}
	return out, nil
}

// Preset is the values a preset sets, ready for the form.
func (h *WebHost) Preset(id, name string) (map[string]json.RawMessage, error) {
	e, err := h.entry(id)
	if err != nil {
		return nil, err
	}
	m := e.Doc.Manifest
	for _, p := range m.Presets {
		if p.Name != name {
			continue
		}
		v := jobs.Defaults(m)
		if err := jobs.ApplyPreset(m, v, p); err != nil {
			return nil, err
		}
		keep := map[string]bool{}
		for k := range p.Values {
			keep[k] = true
		}
		return encodeWebValues(m, v, keep)
	}
	return nil, fmt.Errorf("no preset %q", name)
}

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
	m := e.Doc.Manifest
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

// safeValues turns a browser's values into the app's, with every file a
// browser upload: images and masks name uploads, LoRAs only the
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
		return "", errors.New("an uploaded image is gone; add it again")
	}
	for _, in := range m.Inputs {
		data, ok := req.Values[in.ID]
		if !ok {
			continue
		}
		switch in.Type {
		case manifest.TypeImage:
			var wi webImage
			if err := json.Unmarshal(data, &wi); err != nil {
				return nil, fmt.Errorf("%s: %w", in.DisplayLabel(), err)
			}
			if wi.Mode == "" {
				wi.Mode = engine.ModeSingle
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

// History is a page of outputs, newest first.
func (h *WebHost) History(f webui.Files, model string, offset, limit int) webui.HistoryPage {
	all := h.s.Runner.History.Entries
	page := webui.HistoryPage{Items: []webui.HistoryItem{}}
	for _, e := range slices.Backward(all) {
		rec := e.Record
		id := webID(rec.ManifestPath)
		if model != "" && id != model {
			continue
		}
		page.Total++
		if page.Total <= offset || len(page.Items) >= limit {
			continue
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
		return webui.OutputSettings{}, fmt.Errorf("the model %q that made this image isn't in the library", rec.ManifestName)
	}
	m := e.Doc.Manifest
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
