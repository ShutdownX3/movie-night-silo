#!/usr/bin/env bash
# Create the unsigned Silo Linux amd64 plugin archive.
set -euo pipefail
cd "$(dirname "$0")/.."
output_dir="${1:-dist}"
mkdir -p "$output_dir"
output_dir="$(cd "$output_dir" && pwd)"
build_dir="$(mktemp -d)"
trap 'rm -rf "$build_dir"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$build_dir/plugin" .
"$build_dir/plugin" manifest > "$build_dir/manifest.json"
cp LICENSE "$build_dir/LICENSE"
cp web/fonts/LICENSE "$build_dir/FONT-LICENSE.txt"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}	{{.Version}}	{{.Dir}}{{end}}{{end}}' . | sort -u > "$build_dir/modules.txt"
python3 - "$build_dir" "$(go env GOROOT)" <<'NOTICES'
import pathlib, sys
build, goroot = map(pathlib.Path, sys.argv[1:])
lines = ['Third-party license notices for Movie Night. Dependencies retain their own licenses.']
def collect(label, root):
    lines.append('\n' + '='*72 + '\n' + label)
    files = sorted(p for p in root.iterdir() if p.is_file() and p.name.upper().startswith(('LICENSE','NOTICE','COPYING','PATENTS')))
    for p in files:
        lines.append('\n' + p.name + '\n' + p.read_text(errors='replace'))
collect('Go standard library', goroot)
for line in (build/'modules.txt').read_text().splitlines():
    if line.strip():
        module, version, folder = line.split('\t')
        collect(module + ' ' + version + ' (source: https://' + module + ')', pathlib.Path(folder))
(build/'THIRD-PARTY-NOTICES.txt').write_text('\n'.join(lines)+'\n')
NOTICES
python3 - "$build_dir" "$output_dir" <<'PY'
import hashlib, json, pathlib, sys, zipfile
src, dest = map(pathlib.Path, sys.argv[1:])
manifest = json.loads((src / 'manifest.json').read_text())
assert manifest.get('pluginId', manifest.get('plugin_id')) == 'community.movie-night'
assert manifest['checksum'].split(':')[-1] == hashlib.sha256((src/'plugin').read_bytes()).hexdigest()
path = dest / ('movie-night-silo-v' + manifest['version'] + '-linux-amd64.zip')
with zipfile.ZipFile(path, 'w', compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
    for name in ('plugin','manifest.json','LICENSE','FONT-LICENSE.txt','THIRD-PARTY-NOTICES.txt'):
        archive.write(src/name, name)
with zipfile.ZipFile(path) as archive:
    assert archive.testzip() is None
print(path)
PY
