#!/bin/sh
# `make dev`: run the ctxforge backend and the Vite UI together, both with live
# reload, so the tooling UI and the server reload as you edit.
#
#   * Backend  — air (see .air.toml) rebuilds ./cmd/ctxforge on every Go or
#     embedded-skill change and restarts `ctxforge serve`. The deferred-job
#     scheduler and the audit-log writer run inside that process, so they reload
#     with it.
#   * Frontend — Vite HMR reloads the Svelte UI and proxies /api and /v1 to the
#     backend port.
#
# Ctrl+C stops both. The `ctxforge` binary is the distribution artifact; this
# script is development only.
set -eu

# Always run from the repository root, wherever make was invoked.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

# The API port is owned by the shared root config.json (gitignored; copy
# config.json.example to create it). CTXFORGE_API_PORT overrides it for one run.
port="${CTXFORGE_API_PORT:-}"
if [ -z "$port" ]; then
	port=$(node -e 'const fs=require("fs");let p;try{p=JSON.parse(fs.readFileSync("./config.json","utf8")).port}catch{};process.stdout.write(String(p||7717))' 2>/dev/null || echo 7717)
fi

if ! command -v air >/dev/null 2>&1; then
	echo "air is not installed. Run 'make tools' first." >&2
	exit 1
fi

# Backend: air rebuilds and restarts the server; the extra args after `--` are
# passed straight to the binary, so the port is honoured.
mkdir -p build
air -- serve --port "$port" &
backend=$!

cleanup() {
	kill "$backend" 2>/dev/null || true
	wait "$backend" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# UI: Vite with live reload, pointed at the backend port.
cd web
CTXFORGE_API_PORT="$port" npm run dev
