#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_BUNDLE="$SCRIPT_DIR/build/AIQMenuBar.app"
MACOS_DIR="$APP_BUNDLE/Contents/MacOS"

# Stop running instance and wait for clean exit to avoid LaunchServices / vnode signature races
if pgrep -x AIQMenuBar >/dev/null 2>&1; then
  pkill -x AIQMenuBar >/dev/null 2>&1 || true
  for _ in {1..20}; do
    pgrep -x AIQMenuBar >/dev/null 2>&1 || break
    sleep 0.1
  done
fi

# Remove old bundle completely so Apple Silicon kernel gets a fresh Mach-O inode
rm -rf "$APP_BUNDLE"
mkdir -p "$MACOS_DIR"
cp "$SCRIPT_DIR/Info.plist" "$APP_BUNDLE/Contents/Info.plist"

echo "Compiling native SwiftUI macOS Menu Bar app..."
xcrun swiftc \
  -O \
  -parse-as-library \
  -framework SwiftUI \
  -framework AppKit \
  -framework UserNotifications \
  "$SCRIPT_DIR/Sources/ModelsAndClient.swift" \
  "$SCRIPT_DIR/Sources/MenuBarApp.swift" \
  -o "$MACOS_DIR/AIQMenuBar"

xattr -cr "$APP_BUNDLE" >/dev/null 2>&1 || true
codesign --force --deep --sign - "$APP_BUNDLE" >/dev/null 2>&1 || true
echo "Built: $APP_BUNDLE"
