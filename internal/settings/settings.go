// Package settings stores the app's preferences as JSON in the user's
// config folder (or next to the executable in portable mode).
package settings

import (
	"crucible/internal/appinfo"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// Settings are the user's preferences.
type Settings struct {
	OutputFolder    string   `json:"output_folder"`
	ManifestFolders []string `json:"manifest_folders"`
	Theme           string   `json:"theme"` // "dark", "light"
	Threads         int      `json:"threads"`
	Backend         string   `json:"backend"` // "auto", "sdcpp", "demo"
	Device          string   `json:"device"`
	KeepWorkerAlive bool     `json:"keep_worker_alive"`
	LastManifest    string   `json:"last_manifest,omitempty"`

	path string
}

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
		OutputFolder:    filepath.Join(pics, appinfo.Name),
		ManifestFolders: []string{filepath.Join(ExeDir(), "manifests")},
		Theme:           "dark",
		Backend:         "auto",
		KeepWorkerAlive: true,
	}
}

// Load reads the settings, returning defaults when there are none.
func Load() (*Settings, error) {
	s := Defaults()
	s.path = filepath.Join(Dir(), "settings.json")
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
	return s, nil
}

// Save writes the settings.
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
	return os.WriteFile(s.path, data, 0o644)
}
