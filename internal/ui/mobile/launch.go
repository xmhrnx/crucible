//go:build android || ios

// Package mobile hosts Crucible's shared job runner in a phone and tablet UI.
package mobile

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	gioapp "gioui.org/app"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/power"
	"github.com/xmhrnx/giode/v2/system/securestore"

	"crucible/internal/appinfo"
	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/selfupdate"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// idleUnload is how long the model stays loaded after the last image. The
// system closes apps that hold gigabytes of memory for long.
const idleUnload = 2 * time.Minute

// Launch starts local inference on demand. Mobile systems may suspend the
// app at any point, so settings and completed jobs are persisted as they change.
func Launch() error {
	base, err := gioapp.DataDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(base, appinfo.Name)
	cfg, settingsErr := settings.LoadMobile(dir)
	if err := seed(cfg.ManifestFolders[0], cfg.ModelsFolder); err != nil {
		return err
	}
	if err := theme.RegisterFonts(); err != nil {
		return err
	}
	if err := theme.RegisterIcons(); err != nil {
		return err
	}
	theme.Apply(cfg.Theme)
	hist, err := jobs.OpenMobileHistory(dir)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "session")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0700); err != nil {
		return err
	}
	var runner *jobs.Runner
	var background atomic.Bool
	app := giode.New(giode.Config{
		Title: appinfo.Name, EdgeToEdge: true, Background: theme.Bg, Font: theme.FontUI,
		OnForeground: func() { background.Store(false) },
		OnBackground: func() {
			background.Store(true)
			if runner != nil && !runner.Working() {
				runner.ShutDown()
			}
		},
	})
	client := worker.NewLocalClient(func() (engine.Backend, error) { return engine.Open("sdcpp") }, app.Post)
	runner = jobs.NewRunner(client, cfg, hist, tmp)
	runner.Command = func(backend string) (string, []string, []string, error) {
		if backend != store.EngineSDCpp {
			return "", nil, nil, errors.New("choose a stable-diffusion.cpp image manifest for this device")
		}
		return "", nil, nil, nil
	}
	root := newRoot(app, runner, cfg)
	s := root.s
	if settingsErr != nil {
		s.Error(settingsErr)
	}
	s.LastOutput = store.LatestImage(hist.Entries)
	runner.OnError = s.Error
	runner.OnFinish = func(j *jobs.Job) {
		s.JobFinished(j)
		// Reading and converting the weights again for the next image takes
		// a while, so keep them as long as the app is in use. A failure may
		// have been for lack of memory.
		if j.Status == jobs.Failed || background.Load() {
			app.Post(func() {
				if !runner.Working() {
					runner.ShutDown()
				}
			})
		}
	}
	runner.SetIdleUnload(idleUnload)
	go runner.UnloadWhenIdle(app.Post)
	runner.OnOutput = func(j *jobs.Job, e jobs.HistoryEntry) {
		s.LastOutput = e.Path
		if s.Screen == store.ScreenRun {
			s.Viewing = e.Path
		}
	}
	var awake bool
	keepAwake := func() {
		work := runner.Busy() || runner.Starting() || s.Downloads.Running() > 0
		if work != awake {
			_ = power.KeepScreenOn(app, work)
			awake = work
		}
	}
	runner.OnChange = keepAwake
	s.Downloads.OnChange = keepAwake
	securestore.Service = appinfo.ID
	s.LoadHFToken()
	s.ReloadLibrary()
	return selfupdate.Updates.Run(app, root.View)
}
