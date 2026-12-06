#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./scripts/build.sh
name="WorkDeck-$(cat VERSION)-macOS-$(uname -m).zip"
dest="$PWD/build/$name"
ditto -c -k --keepParent build/WorkDeck.app "$dest"
(cd build && shasum -a 256 "$name" > "$name.sha256")
printf '%s\n' "$dest"
