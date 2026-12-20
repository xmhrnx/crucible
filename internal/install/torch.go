package install

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"crucible/internal/enginedir"
	"crucible/pyworker"
)

// Pinned versions of the PyTorch backend. ComfyUI and ComfyUI-GGUF are
// fetched by commit, which fixes their content.
const (
	uvVersion    = "0.11.32"
	torchVersion = "2.14.1"
	comfyRepo    = "https://github.com/Comfy-Org/ComfyUI"
	comfyCommit  = "d9e719ead762b978bab04d22b25b089e5ba03dbb"
	ggufRepo     = "https://github.com/city96/ComfyUI-GGUF"
	ggufCommit   = "6ea2651e7df66d7585f6ffee804b20e92fb38b8a"
)

// TorchVersion is what the installed environment reports.
var TorchVersion = fmt.Sprintf("ComfyUI %s · PyTorch %s", comfyCommit[:10], torchVersion)

var uvAssets = map[string]asset{
	"darwin/arm64":  {"uv-aarch64-apple-darwin.tar.gz", "ed336d0ba49db8ef89b2b41fffa372ce63bd032f22a56f001c265891aec32829"},
	"linux/amd64":   {"uv-x86_64-unknown-linux-gnu.tar.gz", "aab924fd522efd06f1c5f3b93a243864fc453132c94b2dc49f1371b528a4b967"},
	"linux/arm64":   {"uv-aarch64-unknown-linux-gnu.tar.gz", "4d4fa08d95b06642e5800df6a22bd71455f23f988269e18da2847971d8c0bf31"},
	"windows/amd64": {"uv-x86_64-pc-windows-msvc.zip", "acfde570451cfdb8689fa159a138ee805ba4e241c466432750302c86254b0984"},
}

// TorchInstalled reports the installed environment's version, or "".
func TorchInstalled() string {
	dir := enginedir.Torch()
	if _, err := os.Stat(venvPython(dir)); err != nil {
		return ""
	}
	return enginedir.ReadInfo(dir, "version")
}

func venvPython(dir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(dir, "venv", "bin", "python")
}

// InstallTorch sets up the PyTorch backend: Python and PyTorch in a
// private virtualenv (made with uv), ComfyUI's engine and ComfyUI-GGUF,
// and the app's worker package. It uses PyTorch's MPS build on Macs,
// CUDA 13.0 with an NVIDIA GPU, the CPU build otherwise.
func InstallTorch(ctx context.Context, p *Progress) error {
	return installTorch(ctx, torchVersion, "", p)
}

func installTorch(ctx context.Context, version, existing string, p *Progress) error {
	return stage(ctx, "torch", func(dir string) error {
		return prepareTorch(ctx, dir, version, existing, p)
	})
}

func prepareTorch(ctx context.Context, dir, version, existing string, p *Progress) error {
	// Recheck hardware, but never silently replace CUDA with CPU or
	// change a CPU-only installation to a CUDA build on update.
	var installed string
	if existing != "" {
		installed = packageVersion(existing, "torch")
	}
	index := "https://download.pytorch.org/whl/cpu"
	if !strings.HasSuffix(installed, "+cpu") {
		var err error
		index, err = torchIndex(p)
		if err != nil {
			return err
		}
		if (strings.Contains(installed, "+cu") || existing != "" && enginedir.ReadInfo(existing, "cuda") != "") && !strings.HasSuffix(index, "/cu130") {
			return errors.New("the installed CUDA engine needs a compatible NVIDIA driver")
		}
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
	src := filepath.Join(dir, "src")
	if err := fetchCommit(ctx, p, comfyRepo, comfyCommit, filepath.Join(src, "ComfyUI")); err != nil {
		return err
	}
	if err := fetchCommit(ctx, p, ggufRepo, ggufCommit, filepath.Join(src, "comfyui_gguf")); err != nil {
		return err
	}
	if _, err := os.Stat(venvPython(dir)); err != nil {
		p.step("Installing Python 3.12")
		if err := run(ctx, p, env, uv, "venv", "--python", "3.12", filepath.Join(dir, "venv")); err != nil {
			return err
		}
	}
	p.step("Installing PyTorch " + version + " (a few GB)")
	args := []string{"pip", "install", "torch==" + version, "torchvision"}
	if index != "" {
		args = append(args, "--index-url", index)
	}
	if err := run(ctx, p, env, uv, args...); err != nil {
		return err
	}
	req := filepath.Join(dir, "requirements.txt")
	if err := engineRequirements(filepath.Join(src, "ComfyUI", "requirements.txt"), req); err != nil {
		return err
	}
	p.step("Installing ComfyUI's engine dependencies")
	if err := run(ctx, p, env, uv, "pip", "install", "torch=="+version, "-r", req); err != nil {
		return err
	}
	if err := pyworker.Sync(dir); err != nil {
		return err
	}
	if err := run(ctx, p, env, uv, "pip", "check"); err != nil {
		return err
	}
	label := fmt.Sprintf("ComfyUI %s · PyTorch %s", comfyCommit[:10], version)
	if err := os.WriteFile(filepath.Join(dir, "version"), []byte(label+"\n"), 0o644); err != nil {
		return err
	}
	if strings.HasSuffix(index, "/cu130") {
		if err := os.WriteFile(filepath.Join(dir, "cuda"), []byte("cu130"), 0600); err != nil {
			return err
		}
	}
	return probe(ctx, "torch", dir, label, p)
}

// torchIndex is the PyTorch wheel index for this computer ("" is PyPI,
// whose macOS wheels include MPS).
func torchIndex(p *Progress) (string, error) {
	if runtime.GOOS == "darwin" {
		if runtime.GOARCH != "arm64" {
			return "", errors.New("the PyTorch backend needs an Apple Silicon Mac")
		}
		return "", nil
	}
	p.step("Checking the graphics hardware")
	switch d := nvidiaDriver(); {
	case d == 0:
		p.log("no NVIDIA GPU: installing PyTorch's CPU build")
		return "https://download.pytorch.org/whl/cpu", nil
	case d < 580:
		return "", fmt.Errorf("NVIDIA driver %d is too old for PyTorch's CUDA 13.0 build (needs 580 or newer); update it and install again", d)
	default:
		return "https://download.pytorch.org/whl/cu130", nil
	}
}

var uvMu sync.Mutex

// installUV puts the pinned uv in the tools folder and returns its path.
func installUV(ctx context.Context, p *Progress) (string, error) {
	uvMu.Lock()
	defer uvMu.Unlock()
	a, ok := uvAssets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("the PyTorch backend isn't available for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dir := filepath.Join(enginedir.Tools(), "uv-"+uvVersion)
	exe := filepath.Join(dir, "uv")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if _, err := os.Stat(exe); err == nil {
		return exe, nil
	}
	file, err := download(ctx, "https://github.com/astral-sh/uv/releases/download/"+uvVersion+"/"+a.name, a.name, a.sum, p)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(a.name, ".zip") {
		err = unzip(file, dir, 0, true, nil)
	} else {
		err = untarGz(file, dir, 1)
	}
	if err != nil {
		return "", fmt.Errorf("unpacking uv: %w", err)
	}
	return exe, nil
}

// fetchCommit puts a GitHub repository's files at commit in dest, unless
// they are there already.
func fetchCommit(ctx context.Context, p *Progress, repo, commit, dest string) error {
	if enginedir.ReadInfo(dest, ".crucible-commit") == commit {
		return nil
	}
	name := filepath.Base(repo)
	zip, err := download(ctx, repo+"/archive/"+commit+".zip", name+"-"+commit[:10]+".zip", "", p)
	if err != nil {
		return err
	}
	p.step("Unpacking " + name)
	tmp := dest + ".part"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := unzip(zip, tmp, 1, false, nil); err != nil {
		return fmt.Errorf("unpacking %s: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".crucible-commit"), []byte(commit+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return fmt.Errorf("replacing %s (is the PyTorch worker running?): %w", dest, err)
	}
	return os.Rename(tmp, dest)
}

// frontendPackages are ComfyUI requirements for its web UI and server
// extras, which the engine doesn't use.
var frontendPackages = regexp.MustCompile(`^(comfyui-frontend-package|comfyui-workflow-templates|comfyui-embedded-docs|PyOpenGL|comfy-angle)`)

// engineRequirements writes ComfyUI's requirements without its frontend
// packages, plus ComfyUI-GGUF's.
func engineRequirements(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if !frontendPackages.MatchString(strings.TrimSpace(sc.Text())) {
			out = append(out, sc.Text())
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	out = append(out, "gguf>=0.13.0")
	return os.WriteFile(dest, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}
