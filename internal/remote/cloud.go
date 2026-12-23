package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

func (c *Client) cloudModels(ctx context.Context) error {
	var reply struct{ Data []struct{ ID string } }
	err := c.json(ctx, "/models", nil, &reply)
	var e *httpError
	if err != nil && (!errors.As(err, &e) || (e.code != 404 && e.code != 405)) {
		return err
	}
	ids := strings.FieldsFunc(c.cfg.Models, func(r rune) bool { return r == ',' || r == '\n' })
	video := c.cfg.Provider == Videos
	if len(ids) == 0 {
		for _, row := range reply.Data {
			id := row.ID
			if video && strings.HasPrefix(id, "sora") || !video && (strings.HasPrefix(id, "gpt-image") || strings.HasPrefix(id, "dall-e") || strings.HasPrefix(id, "chatgpt-image")) {
				ids = append(ids, id)
			}
		}
	}
	seen := map[string]bool{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		m := &manifest.Manifest{Name: id, Architecture: "Cloud image", Inputs: []manifest.Input{promptInput()}}
		sizes := []string{"1024x1024", "1536x1024", "1024x1536"}
		switch {
		case video:
			m.Architecture = "Cloud video"
			m.Tasks = []string{"txt2vid"}
			sizes = []string{"1280x720", "720x1280"}
			if strings.HasPrefix(id, "sora-2-pro") {
				sizes = append(sizes, "1792x1024", "1024x1792")
			}
			m.Inputs = append(m.Inputs, choice("seconds", "Duration (seconds)", "4", "8", "12"))
		case id == "dall-e-2":
			sizes = []string{"1024x1024", "512x512", "256x256"}
		case id == "dall-e-3":
			sizes = []string{"1024x1024", "1792x1024", "1024x1792"}
		}
		m.Inputs = append(m.Inputs, choice("size", "Size", sizes...))
		if id != "dall-e-3" {
			m.Inputs = append(m.Inputs, imageInput())
		}
		c.addModel(id, "", m, nil)
	}
	if len(c.Models) == 0 {
		return errors.New("enter the model IDs supported by this endpoint")
	}
	return nil
}

func promptInput() manifest.Input {
	return manifest.Input{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}, Required: true, Label: "Prompt", Multiline: true}
}
func imageInput() manifest.Input {
	return manifest.Input{ID: "image", Type: manifest.TypeImage, Bind: manifest.Bind{"init_image"}, Label: "Input image", Modes: []engine.Mode{engine.ModeSingle, engine.ModeBatch}, DefaultMode: engine.ModeSingle}
}
func choice(id, label string, options ...string) manifest.Input {
	in := manifest.Input{ID: id, Type: manifest.TypeEnum, Label: label}
	for _, v := range options {
		in.Options = append(in.Options, manifest.EnumOption{Value: v})
	}
	return in
}

func (m *Model) image(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	var response struct {
		Data []struct {
			Base64 string `json:"b64_json"`
			URL    string
		}
	}
	var result jobs.RemoteResult
	progress(jobs.RemoteProgress{Activity: "Generating image"})
	fields := map[string]string{"model": m.id, "prompt": fmt.Sprint(r.Values["prompt"]), "size": fmt.Sprint(r.Values["size"])}
	if strings.HasPrefix(m.id, "dall-e") {
		fields["response_format"] = "b64_json"
	}
	var err error
	if len(r.Images) > 0 {
		err = m.client.multipart(ctx, "/images/edits", fields, "image", r.Images[0], &response)
	} else {
		err = m.client.json(ctx, "/images/generations", fields, &response)
	}
	if err != nil {
		return result, err
	}
	if len(response.Data) == 0 {
		return result, errors.New("no image returned by the provider")
	}
	item := response.Data[0]
	if item.Base64 != "" {
		return saveMedia(r, base64.NewDecoder(base64.StdEncoding, strings.NewReader(item.Base64)), false, 0)
	}
	return fetchOutput(ctx, item.URL, r, 0)
}

func (m *Model) video(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	var job struct {
		ID, Status string
		Progress   float64
		Error      struct{ Message string }
	}
	var result jobs.RemoteResult
	fields := map[string]string{"model": m.id}
	for _, k := range []string{"prompt", "size", "seconds"} {
		fields[k] = fmt.Sprint(r.Values[k])
	}
	ref := ""
	if len(r.Images) > 0 {
		ref = r.Images[0]
	}
	c := m.client
	if err := c.multipart(ctx, "/videos", fields, "input_reference", ref, &job); err != nil {
		return result, err
	}
	if !safeID.MatchString(job.ID) {
		return result, errors.New("invalid video job ID")
	}
	path := "/videos/" + job.ID
	for {
		switch job.Status {
		case "completed":
			progress(jobs.RemoteProgress{Activity: "Downloading video"})
			return c.download(ctx, path+"/content", r, true, 0)
		case "queued", "in_progress":
			progress(jobs.RemoteProgress{Activity: "Generating video", Step: int(job.Progress), Total: 100})
		default:
			return result, fmt.Errorf("video job %s: %s", job.Status, job.Error.Message)
		}
		if err := wait(ctx); err != nil {
			return result, err
		}
		if err := c.json(ctx, path, nil, &job); err != nil {
			return result, err
		}
	}
}
