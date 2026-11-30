# Crucible

Run AI models locally, without Python. Images first: a small, fast alternative to ComfyUI without
the node graph. Each model is described by a JSON **manifest** ([reference](docs/manifest.md)); the
app builds its run form from it.

UI: Go + [Giode](https://github.com/xmhrnx/giode). Inference: stable-diffusion.cpp through cgo, in
a separate worker process so a crash in ggml never takes the window down.

## Status

| Part | State |
| --- | --- |
| UI: Create (form from manifest, presets, LoRA stack, seed, size, image inputs with drop/paste/folder/multi-ref), mask painter, before/after compare, live preview, progress + ETA | done |
| Queue (reorder, hold, remove, cancel), History (grid, details, re-run, send params, use as input), drop an output PNG to restore it | done |
| Manifest editor (form ↔ JSON, inline validation, reorderable inputs, presets), new-manifest wizard with folder scan, duplicate/rename/trash/export | done |
| Settings, Logs, status bar (worker, model, memory), crash banner with one-click restart | done |
| Manifest schema, validation (schema + rules + file/header checks), path resolution, examples | done |
| Worker process + NDJSON protocol, job queue, PNG metadata, `run` / `validate` / `bench` | done |
| `internal/engine/sdcpp` (cgo bindings, pinned submodule), Metal/CUDA/Vulkan builds | **not started** — a `demo` backend draws procedural images so everything above can be used and tested |
| Convert to single GGUF | not started (needs sd.cpp) |
| MiniMax H3 Image (`minimax-h3-image`) | manifest, form, wizard, example and validation done; upstream sd.cpp supports it, so it runs once the sdcpp backend exists |

## Run

```bash
giode run
```

Without the CLI: `go run ./cmd/app`. The app looks for manifests in `manifests/` next to the
executable; add folders in Settings. Copy `examples/*.json` there and point their paths at your
model files.

```bash
go run ./cmd/app validate examples/*.json
```

```bash
go run ./cmd/app run --manifest examples/flux-dev.json --job job.json --backend demo
```

```bash
go run ./cmd/app bench --manifest examples/flux-dev.json --job job.json --runs 3 --backend demo
```

`job.json` holds input values by input id, e.g. `{"values": {"prompt": "a red fox", "steps": 8}}`.

## Layout

```
cmd/app/                    UI, --worker and CLI subcommands
internal/appinfo/           name and identifiers
internal/manifest/          types, schema + rule validation, paths, headers, templates
internal/engine/            Backend interface, Params, capability table; demo/ backend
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
