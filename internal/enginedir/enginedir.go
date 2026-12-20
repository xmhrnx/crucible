// Package enginedir says where the app installs its engines: the
// stable-diffusion.cpp release and the PyTorch environment. The app's
// installer writes there and the worker loads from there.
package enginedir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"crucible/internal/appinfo"
	"crucible/internal/settings"
)

// Root is the engines folder: "engines" in the portable data folder, else
// a per-user data folder outside roaming profiles (the PyTorch
// environment is several GB).
func Root() string {
	if d := os.Getenv("CRUCIBLE_ENGINES_DIR"); d != "" {
		return d
	}
	if portable() {
		return filepath.Join(settings.Dir(), "engines")
	}
	switch runtime.GOOS {
	case "windows":
		if d, err := os.UserCacheDir(); err == nil { // %LocalAppData%
			return filepath.Join(d, appinfo.Name, "engines")
		}
	case "darwin":
		if d, err := os.UserConfigDir(); err == nil { // Application Support
			return filepath.Join(d, appinfo.Name, "engines")
		}
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, appinfo.ID, "engines")
		}
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, ".local", "share", appinfo.ID, "engines")
		}
	}
	return filepath.Join(settings.Dir(), "engines")
}

func portable() bool {
	_, err := os.Stat(filepath.Join(settings.ExeDir(), "portable"))
	return err == nil
}

// Active returns the selected build. Older Python installations live
// directly under the engine folder and need no migration.
func Active(engine string) string {
	base := filepath.Join(Root(), engine)
	name := ReadInfo(base, "current")
	if name == "" && engine != "sdcpp" {
		return base
	}
	return Build(engine, name)
}

// Build resolves a local build identifier, never a path from a download.
func Build(engine, name string) string {
	if name == "" || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\:`) || name == "." && engine == "sdcpp" {
		return ""
	}
	return filepath.Join(Root(), engine, name)
}

func SDCpp() string { return Active("sdcpp") }
func Torch() string { return Active("torch") }
func MLX() string   { return Active("mlx") }

// Tools holds uv, the Python builds it installs and its cache.
func Tools() string { return filepath.Join(Root(), "tools") }

// ReadInfo reads a one-line file such as "backend" or "commit" in dir.
func ReadInfo(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
