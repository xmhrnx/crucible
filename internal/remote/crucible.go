package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

func (c *Client) upload(ctx context.Context, kind, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	var reply struct{ ID string }
	err := c.multipart(ctx, "/api/uploads", map[string]string{"kind": kind}, "file", path, &reply)
	if err == nil && !safeID.MatchString(reply.ID) {
		err = errors.New("invalid upload ID")
	}
	return reply.ID, err
}

func (c *Client) inputs(ctx context.Context, r jobs.RemoteRequest) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	first := true
	for _, in := range r.Manifest.Inputs {
		if !jobs.Visible(in, r.Values) {
			continue
		}
		v := r.Values[in.ID]
		switch in.Type {
		case manifest.TypeImage, manifest.TypeVideo, manifest.TypeAudio:
			iv, _ := v.(jobs.ImageValue)
			if first && in.Type == manifest.TypeImage && in.Bind.First() != "end_image" {
				first = false
				iv.Paths = r.Images
			}
			var uploads []string
			for _, p := range iv.Paths {
				id, err := c.upload(ctx, in.Type, p)
				if err != nil {
					return nil, err
				}
				uploads = append(uploads, id)
			}
			v = map[string]any{"mode": iv.Mode, "uploads": uploads}
		case manifest.TypeMask:
			path, _ := v.(string)
			id, err := c.upload(ctx, manifest.TypeImage, path)
			if err != nil {
				return nil, err
			}
			v = id
		case manifest.TypeSeed:
			v = jobs.SeedValue{Seed: r.Seed, Mode: "fixed"}
		case manifest.TypeLoRAStack:
			list, _ := v.([]jobs.LoRAValue)
			selected := []map[string]any{}
			for _, l := range list {
				if l.ID == "" {
					return nil, errors.New("choose a LoRA from the remote server")
				}
				selected = append(selected, map[string]any{"id": l.ID, "enabled": l.Enabled, "strength": l.Strength})
			}
			v = selected
		}
		data, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		values[in.ID] = data
	}
	return values, nil
}

func wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return nil
	}
}

func (c *Client) cancelOnStop(ctx context.Context, path string, body any) {
	if ctx.Err() == nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = c.json(cleanup, path, body, nil)
}

func (m *Model) crucible(ctx context.Context, r jobs.RemoteRequest, progress func(jobs.RemoteProgress)) (jobs.RemoteResult, error) {
	c := m.client
	var result jobs.RemoteResult
	progress(jobs.RemoteProgress{Activity: "Sending inputs"})
	values, err := c.inputs(ctx, r)
	if err != nil {
		return result, err
	}
	var run webui.RunResult
	if err = c.json(ctx, "/api/run", webui.RunRequest{Model: m.id, Values: values}, &run); err != nil {
		return result, err
	}
	if len(run.Jobs) != 1 || !safeID.MatchString(run.Jobs[0]) {
		return result, errors.New("expected one remote job per submission")
	}
	id := run.Jobs[0]
	defer c.cancelOnStop(ctx, "/api/jobs/"+id+"/cancel", struct{}{})
	legacy := false
	var previous string
	var previewIndex, failures int
	for {
		poll, cancel := context.WithTimeout(ctx, 15*time.Second)
		j, err := c.job(poll, id, &legacy)
		cancel()
		// Retry status reads only. Retrying a submission could duplicate a job.
		var network net.Error
		var server *httpError
		if err != nil && failures < 3 && (errors.As(err, &network) || errors.As(err, &server) && server.code >= 500) {
			failures++
			progress(jobs.RemoteProgress{Activity: "Reconnecting"})
			if err := wait(ctx); err != nil {
				return result, err
			}
			continue
		}
		failures = 0
		if err != nil {
			return result, err
		}
		switch j.Status {
		case "done":
			progress(jobs.RemoteProgress{Activity: "Downloading results"})
			for i, path := range j.Outputs {
				if !validFile(path) {
					return result, errors.New("invalid remote file ID")
				}
				part, err := c.download(ctx, path, r, strings.HasSuffix(path, ".mp4"), i)
				if err != nil {
					return result, err
				}
				if i == 0 {
					result = part
				} else {
					result.Paths = append(result.Paths, part.Paths...)
				}
			}
			if len(result.Paths) == 0 {
				return result, errors.New("the remote job returned no files")
			}
			return result, nil
		case "failed":
			return result, fmt.Errorf("remote generation failed: %s", j.Error)
		case "canceled":
			return result, context.Canceled
		case "pending", "running":
			activity := j.Activity
			if activity == "" {
				activity = j.Phase
			}
			if activity == "" {
				activity = "Remote job " + j.Status
			}
			p := jobs.RemoteProgress{Activity: activity, Step: j.Step, Total: j.Total}
			if validFile(j.Preview) && previous != j.Preview {
				p.Preview = c.preview(ctx, j.Preview, r.Dir, previewIndex%2)
				if p.Preview != "" {
					previewIndex++
					previous = j.Preview
				}
			}
			progress(p)
		default:
			return result, errors.New("unexpected remote job status")
		}
		if err := wait(ctx); err != nil {
			return result, err
		}
	}
}

// Older servers only expose the shared queue snapshot.
func (c *Client) job(ctx context.Context, id string, legacy *bool) (webui.JobView, error) {
	var j webui.JobView
	if !*legacy {
		err := c.json(ctx, "/api/jobs/"+id, nil, &j)
		var e *httpError
		if !errors.As(err, &e) || e.code != 404 {
			if err == nil && j.ID != id {
				return j, errors.New("unexpected remote job ID")
			}
			return j, err
		}
		*legacy = true
	}
	var st webui.State
	if err := c.json(ctx, "/api/state", nil, &st); err != nil {
		return j, err
	}
	if st.Current != nil && st.Current.ID == id {
		return *st.Current, nil
	}
	for _, list := range [][]webui.JobView{st.Queue, st.Recent} {
		for _, v := range list {
			if v.ID == id {
				return v, nil
			}
		}
	}
	return j, errors.New("job no longer visible on the remote server. Check its history")
}

func validFile(path string) bool {
	id, ok := strings.CutPrefix(path, "/files/")
	return ok && safeID.MatchString(id)
}

// Preview frames are disposable. A slow or missing frame should never
// interrupt the job, nor should a long run grow the thumbnail cache.
func (c *Client) preview(ctx context.Context, path, dir string, index int) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	resp, err := c.do(ctx, "GET", path, nil, "", 0)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil || len(b) > 4<<20 {
		return ""
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
		return ""
	}
	dst := filepath.Join(dir, fmt.Sprintf("preview-%d.png", index))
	if os.WriteFile(dst, b, 0600) != nil {
		return ""
	}
	return dst
}
