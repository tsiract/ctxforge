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
#
# Which project the backend points at is an argument: `make dev PROJECT=/path`
# serves that directory; with no argument it serves the ctxforge repository
# itself (the default when you develop ctxforge's own UI). The target project
# owns its own ctxforge.config.json, so the config travels with the project.
set -eu

# Always run from the repository root, wherever make was invoked.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

# Resolve the served project: an explicit argument, else the ctxforge repo.
project="${1:-$root}"
case "$project" in
	/*) ;;
	*) project="$root/$project" ;;
esac

# The API port is owned by the served project's ctxforge.config.json (gitignored;
# `ctxforge init` writes it). CTXFORGE_API_PORT overrides it for one run.
port="${CTXFORGE_API_PORT:-}"
if [ -z "$port" ]; then
	port=$(CTXFORGE_CFG="$project/ctxforge.config.json" node -e 'const fs=require("fs");let p;try{p=JSON.parse(fs.readFileSync(process.env.CTXFORGE_CFG,"utf8")).port}catch{};process.stdout.write(String(p||7717))' 2>/dev/null || echo 7717)
fi

if ! command -v air >/dev/null 2>&1; then
	echo "air is not installed. Run 'make tools' first." >&2
	exit 1
fi

# Backend: air rebuilds and restarts the server; the extra args after `--` are
# passed straight to the binary, so the port and the served project are honoured.
mkdir -p build
air -- serve --port "$port" "$project" &
backend=$!

cleanup() {
	kill "$backend" 2>/dev/null || true
	wait "$backend" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# Wait until the backend accepts connections before starting the UI. air builds
# and runs the server on its first pass (and again on every rebuild), so starting
# Vite first leaves a window where the proxy dials a port nothing is listening on
# yet — the "http proxy error: /api/session ECONNREFUSED" seen on first load.
printf 'Waiting for the backend on port %s ' "$port"
i=0
while ! CTXFORGE_WAIT_PORT="$port" node -e 'const net=require("net");const s=net.connect(Number(process.env.CTXFORGE_WAIT_PORT),"127.0.0.1");s.on("connect",()=>{s.end();process.exit(0)});s.on("error",()=>process.exit(1))' 2>/dev/null; do
	i=$((i + 1))
	if [ "$i" -ge 240 ]; then
		printf '\n'
		echo "Backend did not become ready on port $port; starting the UI anyway." >&2
		break
	fi
	printf '.'
	sleep 0.5
done
echo 'ready.'

# UI: Vite with live reload, pointed at the backend port.
cd web
CTXFORGE_API_PORT="$port" npm run dev
