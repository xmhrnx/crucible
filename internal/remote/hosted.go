package remote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

func (c *Client) hostedModels(ctx context.Context) error {
	if c.key == "" {
		return errors.New("enter your API key")
	}
	seen := map[string]bool{}
	for raw := range strings.SplitSeq(c.cfg.Models, ",") {
		id := strings.Trim(strings.TrimSpace(raw), "/")
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		parts := strings.Split(id, "/")
		if len(parts) < 2 || (c.cfg.Provider == Replicate && len(parts) != 2) {
			return errors.New("enter an owner/model ID")
		}
		for _, p := range parts {
			if !safeID.MatchString(p) {
				return errors.New("invalid model ID")
			}
		}
		arch := "fal"
		field := "image_url"
		if c.cfg.Provider == Replicate {
			arch = "Replicate"
			field = "image"
			var info struct{ Name string }
			if err := c.json(ctx, "/models/"+id, nil, &info); err != nil {
				return err
			}
			if info.Name == "" {
				return errors.New("unknown Replicate model")
			}
		}
		m := &manifest.Manifest{Name: id, Architecture: arch, Inputs: []manifest.Input{
			promptInput(), imageInput(),
			{ID: "image_field", Type: manifest.TypeText, Label: "Image parameter", Default: field, Advanced: true},
			{ID: "options", Type: manifest.TypeText, Label: "Additional model inputs (JSON)", Multiline: true, Placeholder: `{"aspect_ratio":"16:9"}`, Advanced: true},
		}}
		c.addModel(id, "", m, nil)
	}
	if len(c.Models) == 0 {
		return errors.New("enter at least one model ID")
	}
	return nil
}

func hostedInputs(r jobs.RemoteRequest) (map[string]any, error) {
	values := map[string]any{}
	if raw, _ := r.Values["options"].(string); strings.TrimSpace(raw) != "" {
		if json.Unmarshal([]byte(raw), &values) != nil || values == nil {
			return nil, errors.New("additional inputs must be a JSON object")
		}
	}
	values["prompt"] = r.Values["prompt"]
	if len(r.Images) > 0 {
		field, _ := r.Values["image_field"].(string)
		if !safeID.MatchString(field) {
			return nil, errors.New("enter the model’s image parameter name")
		}
		f, err := os.Open(r.Images[0])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 8<<20+1))
		if err != nil {
			return nil, err
		}
		if len(data) > 8<<20 {
			return nil, errors.New("choose an input under 8 MiB")
		}
		mime := http.DetectContentType(data)
		if !strings.HasPrefix(mime, "image/") {
			return nil, errors.New("invalid reference image")
		}
		values[field] = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	return values, nil
}

func (m *Model) hosted(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	var result jobs.RemoteResult
	input, err := hostedInputs(r)
	if err != nil {
		return result, err
	}
	progress(jobs.RemoteProgress{Activity: "Waiting for " + r.Manifest.Architecture})
	var links []string
	if m.client.cfg.Provider == Replicate {
		links, err = m.replicate(ctx, input)
	} else {
		links, err = m.fal(ctx, input)
	}
	if err != nil {
		return result, err
	}
	if len(links) == 0 {
		return result, errors.New("the model did not return image or video links")
	}
	progress(jobs.RemoteProgress{Activity: "Downloading results"})
	for i, link := range links {
		part, err := fetchOutput(ctx, link, r, i)
		if err != nil {
			return result, err
		}
		if i > 0 && part.Video != result.Video {
			return result, errors.New("mixed image and video outputs are unsupported")
		}
		if i == 0 {
			result = part
		} else {
			result.Paths = append(result.Paths, part.Paths...)
		}
	}
	return result, nil
}

func (m *Model) replicate(ctx context.Context, input map[string]any) ([]string, error) {
	var job struct {
		ID, Status, Error string
		Output            json.RawMessage
	}
	c := m.client
	if err := c.json(ctx, "/models/"+m.id+"/predictions", map[string]any{"input": input}, &job); err != nil {
		return nil, err
	}
	if !safeID.MatchString(job.ID) {
		return nil, errors.New("invalid prediction ID")
	}
	path := "/predictions/" + job.ID
	defer c.cancelOnStop(ctx, path+"/cancel", struct{}{})
	for job.Status == "starting" || job.Status == "processing" {
		if err := wait(ctx); err != nil {
			return nil, err
		}
		if err := c.json(ctx, path, nil, &job); err != nil {
			return nil, err
		}
	}
	if job.Status != "succeeded" {
		return nil, fmt.Errorf("prediction %s: %s", job.Status, job.Error)
	}
	var link string
	if json.Unmarshal(job.Output, &link) == nil && link != "" {
		return []string{link}, nil
	}
	var links []string
	if json.Unmarshal(job.Output, &links) != nil {
		return nil, errors.New("expected a file URL or list of URLs from Replicate")
	}
	return links, nil
}

func (m *Model) fal(ctx context.Context, input map[string]any) ([]string, error) {
	var run struct {
		ID string `json:"request_id"`
	}
	c := m.client
	if err := c.json(ctx, "/"+m.id, input, &run); err != nil {
		return nil, err
	}
	if !safeID.MatchString(run.ID) {
		return nil, errors.New("invalid fal request ID")
	}
	parts := strings.Split(m.id, "/")
	path := "/" + parts[0] + "/" + parts[1] + "/requests/" + run.ID
	defer func() {
		if ctx.Err() != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if resp, err := c.do(cleanup, "PUT", path+"/cancel", nil, "", 0); err == nil {
				resp.Body.Close()
			}
		}
	}()
	for {
		var status struct{ Status string }
		if err := c.json(ctx, path+"/status", nil, &status); err != nil {
			return nil, err
		}
		if status.Status == "COMPLETED" {
			break
		}
		if status.Status != "IN_QUEUE" && status.Status != "IN_PROGRESS" {
			return nil, fmt.Errorf("fal request %s", status.Status)
		}
		if err := wait(ctx); err != nil {
			return nil, err
		}
	}
	type file struct{ URL string }
	var out struct {
		Image, Video file
		Images       []file
	}
	if err := c.json(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	if out.Video.URL != "" {
		return []string{out.Video.URL}, nil
	}
	if out.Image.URL != "" {
		return []string{out.Image.URL}, nil
	}
	var links []string
	for _, f := range out.Images {
		links = append(links, f.URL)
	}
	return links, nil
}
