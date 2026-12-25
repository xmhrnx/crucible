package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"crucible/internal/engine"
	"crucible/internal/engine/mlxenv"
	"crucible/internal/engine/torchenv"
	"crucible/internal/manifest"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

// WorkerState is the worker process's state as the UI shows it.
type WorkerState int

// Worker states.
const (
	WorkerStopped WorkerState = iota
	WorkerStarting
	WorkerReady
	WorkerCrashed
)

// Loaded describes the model the worker holds.
type Loaded struct {
	ManifestPath string
	Name         string
	Key          string
	Spec         engine.LoadSpec
	LoadTime     time.Duration
	// Warm is set once a job ran on the model: its weights have been read
	// and the next job starts without reading the files.
	Warm bool
}

// Runner owns the queue and drives the worker. Every method and field is
// used on the UI goroutine only; worker events arrive there through the
// client's Post.
type Runner struct {
	Client   *worker.Client
	Settings *settings.Settings
	History  *History
	TempDir  string

	// working mirrors Working for other goroutines (the memory poll).
	working atomic.Bool
	// idleSince is when the engine last went idle while holding something
	// (unix nanoseconds, 0 while busy or holding nothing), for the idle
	// unload's goroutine.
	idleSince atomic.Int64
	// idleAfter mirrors Settings.IdleUnloadMinutes for that goroutine.
	idleAfter atomic.Int64
	// batches counts each batch's finished jobs (Batch).
	batches map[string]*BatchStats
	// stopping keeps the worker down after ShutDown instead of restarting
	// it when it exits.
	stopping     bool
	cancelRemote context.CancelFunc

	Queue   []*Job // pending, in order
	Current *Job
	Recent  []*Job // finished, newest first
	Paused  bool

	State     WorkerState
	Backend   string
	Device    string
	Commit    string
	CanCancel bool
	Memory    engine.Memory
	Loaded    *Loaded
	Loading   bool
	CrashMsg  string
	Notice    string // why the model is being reloaded

	// OnChange runs after any state change; the UI requests a frame.
	OnChange func()
	// OnOutput runs for every saved output.
	OnOutput func(j *Job, e HistoryEntry)
	// OnError reports errors that don't belong to a job.
	OnError func(err error)
	// OnFinish runs when a job that ran ends: done, failed or canceled.
	OnFinish func(j *Job)
	// Install is asked to install a backend's engine when it can't start
	// (err says why); true means it is being installed, and its jobs wait
	// for EngineReady.
	Install func(backend string, err error) bool
	// Command gives the worker process for a backend ("sdcpp", "torch").
	// The default runs the app itself as the stable-diffusion.cpp worker.
	Command func(backend string) (exe string, args, env []string, err error)

	// workerBackend is the backend the worker runs (or will start with).
	workerBackend string
	// installing is the backend whose engine the worker waits for.
	installing      string
	restartWhenIdle bool

	loadReq   string
	loadStart time.Time
	pending   *Loaded
}

// NewRunner wires a runner to a worker client.
func NewRunner(c *worker.Client, s *settings.Settings, h *History, tempDir string) *Runner {
	r := &Runner{Client: c, Settings: s, History: h, TempDir: tempDir, workerBackend: "sdcpp"}
	self, selfArgs := c.Exe, c.Args
	r.Command = func(backend string) (string, []string, []string, error) {
		if backend == "mlx" {
			env, err := mlxenv.Find()
			if err != nil {
				return "", nil, nil, err
			}
			exe, args, vars := env.Command()
			return exe, args, vars, nil
		}
		if !isTorch(backend) {
			return self, selfArgs, nil, nil
		}
		env, err := torchenv.Find()
		if err != nil {
			return "", nil, nil, err
		}
		exe, args, vars := env.Command()
		if backend == "torch-gguf" {
			vars = append(vars, "CRUCIBLE_DISABLE_DYNAMIC_VRAM=1")
		}
		return exe, args, vars, nil
	}
	c.OnEvent = r.onEvent
	c.OnExit = r.onExit
	return r
}

func (r *Runner) changed() {
	busy := r.Current != nil || r.Loading || len(r.Queue) > 0
	r.working.Store(busy)
	switch {
	case busy || !r.holding():
		r.idleSince.Store(0)
	case r.idleSince.Load() == 0:
		r.idleSince.Store(time.Now().UnixNano())
	}
	if r.OnChange != nil {
		r.OnChange()
	}
}

func (r *Runner) fail(err error) {
	if r.OnError != nil {
		r.OnError(err)
	}
}

// StartWorkerFor launches the worker for a backend before any job is
// queued.
func (r *Runner) StartWorkerFor(backend string) {
	r.workerBackend = backend
	r.StartWorker()
}

// StartWorker launches the worker if it isn't running, for the backend
// the next job needs.
func (r *Runner) StartWorker() {
	if j := r.peek(); j != nil && j.Remote != nil && r.Current == nil && r.State != WorkerStarting {
		r.pump()
		return
	}
	if r.Client.Alive() {
		return
	}
	if j := r.peek(); j != nil {
		r.workerBackend = BackendOf(j)
	}
	r.State = WorkerStarting
	r.CrashMsg = ""
	exe, args, env, err := r.Command(r.workerBackend)
	if err != nil && r.Install != nil && r.Install(r.workerBackend, err) {
		r.installing = r.workerBackend
		r.Notice = "Installing the " + backendLabel(r.workerBackend) + " engine (progress in Settings → Engines)"
		r.changed()
		return
	}
	if err != nil {
		r.cannotStart(err)
		return
	}
	r.Client.Exe, r.Client.Args, r.Client.Env = exe, args, env
	err = r.Client.Start()
	if err != nil {
		r.failQueuedFor(r.workerBackend, err)
		r.State = WorkerCrashed
		r.CrashMsg = err.Error()
		r.pumpRemote()
	}
	r.changed()
}

// EngineReady reports that an install of backend's engine ended; a
// worker waiting for it starts, or its jobs fail with err.
func (r *Runner) EngineReady(backend string, err error) {
	if r.installing == "" || family(r.installing) != family(backend) {
		return
	}
	r.installing, r.Notice = "", ""
	r.State = WorkerStopped
	if err != nil {
		r.cannotStart(err)
		return
	}
	r.StartWorker()
}

// cannotStart handles a backend that isn't set up: its jobs fail with the
// reason and the default worker takes over the rest.
func (r *Runner) cannotStart(err error) {
	r.failQueuedFor(r.workerBackend, err)
	r.State, r.Notice = WorkerStopped, ""
	if r.workerBackend != "sdcpp" {
		r.workerBackend = "sdcpp"
		r.changed()
		if len(r.Queue) > 0 {
			r.StartWorker()
		}
		return
	}
	r.State, r.CrashMsg = WorkerCrashed, err.Error()
	r.pumpRemote()
	r.changed()
}

// EngineChanged switches the affected worker to a newly activated build
// between jobs. Never interrupt a generation or unload another backend.
func (r *Runner) EngineChanged(engine string) {
	if family(r.workerBackend) != engine || !r.Client.Alive() {
		return
	}
	r.restartWhenIdle = true
	r.pump()
}

// killWorker kills the worker for onExit to restart. Until then jobs wait:
// one sent to the dying process would fail with it.
func (r *Runner) killWorker() {
	if r.Client.Alive() {
		r.State = WorkerStarting
	}
	r.Client.Kill()
}

// RestartWorker kills and restarts the worker; the model is unloaded.
func (r *Runner) RestartWorker() {
	if r.Client.Alive() {
		r.killWorker()
		return // onExit restarts it
	}
	r.StartWorker()
}

// Enqueue adds jobs at the end of the queue and starts them when idle.
func (r *Runner) Enqueue(js ...*Job) {
	r.Queue = append(r.Queue, js...)
	r.pump()
	r.changed()
}

// Remove drops a pending job.
func (r *Runner) Remove(id string) {
	for i, j := range r.Queue {
		if j.ID == id {
			r.Queue = append(r.Queue[:i], r.Queue[i+1:]...)
			j.removed()
			break
		}
	}
	r.changed()
}

// Move shifts a pending job by delta places.
func (r *Runner) Move(id string, delta int) {
	for i, j := range r.Queue {
		if j.ID != id {
			continue
		}
		k := min(max(i+delta, 0), len(r.Queue)-1)
		r.Queue = append(r.Queue[:i], r.Queue[i+1:]...)
		r.Queue = append(r.Queue[:k], append([]*Job{j}, r.Queue[k:]...)...)
		break
	}
	r.changed()
}

// TogglePause holds or releases one pending job.
func (r *Runner) TogglePause(id string) {
	for _, j := range r.Queue {
		if j.ID == id {
			j.Paused = !j.Paused
		}
	}
	r.pump()
	r.changed()
}

// SetPaused holds or releases the whole queue.
func (r *Runner) SetPaused(p bool) {
	r.Paused = p
	r.pump()
	r.changed()
}

func (r *Runner) clearPending() {
	for _, j := range r.Queue {
		j.removed()
	}
	r.Queue = nil
}

// ClearQueue drops every pending job.
func (r *Runner) ClearQueue() {
	r.clearPending()
	r.changed()
}

// CancelGrace is how long a cancel request may take before the worker is
// killed. The engine only checks for cancellation at some points (between
// sampling steps); loading or encoding can run for minutes without one.
var CancelGrace = 5 * time.Second

// Cancel stops the running job: it asks the engine to stop, and kills the
// worker (which frees the GPU and unloads the model) if the engine hasn't
// stopped within CancelGrace.
// The rest of its batch is dropped from the queue with it.
func (r *Runner) Cancel() {
	j := r.Current
	if j == nil {
		if r.Starting() {
			r.dropQueued(r.Queue[0])
			r.changed()
		}
		return
	}
	if j.Cancelling {
		return
	}
	j.Cancelling = true
	r.dropQueued(j)
	r.changed()
	if r.cancelRemote != nil {
		r.cancelRemote()
		return
	}
	if r.CanCancel && j.reqID != "" {
		if _, err := r.Client.Send(worker.Request{Type: worker.ReqCancel, Target: j.reqID}); err == nil {
			if r.Client.InProcess() {
				return
			}
			time.AfterFunc(CancelGrace, func() {
				r.Client.Post(func() {
					if r.Current == j && j.Cancelling {
						r.forceCancel(j)
					}
				})
			})
			return
		}
	}
	r.forceCancel(j)
}

// dropQueued cancels j if it is queued and the queued jobs of its batch.
func (r *Runner) dropQueued(j *Job) {
	kept := r.Queue[:0]
	var dropped []*Job
	for _, q := range r.Queue {
		if q == j || (j.Group != "" && q.Group == j.Group) {
			dropped = append(dropped, q)
			continue
		}
		kept = append(kept, q)
	}
	r.Queue = kept
	for _, q := range dropped {
		q.Status, q.Finished = Canceled, time.Now()
		r.addRecent(q)
	}
}

// Starting reports queued work waiting for the worker to start, as when
// it switches backends.
func (r *Runner) Starting() bool {
	return r.Current == nil && r.State == WorkerStarting && len(r.Queue) > 0
}

// maxRecent is how many finished jobs Recent keeps for the Queue screen.
// Batch counts don't depend on it (see Batch).
const maxRecent = 50

func (r *Runner) addRecent(j *Job) {
	j.Remote = nil // release the connection and any in-memory credentials
	r.countBatch(j)
	j.settled()
	r.Recent = append([]*Job{j}, r.Recent...)
	if len(r.Recent) > maxRecent {
		r.Recent = r.Recent[:maxRecent]
	}
}

// BatchStats counts a batch's finished jobs, however many there are.
type BatchStats struct {
	Start                  time.Time // when its first job started
	Done, Failed, Canceled int
	updated                time.Time
}

// Finished is how many of the batch's jobs have ended, any way.
func (b BatchStats) Finished() int { return b.Done + b.Failed + b.Canceled }

// Batch returns the counts for a group of jobs enqueued together.
func (r *Runner) Batch(group string) BatchStats {
	if b := r.batches[group]; b != nil {
		return *b
	}
	return BatchStats{}
}

// countBatch adds a finished job to its batch's counts, and forgets
// batches that ended over an hour ago.
func (r *Runner) countBatch(j *Job) {
	if j.Group == "" || j.GroupSize <= 1 {
		return
	}
	if r.batches == nil {
		r.batches = map[string]*BatchStats{}
	}
	now := time.Now()
	b := r.batches[j.Group]
	if b == nil {
		b = &BatchStats{}
		r.batches[j.Group] = b
	}
	if !j.Started.IsZero() && (b.Start.IsZero() || j.Started.Before(b.Start)) {
		b.Start = j.Started
	}
	switch j.Status {
	case Done:
		b.Done++
	case Failed:
		b.Failed++
	case Canceled:
		b.Canceled++
	}
	b.updated = now
	for g, old := range r.batches {
		if now.Sub(old.updated) > time.Hour && !r.groupPending(g) {
			delete(r.batches, g)
		}
	}
}

// groupPending reports a job of the group running or queued.
func (r *Runner) groupPending(group string) bool {
	if r.Current != nil && r.Current.Group == group {
		return true
	}
	for _, q := range r.Queue {
		if q.Group == group {
			return true
		}
	}
	return false
}

// forceCancel ends a job by killing the worker; it restarts on its own.
func (r *Runner) forceCancel(j *Job) {
	r.killWorker()
	r.finish(j, Canceled, "stopped by restarting the engine (the model will reload)")
}

// CancelAll cancels the running job and clears the queue.
func (r *Runner) CancelAll() {
	r.clearPending()
	r.Cancel()
	r.changed()
}

// Unload frees the model now.
func (r *Runner) Unload() {
	if r.Loaded == nil || r.Current != nil {
		return
	}
	if _, err := r.Client.Send(worker.Request{Type: worker.ReqUnload}); err != nil {
		r.fail(err)
		return
	}
	r.Loaded = nil
	r.changed()
}

// Preload loads a manifest's model ahead of the first job by running j, a
// WarmupJob, before anything queued. It reports false, doing nothing, when
// that model is already loaded and warm or a warm-up for it is waiting.
func (r *Runner) Preload(j *Job) bool {
	if r.IsWarm(j) {
		return false
	}
	for _, q := range append([]*Job{r.Current}, r.Queue...) {
		if q != nil && q.Warmup && q.ManifestPath == j.ManifestPath {
			return false
		}
	}
	r.stopping = false
	r.Queue = append([]*Job{j}, r.Queue...)
	r.pump()
	r.changed()
	return true
}

// IsWarm reports whether the model a job needs is loaded and has run.
func (r *Runner) IsWarm(j *Job) bool {
	if r.Loaded == nil || !r.Loaded.Warm || BackendOf(j) != r.workerBackend {
		return false
	}
	spec, err := LoadSpec(j.Manifest, j.Base(), r.Settings.Threads)
	return err == nil && SpecKey(spec) == r.Loaded.Key
}

// ShutDown frees everything the engine holds, the model and the engine
// process with its GPU memory, until the next job starts it again. It
// reports false while a job runs.
func (r *Runner) ShutDown() bool {
	if r.Current != nil {
		return false
	}
	r.Loaded, r.pending, r.Loading = nil, nil, false
	r.Notice = ""
	if r.Client.Alive() {
		r.stopping = true
		r.Client.Kill()
	}
	r.changed()
	return true
}

// holding reports whether the engine holds memory worth freeing: a model,
// or a worker process the settings don't ask to keep.
func (r *Runner) holding() bool {
	return r.Loaded != nil || (r.Client.Alive() && !r.Settings.KeepWorkerAlive)
}

// SetIdleUnload sets how long the engine may idle before UnloadIdle
// frees it (0: never); IdleUnloadAfter reads it from any goroutine.
func (r *Runner) SetIdleUnload(d time.Duration) { r.idleAfter.Store(int64(d)) }

// IdleUnloadAfter is the idle time SetIdleUnload set.
func (r *Runner) IdleUnloadAfter() time.Duration { return time.Duration(r.idleAfter.Load()) }

// IdleFor is how long the engine has held a model (or a process) without
// work; 0 when it's busy or holds nothing. Safe from any goroutine.
func (r *Runner) IdleFor() time.Duration {
	since := r.idleSince.Load()
	if since == 0 {
		return 0
	}
	return time.Since(time.Unix(0, since))
}

// UnloadIdle frees what an idle engine holds once it has been idle for
// after: the model, and the worker too unless the settings keep it
// running. It reports whether it freed anything.
func (r *Runner) UnloadIdle(after time.Duration) bool {
	if after <= 0 || r.Current != nil || r.Loading || len(r.Queue) > 0 || !r.holding() || r.IdleFor() < after {
		return false
	}
	if r.Settings.KeepWorkerAlive {
		r.Unload()
		r.idleSince.Store(0)
		return true
	}
	return r.ShutDown()
}

// UnloadWhenIdle frees the model after the idle time SetIdleUnload set. It
// reads the runner's idle clock off the UI goroutine and posts only when
// it's time, so an idle app isn't woken up to check. It never returns.
func (r *Runner) UnloadWhenIdle(post func(func())) {
	for range time.Tick(20 * time.Second) {
		after := r.IdleUnloadAfter()
		if after <= 0 || r.IdleFor() < after {
			continue
		}
		post(func() {
			name := ""
			if r.Loaded != nil {
				name = r.Loaded.Name
			}
			if r.UnloadIdle(after) && name != "" {
				r.Client.Logs.Add(worker.LogLine{Level: "info", Msg: fmt.Sprintf("freed %s after %s idle", name, after)})
			}
		})
	}
}

// Busy reports whether a job is running.
func (r *Runner) Busy() bool { return r.Current != nil }

// peek returns the job next() would return, without taking it.
func (r *Runner) peek() *Job {
	if r.Paused {
		return nil
	}
	for _, j := range r.Queue {
		if !j.Paused {
			return j
		}
	}
	return nil
}

// BackendOf is the backend a job's manifest asks for.
//
// PyTorch jobs whose model has a GGUF file get their own worker variant,
// "torch-gguf", which runs without ComfyUI's DynamicVRAM: ComfyUI-GGUF
// replaces the model patcher with its own (legacy) class, which crashes
// DynamicVRAM's patcher, and DynamicVRAM can't be turned off in a process
// once it is on.
func BackendOf(j *Job) string {
	if j.Remote != nil {
		return "remote"
	}
	if j.Manifest != nil && j.Manifest.Backend == "mlx" {
		return "mlx"
	}
	if j.Manifest == nil || j.Manifest.Backend != "torch" {
		return "sdcpp"
	}
	for _, s := range manifest.Slots(j.Manifest) {
		for _, f := range s.Path.Files {
			if strings.EqualFold(filepath.Ext(f), ".gguf") {
				return "torch-gguf"
			}
		}
	}
	return "torch"
}

func isTorch(backend string) bool { return strings.HasPrefix(backend, "torch") }

// family is the engine a worker backend belongs to: torch and torch-gguf
// are one.
func family(backend string) string {
	if isTorch(backend) {
		return "torch"
	}
	return backend
}

// failQueuedFor fails the queued jobs that need a backend that can't start,
// so they don't wait for it forever.
func (r *Runner) failQueuedFor(backend string, err error) {
	kept := r.Queue[:0]
	var failed []*Job
	for _, j := range r.Queue {
		if family(BackendOf(j)) == family(backend) {
			failed = append(failed, j)
			continue
		}
		kept = append(kept, j)
	}
	r.Queue = kept
	for _, j := range failed {
		j.Status, j.Err, j.Finished = Failed, err.Error(), time.Now()
		r.addRecent(j)
	}
	if len(failed) > 0 && r.OnError != nil {
		r.OnError(err)
	}
}

// switchBackend replaces the worker with one for backend; the model it
// holds is dropped.
func (r *Runner) switchBackend(backend string) {
	r.workerBackend = backend
	r.Loaded, r.pending, r.Loading = nil, nil, false
	r.Notice = "Switching to the " + backendLabel(backend) + " backend"
	if r.Client.Alive() {
		r.State = WorkerStarting
		r.Client.Kill() // onExit starts the new one
		r.changed()
		return
	}
	r.StartWorker()
}

// StopTorch moves an idle worker off the PyTorch backend, so its
// environment can be replaced. It reports false while a PyTorch job runs.
func (r *Runner) StopTorch() bool { return r.StopEngine("torch") }

// StopEngine frees an engine's environment for reinstalling: it switches
// the worker back to stable-diffusion.cpp unless a job of that engine is
// running (false).
func (r *Runner) StopEngine(engine string) bool {
	if family(r.workerBackend) != engine {
		return true
	}
	if r.Current != nil {
		return false
	}
	r.switchBackend("sdcpp")
	return true
}

func backendLabel(b string) string {
	if isTorch(b) {
		return "PyTorch"
	}
	if b == "mlx" {
		return "MLX"
	}
	return "stable-diffusion.cpp"
}

// next returns the first runnable job.
func (r *Runner) next() *Job {
	if r.Paused {
		return nil
	}
	for i, j := range r.Queue {
		if !j.Paused {
			r.Queue = append(r.Queue[:i], r.Queue[i+1:]...)
			return j
		}
	}
	return nil
}

func (r *Runner) pump() {
	if r.stopping || r.Current != nil || r.State == WorkerStarting {
		return
	}
	if r.restartWhenIdle {
		r.restartWhenIdle = false
		r.switchBackend(r.workerBackend)
		return
	}
	if r.pumpRemote() {
		return
	}
	if r.State != WorkerReady {
		if len(r.Queue) > 0 {
			r.StartWorker()
		}
		return
	}
	if p := r.peek(); p != nil && BackendOf(p) != r.workerBackend {
		r.switchBackend(BackendOf(p))
		return
	}
	j := r.next()
	if j == nil {
		return
	}
	r.Current = j
	j.Status = Running
	j.Started = time.Now()
	spec, err := LoadSpec(j.Manifest, j.Base(), r.Settings.Threads)
	if err != nil {
		r.finish(j, Failed, err.Error())
		return
	}
	key := SpecKey(spec)
	if r.Loaded != nil && r.Loaded.Key == key {
		r.generate(j)
		return
	}
	r.Notice = ""
	if r.Loaded != nil {
		if reason := ReloadReason(r.Loaded.Spec, spec, r.Loaded.Key); reason != "" {
			r.Notice = "Reloading: " + reason
		}
	}
	j.enterPhase(engine.PhaseLoad)
	r.Loading = true
	r.loadStart = time.Now()
	r.pending = &Loaded{ManifestPath: j.ManifestPath, Name: j.Manifest.Name, Key: key, Spec: spec}
	if r.Loaded != nil {
		if _, err := r.Client.Send(worker.Request{Type: worker.ReqUnload}); err != nil {
			r.finish(j, Failed, err.Error())
			return
		}
		r.Loaded = nil
	}
	id, err := r.Client.Send(worker.Request{Type: worker.ReqLoad, Load: &spec})
	if err != nil {
		r.finish(j, Failed, err.Error())
		return
	}
	r.loadReq = id
	j.reqID = id
}

func (r *Runner) generate(j *Job) {
	if j.Phase == "" {
		j.enterPhase(engine.PhaseEncode)
	}
	p := j.Params
	id, err := r.Client.Send(worker.Request{Type: worker.ReqGenerate, Params: &p, OutDir: r.TempDir})
	if err != nil {
		r.finish(j, Failed, err.Error())
		return
	}
	j.reqID = id
}

var (
	readingRe     = regexp.MustCompile(`loading (\d+)/(\d+) tensors from (.+?)(?: ---|$)`)
	readingDoneRe = regexp.MustCompile(`loading tensors completed`)
)

// parseReading follows stable-diffusion.cpp's "loading N/M tensors from
// FILE" and "loading tensors completed" messages.
func parseReading(msg string, cur *Reading) *Reading {
	if m := readingRe.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[2])
		return &Reading{File: filepath.Base(strings.TrimSpace(m[3])), Tensors: n, Total: total, Since: time.Now()}
	}
	if readingDoneRe.MatchString(msg) {
		return nil
	}
	return cur
}

// segmentsRe matches stable-diffusion.cpp's "using N segments" and
// "(peak across N segments)" messages.
var segmentsRe = regexp.MustCompile(`(?:using|peak across) (\d+) segments`)

func (r *Runner) finish(j *Job, s Status, msg string) {
	j.enterPhase("")
	j.Status = s
	j.Err = msg
	j.Finished = time.Now()
	j.reqID = ""
	if r.Current == j {
		r.Current = nil
	}
	if s == Done && r.Loaded != nil && j.Remote == nil {
		r.Loaded.Warm = true
	}
	if !j.Warmup {
		stopGroup := j.settle != nil && (s != Done || len(j.Outputs) == 0)
		r.addRecent(j)
		if stopGroup {
			r.dropQueued(j)
		}
	}
	if r.OnFinish != nil {
		r.OnFinish(j)
	}
	r.changed()
	r.pump()
}

func (r *Runner) onEvent(ev worker.Event) {
	j := r.Current
	mine := j != nil && ev.ID != "" && ev.ID == j.reqID
	switch ev.Type {
	case worker.EvReady:
		r.State = WorkerReady
		r.Backend, r.Device, r.Commit, r.CanCancel = ev.Backend, ev.Device, ev.SDCppCommit, ev.CanCancel
		r.requestMemory()
		r.pump()
	case worker.EvMemory:
		r.Memory = engine.Memory{Used: ev.MemUsed, Total: ev.MemTotal, Known: ev.MemKnown}
	case worker.EvLoading:
		if mine {
			j.LoadComponent, j.LoadDone, j.LoadTotal = ev.Component, ev.BytesDone, ev.BytesTotal
		}
	case worker.EvLoaded:
		r.Loading = false
		if r.pending != nil {
			r.pending.LoadTime = time.Since(r.loadStart)
			r.Loaded, r.pending = r.pending, nil
		}
		r.Notice = ""
		r.requestMemory()
		if mine {
			r.generate(j)
		}
	case worker.EvUnloaded:
		r.requestMemory()
	case worker.EvProgress:
		if mine {
			if ev.Phase == engine.PhaseSample && ev.Step > j.Step {
				now := time.Now()
				if !j.lastStep.IsZero() {
					j.StepTimes = append(j.StepTimes, now.Sub(j.lastStep))
				}
				j.lastStep = now
			}
			if ev.Phase != "" {
				j.enterPhase(ev.Phase)
			}
			j.Step, j.Total = ev.Step, ev.Total
		}
	case worker.EvLog:
		if mine && ev.Msg != "" {
			j.Activity = ev.Msg
			j.Reading = parseReading(ev.Msg, j.Reading)
			if m := segmentsRe.FindStringSubmatch(ev.Msg); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil && n > j.Segments {
					j.Segments = n
				}
			}
		}
	case worker.EvPreview:
		if mine {
			j.Preview = ev.Path
		}
	case worker.EvResult:
		if mine && j.Warmup {
			for _, p := range ev.Paths {
				_ = os.Remove(p) // a warm-up's image isn't kept
			}
			if j.Preview != "" {
				_ = os.Remove(j.Preview)
				j.Preview = ""
			}
			r.finish(j, Done, "")
		} else if mine {
			j.Timings = ev.Timings
			if err := r.saveOutputs(j, ev); err != nil {
				r.finish(j, Failed, err.Error())
			} else {
				r.finish(j, Done, "")
			}
		}
	case worker.EvCanceled:
		if mine {
			r.finish(j, Canceled, "")
		}
	case worker.EvError:
		if ev.Code == "protocol_mismatch" {
			r.CrashMsg = ev.Msg
			r.Client.Kill()
		}
		if mine {
			if ev.ID == r.loadReq {
				r.Loading, r.pending = false, nil
			}
			r.finish(j, Failed, ev.Msg)
		} else if ev.Fatal || ev.ID == "" {
			r.fail(fmt.Errorf("%s", ev.Msg))
		}
	}
	r.changed()
}

func (r *Runner) saveOutputs(j *Job, ev worker.Event) error {
	var saveErr error
	now := time.Now()
	j.Finished = now
	beside := r.inputFolder(j)
	for i, raw := range ev.Paths {
		out := Output{Seed: ev.Seed + int64(i), Index: i}
		out.Path = OutputPath(r.Settings.OutputFolder, j, out, now)
		if beside != "" {
			out.Path = OutputPathIn(beside, j, out, now)
		}
		if j.Params.VideoFrames == 0 && j.Manifest != nil && j.Manifest.Output != nil && j.Manifest.Output.KeepAlpha && j.Params.InitImage != "" {
			if err := keepAlpha(raw, j.Params.InitImage); err != nil {
				r.fail(fmt.Errorf("keeping the input's transparency: %w", err))
			}
		}
		backend, commit := r.Backend, r.Commit
		if j.Remote != nil {
			backend, commit = "remote", ""
		}
		rec, err := NewRecord(j, out, backend, commit)
		if err == nil {
			err = Finalize(raw, out.Path, rec)
			if err != nil && beside != "" {
				// The input's folder may be read-only. Retry in the output folder.
				besideErr := err
				out.Path = OutputPath(r.Settings.OutputFolder, j, out, now)
				err = Finalize(raw, out.Path, rec)
				if err == nil {
					r.fail(fmt.Errorf("couldn't save next to the input, saved in the output folder instead: %w", besideErr))
				}
			}
		}
		if err != nil {
			saveErr = fmt.Errorf("saving output: %w", err)
			r.fail(saveErr)
			continue
		}
		j.Outputs = append(j.Outputs, out)
		e := HistoryEntry{Path: out.Path, Record: rec}
		if err := r.History.Add(e); err != nil {
			r.fail(err)
		}
		if r.OnOutput != nil {
			r.OnOutput(j, e)
		}
	}
	if j.Preview != "" {
		_ = os.Remove(j.Preview)
		j.Preview = ""
	}
	if len(ev.Paths) == 0 {
		return errors.New("worker returned no outputs")
	}
	return saveErr
}

// inputFolder is the folder of the job's first input image when Settings
// save outputs there, or "". Images in the session's temp folder (pasted,
// or uploaded from a browser) are gone when the app quits, so their
// outputs go to the output folder.
func (r *Runner) inputFolder(j *Job) string {
	if !r.Settings.SaveNextToInput || len(j.InputImages) == 0 {
		return ""
	}
	dir := filepath.Dir(j.InputImages[0])
	// A saved workflow owns its private input copies. Deleting the workflow
	// must never delete generated outputs saved beside those copies.
	if rel, err := filepath.Rel(r.Settings.WorkflowsDir(), dir); err == nil && filepath.IsLocal(rel) {
		return ""
	}
	if r.TempDir != "" {
		if rel, err := filepath.Rel(r.TempDir, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return ""
		}
	}
	return dir
}

func (r *Runner) onExit(err error) {
	r.restartWhenIdle = false
	r.Loaded, r.pending, r.Loading = nil, nil, false
	r.Memory = engine.Memory{}
	if r.stopping {
		// Shut down on purpose: stay down until a job needs the engine.
		r.stopping = false
		r.State, r.Notice = WorkerStopped, ""
		r.changed()
		if r.peek() != nil {
			r.StartWorker()
		}
		return
	}
	if j := r.Current; j != nil && j.Remote != nil {
		r.State = WorkerStopped
		r.changed()
		return
	}
	if j := r.Current; j != nil && j.Status == Running {
		msg := "the worker stopped"
		if err != nil {
			msg = "the worker crashed: " + err.Error()
		}
		r.Current = nil
		j.Status, j.Err, j.Finished = Failed, msg, time.Now()
		stopGroup := j.settle != nil
		r.addRecent(j)
		if stopGroup {
			r.dropQueued(j)
		}
		if r.OnFinish != nil {
			r.OnFinish(j)
		}
	}
	if err != nil {
		r.State = WorkerCrashed
		if r.CrashMsg == "" {
			r.CrashMsg = err.Error()
		}
		r.pumpRemote()
		r.changed()
		return
	}
	r.State = WorkerStopped
	r.changed()
	// A deliberate kill (cancel, restart) brings the worker straight back.
	r.StartWorker()
}

func (r *Runner) requestMemory() {
	_, _ = r.Client.Send(worker.Request{Type: worker.ReqMemory})
}

// Working reports, from any goroutine, whether a job runs, a model loads
// or jobs wait (as of the last change).
func (r *Runner) Working() bool { return r.working.Load() }

// PollMemory asks the worker for its memory use; the UI calls it on a
// timer.
func (r *Runner) PollMemory() {
	if r.State == WorkerReady {
		r.requestMemory()
	}
}

// TempPath returns a path in the session temp folder.
func (r *Runner) TempPath(name string) string { return filepath.Join(r.TempDir, name) }
