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

// SDCpp is the folder of the installed stable-diffusion.cpp release, or ""
// when none is installed. Releases go in folders of their own and a
// "current" file names the one in use, so a new one can be installed
// while the worker holds the old one open.
func SDCpp() string {
	base := filepath.Join(Root(), "sdcpp")
	b, err := os.ReadFile(filepath.Join(base, "current"))
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(b))
	if name == "" || strings.ContainsAny(name, `/\`) {
		return ""
	}
	return filepath.Join(base, name)
}

// Torch is the PyTorch environment's folder.
func Torch() string { return filepath.Join(Root(), "torch") }

// MLX is the MLX backend's environment (Apple Silicon only).
func MLX() string { return filepath.Join(Root(), "mlx") }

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
