package remote

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

type Model struct {
	client     *Client
	workflow   []byte
	id         string
	Title      string
	LegacyPath string
	Entry      *library.Entry
	Problem    string
	Defaults   jobs.Values
}

var safeID = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,127}$`)

func (m *Model) Connection() *Client { return m.client }

func (c *Client) addModel(id, problem string, m *manifest.Manifest, vals jobs.Values) {
	// Accounts can share a provider, endpoint and model. Keep each named
	// connection's form and history stable regardless of connection order.
	legacy := sha256.Sum256([]byte(c.cfg.Provider + "\n" + c.cfg.URL + "\n" + id))
	sum := sha256.Sum256(append(legacy[:], c.Name...))
	m.ID = fmt.Sprintf("remote-%x", sum[:12])
	m.Backend = "remote"
	title := m.Name
	m.Name = c.Name + " · " + title
	m.Description = strings.TrimSpace(c.cfg.URL + "\n" + m.Description)
	raw, _ := json.Marshal(m)
	entry := &library.Entry{Doc: &manifest.Doc{Manifest: m, Path: "remote://" + m.ID, Raw: raw}, Checked: true}
	if vals == nil {
		vals = jobs.Defaults(m)
	}
	c.Models = append(c.Models, &Model{
		client: c, id: id, Title: title, LegacyPath: fmt.Sprintf("remote://remote-%x", legacy[:12]),
		Entry: entry, Problem: problem, Defaults: vals,
	})
}

func (c *Client) discover(ctx context.Context, password string) error {
	var auth struct{ Required bool }
	if err := c.json(ctx, "/api/auth", nil, &auth); err != nil {
		return err
	}
	if auth.Required {
		if password == "" {
			return errors.New("this Crucible server requires its web password")
		}
		if err := c.json(ctx, "/api/login", map[string]string{"password": password}, nil); err != nil {
			return err
		}
	}
	var st webui.State
	if err := c.json(ctx, "/api/state", nil, &st); err != nil {
		return err
	}
	if len(st.Models) == 0 {
		return errors.New("no models found on the Crucible server")
	}
	seen := map[string]bool{}
	for _, summary := range st.Models {
		if !safeID.MatchString(summary.ID) || seen[summary.ID] {
			return errors.New("invalid remote model ID")
		}
		seen[summary.ID] = true
		var d webui.ModelDetail
		if err := c.json(ctx, "/api/models/"+summary.ID, nil, &d); err != nil {
			return err
		}
		if err := c.addCrucibleModel(summary.ID, d); err != nil {
			return fmt.Errorf("%s: %w", summary.Name, err)
		}
	}
	return nil
}

// Build a form from the public API, never a runnable local manifest.
// Remote defaults and presets must not supply any local file paths.
func (c *Client) addCrucibleModel(id string, d webui.ModelDetail) error {
	m := &manifest.Manifest{Name: d.Name, Architecture: d.Architecture, Description: d.Description}
	seen := map[string]bool{}
	for _, f := range d.Fields {
		if !safeID.MatchString(f.ID) || seen[f.ID] || !slices.Contains(manifest.InputTypes, f.Type) {
			return fmt.Errorf("unsupported field %q", f.ID)
		}
		seen[f.ID] = true
		in := manifest.Input{ID: f.ID, Type: f.Type, Bind: manifest.Bind{f.Bind}, Label: f.Label, Help: f.Help, Advanced: f.Advanced, VisibleIf: f.VisibleIf, Required: f.Required, Min: f.Min, Max: f.Max, Step: f.Step, Multiline: f.Multiline, Placeholder: f.Placeholder, SeedModes: f.SeedModes, MaxRefs: f.MaxRefs, For: f.For, MultipleOf: f.MultipleOf}
		for _, o := range f.Options {
			in.Options = append(in.Options, manifest.EnumOption{Value: o.Value, Label: o.Label})
		}
		for _, mode := range f.Modes {
			in.Modes = append(in.Modes, engine.Mode(mode))
		}
		if len(in.Modes) > 0 {
			in.DefaultMode = in.Modes[0]
		}
		if f.Strength != nil {
			in.StrengthRange = &manifest.NumericRange{Min: f.Strength.Min, Max: f.Strength.Max, Step: f.Strength.Step}
		}
		for _, l := range f.LoRAs {
			m.Components.LoRAs = append(m.Components.LoRAs, manifest.LoRA{ID: l.ID, Name: l.Name, DefaultStrength: &l.Strength, TriggerWords: l.Triggers, Notes: l.Notes})
		}
		m.Inputs = append(m.Inputs, in)
	}
	for _, name := range d.Presets {
		m.Presets = append(m.Presets, manifest.Preset{Name: name})
	}
	vals, err := formValues(m, d.Values, nil)
	if err != nil {
		return err
	}
	c.addModel(id, d.Problem, m, vals)
	return nil
}

func formValues(m *manifest.Manifest, raw map[string]json.RawMessage, current jobs.Values) (jobs.Values, error) {
	out := jobs.Defaults(m)
	if current != nil {
		out = current.Clone()
	}
	for _, in := range m.Inputs {
		data, ok := raw[in.ID]
		if !ok {
			continue
		}
		switch in.Type {
		case manifest.TypeMask:
			continue
		case manifest.TypeImage, manifest.TypeAudio, manifest.TypeVideo:
			var media struct{ Mode engine.Mode }
			if json.Unmarshal(data, &media) == nil && slices.Contains(in.Modes, media.Mode) {
				iv, _ := out[in.ID].(jobs.ImageValue)
				iv.Mode = media.Mode
				out[in.ID] = iv
			}
		case manifest.TypeLoRAStack:
			var list []jobs.LoRAValue
			if err := json.Unmarshal(data, &list); err != nil {
				return nil, err
			}
			var selected []jobs.LoRAValue
			for _, v := range list {
				for _, l := range m.Components.LoRAs {
					if l.ID != "" && l.ID == v.ID {
						val := jobs.ManifestLoRA(l, v.Strength)
						val.Enabled = v.Enabled
						selected = append(selected, val)
						break
					}
				}
			}
			out[in.ID] = selected
		default:
			if err := jobs.ApplyPreset(m, out, manifest.Preset{Values: map[string]any{in.ID: data}}); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (m *Model) Preset(ctx context.Context, name string, v jobs.Values) (jobs.Values, error) {
	var reply struct{ Values map[string]json.RawMessage }
	if err := m.client.json(ctx, "/api/models/"+m.id+"/preset", map[string]string{"name": name}, &reply); err != nil {
		return nil, err
	}
	return formValues(m.Entry.Doc.Manifest, reply.Values, v)
}

func (m *Model) Generate(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	switch m.client.cfg.Provider {
	case Comfy:
		return m.comfy(ctx, r, progress)
	case Fal, Replicate:
		return m.hosted(ctx, r, progress)
	case Images:
		return m.image(ctx, r, progress)
	case Videos:
		return m.video(ctx, r, progress)
	default:
		return m.crucible(ctx, r, progress)
	}
}
