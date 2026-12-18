#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
stage=$(mktemp -d "$PWD/build/.app-XXXXXX")
trap 'rm -rf "$stage"' EXIT
app="$stage/WorkDeck.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
export MACOSX_DEPLOYMENT_TARGET=13.0
go build -trimpath -o build/workdeck ./cmd/workdeck
cp build/workdeck "$app/Contents/MacOS/workdeck-cli"
swift build -c release --product WorkDeck --disable-automatic-resolution
swift_bin=$(swift build -c release --show-bin-path)
cp "$swift_bin/WorkDeck" "$app/Contents/MacOS/WorkDeck"
cp macos/WorkDeck.icns "$app/Contents/Resources/"
cp macos/Info.plist "$app/Contents/Info.plist"
version=$(cat VERSION)
plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "${version%%-*}" "$app/Contents/Info.plist"
cp LICENSE "$app/Contents/Resources/"
./scripts/copy-notices.sh "$app/Contents/Resources/notices"
cp .build/checkouts/swift-acp/LICENSE "$app/Contents/Resources/notices/swift-acp-LICENSE"
cp -R skills "$app/Contents/Resources/"
codesign --force --sign - "$app/Contents/MacOS/workdeck-cli"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "$version"
test ! "$app/Contents/MacOS/WorkDeck" -ef "$app/Contents/MacOS/workdeck-cli"
test "$("$app/Contents/MacOS/workdeck-cli" --version)" = "$(cat VERSION)"
dest="$PWD/build/WorkDeck.app"
if [ -d "$dest" ]; then mv "$dest" "$stage/previous.app"; fi
if ! mv "$app" "$dest"; then
  if [ -d "$stage/previous.app" ]; then mv "$stage/previous.app" "$dest"; fi
  exit 1
fi
printf '%s\n' "$dest"
