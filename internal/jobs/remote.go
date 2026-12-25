package jobs

import (
	"context"
	"errors"
	"os"
	"time"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/worker"
)

// Remote runs a job outside the local engine. The provider only receives
// the immutable form snapshot. Credentials never enter history or PNGs.
type Remote interface {
	Generate(context.Context, RemoteRequest, func(RemoteProgress)) (RemoteResult, error)
}

type RemoteRequest struct {
	Dir      string
	Manifest *manifest.Manifest
	Values   Values
	Images   []string
	Seed     int64
}

type RemoteProgress struct {
	Activity, Preview string
	Step, Total       int
}

type RemoteResult struct {
	Paths         []string
	Video         bool
	Width, Height int
	Seed          int64
}

// PlanRemote uses the normal batch and seed planner. The remote server
// resolves its own model paths, fixed parameters and engine capabilities.
func PlanRemote(doc *manifest.Doc, v Values, provider Remote) ([]*Job, []string, error) {
	if provider == nil {
		return nil, nil, errors.New("reconnect to the remote model first")
	}
	return plan(doc, v, provider)
}

func remoteParams(m *manifest.Manifest, v Values, images []string, seed int64) engine.Params {
	p := engine.Params{Seed: seed, Prompt: FormPrompt(m, v), BatchCount: 1}
	for _, in := range m.Inputs {
		if !Visible(in, v) {
			continue
		}
		val := v[in.ID]
		switch in.Type {
		case manifest.TypeAudio, manifest.TypeVideo:
			media, _ := val.(ImageValue)
			if in.Type == manifest.TypeVideo {
				p.RefVideos = media.Paths
			} else {
				p.RefAudios = media.Paths
			}
		case manifest.TypeSize:
			size, _ := val.(string)
			p.Width, p.Height, _ = ParseSize(size)
		case manifest.TypeImage:
			switch {
			case in.Bind.First() == "end_image":
				media, _ := val.(ImageValue)
				if len(media.Paths) > 0 {
					p.EndImage = media.Paths[0]
				}
			case in.Bind.First() == "init_image" && len(images) > 0:
				p.InitImage = images[0]
			default:
				p.RefImages = images
			}
		case manifest.TypeInt, manifest.TypeFloat, manifest.TypeEnum, manifest.TypeBool, manifest.TypeText:
			// Bind known fields for local history. Provider-specific
			// fields remain in Values and are sent unchanged.
			_ = setBind(&p, in.Bind.First(), val)
		}
	}
	return p
}

// An unavailable local engine does not prevent running a queued remote job.
func (r *Runner) pumpRemote() bool {
	if r.Current != nil || r.stopping || r.State == WorkerStarting {
		return false
	}
	if j := r.peek(); j == nil || j.Remote == nil {
		return false
	}
	r.startRemote(r.next())
	return true
}

func (r *Runner) startRemote(j *Job) {
	r.Current = j
	j.Status, j.Started = Running, time.Now()
	j.enterPhase("remote")
	j.Activity = "Connecting"
	ctx, cancel := context.WithCancel(context.Background())
	r.cancelRemote = cancel
	provider := j.Remote
	request := RemoteRequest{Manifest: j.Manifest, Values: j.Values, Images: j.InputImages, Seed: j.Params.Seed}
	report := func(p RemoteProgress) {
		r.Client.Post(func() {
			if r.Current != j || j.Cancelling {
				return
			}
			j.Activity, j.Step, j.Total = p.Activity, p.Step, p.Total
			if p.Preview != "" {
				j.Preview = p.Preview
			}
			r.changed()
		})
	}
	go func() {
		dir, err := os.MkdirTemp(r.TempDir, "remote-*")
		var result RemoteResult
		if err == nil {
			request.Dir = dir
			result, err = provider.Generate(ctx, request, report)
		}
		r.Client.Post(func() {
			defer cancel()
			if dir != "" {
				defer os.RemoveAll(dir)
			}
			if r.Current != j {
				return
			}
			r.cancelRemote = nil
			j.Preview = ""
			if j.Cancelling || errors.Is(err, context.Canceled) {
				r.finish(j, Canceled, "")
				return
			}
			if err == nil {
				if result.Video {
					j.Params.VideoFrames = max(j.Params.VideoFrames, 1)
				} else {
					j.Params.VideoFrames = 0
				}
				if result.Width > 0 && result.Height > 0 {
					j.Params.Width, j.Params.Height = result.Width, result.Height
				}
				err = r.saveOutputs(j, worker.Event{Paths: result.Paths, Seed: result.Seed})
			}
			if err != nil {
				r.finish(j, Failed, err.Error())
				return
			}
			r.finish(j, Done, "")
		})
	}()
	r.changed()
}
