#!/bin/sh
# `make dev`: run the ctxforge backend and the Vite UI together so the tooling
# UI reloads live while you edit it. Ctrl+C stops both. The `ctxforge` binary is
# the distribution artifact; this script is development only.
set -eu

# Always run from the repository root, wherever make was invoked.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

port="${CTXFORGE_API_PORT:-7717}"

# Backend: the real server, loopback-only, serving the human API, the machine
# Context API and the knowledge store. Vite proxies /api and /v1 to it.
mkdir -p build
go build -trimpath -o build/ctxforge ./cmd/ctxforge
./build/ctxforge serve --port "$port" &
backend=$!

cleanup() {
	kill "$backend" 2>/dev/null || true
	wait "$backend" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# UI: Vite with live reload, pointed at the backend port.
cd web
CTXFORGE_API_PORT="$port" npm run dev
