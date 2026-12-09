#!/bin/sh
# Assemble only distributable files in an empty staging area.
set -eu
cd "$(dirname "$0")/.."
dest="$PWD/build"
mkdir -p "$dest"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
variant=${1:-npm}
case "$variant" in
  npm) package=workdeck ;;
  github) package=@chicogong/workdeck ;;
  *) echo "usage: $0 [npm|github]" >&2; exit 2 ;;
esac
mkdir -p "$stage/bin" "$stage/notices"
cp packaging/npm/workdeck "$stage/bin/"
cp packaging/npm/README.md "$stage/"
cp -R skills "$stage/"
cp LICENSE "$stage/"
./scripts/copy-notices.sh "$stage/notices"
node - "$stage" "$package" <<'JS'
const fs = require("node:fs");
const manifest = JSON.parse(fs.readFileSync("packaging/npm/package.json"));
delete manifest.private;
manifest.name = process.argv[3];
manifest.version = fs.readFileSync("VERSION", "utf8").trim();
fs.writeFileSync(process.argv[2] + "/package.json", JSON.stringify(manifest, null, 2) + "\n");
JS
for platform in darwin linux; do
  for arch in arm64 amd64; do
    GOOS="$platform" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/bin/workdeck-$platform-$arch" ./cmd/workdeck
  done
done
(cd "$stage" && npm pack --ignore-scripts --pack-destination "$dest" --silent)
