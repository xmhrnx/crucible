#!/usr/bin/env bash
# Combine several builds of ggml's CPU backend into one static library that
# picks the fastest one the phone's processor supports at startup.
#
#   android-cpu-variants.sh LLVM_BIN CLANG OUT.a NAME=libggml-cpu.a...
#
# The first variant must run on every arm64 phone; list the others in
# order of preference, slowest first. Every symbol a variant defines gets the
# variant's suffix, so the copies never mix, and a stub under the original
# name jumps to the chosen one. ggml's own way of doing this needs a separate
# shared library per variant, found by scanning a folder; Android normally
# leaves an app's libraries inside the APK, where there is no folder to scan.
set -euo pipefail
llvm=$1 clang=$2 out=$3
shift 3
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export LC_ALL=C

names=()
for spec in "$@"; do
  name=${spec%%=*} lib=${spec#*=}
  names+=("$name")
  "$llvm/llvm-nm" --defined-only --extern-only --format=posix "$lib" > "$work/$name.nm"
  awk -v v="$name" 'NF >= 2 && $2 ~ /^[A-Za-z]$/ { print $1, $1 "__" v }' "$work/$name.nm" | sort -u > "$work/$name.map"
  awk '$2 == "T" { print $1 }' "$work/$name.nm" | sort -u > "$work/$name.public"
  "$llvm/llvm-objcopy" "--redefine-syms=$work/$name.map" "$lib" "$work/$name.a"
done

# Functions only some variants define are internal to those variants.
cp "$work/${names[0]}.public" "$work/public"
for name in "${names[@]:1}"; do
  comm -12 "$work/public" "$work/$name.public" > "$work/next"
  mv "$work/next" "$work/public"
done
[[ -s $work/public ]] || { echo "no public ggml CPU symbols found" >&2; exit 1; }

{
  cat <<'C'
#include <stdint.h>
#include <sys/auxv.h>

// The kernel reports only what every core supports, so a big.LITTLE phone
// never picks instructions its small cores lack.
#define HAS_FP16 ((1UL << 9) | (1UL << 10)) // HWCAP_FPHP, HWCAP_ASIMDHP
#define HAS_DOTPROD (1UL << 20)             // HWCAP_ASIMDDP
#define HAS_I8MM (1UL << 13)                // HWCAP2_I8MM

static int supported_baseline(unsigned long cap, unsigned long cap2) { return 1; }
static int supported_dotprod(unsigned long cap, unsigned long cap2) {
  return (cap & (HAS_FP16 | HAS_DOTPROD)) == (HAS_FP16 | HAS_DOTPROD);
}
static int supported_i8mm(unsigned long cap, unsigned long cap2) {
  return supported_dotprod(cap, cap2) && (cap2 & HAS_I8MM);
}
C
  n=$(wc -l < "$work/public")
  for name in "${names[@]}"; do
    sed "s/.*/extern void &__$name(void);/" "$work/public"
    echo "static void (*const table_${name}[$n])(void) = {"
    sed "s/.*/  &__$name,/" "$work/public"
    echo "};"
  done
  echo "__attribute__((visibility(\"hidden\"))) void (*const *crucible_cpu_table)(void) = table_${names[0]};"
  echo "__attribute__((visibility(\"hidden\"))) const char *crucible_cpu_variant = \"${names[0]}\";"
  # Before C++ static initializers, which may already call into ggml.
  echo "__attribute__((constructor(101))) static void crucible_pick_cpu(void) {"
  echo "  unsigned long cap = getauxval(AT_HWCAP), cap2 = getauxval(AT_HWCAP2);"
  for name in "${names[@]}"; do
    echo "  if (supported_$name(cap, cap2)) { crucible_cpu_table = table_$name; crucible_cpu_variant = \"$name\"; }"
  done
  echo "}"
  # x16 and x17 are the registers the ABI reserves for such stubs; all
  # arguments pass through untouched, whatever the function's signature.
  awk '{
    printf "__asm__(\".text\\n.p2align 2\\n.globl %s\\n.type %s,%%function\\n%s:\\n\"\n", $1, $1, $1
    printf "  \"hint #34\\nadrp x16, crucible_cpu_table\\nldr x16, [x16, :lo12:crucible_cpu_table]\\n\"\n"
    printf "  \"mov x17, #%d\\nldr x16, [x16, x17]\\nbr x16\\n.size %s, .-%s\\n\");\n", (NR - 1) * 8, $1, $1
  }' "$work/public"
} > "$work/dispatch.c"
"$clang" --target=aarch64-linux-android24 -O2 -fPIC -c "$work/dispatch.c" -o "$work/dispatch.o"

rm -f "$out"
{
  echo "CREATE $out"
  for name in "${names[@]}"; do echo "ADDLIB $work/$name.a"; done
  echo "ADDMOD $work/dispatch.o"
  echo SAVE
  echo END
} | "$llvm/llvm-ar" -M
"$llvm/llvm-ranlib" "$out"
echo "CPU variants: ${names[*]} ($(wc -l < "$work/public") functions)"
