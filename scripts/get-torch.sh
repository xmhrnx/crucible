#!/usr/bin/env bash
# Sets up the PyTorch backend: Python and PyTorch in a private virtualenv,
# plus ComfyUI's engine and ComfyUI-GGUF at pinned commits, all under
# third_party/torch. Crucible runs them headless (no ComfyUI server or UI)
# for manifests with "backend": "torch".
#
#   scripts/get-torch.sh
#
# macOS uses PyTorch's Metal (MPS) build; Linux uses CUDA 13.0 when an
# NVIDIA driver is present, the CPU build otherwise. Needs git and curl.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="$root/third_party/torch"
tools="$root/third_party/tools"

# Pinned versions. ComfyUI and ComfyUI-GGUF are fetched by commit, which
# fixes their content.
uv_version=0.11.32
torch_version=2.14.1
comfy_repo=https://github.com/Comfy-Org/ComfyUI.git
comfy_commit=d9e719ead762b978bab04d22b25b089e5ba03dbb
gguf_repo=https://github.com/city96/ComfyUI-GGUF.git
gguf_commit=6ea2651e7df66d7585f6ffee804b20e92fb38b8a

sha() { if command -v shasum >/dev/null; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) uv_asset=uv-aarch64-apple-darwin; uv_sum=ed336d0ba49db8ef89b2b41fffa372ce63bd032f22a56f001c265891aec32829 ;;
  Linux-x86_64) uv_asset=uv-x86_64-unknown-linux-gnu; uv_sum=aab924fd522efd06f1c5f3b93a243864fc453132c94b2dc49f1371b528a4b967 ;;
  Linux-aarch64 | Linux-arm64) uv_asset=uv-aarch64-unknown-linux-gnu; uv_sum=4d4fa08d95b06642e5800df6a22bd71455f23f988269e18da2847971d8c0bf31 ;;
  *) echo "the PyTorch backend supports Apple Silicon Macs and Linux here; on Windows use scripts\\get-torch.ps1" >&2; exit 1 ;;
esac

# uv installs Python and the packages.
uv="$tools/uv-$uv_version/uv"
if [ ! -x "$uv" ]; then
  echo "downloading uv $uv_version"
  mkdir -p "$tools/uv-$uv_version"
  tgz="$tools/$uv_asset.tar.gz"
  curl -fL --retry 3 -o "$tgz" "https://github.com/astral-sh/uv/releases/download/$uv_version/$uv_asset.tar.gz"
  got="$(sha "$tgz")"
  if [ "$got" != "$uv_sum" ]; then rm -f "$tgz"; echo "uv download checksum mismatch ($got)" >&2; exit 1; fi
  tar -xzf "$tgz" -C "$tools/uv-$uv_version" --strip-components 1
  rm -f "$tgz"
fi
export UV_CACHE_DIR="$tools/uv-cache" UV_PYTHON_INSTALL_DIR="$tools/python"

fetch() { # repo commit dest
  if [ "$(git -C "$3" rev-parse HEAD 2>/dev/null || true)" = "$2" ]; then return; fi
  rm -rf "$3"
  mkdir -p "$3"
  git -C "$3" init -q
  git -C "$3" fetch -q --depth 1 "$1" "$2"
  git -C "$3" checkout -q FETCH_HEAD
}
mkdir -p "$dir/src"
echo "fetching ComfyUI ${comfy_commit:0:10} and ComfyUI-GGUF ${gguf_commit:0:10}"
fetch "$comfy_repo" "$comfy_commit" "$dir/src/ComfyUI"
fetch "$gguf_repo" "$gguf_commit" "$dir/src/comfyui_gguf"

[ -x "$dir/venv/bin/python" ] || "$uv" venv -q --python 3.12 "$dir/venv"
export VIRTUAL_ENV="$dir/venv"

if [ "$(uname -s)" = "Darwin" ]; then
  index=() # PyPI's macOS wheels include MPS
elif command -v nvidia-smi >/dev/null && nvidia-smi >/dev/null 2>&1; then
  driver="$(nvidia-smi --query-gpu=driver_version --format=csv,noheader | head -1)"
  if [ "${driver%%.*}" -lt 580 ]; then
    echo "NVIDIA driver $driver is too old for PyTorch's CUDA 13.0 build (needs 580 or newer); update it and run this again" >&2
    exit 1
  fi
  index=(--index-url https://download.pytorch.org/whl/cu130)
else
  index=(--index-url https://download.pytorch.org/whl/cpu)
fi
echo "installing PyTorch $torch_version"
# ${index[@]+...}: macOS's bash 3.2 rejects an empty array under set -u.
"$uv" pip install -q "torch==$torch_version" torchvision ${index[@]+"${index[@]}"}

# ComfyUI's own requirements, without its web frontend packages.
grep -v -E '^(comfyui-frontend-package|comfyui-workflow-templates|comfyui-embedded-docs|PyOpenGL|comfy-angle)' \
  "$dir/src/ComfyUI/requirements.txt" > "$dir/requirements.txt"
echo "gguf>=0.13.0" >> "$dir/requirements.txt"
echo "installing ComfyUI's engine dependencies"
"$uv" pip install -q -r "$dir/requirements.txt"

device="$("$dir/venv/bin/python" -c 'import torch; print("cuda" if torch.cuda.is_available() else "mps" if torch.backends.mps.is_available() else "cpu")')"
echo "ComfyUI ${comfy_commit:0:10} · PyTorch $torch_version" > "$dir/version"
"$root/scripts/torch-gen.sh" "$dir" "$root/pyworker" "$(cat "$dir/version")"
echo "installed the PyTorch backend in $dir (device: $device)"
