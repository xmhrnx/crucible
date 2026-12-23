package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/appinfo"
	"crucible/internal/download"
	"crucible/internal/hwinfo"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/webui"
)

// Store is the state the screens share.
type Store struct {
	// ImportReport, when set, lists what an imported ComfyUI workflow
	// couldn't carry over; the shell shows it once.
	ImportReport *ImportReport
	App          *giode.App
	Mobile       bool
	Runner       *jobs.Runner
	Settings     *settings.Settings
	Images       *ImageCache
	Toasts       *giode.ToasterElement
	// Downloads is the model download list.
	Downloads *download.Manager
	// HW is the machine's graphics hardware and memory.
	HW hwinfo.Info
	// Web serves the app to browsers (nil until StartWeb).
	Web          *webui.Server
	Connections  []*remote.Client
	remoteModels map[string]*remote.Model
	enhancing    map[*remote.Client]int
	WorkflowUses func(*remote.Client) bool

	FlushEditor func() error
	Screen      Screen
	Entries     []*library.Entry
	Active      string // path of the selected manifest
	Editing     string // path of the manifest open in the editor

	// LastOutput is the newest image output path, for "use last output".
	LastOutput string
	// Compare is the stage's view of an edit result.
	Compare CompareMode
	// Viewing is the output shown on the stage ("" for the live job).
	Viewing string
	// Painting is set while the stage paints the mask.
	Painting bool
	// Installs are the engine installs started this session, by engine.
	Installs     map[string]*InstallTask
	EngineChecks map[string]*EngineCheck
	// Prompts is what the Prompts screen edits.
	Prompts PromptsTarget
	// OnHistory runs when the History screen opens, with the selected
	// manifest's id, so it shows that model's outputs.
	OnHistory   func(manifestID string)
	OnSettings  func()
	OnEnhancers func()

	forms    map[string]*Form
	scanning bool
	hfToken  atomic.Value // string; read by download and worker goroutines
	// watchList is the library as the file watcher sees it (nil while
	// a scan runs).
	watchList atomic.Pointer[[]*library.Entry]
	missing   map[*library.Entry]missingCache
	fits      map[string]fitCache
}

// CompareMode is how the stage shows an edit result.
type CompareMode int

// Compare modes.
const (
	CompareSlider CompareMode = iota
	CompareSideBySide
	CompareAfter
)

// New creates the store.
func New(app *giode.App, r *jobs.Runner, s *settings.Settings, toasts *giode.ToasterElement) *Store {
	st := &Store{
		App: app, Runner: r, Settings: s,
		Images: NewImageCache(app.Post, 300),
		Toasts: toasts,
		Active: s.LastManifest,
		forms:  map[string]*Form{},
	}
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		st.Images.SetDiskCache(filepath.Join(filepath.Dir(s.OutputFolder), "thumbnails"))
	} else if dir, err := os.UserCacheDir(); err == nil {
		st.Images.SetDiskCache(filepath.Join(dir, appinfo.Name, "thumbnails"))
	}
	st.Downloads = download.NewManager(app.Post)
	st.Downloads.Token = st.tokenFor
	if s.DownloadConnections > 0 {
		st.Downloads.Connections = s.DownloadConnections
	}
	st.Downloads.OnFinish = st.downloadFinished
	st.HW = hwinfo.Info{Accelerator: "cpu"}
	if runtime.GOOS == "darwin" {
		st.HW.Accelerator, st.HW.Unified = "metal", true
	}
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		st.Mobile = true
		st.Images.budget = 48 << 20
		st.Images.workers = 2
		st.HW.Unified = true
		if runtime.GOOS == "ios" {
			st.HW.Accelerator = "metal"
		}
	}
	st.applyEnv()
	return st
}

// Go switches screens. The editor and History always open on the
// manifest selected in the sidebar; editor drafts of others keep their
// unsaved changes.
func (s *Store) Go(sc Screen) {
	if sc == ScreenEditor && s.RemoteModel(s.Active) != nil {
		s.Toast(giode.ToastInfo, "Select a local model to edit its manifest")
		return
	}
	if s.Screen == ScreenEditor && sc != s.Screen && s.FlushEditor != nil {
		s.Error(s.FlushEditor())
	}
	if sc == ScreenEditor && s.Active != "" {
		s.Editing = s.Active
	}
	if sc == ScreenSettings && sc != s.Screen && s.OnSettings != nil {
		s.OnSettings()
	}
	if sc == ScreenHistory && sc != s.Screen && s.OnHistory != nil {
		id := ""
		if e := s.ActiveEntry(); e != nil && e.Doc.Manifest != nil {
			id = e.Doc.Manifest.ID
		}
		s.OnHistory(id)
	}
	s.Screen = sc
}

// applyEnv tells manifests which accelerator's variants apply and where
// downloads go.
func (s *Store) applyEnv() {
	manifest.SetEnv(manifest.Env{Accelerator: s.HW.Accelerator, ModelsDir: s.Settings.ModelsFolder})
}

// DetectHardware looks at the machine in the background; when it changes
// which variants apply, the library is checked again.
func (s *Store) DetectHardware() {
	go func() {
		hw := hwinfo.Detect()
		s.App.Post(func() {
			changed := hw.Accelerator != s.HW.Accelerator
			s.HW = hw
			s.applyEnv()
			if changed {
				s.ReloadLibrary()
			}
		})
	}()
}

// NoteWorkerLine refines the hardware info with the engine's startup lines
// (the exact GPU memory). It runs on the UI goroutine.
func (s *Store) NoteWorkerLine(line string) { s.HW.FromLog(line) }

// SetModelsFolder changes where downloads go.
func (s *Store) SetModelsFolder(dir string) {
	s.Settings.ModelsFolder = dir
	s.SaveSettings()
	s.applyEnv()
	s.ReloadLibrary()
}

// Toast shows a notice.
func (s *Store) Toast(kind giode.ToastKind, format string, args ...any) {
	s.Toasts.Show(kind, fmt.Sprintf(format, args...))
}

// Error shows an error toast; canceled pickers are ignored.
func (s *Store) Error(err error) {
	if err == nil || errors.Is(err, giode.ErrCanceled) {
		return
	}
	s.Toasts.Show(giode.ToastError, err.Error())
}

// Select makes a manifest the active one and remembers it.
func (s *Store) Select(path string) {
	if s.Screen == ScreenEditor && path != s.Active && s.FlushEditor != nil {
		s.Error(s.FlushEditor())
	}
	s.Active = path
	s.Viewing = ""
	if s.RemoteModel(path) != nil {
		return
	}
	s.Settings.LastManifest = path
	s.SaveSettings()
}

// SaveSettings writes the settings, reporting failures.
func (s *Store) SaveSettings() {
	if err := s.Settings.Save(); err != nil {
		s.Error(fmt.Errorf("saving settings: %w", err))
	}
}

// TempDir is the session temp folder.
func (s *Store) TempDir() string { return s.Runner.TempDir }

// FileExists reports whether a path exists.
func FileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
