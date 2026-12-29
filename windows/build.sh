#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p scripts
cp ../*.sh scripts/
go run github.com/akavel/rsrc@v0.10.2 -ico terminal.ico -o icon_windows_amd64.syso
go test -buildvcs=false -timeout 30s ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o UbuntuEssentials.exe .
python3 - <<'PY'
import pathlib, json, hashlib, re
b = pathlib.Path('UbuntuEssentials.exe').read_bytes()
v = re.search(r'const version = "(.+)"', pathlib.Path('update.go').read_text())[1]
pathlib.Path('update.json').write_text(json.dumps(dict(Version=v, Size=len(b), SHA256=hashlib.sha256(b).hexdigest()),indent=2)+'\n')
PY
