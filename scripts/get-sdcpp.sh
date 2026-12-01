#!/usr/bin/env bash
# Downloads stable-diffusion.cpp's prebuilt release for the pinned commit
# into third_party/build/lib, where the app loads it from. Nothing is
# compiled. Checksums are pinned below.
#
#   scripts/get-sdcpp.sh [metal|vulkan|cpu]
#
# Default: metal on Apple Silicon; on Linux, vulkan when a Vulkan loader is
# installed, cpu otherwise. The Linux releases are built on Ubuntu 26.04;
# on an older system use scripts/build-sdcpp.sh instead.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"

# Must match the commit of third_party/stable-diffusion.cpp.
tag=master-1163-0915ceb
base="https://github.com/leejet/stable-diffusion.cpp/releases/download/$tag"

backend="${1:-}"
os="$(uname -s)"
if [ -z "$backend" ]; then
  if [ "$os" = "Darwin" ]; then
    backend=metal
  elif ldconfig -p 2>/dev/null | grep -q 'libvulkan\.so\.1'; then
    backend=vulkan
  else
    backend=cpu
  fi
fi
case "$os-$backend" in
  Darwin-metal)
    [ "$(uname -m)" = arm64 ] || { echo "the macOS release is for Apple Silicon only; use scripts/build-sdcpp.sh" >&2; exit 1; }
    asset=sd-master-0915ceb-bin-Darwin-macOS-26.7.2-arm64.zip
    sum=f1f2304ef04385440bf2f781b32c21a44f53876e2be25f2df7662e20593ff39a ;;
  Linux-vulkan)
    asset=sd-master-0915ceb-bin-Linux-Ubuntu-26.04-x86_64-vulkan.zip
    sum=ee22b9fc233a2088eeb1d581fc5171a88a8478377057c0c563238765db965dc5 ;;
  Linux-cpu)
    asset=sd-master-0915ceb-bin-Linux-Ubuntu-26.04-x86_64.zip
    sum=03a5a63ac8c13f591bdb11de1fbaa8ab1e2f78434c395accb423bbd1362629e0 ;;
  *) echo "no prebuilt $backend release for $os; use scripts/build-sdcpp.sh $backend" >&2; exit 2 ;;
esac

if [ "$os" = "Linux" ]; then
  glibc="$(getconf GNU_LIBC_VERSION 2>/dev/null | awk '{print $2}')"
  if [ -n "$glibc" ] && [ "$(printf '%s\n2.43\n' "$glibc" | sort -V | head -1)" != "2.43" ]; then
    echo "this system has glibc $glibc; the Linux release needs 2.43 (Ubuntu 26.04)." >&2
    echo "build it from source instead: scripts/build-sdcpp.sh $backend" >&2
    exit 1
  fi
fi

cache="$root/third_party/tools/downloads"
mkdir -p "$cache"
zip="$cache/$asset"
sha() { if command -v shasum >/dev/null; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }
if [ ! -f "$zip" ] || [ "$(sha "$zip")" != "$sum" ]; then
  echo "downloading $asset"
  curl -fL --retry 3 -o "$zip.part" "$base/$asset"
  got="$(sha "$zip.part")"
  if [ "$got" != "$sum" ]; then
    rm -f "$zip.part"
    echo "checksum mismatch for $asset ($got)" >&2
    exit 1
  fi
  mv "$zip.part" "$zip"
fi

out="$root/third_party/build/lib"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
unzip -q "$zip" -d "$tmp"
rm -rf "$out"
mkdir -p "$out"
find "$tmp" \( -name '*.dylib' -o -name '*.so' -o -name '*.so.*' \) -exec cp -a {} "$out/" \;
if [ "$os" = "Darwin" ]; then
  # The release isn't signed, and Apple Silicon won't load unsigned code.
  for f in "$out"/*.dylib; do codesign --force --sign - "$f"; done
fi
"$root/scripts/sdcpp-gen.sh" "$backend" "$out"
echo "${tag##*-}" > "$out/commit"
echo "installed stable-diffusion.cpp $tag ($backend) in $out"
