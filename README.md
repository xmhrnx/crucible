# Crucible

Run AI models locally, without Python. Images first: a small, fast alternative to ComfyUI without
the node graph. Each model is described by a JSON **manifest** ([reference](docs/manifest.md)); the
app builds its run form from it.

UI: Go + [Giode](https://github.com/xmhrnx/giode). Inference: stable-diffusion.cpp through cgo, in
a separate worker process so a crash in ggml never takes the window down.

## Engines

The app downloads and installs the engines it runs; nothing is compiled and no script is needed.

- **stable-diffusion.cpp**: installed on first launch, the project's prebuilt release for the
  pinned commit (checksums pinned). Metal on Apple Silicon; on Windows the CUDA build for NVIDIA GPUs
  (CUDA runtime included), Vulkan for AMD and Intel Arc, the CPU build otherwise, plus Microsoft's
  Visual C++ runtime if it's missing; on Linux (Ubuntu 26.04 or newer) Vulkan or CPU.
- **PyTorch**: installed the first time a manifest with `"backend": "torch"` runs, or from
  Settings → Engines. A private Python and PyTorch (CUDA 13.0 on NVIDIA with driver 580 or newer, MPS
  on Apple Silicon, CPU otherwise) made with uv, plus ComfyUI's engine (the `comfy` package and its
  model code) and ComfyUI-GGUF at pinned commits. It runs headless: no ComfyUI server, node graph or
  UI. ComfyUI and ComfyUI-GGUF are GPL-3.0; the app downloads them rather than shipping them. The
  worker is `pyworker/crucible_torch`, embedded in the app.

Settings → Engines shows what's installed, its progress while installing, and reinstalls or updates
either engine. Engines go in `%LocalAppData%\Crucible\engines` on Windows,
`~/Library/Application Support/Crucible/engines` on macOS and `~/.local/share/crucible/engines` on
Linux (`CRUCIBLE_ENGINES_DIR` overrides it). Jobs on different backends can share a queue; the app
switches workers between them. `examples/minimax-h3-image-torch.json` is MiniMax H3 Image on the
PyTorch backend.

The status bar shows the device in use, e.g. `sdcpp · CUDA0 (NVIDIA GeForce RTX 5070)`.

## Build

Needs Go and a C compiler for cgo (Xcode Command Line Tools on macOS: `xcode-select --install`;
on Windows a MinGW GCC, which `scripts\get-sdcpp.ps1` sets up when `gcc` isn't on PATH).

```bash
git submodule update --init third_party/stable-diffusion.cpp
```

```bash
giode run                         # or: go run ./cmd/app
```

As an app instead of running from the terminal:

```bash
giode build -arch arm64 macos     # → dist/macos/Crucible.app
```

For development, `scripts/get-sdcpp.sh` / `scripts\get-sdcpp.ps1` and `scripts/get-torch.sh` /
`scripts\get-torch.ps1` still set the engines up inside the repository, and
`scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan]` builds stable-diffusion.cpp from source (another
backend, or a Linux older than Ubuntu 26.04). The app looks for the library in
`CRUCIBLE_SDCPP_DIR`, an `sdcpp` folder next to the executable, the installed engine, then where the
scripts put it.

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
