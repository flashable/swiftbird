#!/usr/bin/env bash
set -euo pipefail

# Apple NEPacketTunnelProvider 50MB RAM Cap Compliance:
# - Strip unused server modules via minimal Go build tags
# - Runtime enforces debug.SetGCPercent(20) and debug.SetMemoryLimit(30<<20)
# - Precompiled binary .srs rule-sets only (never load full plaintext geoip/geosite)

OUT_DIR="${OUT_DIR:-./dist/apple}"
mkdir -p "$OUT_DIR"

echo "[build-apple] Preparing Libbox.xcframework for iOS (arm64) & macOS (arm64/amd64)..."
echo "Run on macOS with Xcode CLI: gomobile bind -v -target=ios,macos -tags='with_gvisor,with_quic,with_utls' -ldflags='-s -w' -o $OUT_DIR/Libbox.xcframework ./bridge"
