// Package mlxenv finds the MLX backend's environment: the Python
// interpreter of its virtualenv (with mflux and MLX) and the crucible_mlx
// worker package. The app installs it on Apple Silicon (internal/install).
package mlxenv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"crucible/internal/enginedir"
	"crucible/pyworker"
)

// Env is a located environment.
type Env struct {
	Dir     string // holds venv/ and the crucible_mlx package
	Version string
}

// Python is the virtualenv's interpreter.
func (e Env) Python() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(e.Dir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(e.Dir, "venv", "bin", "python")
}

// Command is the worker's command line and the extra environment it
// needs. mflux keeps downloaded models in the Hugging Face cache.
func (e Env) Command() (exe string, args, env []string) {
	return e.Python(), []string{"-u", "-m", "crucible_mlx", "--version", e.Version},
		[]string{"PYTHONPATH=" + e.Dir, "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8", "TQDM_DISABLE=1"}
}

// ErrNotInstalled reports a missing environment.
var ErrNotInstalled = errors.New("the MLX backend isn't installed")

// ErrUnsupported reports a computer MLX doesn't run on.
var ErrUnsupported = errors.New("the MLX backend runs on Apple Silicon Macs only")

// Supported reports whether this computer can run MLX.
func Supported() bool {
	return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" || os.Getenv("CRUCIBLE_MLX_DIR") != ""
}

// Find locates the environment: CRUCIBLE_MLX_DIR, an mlx folder next to
// the executable, or the one the app installed. The worker package in it
// is brought up to date with the app's.
func Find() (Env, error) {
	if !Supported() {
		return Env{}, ErrUnsupported
	}
	var cands []string
	if d := os.Getenv("CRUCIBLE_MLX_DIR"); d != "" {
		cands = append(cands, d)
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		cands = append(cands, filepath.Join(filepath.Dir(exe), "mlx"), filepath.Join(filepath.Dir(exe), "..", "Resources", "mlx"))
	}
	cands = append(cands, enginedir.MLX())
	for _, d := range cands {
		e := Env{Dir: d, Version: enginedir.ReadInfo(d, "version")}
		if _, err := os.Stat(e.Python()); err != nil {
			continue
		}
		if err := pyworker.SyncMLX(d); err != nil {
			return Env{}, fmt.Errorf("updating the MLX worker: %w", err)
		}
		return e, nil
	}
	return Env{}, fmt.Errorf("%w (looked in %s)", ErrNotInstalled, strings.Join(cands, ", "))
}
