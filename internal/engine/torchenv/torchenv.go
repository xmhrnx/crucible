// Package torchenv finds the PyTorch backend's environment: the Python
// interpreter of its virtualenv, the pinned ComfyUI and ComfyUI-GGUF
// checkouts, and the crucible_torch worker package. The app installs it
// (internal/install); scripts/get-torch can set one up for development
// and writes zz_torch_gen.go, which records where.
package torchenv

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

// Set by the generated zz_torch_gen.go: the environment's folder
// (third_party/torch), the worker package's parent folder (pyworker) and
// the version string the worker reports.
var envDir, workerDir, version string

// Env is a located environment.
type Env struct {
	Dir     string // holds venv/, src/ComfyUI, src/comfyui_gguf
	Worker  string // holds the crucible_torch package
	Version string
}

// Python is the virtualenv's interpreter.
func (e Env) Python() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(e.Dir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(e.Dir, "venv", "bin", "python")
}

// Command is the worker's command line and the extra environment it needs.
func (e Env) Command() (exe string, args, env []string) {
	src := filepath.Join(e.Dir, "src")
	args = []string{"-u", "-m", "crucible_torch",
		"--comfy", filepath.Join(src, "ComfyUI"), "--gguf-parent", src, "--version", e.Version}
	env = []string{"PYTHONPATH=" + e.Worker, "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8"}
	return e.Python(), args, env
}

// ErrNotInstalled reports a missing environment.
var ErrNotInstalled = errors.New("the PyTorch backend isn't installed")

// Find locates the environment: CRUCIBLE_TORCH_DIR, a torch folder next
// to the executable (with crucible_torch inside it), the one the app
// installed, or where the setup script put it.
func Find() (Env, error) {
	var cands []Env
	if d := os.Getenv("CRUCIBLE_TORCH_DIR"); d != "" {
		cands = append(cands, Env{Dir: d, Worker: d, Version: readVersion(d)})
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		for _, d := range []string{filepath.Join(filepath.Dir(exe), "torch"), filepath.Join(filepath.Dir(exe), "..", "Resources", "torch")} {
			cands = append(cands, Env{Dir: d, Worker: d, Version: readVersion(d)})
		}
	}
	installed := enginedir.Torch()
	cands = append(cands, Env{Dir: installed, Worker: installed, Version: readVersion(installed)})
	if envDir != "" {
		cands = append(cands, Env{Dir: envDir, Worker: workerDir, Version: version})
	}
	var looked []string
	for _, c := range cands {
		looked = append(looked, c.Dir)
		if _, err := os.Stat(c.Python()); err != nil {
			continue
		}
		if c.Dir == installed {
			// The app's own worker package, so it matches this version.
			if err := pyworker.Sync(c.Worker); err != nil {
				return Env{}, fmt.Errorf("updating the PyTorch worker: %w", err)
			}
		}
		if _, err := os.Stat(filepath.Join(c.Worker, "crucible_torch", "__main__.py")); err != nil {
			continue
		}
		return c, nil
	}
	return Env{}, fmt.Errorf("%w (looked in %s)", ErrNotInstalled, strings.Join(looked, ", "))
}

func readVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "version"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
