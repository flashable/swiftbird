#!/usr/bin/env bash
set -euo pipefail

# Builds real SagerNet/sing-box Libbox.xcframework for iOS (device arm64)
# using sing-box's official build_libbox tool with with_low_memory enabled
# to respect the iOS 50 MB NEPacketTunnelProvider RAM cap.

SB_VER="${SING_BOX_VERSION:-1.14.11}"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/apps/client-flutter/ios/Frameworks}"
WORK_DIR="${WORK_DIR:-/tmp/sing-box-libbox-${SB_VER}}"

mkdir -p "$OUT_DIR"

echo "[build-apple] Installing gomobile/gobind (sagernet fork v0.1.13)..."
go install -v github.com/sagernet/gomobile/cmd/gomobile@v0.1.13
go install -v github.com/sagernet/gomobile/cmd/gobind@v0.1.13
export PATH="$(go env GOPATH)/bin:$PATH"
gomobile init

if [ ! -d "$WORK_DIR" ]; then
  echo "[build-apple] Cloning SagerNet/sing-box v${SB_VER}..."
  git clone --depth 1 --branch "v${SB_VER}" https://github.com/SagerNet/sing-box.git "$WORK_DIR"
fi

echo "[build-apple] Building Libbox.xcframework for iOS..."
cd "$WORK_DIR"
go run ./cmd/internal/build_libbox -target apple -platform ios

if [ ! -d "$WORK_DIR/Libbox.xcframework" ]; then
  echo "[build-apple] ERROR: Libbox.xcframework not generated!" >&2
  exit 1
fi

rm -rf "$OUT_DIR/Libbox.xcframework"
cp -R "$WORK_DIR/Libbox.xcframework" "$OUT_DIR/Libbox.xcframework"
echo "[build-apple] Done: $OUT_DIR/Libbox.xcframework"
ls -lh "$OUT_DIR/Libbox.xcframework"
