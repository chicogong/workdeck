#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
app=build/WorkDeck.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
go build -trimpath -o build/workdeck .
cp build/workdeck "$app/Contents/MacOS/workdeck-cli"
swiftc -swift-version 5 -O macos/WorkDeck.swift -o "$app/Contents/MacOS/WorkDeck" -framework AppKit -framework WebKit
cp macos/Info.plist "$app/Contents/Info.plist"
cp -R skills "$app/Contents/Resources/"
codesign --force --sign - "$app/Contents/MacOS/workdeck-cli"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
# Default Mac volumes are case-insensitive. Exercise the embedded helper itself.
if [ "$app/Contents/MacOS/WorkDeck" -ef "$app/Contents/MacOS/workdeck-cli" ]; then
  echo "Desktop executable collides with CLI" >&2
  exit 1
fi
"$app/Contents/MacOS/workdeck-cli" help | grep -q 'workdeck inbox'
printf '%s\n' "$PWD/$app"
