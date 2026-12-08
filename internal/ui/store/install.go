package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/install"
	"crucible/internal/worker"
)

// Engines the app installs.
const (
	EngineSDCpp = "sdcpp"
	EngineTorch = "torch"
	EngineMLX   = "mlx"
)

// InstallTask is an engine install, shown in Settings → Engines.
type InstallTask struct {
	Engine      string
	Step        string
	Done, Total int64
	Lines       []string // the latest output lines
	Err         error
	Running     bool
	Started     time.Time
	cancel      context.CancelFunc
}

// EngineName is an engine's display name.
func EngineName(engine string) string {
	switch engine {
	case EngineTorch:
		return "PyTorch"
	case EngineMLX:
		return "MLX"
	}
	return "stable-diffusion.cpp"
}

// EngineOf maps a worker backend (sdcpp, torch, torch-gguf) to its engine.
func EngineOf(backend string) string {
	if backend == EngineSDCpp || backend == EngineMLX {
		return backend
	}
	return EngineTorch
}

// Installing reports an install of engine in progress.
func (s *Store) Installing(engine string) bool {
	t := s.Installs[engine]
	return t != nil && t.Running
}

// Install downloads and installs an engine in the background. The worker
// restarts on the new stable-diffusion.cpp; jobs waiting for an engine
// start when it's in place.
func (s *Store) Install(engine string) {
	if s.Installing(engine) {
		return
	}
	if engine != EngineSDCpp && !s.Runner.StopEngine(engine) {
		s.Toast(giode.ToastWarning, "Wait for the running %s job to finish, then install again.", EngineName(engine))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &InstallTask{Engine: engine, Running: true, Started: time.Now(), cancel: cancel, Step: "Starting"}
	if s.Installs == nil {
		s.Installs = map[string]*InstallTask{}
	}
	s.Installs[engine] = t
	post := s.App.Post
	p := &install.Progress{
		Step: func(msg string) { post(func() { t.Step, t.Done, t.Total = msg, 0, 0 }) },
		Bytes: func(done, total int64) {
			post(func() { t.Done, t.Total = done, total })
		},
		Log: func(line string) {
			post(func() {
				if t.Lines = append(t.Lines, line); len(t.Lines) > 4 {
					t.Lines = t.Lines[1:]
				}
				s.Runner.Client.Logs.Add(worker.LogLine{Level: "info", Msg: "[install] " + line})
			})
		},
	}
	go func() {
		var err error
		switch engine {
		case EngineTorch:
			err = install.InstallTorch(ctx, p)
		case EngineMLX:
			err = install.InstallMLX(ctx, p)
		default:
			err = install.InstallSDCpp(ctx, "", p)
		}
		post(func() { s.installDone(t, err) })
	}()
}

func (s *Store) installDone(t *InstallTask, err error) {
	t.Running, t.cancel = false, nil
	if errors.Is(err, context.Canceled) {
		err = errors.New("canceled")
	}
	t.Err = err
	name := EngineName(t.Engine)
	backend := t.Engine
	if err != nil {
		s.Toast(giode.ToastError, "Installing %s failed: %v", name, err)
		s.Runner.EngineReady(backend, fmt.Errorf("installing %s failed: %w", name, err))
		return
	}
	t.Step = "Installed in " + FormatDuration(time.Since(t.Started))
	s.Toast(giode.ToastSuccess, "%s is installed", name)
	if t.Engine == EngineSDCpp && s.Runner.Client.Alive() {
		s.Runner.RestartWorker() // load the new library
	}
	s.Runner.EngineReady(backend, nil)
}

// CancelInstall stops an engine install.
func (s *Store) CancelInstall(engine string) {
	if t := s.Installs[engine]; t != nil && t.cancel != nil {
		t.cancel()
	}
}

// InstallFor installs the engine a worker backend needs and reports
// whether it is being installed.
func (s *Store) InstallFor(backend string) bool {
	s.Install(EngineOf(backend))
	return s.Installing(EngineOf(backend))
}
