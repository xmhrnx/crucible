// Package settings stores the app's preferences as JSON in the user's
// config folder (or next to the executable in portable mode).
package settings

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"crucible/internal/appinfo"
)

// Settings are the user's preferences.
type Settings struct {
	OutputFolder string `json:"output_folder"`
	// SaveNextToInput saves the outputs of jobs with an input image in
	// that image's folder instead of OutputFolder.
	SaveNextToInput bool     `json:"save_next_to_input,omitempty"`
	ManifestFolders []string `json:"manifest_folders"`
	Theme           string   `json:"theme"` // "dark", "light"
	Threads         int      `json:"threads"`
	Backend         string   `json:"backend"` // "sdcpp"
	Device          string   `json:"device"`
	KeepWorkerAlive bool     `json:"keep_worker_alive"`
	// IdleUnloadMinutes frees the loaded model (and the worker, unless
	// KeepWorkerAlive) after this many minutes without a job; 0 never.
	IdleUnloadMinutes int `json:"idle_unload_minutes"`
	// RecentCleared hides a manifest's outputs made before this time from
	// the Recent strip under the stage (by manifest path); they stay in
	// History and on disk.
	RecentCleared map[string]time.Time `json:"recent_cleared,omitempty"`
	// MCP serves the app to AI agents over the Model Context Protocol on
	// this machine (127.0.0.1:7600), read at launch.
	MCP          bool   `json:"mcp"`
	LastManifest string `json:"last_manifest,omitempty"`
	// ModelsFolder is where downloads without a path in their manifest go,
	// in ComfyUI's layout (diffusion_models, text_encoders, vae, loras…).
	ModelsFolder string `json:"models_folder"`
	// DownloadConnections is how many connections fetch one file.
	DownloadConnections int `json:"download_connections,omitempty"`
	// GPUMemoryGB overrides the detected GPU memory for fit warnings; 0
	// uses what was detected.
	GPUMemoryGB float64 `json:"gpu_memory_gb,omitempty"`
	// Web serves the app to browsers, on this computer or the network.
	Web     Web             `json:"web"`
	Remote  Remote          `json:"remote,omitzero"` // legacy single endpoint
	Remotes []RemoteProfile `json:"remotes,omitempty"`

	path string
}

// RemoteProfile contains no passwords or API keys. Workflow is a basename
// inside this profile's private directory, including on mobile.
type RemoteProfile struct {
	Remote
	ID         string `json:"id"`
	Name       string `json:"name"`
	Credential bool   `json:"credential,omitempty"`
	Workflow   string `json:"workflow,omitempty"`
}

// Remote holds public endpoint details.
type Remote struct {
	Provider    string `json:"provider"`
	URL         string `json:"url"`
	Models      string `json:"models,omitempty"`
	Certificate string `json:"certificate,omitempty"`
}

// Web is the web server's settings.
type Web struct {
	HTTPS   bool `json:"https,omitempty"`
	Enabled bool `json:"enabled"`
	Port    int  `json:"port"`
	// LAN lets other devices on the network connect; otherwise only this
	// computer can.
	LAN bool `json:"lan"`
	// PasswordHash is the salted hash of the password browsers sign in
	// with ("" for none); the password itself isn't kept.
	PasswordHash string `json:"password_hash,omitempty"`
}

// DefaultWebPort is the web server's port unless set.
const DefaultWebPort = 7880

// Dir is where settings, history and the session temp folder live: a
// "data" folder next to the executable when a "portable" file is there,
// else the user's config folder.
func Dir() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(d, "portable")); err == nil {
			return filepath.Join(d, "data")
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, appinfo.Name)
	}
	return "." + appinfo.ID
}

// ExeDir is the folder of the running executable.
func ExeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// DefaultManifestDir is where manifests live unless the user adds other
// folders: next to the executable in portable mode, else in the data
// folder. Never inside a macOS app bundle, which a rebuild replaces.
func DefaultManifestDir() string {
	if Portable() {
		return filepath.Join(ExeDir(), "manifests")
	}
	return filepath.Join(Dir(), "manifests")
}

// Portable reports whether the executable has a portable marker beside it.
func Portable() bool {
	_, err := os.Stat(filepath.Join(ExeDir(), "portable"))
	return err == nil
}

// insideBundle reports whether a path is inside a macOS .app bundle.
func insideBundle(p string) bool {
	return strings.Contains(filepath.ToSlash(p), ".app/Contents/")
}

// DefaultModelsDir is the models folder: "models" in the portable data
// folder, else Crucible/models in the home folder.
func DefaultModelsDir() string {
	if Portable() {
		return filepath.Join(Dir(), "models")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, appinfo.Name, "models")
}

// Defaults are the settings on first start.
func Defaults() *Settings {
	home, _ := os.UserHomeDir()
	pics := filepath.Join(home, "Pictures")
	if runtime.GOOS == "linux" {
		if _, err := os.Stat(pics); err != nil {
			pics = home
		}
	}
	return &Settings{
		OutputFolder:      filepath.Join(pics, appinfo.Name),
		ManifestFolders:   []string{DefaultManifestDir()},
		ModelsFolder:      DefaultModelsDir(),
		Theme:             "dark",
		Backend:           "sdcpp",
		KeepWorkerAlive:   true,
		IdleUnloadMinutes: 15,
		MCP:               true,
		Web:               Web{Port: DefaultWebPort, LAN: true},
	}
}

// Load reads the settings, returning defaults when there are none.
func Load() (*Settings, error) {
	s := Defaults()
	return load(Dir(), s)
}

// LoadMobile binds paths to the current app container. iOS may move the
// container between launches, so saved absolute folder paths cannot win.
func LoadMobile(dir string) (*Settings, error) {
	s, err := load(dir, &Settings{Theme: "dark", Backend: "sdcpp", Threads: 4})
	s.OutputFolder = filepath.Join(dir, "outputs")
	s.ModelsFolder = filepath.Join(dir, "models")
	s.ManifestFolders = []string{filepath.Join(dir, "manifests")}
	if s.LastManifest == "" {
		s.LastManifest = "sdxs.json"
	}
	s.LastManifest = filepath.Join(s.ManifestFolders[0], filepath.Base(s.LastManifest))
	s.SaveNextToInput, s.MCP, s.Web.Enabled = false, false, false
	s.KeepWorkerAlive = false
	return s, err
}

func load(dir string, s *Settings) (*Settings, error) {
	s.path = filepath.Join(dir, "settings.json")
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return s, err
	}
	s.migrate()
	return s, nil
}

// migrate moves manifest folders that point inside an app bundle (what
// earlier versions used) to the data folder, copying any manifests that
// are still there.
func (s *Settings) migrate() {
	if s.Remote.URL != "" {
		if len(s.Remotes) == 0 {
			s.Remotes = []RemoteProfile{{ID: rand.Text(), Name: s.Remote.URL, Remote: s.Remote}}
		}
		s.Remote = Remote{}
	}
	if s.ModelsFolder == "" {
		s.ModelsFolder = DefaultModelsDir()
	}
	if s.Web.Port <= 0 || s.Web.Port > 65535 {
		s.Web.Port = DefaultWebPort
	}
	var kept []string
	moved := false
	for _, f := range s.ManifestFolders {
		if !insideBundle(f) {
			kept = append(kept, f)
			continue
		}
		moved = true
		copyManifests(f, DefaultManifestDir())
	}
	if !moved {
		return
	}
	def := DefaultManifestDir()
	if slices.Contains(kept, def) {
		s.ManifestFolders = kept
		return
	}
	s.ManifestFolders = append([]string{def}, kept...)
	_ = s.Save()
}

// copyManifests copies *.json from src into dst, skipping names that exist.
func copyManifests(src, dst string) {
	files, _ := filepath.Glob(filepath.Join(src, "*.json"))
	if len(files) == 0 {
		return
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return
	}
	for _, f := range files {
		to := filepath.Join(dst, filepath.Base(f))
		if _, err := os.Stat(to); err == nil {
			continue
		}
		if data, err := os.ReadFile(f); err == nil {
			_ = os.WriteFile(to, data, 0o644)
		}
	}
}

// Save writes the settings, replacing the file in one step so a crash
// can't leave half of it. Only the user can read it: it holds the web
// password's hash.
func (s *Settings) Save() error {
	if s.path == "" {
		s.path = filepath.Join(Dir(), "settings.json")
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	path := s.path
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target // keep a linked settings file linked
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // gone already once renamed
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// WorkflowsDir holds named generation sequences and their private inputs.
// Remote ComfyUI API graphs live separately with the connection profiles.
func (s *Settings) WorkflowsDir() string {
	dir := Dir()
	if s.path != "" {
		dir = filepath.Dir(s.path)
	}
	return filepath.Join(dir, "workflows")
}
