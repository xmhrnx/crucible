package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

// Keep every node and link in the API export, including custom nodes.
// Decode a fresh copy per job so simultaneous edits cannot change a run.
type graph map[string]struct {
	Type   string         `json:"class_type"`
	Inputs map[string]any `json:"inputs"`
	Meta   struct {
		Title string `json:"title"`
	} `json:"_meta"`
}

func readGraph(data []byte) (graph, error) {
	var g graph
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&g) != nil || len(g) == 0 || !json.Valid(data) {
		return nil, errors.New("select a ComfyUI workflow exported in API format")
	}
	for _, n := range g {
		if n.Type == "" || n.Inputs == nil {
			return nil, errors.New("use Export (API) in ComfyUI to save this workflow")
		}
	}
	return g, nil
}

func workflowData(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("choose an API workflow JSON file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errors.New("workflow exceeds 8 MiB")
	}
	return data, nil
}

func (c *Client) comfyModel(ctx context.Context, path string) error {
	data, err := workflowData(path)
	if err != nil {
		return err
	}
	g, err := readGraph(data)
	if err != nil {
		return err
	}
	m := &manifest.Manifest{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Architecture: "ComfyUI"}
	var hasSeed, hasImage, hasPrompt bool
	neg := map[string]bool{}
	for _, n := range g {
		if link, ok := n.Inputs["negative"].([]any); ok && len(link) > 0 {
			neg[fmt.Sprint(link[0])] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(g)) {
		n := g[id]
		title := n.Meta.Title
		if title == "" {
			title = n.Type
		}
		if text, ok := n.Inputs["text"].(string); ok {
			in := promptInput()
			in.ID = "text_" + id
			in.Label = title + " · " + id
			in.Required = false
			in.Default = text
			switch {
			case neg[id] || strings.Contains(strings.ToLower(title), "negative"):
				in.Bind = manifest.Bind{"negative_prompt"}
			case hasPrompt:
				in.Bind = nil
			default:
				hasPrompt = true
			}
			m.Inputs = append(m.Inputs, in)
		}
		if n.Type == "LoadImage" && !hasImage {
			in := imageInput()
			in.ID = "image_" + id
			in.Help = "Leave empty to use the workflow’s image on the server."
			m.Inputs = append(m.Inputs, in)
			hasImage = true
		}
		for _, k := range []string{"seed", "noise_seed"} {
			if _, ok := n.Inputs[k].(json.Number); ok && !hasSeed {
				m.Inputs = append(m.Inputs, manifest.Input{ID: "seed", Type: manifest.TypeSeed, Label: "Seed", Bind: manifest.Bind{"seed"}})
				hasSeed = true
			}
		}
		if strings.Contains(strings.ToLower(n.Type), "video") {
			m.Tasks = []string{"txt2vid"}
		}
	}
	var queue struct{ Running, Pending any }
	if err := c.json(ctx, "/queue", nil, &queue); err != nil {
		return err
	}
	c.addModel(fmt.Sprintf("%x", sha256.Sum256(data)), "", m, nil)
	c.Models[0].workflow = data
	return nil
}

func (m *Model) comfy(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	var result jobs.RemoteResult
	g, err := readGraph(m.workflow)
	if err != nil {
		return result, err
	}
	for id, n := range g {
		if s, ok := r.Values["text_"+id].(string); ok {
			n.Inputs["text"] = s
		}
		for _, k := range []string{"seed", "noise_seed"} {
			if _, ok := n.Inputs[k].(json.Number); ok {
				n.Inputs[k] = r.Seed
			}
		}
		if _, ok := r.Values["image_"+id]; ok && len(r.Images) > 0 {
			var img struct{ Name, Subfolder string }
			if err := m.client.multipart(ctx, "/upload/image", nil, "image", r.Images[0], &img); err != nil {
				return result, err
			}
			if img.Name == "" {
				return result, errors.New("ComfyUI did not accept the image")
			}
			n.Inputs["image"] = strings.TrimPrefix(img.Subfolder+"/"+img.Name, "/")
		}
	}
	var run struct {
		ID string `json:"prompt_id"`
	}
	c := m.client
	if err := c.json(ctx, "/prompt", map[string]any{"prompt": g}, &run); err != nil {
		return result, err
	}
	if !safeID.MatchString(run.ID) {
		return result, errors.New("ComfyUI did not return a prompt ID")
	}
	// A global interrupt could cancel someone else's job on this server.
	defer c.cancelOnStop(ctx, "/queue", map[string][]string{"delete": {run.ID}})
	progress(jobs.RemoteProgress{Activity: "Waiting for ComfyUI"})
	for {
		var history map[string]struct {
			Status struct {
				Status string `json:"status_str"`
			}
			Outputs map[string]map[string]json.RawMessage
		}
		if err := c.json(ctx, "/history/"+run.ID, nil, &history); err != nil {
			return result, err
		}
		if item, ok := history[run.ID]; ok {
			if item.Status.Status == "error" {
				return result, errors.New("workflow execution failed. Check the ComfyUI log")
			}
			progress(jobs.RemoteProgress{Activity: "Downloading results"})
			return c.comfyOutputs(ctx, r, item.Outputs)
		}
		if err := wait(ctx); err != nil {
			return result, err
		}
	}
}

func (c *Client) comfyOutputs(ctx context.Context, r jobs.RemoteRequest, outputs map[string]map[string]json.RawMessage) (jobs.RemoteResult, error) {
	var result jobs.RemoteResult
	var images, videos []string
	for _, id := range slices.Sorted(maps.Keys(outputs)) {
		for _, kind := range []string{"images", "videos", "gifs"} {
			var files []struct{ Filename, Subfolder, Type string }
			if json.Unmarshal(outputs[id][kind], &files) != nil {
				continue
			}
			for _, f := range files {
				if f.Type != "output" {
					continue
				}
				path := "/view?" + url.Values{"filename": {f.Filename}, "subfolder": {f.Subfolder}, "type": {"output"}}.Encode()
				switch strings.ToLower(filepath.Ext(f.Filename)) {
				case ".mp4":
					videos = append(videos, path)
				case ".png", ".jpg", ".jpeg", ".webp":
					images = append(images, path)
				}
			}
		}
	}
	paths := images
	if len(videos) > 0 {
		paths = videos
	}
	if len(paths) == 0 {
		return result, errors.New("add an image or MP4 save node to the ComfyUI workflow")
	}
	for i, path := range paths {
		part, err := c.download(ctx, path, r, len(videos) > 0, i)
		if err != nil {
			return result, err
		}
		if i == 0 {
			result = part
		} else {
			result.Paths = append(result.Paths, part.Paths...)
		}
	}
	return result, nil
}
