#!/usr/bin/env bash
# Builds the pinned stable-diffusion.cpp as one static library for cgo:
# third_party/build/lib/libsdcpp.a. No Python is involved.
#
#   scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan]
#
# Default: metal on macOS, cpu elsewhere.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
src="$root/third_party/stable-diffusion.cpp"
backend="${1:-}"
if [ -z "$backend" ]; then
  if [ "$(uname -s)" = "Darwin" ]; then backend=metal; else backend=cpu; fi
fi
flags=(-DSD_BUILD_EXAMPLES=OFF -DSD_WEBP=OFF -DSD_WEBM=OFF -DSD_BUILD_SHARED_LIBS=OFF -DCMAKE_BUILD_TYPE=Release
       -DGGML_NATIVE=ON -DCMAKE_POSITION_INDEPENDENT_CODE=ON)
case "$backend" in
  cpu) ;;
  metal) flags+=(-DSD_METAL=ON -DGGML_METAL_EMBED_LIBRARY=ON) ;;
  cuda) flags+=(-DSD_CUDA=ON) ;;
  vulkan) flags+=(-DSD_VULKAN=ON) ;;
  *) echo "unknown backend $backend (cpu, metal, cuda, vulkan)" >&2; exit 2 ;;
esac
if [ ! -f "$src/CMakeLists.txt" ] || [ ! -f "$src/ggml/CMakeLists.txt" ]; then
  git -C "$root" submodule update --init --recursive third_party/stable-diffusion.cpp
fi
build="$root/third_party/build/$backend"
cmake -S "$src" -B "$build" -G "${CMAKE_GENERATOR:-Ninja}" "${flags[@]}"
cmake --build "$build" --config Release -j "$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)"

# Merge every static library the build produced into one archive, so the
# Go side links a single -lsdcpp whatever backend was chosen.
out="$root/third_party/build/lib"
mkdir -p "$out"
rm -f "$out/libsdcpp.a"
mapfile -t libs < <(find "$build" -name '*.a' -not -name 'libsdcpp.a' | sort)
if [ "$(uname -s)" = "Darwin" ]; then
  libtool -static -o "$out/libsdcpp.a" "${libs[@]}"
else
  { echo "CREATE $out/libsdcpp.a"; for l in "${libs[@]}"; do echo "ADDLIB $l"; done; echo SAVE; echo END; } | ar -M
fi
echo "$backend" > "$out/backend"
git -C "$src" rev-parse --short=12 HEAD > "$out/commit"
echo "built $out/libsdcpp.a ($backend, sd.cpp $(cat "$out/commit")) from ${#libs[@]} libraries"
