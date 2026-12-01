# crucible_torch

The PyTorch backend's worker process. It runs models with ComfyUI's engine
(the `comfy` package and the node classes in `comfy_extras`, called as
library functions) and ComfyUI-GGUF's loaders, headless: no server, no node
graph, no UI. Crucible's app starts it for manifests with `"backend": "torch"`
and talks to it over the same newline-delimited JSON protocol as the
stable-diffusion.cpp worker (`internal/worker/protocol.go`).

`scripts/get-torch.sh` / `scripts/get-torch.ps1` set up its environment:
Python and PyTorch (CUDA on NVIDIA, MPS on Apple Silicon) in a private
virtualenv, plus pinned copies of ComfyUI and ComfyUI-GGUF in
`third_party/torch`. Both are GPL-3.0; they are downloaded, not vendored.

    python -m crucible_torch --comfy <ComfyUI dir> --gguf-parent <dir holding comfyui_gguf>
