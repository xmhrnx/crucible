package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/appinfo"
	"crucible/internal/download"
	"crucible/internal/hwinfo"
	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/settings"
	"crucible/internal/webui"
)

// Store is the state the screens share.
type Store struct {
	// ImportReport, when set, lists what an imported ComfyUI workflow
	// couldn't carry over; the shell shows it once.
	ImportReport *ImportReport
	App          *giode.App
	Runner       *jobs.Runner
	Settings     *settings.Settings
	Images       *ImageCache
	Toasts       *giode.ToasterElement
	// Downloads is the model download list.
	Downloads *download.Manager
	// HW is the machine's graphics hardware and memory.
	HW hwinfo.Info
	// Web serves the app to browsers (nil until StartWeb).
	Web *webui.Server

	Screen  Screen
	Entries []*library.Entry
	Active  string // path of the selected manifest
	Editing string // path of the manifest open in the editor

	// LastOutput is the newest output path, for "use last output".
	LastOutput string
	// Compare is the stage's view of an edit result.
	Compare CompareMode
	// Viewing is the output shown on the stage ("" for the live job).
	Viewing string
	// Painting is set while the stage paints the mask.
	Painting bool
	// Installs are the engine installs started this session, by engine.
	Installs map[string]*InstallTask
	// Prompts is what the Prompts screen edits.
	Prompts PromptsTarget
	// OnHistory runs when the History screen opens, with the selected
	// manifest's id, so it shows that model's outputs.
	OnHistory func(manifestID string)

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
func New(app *giode.App, r *jobs.Runner, s *settings.Settings) *Store {
	st := &Store{
		App: app, Runner: r, Settings: s,
		Images: NewImageCache(app.Post, 300),
		Toasts: giode.Toaster().Placement(giode.ToastBottomEnd).Duration(4 * time.Second).Max(3),
		Active: s.LastManifest,
		forms:  map[string]*Form{},
	}
	if dir, err := os.UserCacheDir(); err == nil {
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
	st.applyEnv()
	return st
}

// Go switches screens. The editor and History always open on the
// manifest selected in the sidebar; editor drafts of others keep their
// unsaved changes.
func (s *Store) Go(sc Screen) {
	if sc == ScreenEditor && s.Active != "" {
		s.Editing = s.Active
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

// Entry finds a library entry by path.
func (s *Store) Entry(path string) *library.Entry {
	for _, e := range s.Entries {
		if e.Doc.Path == path {
			return e
		}
	}
	return nil
}

// ActiveEntry is the selected manifest's entry.
func (s *Store) ActiveEntry() *library.Entry { return s.Entry(s.Active) }

// Select makes a manifest the active one and remembers it.
func (s *Store) Select(path string) {
	s.Active = path
	s.Viewing = ""
	s.Settings.LastManifest = path
	s.SaveSettings()
}

// SaveSettings writes the settings, reporting failures.
func (s *Store) SaveSettings() {
	if err := s.Settings.Save(); err != nil {
		s.Error(fmt.Errorf("saving settings: %w", err))
	}
}

// Form returns the run form for a library entry, rebuilding it when the
// manifest changed on disk.
func (s *Store) Form(e *library.Entry) *Form {
	if e == nil || e.Doc.Manifest == nil {
		return nil
	}
	f := s.forms[e.Doc.Path]
	if f == nil || f.Raw != string(e.Doc.Raw) {
		f = newForm(&manifestEntry{path: e.Doc.Path, m: e.Doc.Manifest, raw: string(e.Doc.Raw)})
		if old := s.forms[e.Doc.Path]; old != nil {
			carry(old, f)
		}
		s.forms[e.Doc.Path] = f
	}
	return f
}

// carry keeps values of inputs that still exist with the same type when a
// manifest is edited.
func carry(old, f *Form) {
	for _, in := range f.Manifest.Inputs {
		if oi, ok := old.Input(in.ID); ok && oi.Type == in.Type {
			f.Values[in.ID] = old.Values[in.ID]
		}
	}
	f.Masks = old.Masks
	f.Rev = old.Rev + 1
}

// ActiveForm is the selected manifest's form.
func (s *Store) ActiveForm() *Form { return s.Form(s.ActiveEntry()) }

// ReloadLibrary rescans the manifest folders, then checks files in the
// background.
func (s *Store) ReloadLibrary() {
	if s.scanning {
		return
	}
	s.scanning = true
	s.watchList.Store(nil)
	folders := append([]string{}, s.Settings.ManifestFolders...)
	go func() {
		entries := library.Scan(folders)
		s.App.Post(func() {
			s.Entries = entries
			if s.ActiveEntry() == nil && len(entries) > 0 {
				s.Active = entries[0].Doc.Path
			}
		})
		for _, e := range entries {
			checked := library.LoadEntry(e.Doc.Path, true)
			if checked == nil {
				continue
			}
			s.App.Post(func() { s.replaceEntry(checked) })
		}
		s.App.Post(func() {
			s.scanning = false
			s.publishEntries()
		})
	}()
}

// Scanning reports whether a library scan runs.
func (s *Store) Scanning() bool { return s.scanning }

// RefreshEntry re-reads and re-checks one manifest file.
func (s *Store) RefreshEntry(path string) {
	go func() {
		e := library.LoadEntry(path, true)
		s.App.Post(func() {
			if e == nil {
				s.removeEntry(path)
				return
			}
			s.replaceEntry(e)
		})
	}()
}

func (s *Store) replaceEntry(e *library.Entry) {
	defer s.publishEntries()
	for i, old := range s.Entries {
		if old.Doc.Path == e.Doc.Path {
			s.Entries[i] = e
			return
		}
	}
	s.Entries = append(s.Entries, e)
}

// publishEntries gives the file watcher a copy of the library, so it
// needn't wake the UI to read it. Nothing is published while a scan runs.
func (s *Store) publishEntries() {
	if s.scanning {
		return
	}
	list := append([]*library.Entry(nil), s.Entries...)
	s.watchList.Store(&list)
	s.NotifyWeb()
}

func (s *Store) removeEntry(path string) {
	defer s.publishEntries()
	for i, e := range s.Entries {
		if e.Doc.Path == path {
			s.Entries = append(s.Entries[:i], s.Entries[i+1:]...)
			break
		}
	}
	if s.Active == path {
		s.Active = ""
	}
}

// ManifestDir is the folder new manifests are written to.
func (s *Store) ManifestDir() string {
	if len(s.Settings.ManifestFolders) > 0 {
		return s.Settings.ManifestFolders[0]
	}
	return settings.DefaultManifestDir()
}

// RestoreFromPNG reads the job record in an output PNG and puts its
// values into that manifest's form.
func (s *Store) RestoreFromPNG(path string) error {
	rec, err := jobs.ReadRecord(path)
	if err != nil {
		return err
	}
	e := s.Entry(rec.ManifestPath)
	if e == nil {
		for _, x := range s.Entries {
			if x.Doc.Manifest != nil && x.Doc.Manifest.ID == rec.ManifestID {
				e = x
				break
			}
		}
	}
	if e == nil {
		return fmt.Errorf("the manifest %q that made this image isn't in the library", rec.ManifestID)
	}
	f := s.Form(e)
	vals, err := jobs.DecodeValues(f.Manifest, rec.Values)
	if err != nil {
		return err
	}
	for _, in := range f.Manifest.Inputs {
		if in.Type == "seed" {
			vals[in.ID] = jobs.SeedValue{Seed: rec.Seed, Mode: "fixed"}
		}
	}
	f.Replace(vals)
	s.Select(e.Doc.Path)
	s.Screen = ScreenRun
	return nil
}

// RecordJSON pretty-prints a record for display.
func RecordJSON(rec jobs.Record) string {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// TempDir is the session temp folder.
func (s *Store) TempDir() string { return s.Runner.TempDir }

// FileExists reports whether a path exists.
func FileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// DeleteOutput removes an output's file and its history entry.
func (s *Store) DeleteOutput(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		s.Error(err)
		return
	}
	if err := s.Runner.History.Remove(path); err != nil {
		s.Error(err)
	}
	if s.Viewing == path {
		s.Viewing = ""
	}
	if s.LastOutput == path {
		s.LastOutput = ""
		if n := len(s.Runner.History.Entries); n > 0 {
			s.LastOutput = s.Runner.History.Entries[n-1].Path
		}
	}
}

// ImportManifests copies manifest files into the manifest folder, or
// converts ComfyUI workflows, and selects the last one.
func (s *Store) ImportManifests(paths []string) {
	last := ""
	for _, p := range paths {
		dest, err := s.importFile(p)
		if err != nil {
			s.Error(fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		s.RefreshEntry(dest)
		last = dest
	}
	if last == "" {
		return
	}
	s.Select(last)
	if s.ImportReport != nil {
		return
	}
	if len(paths) == 1 {
		s.Toast(giode.ToastSuccess, "Imported %s", filepath.Base(paths[0]))
	} else {
		s.Toast(giode.ToastSuccess, "Imported %d manifests", len(paths))
	}
}

// PickManifests asks for manifest files and imports them.
func (s *Store) PickManifests() {
	s.PickFiles([]string{"json", "png"}, true, s.ImportManifests)
}
