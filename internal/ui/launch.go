package ui

import (
	"crucible/internal/appinfo"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/settings"
	"crucible/internal/ui/screens/run"
	"crucible/internal/ui/shell"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// Launch opens the window and blocks until it closes.
func Launch() error {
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
	app := giode.New(giode.Config{
		Title:           appinfo.Name,
		Size:            image.Pt(1440, 900),
		MinSize:         image.Pt(1040, 640),
		Resizable:       true,
		Center:          true,
		Font:            theme.FontUI,
		Background:      "theme.background",
		FileDropTargets: true,
		OnFileDrop:      func(paths []string) { root.dropFiles(paths) },
	})

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	client := worker.NewClient(exe, []string{"--worker", "--backend", cfg.Backend}, app.Post)
	runner := jobs.NewRunner(client, cfg, hist, tmp)
	s := store.New(app, runner, cfg)
	root = newRoot(s)

	runner.OnChange = func() {}
	runner.OnOutput = func(j *jobs.Job, e jobs.HistoryEntry) { s.LastOutput = e.Path }
	runner.OnError = s.Error
	if cfgErr != nil {
		s.Error(fmt.Errorf("settings: %w", cfgErr))
	}
	if histErr != nil {
		s.Error(fmt.Errorf("history: %w", histErr))
	}
	if n := len(hist.Entries); n > 0 {
		s.LastOutput = hist.Entries[n-1].Path
	}
	s.ReloadLibrary()
	go pollMemory(app, runner)
	app.Post(func() {
		if cfg.KeepWorkerAlive {
			runner.StartWorker()
		}
	})
	defer client.Shutdown()
	return app.Run(root.View)
}

func pollMemory(app *giode.App, r *jobs.Runner) {
	for range time.Tick(2 * time.Second) {
		app.Post(r.PollMemory)
	}
}

func newRoot(s *store.Store) *Root {
	r := &Root{s: s, screens: map[store.Screen]Screen{}}
	r.run = run.New(s)
	r.status = shell.NewStatusBar(s)
	r.crash = shell.NewCrashBanner(s)
	r.screens[store.ScreenRun] = r.run
	addScreens(r)
	r.sidebar = shell.NewSidebar(s, r.newManifest)
	return r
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

func (r *Root) importManifest(p string) {
	data, err := os.ReadFile(p)
	if err != nil {
		r.s.Error(err)
		return
	}
	dest := filepath.Join(r.s.ManifestDir(), filepath.Base(p))
	if store.FileExists(dest) {
		r.s.Toast(giode.ToastWarning, "%s is already in the library", filepath.Base(p))
		return
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		r.s.Error(err)
		return
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		r.s.Error(err)
		return
	}
	r.s.RefreshEntry(dest)
	r.s.Toast(giode.ToastSuccess, "Imported %s", filepath.Base(p))
}
