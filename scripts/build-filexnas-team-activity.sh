#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
output="${1:-$root/../.local/team-activity}"
mkdir -p "$output"
output="$(cd "$output" && pwd)"
cd "$root/backend"
GOOS=wasip1 GOARCH=wasm go build -trimpath -ldflags='-s -w' -buildmode=c-shared -o "$output/team-activity.wasm" ./filexnas-apps/team-activity
cp filexnas-apps/team-activity/filex-app.json "$output/filex-app.json"
cp "$root/LICENSE" "$output/LICENSE"
cd "$output"
shasum -a 256 filex-app.json team-activity.wasm LICENSE > SHA256SUMS
echo "Team activity app: $output"
cd "$root"
node web/node_modules/typescript/bin/tsc -p backend/filexnas-apps/team-activity/ui/tsconfig.json
FILEXNAS_UI_OUT="$output/ui" node web/node_modules/vite/bin/vite.js build --config backend/filexnas-apps/team-activity/ui/vite.config.mjs
cp "$root/LICENSE" "$output/ui/LICENSE"
rm -f "$output/ui.zip"
(cd "$output/ui" && zip -qr "$output/ui.zip" .)
cd "$output"
shasum -a 256 filex-app.json team-activity.wasm ui.zip LICENSE > SHA256SUMS
