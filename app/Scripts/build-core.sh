#!/bin/bash
# Builds the Go core as a static library for the platform Xcode is building.
# Runs on every build; Go's own cache makes an unchanged core quick.
#
# Uses Xcode's PLATFORM_NAME, SDKROOT, CONFIGURATION and BUILT_PRODUCTS_DIR.
set -euo pipefail

export PATH="$PATH:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin"
root="$(cd "$(dirname "$0")/../.." && pwd)"
output="${CORE_OUTPUT_DIR:-$BUILT_PRODUCTS_DIR}/libstudypalcore.a"

if ! command -v go >/dev/null; then
  echo "error: Go is required to build studyPal's core (brew install go)" >&2
  exit 1
fi

case "$PLATFORM_NAME" in
  macosx) goos=darwin target="arm64-apple-macos${MACOSX_DEPLOYMENT_TARGET:-14.0}" ;;
  iphoneos) goos=ios target="arm64-apple-ios${IPHONEOS_DEPLOYMENT_TARGET:-17.0}" ;;
  iphonesimulator) goos=ios target="arm64-apple-ios${IPHONEOS_DEPLOYMENT_TARGET:-17.0}-simulator" ;;
  *) echo "error: unsupported platform $PLATFORM_NAME" >&2; exit 1 ;;
esac

clang="$(xcrun --sdk "$PLATFORM_NAME" --find clang)"
sdk="$(xcrun --sdk "$PLATFORM_NAME" --show-sdk-path)"
flags="-isysroot $sdk -target $target"

mkdir -p "$(dirname "$output")"
cd "$root/core"
# Xcode's own variables would leak into cgo's compiler calls.
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" \
  CGO_ENABLED=1 GOOS="$goos" GOARCH=arm64 CC="$clang" \
  CGO_CFLAGS="$flags -O2" CGO_LDFLAGS="$flags" \
  go build -trimpath -ldflags="-s -w" -buildmode=c-archive -o "$output" ./bridge
# The app uses its own header, not the one cgo generates.
rm -f "${output%.a}.h"
