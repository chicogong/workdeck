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
if ! iconutil -c icns "$tmp/WorkDeck.iconset" -o macos/WorkDeck.icns 2>/dev/null; then
  python3 - "$art" macos/WorkDeck.icns << 'PYEOF'
import sys
from PIL import Image
im = Image.open(sys.argv[1]).convert("RGBA")
im.save(sys.argv[2], format="ICNS", sizes=[(16,16),(32,32),(64,64),(128,128),(256,256),(512,512),(1024,1024)])
PYEOF
fi
# Crop centered 824x824 macOS HIG tile so Web mark stays full-bleed & crisp at 128x128
sips --cropToHeightWidth 824 824 "$art" --out "$tmp/mark_crop.png" >/dev/null
sips -z 128 128 "$tmp/mark_crop.png" --out ui/mark.png >/dev/null
