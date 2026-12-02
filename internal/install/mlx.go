package install

import (
	"context"
	"os"
	"path/filepath"

	"crucible/internal/engine/mlxenv"
	"crucible/internal/enginedir"
	"crucible/pyworker"
)

// mfluxVersion is the pinned mflux release the MLX backend runs; it pins
// MLX itself.
const mfluxVersion = "0.24.0"

// MLXVersion is what the installed environment reports.
var MLXVersion = "mflux " + mfluxVersion

// MLXInstalled reports the installed environment's version, or "".
func MLXInstalled() string {
	dir := enginedir.MLX()
	if _, err := os.Stat(venvPython(dir)); err != nil {
		return ""
	}
	return enginedir.ReadInfo(dir, "version")
}

// InstallMLX sets up the MLX backend on an Apple Silicon Mac: Python and
// mflux (with MLX) in a private virtualenv made with uv, and the app's
// worker package.
func InstallMLX(ctx context.Context, p *Progress) error {
	if !mlxenv.Supported() {
		return mlxenv.ErrUnsupported
	}
	dir := enginedir.MLX()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	uv, err := installUV(ctx, p)
	if err != nil {
		return err
	}
	tools := enginedir.Tools()
	env := []string{
		"UV_CACHE_DIR=" + filepath.Join(tools, "uv-cache"),
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(tools, "python"),
		"VIRTUAL_ENV=" + filepath.Join(dir, "venv"),
		"UV_NO_PROGRESS=1",
	}
	if _, err := os.Stat(venvPython(dir)); err != nil {
		p.step("Installing Python 3.12")
		if err := run(ctx, p, env, uv, "venv", "--python", "3.12", filepath.Join(dir, "venv")); err != nil {
			return err
		}
	}
	p.step("Installing mflux " + mfluxVersion + " and MLX")
	if err := run(ctx, p, env, uv, "pip", "install", "mflux=="+mfluxVersion); err != nil {
		return err
	}
	if err := pyworker.SyncMLX(dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "version"), []byte(MLXVersion+"\n"), 0o644); err != nil {
		return err
	}
	p.step("Installed the MLX backend (" + MLXVersion + ")")
	return nil
}
