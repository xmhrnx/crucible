#!/usr/bin/env bash
# Check public downloads without fetching multi-gigabyte model files.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

jq -sr '[.[] | .components | (.diffusion_model, .vae, .text_encoders[]) | .download |
  [.url, .size, .sha256]] | unique[] | @tsv' site/presets/video/*.json site/presets/video/*/*.json > "$tmp/files"
test -s "$tmp/files"
while read -r url size sha; do
  name=${url##*/}
  echo "Checking $name"
  [[ $url == https://huggingface.co/Comfy-Org/*/resolve/main/split_files/*.safetensors ]]
  # The Hub supplies Git LFS size and SHA-256 on the redirect. Check the
  # signed destination too, using only the safetensors length prefix.
  curl --proto '=https' -fsSL --retry 3 --max-time 45 --range 0-7 --max-filesize 8 \
    --dump-header "$tmp/headers" --output "$tmp/prefix" "$url"
  test "$(wc -c < "$tmp/prefix")" -eq 8
  actual_size=$(awk 'tolower($1)=="x-linked-size:" {print $2}' "$tmp/headers" | tr -d '\r' | tail -1)
  actual_sha=$(awk 'tolower($1)=="x-linked-etag:" {print $2}' "$tmp/headers" | tr -d '"\r' | tail -1)
  [[ $actual_size =~ ^[1-9][0-9]+$ && $actual_sha =~ ^[a-f0-9]{64}$ ]]
  if [[ $size != "$actual_size" || $sha != "$actual_sha" ]]; then
    echo "::error::Size or SHA-256 changed for $name"
    exit 1
  fi
done < "$tmp/files"
echo "Verified $(wc -l < "$tmp/files") video downloads"
