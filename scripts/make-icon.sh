#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/WorkDeck.iconset"
art=artwork/WorkDeck.png
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" "$art" --out "$tmp/WorkDeck.iconset/icon_${size}x${size}.png" >/dev/null
  twice=$((size * 2))
  sips -z "$twice" "$twice" "$art" --out "$tmp/WorkDeck.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$tmp/WorkDeck.iconset" -o macos/WorkDeck.icns
cp "$tmp/WorkDeck.iconset/icon_128x128.png" ui/mark.png
