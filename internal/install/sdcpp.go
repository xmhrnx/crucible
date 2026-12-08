package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"crucible/internal/enginedir"
)

// SDCppTag is the stable-diffusion.cpp release the app is built against;
// it must match the commit of third_party/stable-diffusion.cpp.
// Update internal/engine/sdcpp/include/stable-diffusion.h from the same commit with it.
const SDCppTag = "master-1163-0915ceb"

// SDCppCommit is the tag's commit.
var SDCppCommit = SDCppTag[strings.LastIndex(SDCppTag, "-")+1:]

type asset struct{ name, sum string }

// sdcppAssets are the release's files per system and GPU backend.
var sdcppAssets = map[string][]asset{
	"darwin/metal": {{"sd-master-0915ceb-bin-Darwin-macOS-26.7.2-arm64.zip", "f1f2304ef04385440bf2f781b32c21a44f53876e2be25f2df7662e20593ff39a"}},
	"linux/vulkan": {{"sd-master-0915ceb-bin-Linux-Ubuntu-26.04-x86_64-vulkan.zip", "ee22b9fc233a2088eeb1d581fc5171a88a8478377057c0c563238765db965dc5"}},
	"linux/cpu":    {{"sd-master-0915ceb-bin-Linux-Ubuntu-26.04-x86_64.zip", "03a5a63ac8c13f591bdb11de1fbaa8ab1e2f78434c395accb423bbd1362629e0"}},
	"windows/cuda": {
		{"sd-master-0915ceb-bin-win-cuda12-x64.zip", "b70a9b54fa80ac257a4b1f793c5f421a2af057c1f35fb59b183a4b27d9f2f232"},
		{"cudart-sd-bin-win-cu12-x64.zip", "fe20366827d357c00797eebb58244dddab7fd9a348d70090c3871004c320f38d"},
	},
	"windows/vulkan": {{"sd-master-0915ceb-bin-win-vulkan-x64.zip", "d80bee487de133f62f8fff672030791cca8b8c8a8cc9e2dfc18c956a5e0f0512"}},
	"windows/cpu":    {{"sd-master-0915ceb-bin-win-cpu-x64.zip", "d614a3e70b6f4bce6a8d0232deb1b4dee63b2e77601dfb2c8882eecfa3bdc3e7"}},
}

// SDCppBackend picks the release for this computer: Metal on Apple
// Silicon; CUDA with an NVIDIA GPU on Windows, Vulkan with an AMD or
// Intel Arc GPU; Vulkan on Linux when a Vulkan loader is installed; the
// CPU build otherwise.
func SDCppBackend() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		if runtime.GOARCH != "arm64" {
			return "", errors.New("stable-diffusion.cpp's macOS release is for Apple Silicon; build it with scripts/build-sdcpp.sh")
		}
		return "metal", nil
	case "windows":
		if nvidiaDriver() > 0 {
			return "cuda", nil
		}
		if amdOrArc.MatchString(windowsGPUs()) {
			return "vulkan", nil
		}
		return "cpu", nil
	case "linux":
		if runtime.GOARCH != "amd64" {
			return "", fmt.Errorf("stable-diffusion.cpp has no Linux release for %s; build it with scripts/build-sdcpp.sh", runtime.GOARCH)
		}
		if v := glibcVersion(); v != "" && versionLess(v, "2.43") {
			return "", fmt.Errorf("this system has glibc %s; stable-diffusion.cpp's Linux release needs 2.43 (Ubuntu 26.04); build it with scripts/build-sdcpp.sh", v)
		}
		if linuxVulkan() {
			return "vulkan", nil
		}
		return "cpu", nil
	}
	return "", fmt.Errorf("no stable-diffusion.cpp release for %s", runtime.GOOS)
}

// SDCppInstalled describes the installed release: its folder, backend
// and commit, or "" for each when none is installed.
func SDCppInstalled() (dir, backend, commit string) {
	dir = enginedir.SDCpp()
	if dir == "" {
		return "", "", ""
	}
	return dir, enginedir.ReadInfo(dir, "backend"), enginedir.ReadInfo(dir, "commit")
}

// InstallSDCpp downloads and installs the release for backend ("" picks
// one). It goes into a folder of its own; the one in use is switched at
// the end, so a running worker keeps the old one until it restarts.
func InstallSDCpp(ctx context.Context, backend string, p *Progress) error {
	if backend == "" {
		p.step("Checking the graphics hardware")
		b, err := SDCppBackend()
		if err != nil {
			return err
		}
		backend = b
	}
	assets, ok := sdcppAssets[runtime.GOOS+"/"+backend]
	if !ok {
		return fmt.Errorf("no prebuilt %s release of stable-diffusion.cpp for %s", backend, runtime.GOOS)
	}
	base := filepath.Join(enginedir.Root(), "sdcpp")
	name := SDCppTag + "-" + backend
	dir := filepath.Join(base, name)
	tmp := dir + ".part"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	url := "https://github.com/leejet/stable-diffusion.cpp/releases/download/" + SDCppTag + "/"
	for _, a := range assets {
		zip, err := download(ctx, url+a.name, a.name, a.sum, p)
		if err != nil {
			return err
		}
		p.step("Unpacking " + a.name)
		if err := unzip(zip, tmp, 0, true, isLibrary); err != nil {
			return fmt.Errorf("unpacking %s: %w", a.name, err)
		}
	}
	if runtime.GOOS == "darwin" {
		// The release isn't signed, and Apple Silicon won't load unsigned code.
		p.step("Signing the libraries for this Mac")
		libs, _ := filepath.Glob(filepath.Join(tmp, "*.dylib"))
		for _, l := range libs {
			if err := run(ctx, p, nil, "codesign", "--force", "--sign", "-", l); err != nil {
				return err
			}
		}
	}
	if runtime.GOOS == "windows" {
		if err := ensureVCRuntime(ctx, p); err != nil {
			return err
		}
	}
	for file, v := range map[string]string{"backend": backend, "commit": SDCppCommit} {
		if err := os.WriteFile(filepath.Join(tmp, file), []byte(v+"\n"), 0o644); err != nil {
			return err
		}
	}
	// A folder of the same name may be in use by the worker (Windows locks
	// loaded DLLs); install beside it then.
	if err := os.RemoveAll(dir); err != nil {
		dir = fmt.Sprintf("%s-%d", dir, os.Getpid())
		name = filepath.Base(dir)
	}
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(base, "current"), []byte(name+"\n"), 0o644); err != nil {
		return err
	}
	removeOld(base, name)
	p.step(fmt.Sprintf("Installed stable-diffusion.cpp %s (%s)", SDCppCommit, backend))
	return nil
}

// removeOld deletes other releases; ones still loaded stay until the next
// install.
func removeOld(base, keep string) {
	ents, _ := os.ReadDir(base)
	for _, e := range ents {
		if e.IsDir() && e.Name() != keep {
			os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

func isLibrary(name string) bool {
	n := strings.ToLower(name)
	return strings.HasSuffix(n, ".dll") || strings.HasSuffix(n, ".dylib") || strings.HasSuffix(n, ".so") || strings.Contains(n, ".so.")
}
