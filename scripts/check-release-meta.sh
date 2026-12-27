#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

version="$(tr -d '[:space:]' < VERSION)"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "FAIL: VERSION '$version' is not valid semver" >&2
  exit 1
fi

# 1. macos/Info.plist version parity
plist_ver="$(python3 -c '
import plistlib
with open("macos/Info.plist", "rb") as f:
    d = plistlib.load(f)
print(d.get("CFBundleShortVersionString", ""))
')"
if [[ "$plist_ver" != "$version" ]]; then
  echo "FAIL: macos/Info.plist CFBundleShortVersionString ($plist_ver) != VERSION ($version)" >&2
  exit 1
fi

# 2. CHANGELOG.md entry check
if ! grep -q "^## \[$version\]" CHANGELOG.md; then
  echo "FAIL: CHANGELOG.md missing heading '## [$version]'" >&2
  exit 1
fi

# 3. README.md & README.en.md release badge parity
for readme in README.md README.en.md; do
  if ! grep -q "release-v${version}-" "$readme"; then
    echo "FAIL: $readme release badge does not match v$version" >&2
    exit 1
  fi
done

# 4. packaging/npm/package.json JSON validity & required paths
python3 - << 'PY'
import json
from pathlib import Path

pkg = json.loads(Path("packaging/npm/package.json").read_text())
assert pkg.get("name") == "workdeck", f"unexpected npm name: {pkg.get('name')}"
assert pkg.get("bin", {}).get("workdeck") == "bin/workdeck", "missing bin.workdeck"
for req in ["packaging/npm/workdeck", "packaging/npm/README.md", "skills", "LICENSE"]:
    assert Path(req).exists(), f"missing required packaging path: {req}"
PY

# 5. GitHub Actions workflow YAML validity (PyYAML or stdlib Ruby YAML fallback)
if python3 -c "import yaml" >/dev/null 2>&1; then
  python3 - << 'PY'
from pathlib import Path
import yaml

workflows = sorted(Path(".github/workflows").glob("*.yml"))
assert workflows, "no workflows found"
for wf in workflows:
    data = yaml.safe_load(wf.read_text())
    assert isinstance(data, dict) and "jobs" in data, f"invalid workflow: {wf}"
print(f"OK: validated {len(workflows)} workflows (pyyaml)")
PY
elif command -v ruby >/dev/null 2>&1; then
  ruby -ryaml -e '
    files = Dir.glob(".github/workflows/*.yml").sort
    abort("no workflows found") if files.empty?
    files.each do |f|
      data = YAML.load_file(f)
      abort("invalid workflow: #{f}") unless data.is_a?(Hash) && data.key?("jobs")
    end
    puts "OK: validated #{files.length} workflows (ruby)"
  '
else
  echo "FAIL: neither PyYAML nor ruby available to validate workflow YAML" >&2
  exit 1
fi

# 6. Go formatting gate
if command -v gofmt >/dev/null 2>&1; then
  unformatted="$(gofmt -l cmd internal)"
  if [[ -n "$unformatted" ]]; then
    echo "FAIL: unformatted Go files (run gofmt -w):" >&2
    printf '%s\n' "$unformatted" >&2
    exit 1
  fi
fi

# 7. Script syntax gates (shell, python, UI smoke test)
for sh_file in scripts/*.sh; do
  bash -n "$sh_file"
done
python3 -B -c "import ast, glob; [ast.parse(open(f, encoding='utf-8').read(), f) for f in sorted(glob.glob('scripts/*.py'))]"
if command -v node >/dev/null 2>&1 && [[ -f scripts/test_ui.cjs ]]; then
  node --check scripts/test_ui.cjs
fi

echo "OK: release metadata consistent for v$version"
