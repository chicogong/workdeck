#!/bin/sh
set -eu
out=$1
mkdir -p "$out"
go_root=$(go env GOROOT)
go_license="$go_root/LICENSE"
if [ ! -f "$go_license" ]; then go_license="$(dirname "$go_root")/LICENSE"; fi
cp "$go_license" "$out/Go-LICENSE"
for lib in crypto net sys text; do
  cp "$go_root/src/vendor/golang.org/x/$lib/LICENSE" "$out/x-$lib-LICENSE"
done
go mod download
ignore_dir=$(go list -m -f '{{.Dir}}' github.com/sabhiram/go-gitignore)
cp "$ignore_dir/LICENSE" "$out/go-gitignore-LICENSE"
yaml_dir=$(go list -m -f '{{.Dir}}' gopkg.in/yaml.v3)
cp "$yaml_dir/LICENSE" "$out/yaml-LICENSE"
if [ -f "$yaml_dir/NOTICE" ]; then cp "$yaml_dir/NOTICE" "$out/yaml-NOTICE"; fi
