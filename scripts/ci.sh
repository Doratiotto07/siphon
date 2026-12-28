#!/usr/bin/env bash
set -euo pipefail

if ! command -v "go" >/dev/null 2>&1; then
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND="noninteractive" apt-get install -y -qq "golang-go"
fi

echo "==> Go version"
go version

echo "==> Validating backend Go"
cd "backend"
go vet "./..."
go test -v -race "./..."
mkdir -p "bin"
go build -o "bin/server" "./cmd/server"
cd ".."

echo "==> Validating extension manifest and JS syntax"
node -e '
  const fs = require("node:fs");
  const m = JSON.parse(fs.readFileSync("extension/manifest.json", "utf8"));
  if (m.manifest_version !== 3) throw new Error("manifest_version must be 3");
  console.log("manifest OK:", m.name, m.version);
'
node --check "extension/background/service_worker.js"
node --check "extension/content/scanner.js"
node --check "extension/content/overlay.js"
node --check "extension/popup/popup.js"

mkdir -p "dist"
cat > "dist/build-result.txt" <<EOF
status=success
timestamp_utc=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
source_sha=${SOURCE_SHA:-unknown}
kernel=$(uname -srmo)
go_version=$(go version)
node_version=$(node --version)
EOF

echo "==> Saved dist/build-result.txt"
