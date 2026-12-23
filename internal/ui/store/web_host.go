package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/library"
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
			Backend: r.Backend, Device: r.Device, Loading: r.LoadingModel(),
			Notice: r.Notice, Crash: r.CrashMsg,
		},
		Queue:  []webui.JobView{},
		Recent: []webui.JobView{},
		Models: []webui.Model{},
	}
	if r.History != nil {
		st.HistoryRevision = r.History.Revision()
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
	if s.Active != "" && s.RemoteModel(s.Active) == nil {
		st.Active = webID(s.Active)
	}
	return st
}

func jobView(f webui.Files, j *jobs.Job) webui.JobView {
	v := webui.JobView{
		ID: j.ID, Model: j.Manifest.Name, ModelID: webID(j.ManifestPath),
		Status: j.Status.String(), Phase: j.DisplayPhase(), Activity: j.Activity,
		Step: j.Step, Total: j.Total, Fraction: j.Fraction(), ETA: j.ETA().Seconds(),
		Prompt: j.Params.Prompt, Input: j.InputName, Error: j.Err,
		GroupIndex: j.GroupIndex, GroupSize: j.GroupSize, Cancelling: j.Cancelling,
	}
	if v.Phase == engine.PhaseLoad {
		v.Activity = ""
		v.Step, v.Total = 0, 0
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

func (h *WebHost) Job(f webui.Files, id string) (webui.JobView, bool) {
	r := h.s.Runner
	if j := r.Current; j != nil && !j.Warmup && j.ID == id {
		return jobView(f, j), true
	}
	for _, list := range [][]*jobs.Job{r.Queue, r.Recent} {
		for _, j := range list {
			if !j.Warmup && j.ID == id {
				return jobView(f, j), true
			}
		}
	}
	return webui.JobView{}, false
}
