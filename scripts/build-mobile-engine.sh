#!/usr/bin/env bash
# Build the same pinned inference backend as desktop, statically linked into the app.
set -euo pipefail
cd "$(dirname "$0")/.."
src=third_party/stable-diffusion.cpp
if [[ ! -f "$src/ggml/CMakeLists.txt" ]]; then
  git submodule update --init --depth 1 "$src"
  git -C "$src" submodule update --init --depth 1 ggml
fi
target=${1:?expected android, ios or ios-sim}
shift
flags=(-DSD_BUILD_EXAMPLES=OFF -DSD_WEBP=OFF -DSD_WEBM=OFF -DSD_BUILD_SHARED_LIBS=OFF
  -DCMAKE_BUILD_TYPE=Release -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DGGML_NATIVE=OFF
  -DGGML_OPENMP=OFF -DGGML_LLAMAFILE=OFF -DGGML_CPU_REPACK=OFF)
case "$target" in
  android)
    ndk=${ANDROID_NDK_ROOT:-${ANDROID_NDK_HOME:?set ANDROID_NDK_ROOT}}
    flags+=("-DCMAKE_TOOLCHAIN_FILE=$ndk/build/cmake/android.toolchain.cmake"
      -DANDROID_PLATFORM=android-24 -DANDROID_STL=c++_static -DANDROID_SUPPORT_FLEXIBLE_PAGE_SIZES=ON
      -DGGML_AVX=OFF -DGGML_AVX2=OFF -DGGML_FMA=OFF -DGGML_F16C=OFF)
    if [[ $# == 0 ]]; then set -- arm64 amd64; fi ;;
  ios|ios-sim)
    sdk=iphoneos
    if [[ $target == ios-sim ]]; then sdk=iphonesimulator; fi
    flags+=(-DCMAKE_SYSTEM_NAME=iOS "-DCMAKE_OSX_SYSROOT=$(xcrun --sdk "$sdk" --show-sdk-path)"
      -DCMAKE_OSX_DEPLOYMENT_TARGET=15.0 -DSD_METAL=ON -DGGML_METAL_EMBED_LIBRARY=ON -DGGML_ACCELERATE=ON)
    if [[ $# == 0 ]]; then set -- arm64; fi ;;
  *) echo "Unknown target $target" >&2; exit 2 ;;
esac
for arch in "$@"; do
  dir=third_party/build/$target-$arch
  case "$arch" in
    arm64) abi=arm64-v8a; apple=arm64 ;;
    amd64) abi=x86_64; apple=x86_64 ;;
    *) echo "Unsupported architecture $arch" >&2; exit 2 ;;
  esac
  if [[ $target == android ]]; then
    platform=("-DANDROID_ABI=$abi")
  else
    platform=("-DCMAKE_OSX_ARCHITECTURES=$apple" "-DCMAKE_SYSTEM_PROCESSOR=$apple")
  fi
  # Phones that share arm64 differ widely in what their processors can do.
  # The faster matrix code needs newer instructions, so the backend is built
  # once per generation and picked at startup.
  variants=()
  if [[ $target == android && $arch == arm64 ]]; then
    platform+=(-DGGML_LLAMAFILE=ON)
    variants=(dotprod=armv8.2-a+dotprod+fp16 i8mm=armv8.2-a+dotprod+fp16+i8mm)
  fi
  cmake -S "$src" -B "$dir" "${flags[@]}" "${platform[@]}"
  cmake --build "$dir" --config Release -j "${JOBS:-3}" --target stable-diffusion
  shopt -s nullglob
  libs=("$dir/libstable-diffusion.a" "$dir"/ggml/src/libggml*.a "$dir"/ggml/src/*/libggml*.a)
  shopt -u nullglob
  if [[ ${#variants[@]} -gt 0 ]]; then
    llvm=("$ndk"/toolchains/llvm/prebuilt/*/bin)
    cpu=("baseline=$dir/ggml/src/libggml-cpu.a")
    for v in "${variants[@]}"; do
      cmake -S "$src" -B "$dir-${v%%=*}" "${flags[@]}" "${platform[@]}" "-DGGML_CPU_ARM_ARCH=${v#*=}"
      cmake --build "$dir-${v%%=*}" --config Release -j "${JOBS:-3}" --target ggml-cpu
      cpu+=("${v%%=*}=$dir-${v%%=*}/ggml/src/libggml-cpu.a")
    done
    scripts/android-cpu-variants.sh "${llvm[0]}" "${llvm[0]}/clang" "$dir/libcpu-variants.a" "${cpu[@]}"
    for i in "${!libs[@]}"; do
      if [[ ${libs[i]} == */libggml-cpu.a ]]; then libs[i]=$dir/libcpu-variants.a; fi
    done
  fi
  if [[ $target == android ]]; then
    ar=("$ndk"/toolchains/llvm/prebuilt/*/bin/llvm-ar)
    { echo "CREATE $dir/libcrucible_sd.a"; printf 'ADDLIB %s\n' "${libs[@]}"; echo SAVE; echo END; } | "${ar[0]}" -M
  else
    xcrun libtool -static -o "$dir/libcrucible_sd.a" "${libs[@]}"
    # The simulator and device can both be arm64, but use distinct SDKs.
    mkdir -p "third_party/build/apple-$arch"
    cp "$dir/libcrucible_sd.a" "third_party/build/apple-$arch/"
  fi
done
