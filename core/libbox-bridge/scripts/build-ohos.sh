#!/usr/bin/env bash
set -euo pipefail

# HarmonyOS NEXT (API 12+/14+) Native C-ABI Shared Library Builder
# Compiles libbox.so for arm64-v8a using OHOS NDK clang/musl, bridged to ArkTS via C++ N-API.

OUT_DIR="${OUT_DIR:-./dist/ohos/arm64-v8a}"
mkdir -p "$OUT_DIR"

echo "[build-ohos] Requires OHOS_NDK_HOME (DevEco Studio Command Line Tools)."
echo "Command: GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=\$OHOS_NDK_HOME/native/llvm/bin/aarch64-unknown-linux-ohos-clang go build -buildmode=c-shared -trimpath -ldflags='-s -w' -o $OUT_DIR/libbox.so ./bridge"
