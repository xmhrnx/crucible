package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/securestore"

	"crucible/internal/appinfo"
	"crucible/internal/comfy"
	"crucible/internal/engine/mlxenv"
	"crucible/internal/engine/sdcpp"
	"crucible/internal/engine/torchenv"
	"crucible/internal/jobs"
	"crucible/internal/selfupdate"
	"crucible/internal/settings"
	"crucible/internal/ui/shell"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// Launch opens the window and blocks until it closes.
func Launch() error {
	// A frame can temporarily allocate tens of MiB of decoded pixels.
	// Reclaim them sooner in the desktop UI, leaving engine workers and
	// explicit runtime settings alone.
	if os.Getenv("GOGC") == "" && os.Getenv("GOMEMLIMIT") == "" {
		previous := debug.SetGCPercent(50)
		defer debug.SetGCPercent(previous)
	}
	cfg, cfgErr := settings.Load()
	if err := theme.RegisterFonts(); err != nil {
		return err
	}
	if err := theme.RegisterIcons(); err != nil {
		return err
	}
	theme.Apply(cfg.Theme)

	tmp, err := os.MkdirTemp("", appinfo.ID+"-session-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	hist, histErr := jobs.OpenHistory(settings.Dir())

	var root *Root
	var client *worker.Client
	killWorker := func() {
		if client != nil {
			client.Kill()
		}
	}
	ctx, stopChecks := context.WithCancel(context.Background())
	defer stopChecks()
	app := giode.New(giode.Config{
		Title:           appinfo.Name,
		Size:            image.Pt(1440, 900),
		MinSize:         image.Pt(1040, 640),
		Resizable:       true,
		NativeFrame:     shell.WindowFrame(giode.CurrentPlatform),
		Center:          true,
		Font:            theme.FontUI,
		Background:      "theme.background",
		FileDropTargets: true,
		// AI agents (Claude Code and others) can see and drive the app on
		// http://127.0.0.1:7600/mcp; GIODE_MCP=1 turns it on regardless.
		MCP:        cfg.MCP,
		MCPOptions: giode.MCPOptions{Name: appinfo.Name, Version: jobs.AppVersion},
		OnFileDrop: func(paths []string) { root.dropFiles(paths) },
		// Stop the engine with the window, whatever it is doing, so it can't
		// keep the GPU busy after the app is gone.
		OnShutdown: func() { stopChecks(); killWorker() },
		OnBeforeClose: func() {
			// Giode exits from the window loop without returning from Run.
			if err := root.s.FlushEditor(); err != nil {
				fmt.Fprintln(os.Stderr, "Saving manifest:", err)
			}
			killWorker()
		},
	})

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	client = worker.NewClient(exe, []string{"--worker", "--backend", cfg.Backend}, app.Post)
	runner := jobs.NewRunner(client, cfg, hist, tmp)
	root = newRoot(app, runner, cfg)
	s := root.s

	runner.OnChange = s.NotifyWeb
	runner.OnOutput = func(j *jobs.Job, e jobs.HistoryEntry) {
		if !store.IsVideo(e.Path) {
			s.LastOutput = e.Path
		}
	}
	runner.OnError = s.Error
	runner.OnFinish = s.JobFinished
	client.Logs.OnAdd = func(l worker.LogLine) {
		if strings.Contains(l.Msg, "VRAM:") || strings.Contains(l.Msg, "recommendedMaxWorkingSetSize") {
			app.Post(func() { s.NoteWorkerLine(l.Msg) })
		}
	}
	securestore.Service = appinfo.ID
	s.LoadHFToken()
	s.DetectHardware()
	command := runner.Command
	runner.Command = func(backend string) (string, []string, []string, error) {
		if backend == store.EngineSDCpp {
			if _, err := sdcpp.LibraryDir(); err != nil {
				return "", nil, nil, err
			}
		}
		exe, args, env, err := command(backend)
		if backend == store.EngineMLX && err == nil {
			// mflux downloads models from Hugging Face; FLUX.1 dev is gated.
			if tok := s.HFToken(); tok != "" {
				env = append(env, "HF_TOKEN="+tok)
			}
		}
		return exe, args, env, err
	}
	runner.Install = func(backend string, err error) bool {
		if !errors.Is(err, sdcpp.ErrNotInstalled) && !errors.Is(err, torchenv.ErrNotInstalled) && !errors.Is(err, mlxenv.ErrNotInstalled) {
			return false
		}
		return s.InstallFor(backend)
	}
	if cfgErr != nil {
		s.Error(fmt.Errorf("settings: %w", cfgErr))
	}
	if histErr != nil {
		s.Error(fmt.Errorf("history: %w", histErr))
	}
	s.LastOutput = store.LatestImage(hist.Entries)
	s.ReloadLibrary()
	s.WatchFiles()
	s.StartWeb()
	defer s.StopWeb()
	go pollMemory(app, runner)
	runner.SetIdleUnload(time.Duration(cfg.IdleUnloadMinutes) * time.Minute)
	go unloadWhenIdle(app, runner)
	app.Post(func() {
		// The engine every manifest can use is installed on first launch.
		if _, err := sdcpp.LibraryDir(); err != nil {
			s.Install(store.EngineSDCpp)
		}
		s.WatchEngines(ctx)
		if cfg.KeepWorkerAlive {
			runner.StartWorker()
		}
	})
	defer client.Kill()
	return selfupdate.Updates.Run(app, root.View)
}

// unloadWhenIdle frees the model after Settings' idle time without a job.
// It reads the runner's idle clock off the UI goroutine and posts only
// when it's time, so an idle app isn't woken up to check.
func unloadWhenIdle(app *giode.App, r *jobs.Runner) {
	for range time.Tick(20 * time.Second) {
		after := r.IdleUnloadAfter()
		if after > 0 && r.IdleFor() >= after {
			app.Post(func() {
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
}

// pollMemory asks the worker for its memory use every second while it
// works, and every 10 seconds otherwise: each ask, and each answer,
// redraws the window.
func pollMemory(app *giode.App, r *jobs.Runner) {
	n := 0
	for range time.Tick(time.Second) {
		n++
		if r.Working() || n%10 == 0 {
			app.Post(r.PollMemory)
		}
	}
}

// dropFiles handles files dropped where no drop zone took them: an output
// PNG restores its parameters, images become the input, a JSON manifest
// is copied into the library.
func (r *Root) dropFiles(paths []string) {
	s := r.s
	var images []string
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".png":
			if err := s.RestoreFromPNG(p); err == nil {
				s.Toast(giode.ToastSuccess, "Parameters restored from %s", filepath.Base(p))
				continue
			}
			if comfy.IsWorkflow(p) {
				r.importManifest(p)
				continue
			}
			images = append(images, p)
		case ".jpg", ".jpeg", ".webp":
			images = append(images, p)
		case ".json":
			r.importManifest(p)
		}
	}
	if len(images) == 0 {
		return
	}
	f := s.ActiveForm()
	if f == nil {
		s.Toast(giode.ToastInfo, "Pick a model first")
		return
	}
	if _, ok := f.ImageInput(); !ok {
		s.Toast(giode.ToastInfo, "%s takes no input image", f.Manifest.Name)
		return
	}
	iv := f.Images()
	iv.Paths = images
	if len(images) > 1 && iv.Mode == "single" {
		iv.Mode = "batch"
	}
	f.SetImages(iv)
	f.Rev++
	s.Go(store.ScreenRun)
}

func (r *Root) importManifest(p string) { r.s.ImportManifests([]string{p}) }
