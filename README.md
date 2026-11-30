# Crucible

Run AI models locally, without Python. Images first: a small, fast alternative to ComfyUI without
the node graph. Each model is described by a JSON **manifest** ([reference](docs/manifest.md)); the
app builds its run form from it.

UI: Go + [Giode](https://github.com/xmhrnx/giode). Inference: stable-diffusion.cpp through cgo, in
a separate worker process so a crash in ggml never takes the window down.

## Build

Needs Go and a C/C++ toolchain (Xcode Command Line Tools on macOS: `xcode-select --install`). The script uses your CMake, or downloads a portable one into `third_party/tools`; Ninja is used when present. No Python, no Homebrew.

```bash
git submodule update --init --recursive
```

```bash
scripts/build-sdcpp.sh            # metal on macOS, cpu elsewhere; or: cpu | metal | cuda | vulkan
```

```bash
giode run                         # or: go run ./cmd/app
```

To get an app instead of running from the terminal (`giode build` makes a universal app by
default; the library above is built for your Mac's CPU only, hence `-arch arm64` on Apple Silicon):

```bash
giode build -arch arm64 macos     # → dist/macos/Crucible.app
```

On Windows, in PowerShell. It downloads portable CMake and MinGW GCC when missing, and builds the GPU (Vulkan) backend when it finds an NVIDIA, AMD or Intel Arc GPU, installing a pinned Vulkan SDK into `third_party\tools` if needed. Pass `cpu` to skip the GPU.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-sdcpp.ps1
```

```powershell
. .\third_party\build\env.ps1
```

```powershell
giode run
```

The build script records the backend's link flags in `internal/engine/sdcpp/zz_backend_gen.go`, so no
build tags are needed. stable-diffusion.cpp is pinned as a submodule in `third_party/stable-diffusion.cpp`.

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
