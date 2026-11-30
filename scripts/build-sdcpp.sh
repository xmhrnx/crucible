#!/usr/bin/env bash
# Builds the pinned stable-diffusion.cpp as one static library for cgo:
# third_party/build/lib/libsdcpp.a. No Python is involved.
#
#   scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan]      (JOBS=N to set parallel jobs)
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
# Without a system CMake, fetch Kitware's portable build into
# third_party/tools (no installer, no admin rights), checked against pinned
# SHA-256 sums.
cmake_version=3.31.6
fetch_cmake() {
  local name sum
  case "$(uname -s)-$(uname -m)" in
    Darwin-*) name="cmake-$cmake_version-macos-universal"; sum=330b9514f5112e5ed4fb08b8b05803b776fd9b539a6ae12927d14dcc0ee2ba8d ;;
    Linux-x86_64) name="cmake-$cmake_version-linux-x86_64"; sum=5a1133ff103c71eb5120e2cc3de922733e7d8a26a98ae716397e8676adb367bf ;;
    Linux-aarch64 | Linux-arm64) name="cmake-$cmake_version-linux-aarch64"; sum=b4cc788d63112b2749b40627e719eb5d3b8ed8f00c36d77189f4019cfe64bc9e ;;
    *) echo "cmake not found; install CMake $cmake_version or newer and run this again" >&2; exit 1 ;;
  esac
  local tools="$root/third_party/tools"
  local bin="$tools/$name/bin"
  [ -d "$tools/$name/CMake.app" ] && bin="$tools/$name/CMake.app/Contents/bin"
  if [ ! -x "$bin/cmake" ]; then
    echo "cmake not found; downloading portable CMake $cmake_version into third_party/tools" >&2
    mkdir -p "$tools"
    local tgz="$tools/$name.tar.gz"
    curl -fL --retry 3 -o "$tgz" "https://github.com/Kitware/CMake/releases/download/v$cmake_version/$name.tar.gz"
    local got
    if command -v shasum >/dev/null; then got=$(shasum -a 256 "$tgz" | cut -d' ' -f1); else got=$(sha256sum "$tgz" | cut -d' ' -f1); fi
    if [ "$got" != "$sum" ]; then
      rm -f "$tgz"
      echo "CMake download checksum mismatch ($got)" >&2
      exit 1
    fi
    tar -xzf "$tgz" -C "$tools"
    rm -f "$tgz"
    bin="$tools/$name/bin"
    [ -d "$tools/$name/CMake.app" ] && bin="$tools/$name/CMake.app/Contents/bin"
  fi
  export PATH="$bin:$PATH"
}
command -v cmake >/dev/null || fetch_cmake
generator="${CMAKE_GENERATOR:-}"
if [ -z "$generator" ]; then
  if command -v ninja >/dev/null; then generator=Ninja; else generator="Unix Makefiles"; fi
fi
build="$root/third_party/build/$backend"
cmake -S "$src" -B "$build" -G "$generator" "${flags[@]}"
# One compiler per CPU thread can run out of memory on sd.cpp's large C++
# files: allow one per ~3 GB of RAM, at most one per thread.
if [ -z "${JOBS:-}" ]; then
  cpus=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)
  if [ "$(uname -s)" = "Darwin" ]; then
    mem_gb=$(( $(sysctl -n hw.memsize) / 1073741824 ))
  else
    mem_gb=$(( $(awk '/MemTotal/ {print $2}' /proc/meminfo) / 1048576 ))
  fi
  JOBS=$(( mem_gb / 3 ))
  [ "$JOBS" -gt "$cpus" ] && JOBS=$cpus
  [ "$JOBS" -lt 1 ] && JOBS=1
fi
echo "building with $JOBS parallel jobs (override with JOBS=N)"
cmake --build "$build" --config Release -j "$JOBS"

# Merge every static library the build produced into one archive, so the
# Go side links a single -lsdcpp whatever backend was chosen.
out="$root/third_party/build/lib"
mkdir -p "$out"
rm -f "$out/libsdcpp.a"
# macOS ships bash 3.2, which has no mapfile.
libs=()
while IFS= read -r lib; do libs+=("$lib"); done < <(find "$build" -name '*.a' -not -name 'libsdcpp.a' | sort)
if [ "$(uname -s)" = "Darwin" ]; then
  libtool -static -o "$out/libsdcpp.a" "${libs[@]}"
else
  { echo "CREATE $out/libsdcpp.a"; for l in "${libs[@]}"; do echo "ADDLIB $l"; done; echo SAVE; echo END; } | ar -M
fi
echo "$backend" > "$out/backend"
git -C "$src" rev-parse --short=12 HEAD > "$out/commit"
echo "built $out/libsdcpp.a ($backend, sd.cpp $(cat "$out/commit")) from ${#libs[@]} libraries"
