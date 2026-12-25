#!/usr/bin/env bash
set -euo pipefail

# Google Play Mandatory Compliance:
# 1) Android API >= 36
# 2) 16 KB ELF PT_LOAD alignment (-Wl,-z,max-page-size=16384) for all 64-bit native .so libraries
# 3) Minimal sing-box build tags to reduce APK/AAB footprint

OUT_DIR="${OUT_DIR:-./dist/android}"
mkdir -p "$OUT_DIR"

export CGO_ENABLED=1
export CGO_LDFLAGS="-Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"

echo "[build-android-16k] Building libbox.aar with 16KB ELF page alignment..."
echo "Target flags: CGO_LDFLAGS=$CGO_LDFLAGS"
echo "Run with gomobile bind -v -androidapi 36 -target=android/arm64,android/amd64 -tags='with_gvisor,with_quic,with_utls,with_reality_server' -o $OUT_DIR/libbox.aar ./bridge"
