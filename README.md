# Crucible

Run AI models locally, without Python. Images first: a small, fast alternative to ComfyUI without
the node graph. Each model is described by a JSON **manifest** ([reference](docs/manifest.md)); the
app builds its run form from it.

UI: Go + [Giode](https://github.com/xmhrnx/giode). Inference: stable-diffusion.cpp through cgo, in
a separate worker process so a crash in ggml never takes the window down.

## Build

stable-diffusion.cpp isn't compiled: a script downloads the project's prebuilt release for the
pinned commit (checksums pinned) into `third_party/build/lib`, and the app loads it at startup.

Needs Go and a C compiler for cgo (Xcode Command Line Tools on macOS: `xcode-select --install`).

```bash
git submodule update --init third_party/stable-diffusion.cpp
```

```bash
scripts/get-sdcpp.sh              # macOS (Apple Silicon, Metal); Linux: vulkan or cpu
```

```bash
giode run                         # or: go run ./cmd/app
```

As an app instead of running from the terminal:

```bash
giode build -arch arm64 macos     # → dist/macos/Crucible.app
```

On Windows, in PowerShell. NVIDIA GPUs get the CUDA build (CUDA runtime included), AMD and Intel Arc
GPUs the Vulkan build; pass `cuda`, `vulkan` or `cpu` to choose. It also installs the Visual C++
runtime if it's missing, and a portable MinGW GCC for cgo if `gcc` isn't on PATH.

```powershell
git submodule update --init third_party/stable-diffusion.cpp
```

```powershell
powershell -ExecutionPolicy Bypass -File scripts\get-sdcpp.ps1
```

```powershell
. .\third_party\build\env.ps1
```

```powershell
giode run
```

The status bar shows the device in use, e.g. `sdcpp · CUDA0 (NVIDIA GeForce RTX 5070)`.
To build stable-diffusion.cpp from source instead (another backend, or a Linux older than
Ubuntu 26.04), use `scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan]`. The app looks for the library in
`CRUCIBLE_SDCPP_DIR`, then in an `sdcpp` folder next to the executable, then where the script put it.

## PyTorch backend

Manifests with `"backend": "torch"` run on ComfyUI's engine (the `comfy` package and its model
code, plus ComfyUI-GGUF) through PyTorch: CUDA on NVIDIA, MPS on Apple Silicon. It's headless, with
no ComfyUI server, node graph or UI, and Crucible's app and manifests stay the same. It loads the
same files ComfyUI does and matches its speed. The worker is `pyworker/crucible_torch`.
ComfyUI and ComfyUI-GGUF are GPL-3.0; the script downloads them at pinned commits rather than
shipping them.

```bash
scripts/get-torch.sh
```

```powershell
powershell -ExecutionPolicy Bypass -File scripts\get-torch.ps1
```

Then rebuild the app. On NVIDIA it needs driver 580 or newer (PyTorch's CUDA 13.0 build).
`examples/minimax-h3-image-torch.json` is MiniMax H3 Image on this backend. Jobs on different
backends can share a queue; the app switches workers between them.

## Use

The app reads manifests from `manifests/` next to the executable and from the folders in Settings.
Copy an example from `examples/`, point its paths at your model files, or use **New manifest**.
For MiniMax H3 Image there are tuned versions: `minimax-h3-image-mac.json` (Apple Silicon, 48 GB or
more) and `minimax-h3-image-12gb.json` (NVIDIA/AMD GPUs with 12–16 GB of VRAM). On a 12–16 GB card,
leave "Never split the model into segments" off: the diffusion model is larger than the card and has
to be streamed.

```bash
go run ./cmd/app validate examples/*.json
```

```bash
go run ./cmd/app run --manifest examples/sdxl.json --job job.json
```

```bash
go run ./cmd/app bench --manifest examples/sdxl.json --job job.json --runs 3
```

`job.json` holds input values by input id, e.g. `{"values": {"prompt": "a red fox"}}`.

GGUF files made for ComfyUI-GGUF can store tensors in a layout only ComfyUI reads (a
`comfy.gguf.orig_shape.*` key). Validation flags them, and the editor's **Convert** button (or
`app fix-gguf file.gguf`) writes a copy stable-diffusion.cpp loads, next to the original.

## Layout

```
cmd/app/                    UI, --worker and CLI subcommands
internal/appinfo/           name and identifiers
internal/manifest/          types, schema + rule validation, paths, headers, templates
internal/engine/            Backend interface, Params, capability table; sdcpp/ (cgo, the only cgo package)
internal/worker/            NDJSON protocol, worker server, process client
internal/jobs/              planning, queue runner, outputs, history, PNG records
internal/library/           manifest files: scan, duplicate, rename, trash, export, folder scan
internal/settings/          preferences
internal/pngmeta/           job JSON in a PNG tEXt chunk
internal/ui/                window: app.go (root), launch.go, store/, theme/, components/,
                            shell/, maskpaint/, screens/{run,queue,history,editor,settings,logs,wizard}
schema/manifest.schema.json
docs/manifest.md, docs/capabilities.md
```

One UI component per file. Fonts: Inter and JetBrains Mono (SIL OFL, licenses in
`internal/ui/theme/fonts`).
