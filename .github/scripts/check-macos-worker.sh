#!/usr/bin/env bash
# Exercise the packaged --worker path against the same ad-hoc signed library
# used by the installer. No GPU or model weights are needed for a handshake.
set -euo pipefail
app=dist/macos/Crucible.app
exe="$app/Contents/MacOS/Crucible"
if [[ "${SIGNED_BUILD:-}" == true ]]; then
  codesign --verify --strict "$app"
  entitlements=$(codesign -d --entitlements - "$app" 2>/dev/null)
  if grep -q 'com.apple.security.cs.disable-library-validation' <<<"$entitlements"; then
    echo "::error::The library validation exception must be restricted to the worker"
    exit 1
  fi
fi
scripts/get-sdcpp.sh metal
export CRUCIBLE_SDCPP_DIR="$PWD/third_party/build/lib"
export CRUCIBLE_ENGINE_PROBE=1
printf '%s\n' '{"type":"hello","protocol":1,"id":"test"}' '{"type":"shutdown"}' |
  "$exe" --worker --backend sdcpp |
  jq -se --arg commit "$(cat "$CRUCIBLE_SDCPP_DIR/commit")" \
    'any(.[]; .type == "ready" and .id == "test" and .backend == "sdcpp" and
              .protocol == 1 and .sdcpp_commit == $commit)'
if [[ "${SIGNED_BUILD:-}" == true ]]; then
  echo "::notice::Signed app successfully loaded the pinned Metal engine in the native worker"
fi
