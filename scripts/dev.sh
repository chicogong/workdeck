#!/bin/sh
# Fast incremental debug build + hot-restart for WorkDeck macOS development.
# Usage:
#   ./scripts/dev.sh           # Single incremental build + hot-restart (~2-3s warm)
#   ./scripts/dev.sh --watch   # Watch macos/*.swift & internal/**/*.go and auto hot-restart on save
set -eu
cd "$(dirname "$0")/.."

DEV_APP="$PWD/build/WorkDeck-Dev.app"
WATCH_MODE=0
if [ "${1:-}" = "--watch" ]; then
  WATCH_MODE=1
fi

ensure_bundle_skeleton() {
  mkdir -p "$DEV_APP/Contents/MacOS" "$DEV_APP/Contents/Resources"
  if [ ! -f "$DEV_APP/Contents/Resources/WorkDeck.icns" ]; then
    cp macos/WorkDeck.icns "$DEV_APP/Contents/Resources/"
  fi
  if [ ! -d "$DEV_APP/Contents/Resources/skills" ]; then
    cp -R skills "$DEV_APP/Contents/Resources/"
  fi
  cp macos/Info.plist "$DEV_APP/Contents/Info.plist"
  version=$(cat VERSION)
  plutil -replace CFBundleShortVersionString -string "${version}-dev" "$DEV_APP/Contents/Info.plist" >/dev/null
  plutil -replace CFBundleVersion -string "${version%%-*}" "$DEV_APP/Contents/Info.plist" >/dev/null
}

atomic_install_bin() {
  src="$1"
  dst="$2"
  tmp="$(mktemp "$(dirname "$dst")/.tmp.XXXXXX")"
  cp "$src" "$tmp"
  chmod 755 "$tmp"
  if [ "$(uname -s)" = "Darwin" ]; then
    codesign --force --sign - "$tmp" >/dev/null 2>&1 || true
  fi
  mv -f "$tmp" "$dst"
}

build_go() {
  echo "[dev] Building Go CLI (incremental)..."
  tmp_go="$(mktemp "$DEV_APP/Contents/MacOS/.cli.XXXXXX")"
  go build -o "$tmp_go" ./cmd/workdeck
  if [ "$(uname -s)" = "Darwin" ]; then
    codesign --force --sign - "$tmp_go" >/dev/null 2>&1 || true
  fi
  mv -f "$tmp_go" "$DEV_APP/Contents/MacOS/workdeck-cli"
}

build_swift() {
  echo "[dev] Building SwiftUI app (debug incremental)..."
  export MACOSX_DEPLOYMENT_TARGET=13.0
  swift build --product WorkDeck --disable-automatic-resolution
  swift_bin=$(swift build --show-bin-path)
  atomic_install_bin "$swift_bin/WorkDeck" "$DEV_APP/Contents/MacOS/WorkDeck"
}

hot_restart() {
  # Minimal ad-hoc sign on the binary only (no slow --deep --strict verify)
  codesign --force --sign - "$DEV_APP/Contents/MacOS/WorkDeck" >/dev/null 2>&1 || true
  killall WorkDeck 2>/dev/null || true
  open "$DEV_APP"
  echo "[dev] Hot-restarted -> $DEV_APP"
}

run_once() {
  mode="${1:-both}"
  t0=$(date +%s)
  ensure_bundle_skeleton
  if [ "$mode" = "both" ] || [ "$mode" = "go" ] || [ ! -x "$DEV_APP/Contents/MacOS/workdeck-cli" ]; then
    build_go
  fi
  if [ "$mode" = "both" ] || [ "$mode" = "swift" ] || [ ! -x "$DEV_APP/Contents/MacOS/WorkDeck" ]; then
    build_swift
  fi
  hot_restart
  t1=$(date +%s)
  echo "[dev] Done in $((t1 - t0))s"
}

snapshot_hash() {
  find "$@" -type f \( -name '*.swift' -o -name '*.go' -o -name 'Info.plist' \) -exec stat -f '%m %N' {} + 2>/dev/null | sort | shasum
}

if [ "$WATCH_MODE" -eq 1 ]; then
  run_once both || true
else
  run_once both
fi

if [ "$WATCH_MODE" -eq 1 ]; then
  echo "[dev] Watching macos/ and internal/ + cmd/ for changes (Ctrl+C to stop)..."
  last_swift=$(snapshot_hash macos)
  last_go=$(snapshot_hash cmd internal)
  while true; do
    sleep 1
    cur_swift=$(snapshot_hash macos)
    cur_go=$(snapshot_hash cmd internal)
    if [ "$cur_swift" != "$last_swift" ] && [ "$cur_go" != "$last_go" ]; then
      last_swift="$cur_swift"
      last_go="$cur_go"
      run_once both || true
    elif [ "$cur_swift" != "$last_swift" ]; then
      last_swift="$cur_swift"
      run_once swift || true
    elif [ "$cur_go" != "$last_go" ]; then
      last_go="$cur_go"
      run_once go || true
    fi
  done
fi
