package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"crucible/internal/enginedir"
	"crucible/internal/worker"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func feeds(t *testing.T, data map[string]string) {
	t.Helper()
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		v, ok := data[r.URL.String()]
		if !ok {
			return nil, fmt.Errorf("no response for %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(v))}, nil
	})}
}

func TestSDReleaseCompatibility(t *testing.T) {
	header, err := os.ReadFile("../engine/sdcpp/include/stable-diffusion.h")
	if err != nil {
		t.Fatal(err)
	}
	url := "https://raw.githubusercontent.com/leejet/stable-diffusion.cpp/" + sdFallback + "/include/stable-diffusion.h"
	data := map[string]string{url: strings.ReplaceAll(string(header), "\r\n", "\n")}
	feeds(t, data)
	r := sdRelease{Tag: sdFallback}
	for _, platform := range []string{"linux/cpu", "windows/cpu", "darwin/metal", "windows/cuda"} {
		for _, a := range sdcppAssets[platform] {
			r.Assets = append(r.Assets, struct{ Name, Digest string }{strings.Replace(a.name, SDCppCommit, "5544c54", 1), "sha256:" + a.sum})
		}
	}
	u := Update{backend: "cpu"}
	if len(r.matchAssets("windows/cuda")) != 2 {
		t.Fatal("CUDA must include the runtime")
	}
	if len(r.matchAssets("windows/vulkan")) != 0 {
		t.Fatal("wrong accelerator selected")
	}
	if runtime.GOOS == "darwin" {
		u.backend = "metal"
	}
	ok, err := u.considerSD(t.Context(), r)
	if err != nil || !ok || u.Version != "5544c54" {
		t.Fatalf("matching header rejected, check the pinned header digest: %v", err)
	}
	data[url] += "changed callback"
	u.Version = ""
	if ok, err := u.considerSD(t.Context(), r); ok || err != nil || u.Version != "" {
		t.Fatal("changed header accepted")
	}
	r.Assets[len(r.Assets)-1].Digest = "sha256:bad"
	if len(r.matchAssets("windows/cuda")) != 0 {
		t.Fatal("unverified runtime offered")
	}
	r.Assets = r.Assets[:len(r.Assets)-1]
	if len(r.matchAssets("windows/cuda")) != 0 {
		t.Fatal("incomplete download offered")
	}
	r.Prerelease = true
	if len(r.matchAssets("linux/cpu")) != 0 {
		t.Fatal("prerelease offered")
	}
	for _, tag := range []string{"master-10-../../../bad", "v1", "master-10-1234567-rc"} {
		if buildNumber(tag) != 0 {
			t.Errorf("accepted %q", tag)
		}
	}
}

func writeVersion(t *testing.T, dir, v string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(venvPython(dir)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(venvPython(dir), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "version"), []byte(v), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateStaging(t *testing.T) {
	t.Setenv("CRUCIBLE_ENGINES_DIR", t.TempDir())
	t.Setenv("CRUCIBLE_TORCH_DIR", "")
	old := enginedir.Torch()
	writeVersion(t, old, TorchVersion)
	torch := `{"info":{"name":"torch","version":"2.16.0"},"urls":[{"filename":"torch-2.16.0-cp312-cp312-manylinux_2_28_x86_64.whl"},{"filename":"torch-2.16.0-cp312-cp312-win_amd64.whl"},{"filename":"torch-2.16.0-cp312-cp312-macosx_14_0_arm64.whl"},{"filename":"torch-2.16.0-cp312-cp312-manylinux_2_28_aarch64.whl"}]}`
	url := "https://pypi.org/pypi/torch/json"
	data := map[string]string{url: torch}
	feeds(t, data)
	u, err := CheckUpdate(t.Context(), "torch")
	if err != nil || u.Version != "PyTorch 2.16.0" {
		t.Fatalf("candidate %v %v", u, err)
	}
	prepare := func(dir string) error {
		if enginedir.Torch() != old {
			t.Fatal("changed current before completing worker check")
		}
		writeVersion(t, dir, "ComfyUI test · PyTorch 2.16.0")
		return nil
	}
	bad := errors.New("incompatible worker")
	if err := stage(t.Context(), "torch", func(dir string) error { prepare(dir); return bad }); !errors.Is(err, bad) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if err := stage(ctx, "torch", func(dir string) error { cancel(); return prepare(dir) }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(old, "build-*")); len(dirs) > 0 || enginedir.Torch() != old {
		t.Fatal("failed update modified installation")
	}
	if err := stage(t.Context(), "torch", prepare); err != nil {
		t.Fatal(err)
	}
	if PreviousVersion("torch") != TorchVersion || enginedir.Torch() == old {
		t.Fatal("legacy installation not retained")
	}
	if err := u.Apply(t.Context(), nil); err == nil {
		t.Fatal("accepted stale candidate")
	}
	for _, v := range []string{"2.16.0", "2.15.0", "3.0.0", "2.17.0rc1", "2.17.0 --extra-index-url"} {
		data[url] = strings.ReplaceAll(torch, "2.16.0", v)
		if c, _ := CheckUpdate(t.Context(), "torch"); c.Version != "" {
			t.Fatalf("offered %s", v)
		}
	}
	t.Setenv("CRUCIBLE_TORCH_DIR", "custom")
	if c, err := CheckUpdate(t.Context(), "torch"); err != nil || !c.External || c.Version != "" {
		t.Fatal("overrode custom installation")
	}
}

func TestMLXVersionPair(t *testing.T) {
	var mflux, mlx project
	mflux.Info.Version = "0.25.0"
	mflux.Info.Requires = []string{`mlx<0.33.0,>=0.32.0; sys_platform == "darwin"`}
	mflux.URLs = []wheel{{Filename: "mflux-0.25.0-py3-none-any.whl"}}
	mlx.Info.Version = "0.33.0"
	w := wheel{Filename: "mlx-test-cp312-cp312-macosx_14_0_arm64.whl"}
	mlx.Releases = map[string][]wheel{"0.33.0": {w}, "0.32.10": {w}, "0.32.9": {w}, "0.32.11": {{Filename: w.Filename, Yanked: true}}, "0.32.12": {{Filename: "linux.whl"}}}
	for _, installed := range []string{"0.24.0", "0.25.0"} {
		u := Update{}
		if err := u.selectMLX(installed, "0.32.4", mflux, mlx); err != nil || u.mlx != "0.32.10" {
			t.Fatalf("wrong MLX pairing: %v %v", u, err)
		}
	}
	mflux.Info.Requires = nil
	if err := new(Update).selectMLX("0.24.0", "0.32.3", mflux, mlx); err == nil {
		t.Fatal("unknown dependency range accepted")
	}
}

func TestWorkerHandshake(t *testing.T) {
	ev := worker.Event{Type: worker.EvReady, ID: "test", Backend: "sdcpp", SDCppCommit: "abc", Protocol: worker.ProtocolVersion}
	for _, change := range []string{"", "protocol", "engine", "version", "error"} {
		other := ev
		switch change {
		case "protocol":
			other.Protocol++
		case "engine":
			other.Backend = "mlx"
		case "version":
			other.SDCppCommit = "def"
		case "error":
			other.Type = worker.EvError
		}
		b, _ := json.Marshal(other)
		if (verifyReady(b, "sdcpp", "abc") == nil) != (change == "") {
			t.Errorf("incorrect check for %q", change)
		}
	}
}
