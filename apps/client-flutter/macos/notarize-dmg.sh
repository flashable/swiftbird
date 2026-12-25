#!/usr/bin/env bash
set -euo pipefail

# macOS Direct Distribution Pipeline: Developer ID Signing + Apple Notarization + Stapler
# Required env: APPLE_SIGNING_IDENTITY, APPLE_ID, APPLE_TEAM_ID, APPLE_APP_PASSWORD

APP_PATH="${1:-build/macos/Build/Products/Release/SwiftBird.app}"
DMG_PATH="${2:-dist/SwiftBird-Universal.dmg}"
mkdir -p "$(dirname "$DMG_PATH")"

echo "[macos-release] Signing $APP_PATH with Hardened Runtime..."
codesign --deep --force --verify --verbose --options runtime \
  --sign "${APPLE_SIGNING_IDENTITY:?set APPLE_SIGNING_IDENTITY}" \
  "$APP_PATH"

echo "[macos-release] Creating DMG $DMG_PATH..."
hdiutil create -volname "SwiftBird" -srcfolder "$APP_PATH" -ov -format UDZO "$DMG_PATH"

echo "[macos-release] Submitting to Apple Notary Service..."
xcrun notarytool submit "$DMG_PATH" \
  --apple-id "${APPLE_ID:?set APPLE_ID}" \
  --team-id "${APPLE_TEAM_ID:?set APPLE_TEAM_ID}" \
  --password "${APPLE_APP_PASSWORD:?set APPLE_APP_PASSWORD}" \
  --wait

xcrun stapler staple "$DMG_PATH"
echo "[macos-release] Done! Notarized & stapled: $DMG_PATH"
