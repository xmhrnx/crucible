#!/usr/bin/env bash
# Check public downloads without fetching multi-gigabyte model files.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# A manual catalog check also reports metadata for candidate files before
# their sizes and checksums have been pinned. Never deploy in that mode.
if [[ ${1:-} == --catalog ]]; then
  jq -r '.[] | [.url, .size, .sha256] | @tsv' cmd/presetgen/video.json > "$tmp/files"
else
  jq -sr '[.[] | .components | (.model, .diffusion_model, .vae, .audio_vae, .preview_decoder, .text_encoders[]?) | .download | select(.url) |
  [.url, .size, .sha256]] | unique[] | @tsv' site/presets/mobile/*.json site/presets/video/*.json site/presets/video/*/*.json > "$tmp/files"
fi
test -s "$tmp/files"
while read -r url size sha; do
  name=${url##*/}
  echo "Checking $name"
  case "$url" in
    https://huggingface.co/leejet/MiniMax-H3-GGUF/resolve/main/*.gguf|\
    https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/vae/*.safetensors|\
    https://huggingface.co/Comfy-Org/*/resolve/main/split_files/*.safetensors|\
    https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors|\
    https://huggingface.co/madebyollin/sdxl-vae-fp16-fix/resolve/main/sdxl_vae.safetensors|\
    https://huggingface.co/madebyollin/taesd/resolve/*/diffusion_pytorch_model.safetensors|\
    https://huggingface.co/madebyollin/taesdxl/resolve/*/diffusion_pytorch_model.safetensors|\
    https://huggingface.co/concedo/sdxs-512-tinySDdistilled-GGUF/resolve/*.gguf|\
    https://huggingface.co/haven-ai-companion/dreamshaper8-lcm-gguf/resolve/*.gguf|\
    https://huggingface.co/second-state/stable-diffusion-v1-5-GGUF/resolve/*.gguf|\
    https://huggingface.co/off-grid-ai/dreamshaper-xl-v2-turbo-GGUF/resolve/*.gguf) ;;
    *) echo "::error::Unexpected source for $name"; exit 1 ;;
  esac
  # The Hub supplies Git LFS size and SHA-256 on the redirect. Check the
  # signed destination too, using only the file prefix.
  curl --proto '=https' -fsSL --retry 3 --max-time 45 --range 0-7 --max-filesize 8 \
    --dump-header "$tmp/headers" --output "$tmp/prefix" "$url"
  test "$(wc -c < "$tmp/prefix")" -eq 8
  actual_size=$(awk 'tolower($1)=="x-linked-size:" {print $2}' "$tmp/headers" | tr -d '\r' | tail -1)
  actual_sha=$(awk 'tolower($1)=="x-linked-etag:" {print $2}' "$tmp/headers" | tr -d '"\r' | tail -1)
  [[ $actual_size =~ ^[1-9][0-9]+$ && $actual_sha =~ ^[a-f0-9]{64}$ ]]
  echo "$name $actual_size $actual_sha"
  if [[ ${1:-} == --catalog && -z $size && -z $sha ]]; then
    echo "::notice title=New model file::$name $actual_size $actual_sha"
    continue
  fi
  if [[ $size != "$actual_size" || $sha != "$actual_sha" ]]; then
    echo "::error::Size or SHA-256 changed for $name"
    exit 1
  fi
done < "$tmp/files"
echo "Verified $(wc -l < "$tmp/files") mobile and video downloads"
