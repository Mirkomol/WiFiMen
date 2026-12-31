#!/bin/sh
# Builds release/WiFiMen.app. Needs Go and the Xcode Command Line Tools.
# ARCHS="x86_64" builds faster while developing.
set -eu
cd "$(dirname "$0")/../.."

VERSION=${VERSION:-0.1.0}
ARCHS=${ARCHS:-x86_64 arm64}
APP=release/WiFiMen.app
WORK=release/mac
RES=$APP/Contents/Resources
mkdir -p "$APP/Contents/MacOS" "$RES" "$WORK/icon.iconset"

servers=
apps=
for arch in $ARCHS; do
  goarch=$arch
  [ "$arch" = x86_64 ] && goarch=amd64
  CGO_ENABLED=0 GOOS=darwin GOARCH=$goarch go build -trimpath -ldflags="-s -w" -o "$WORK/wifimen-$arch" ./cmd/wifimen
  swiftc -O -swift-version 5 -target "$arch-apple-macos13.0" -o "$WORK/app-$arch" desktop/mac/main.swift
  servers="$servers $WORK/wifimen-$arch"
  apps="$apps $WORK/app-$arch"
done
# shellcheck disable=SC2086
lipo -create $servers -output "$RES/wifimen"
# shellcheck disable=SC2086
lipo -create $apps -output "$APP/Contents/MacOS/WiFiMen"

for size in 16 32 128 256 512; do
  sips -s format png -z $size $size internal/server/web/icon.svg --out "$WORK/icon.iconset/icon_${size}x$size.png" >/dev/null
  double=$((size * 2))
  sips -s format png -z $double $double internal/server/web/icon.svg --out "$WORK/icon.iconset/icon_${size}x$size@2x.png" >/dev/null
done
iconutil -c icns "$WORK/icon.iconset" -o "$RES/icon.icns"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>io.github.mirkomol.wifimen</string>
  <key>CFBundleName</key><string>WiFiMen</string>
  <key>CFBundleExecutable</key><string>WiFiMen</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSLocalNetworkUsageDescription</key><string>WiFiMen reads your modem on the home network.</string>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict>
</plist>
PLIST
codesign --force --sign - "$RES/wifimen"
codesign --force --sign - "$APP"
echo "Built $APP $VERSION"
