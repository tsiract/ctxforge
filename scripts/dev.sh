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
# Which project the backend points at:
#   * `make dev PROJECT=/path` — serve that directory, no question asked;
#   * otherwise, at an interactive terminal, ask which project to serve, with
#     this repository as the default (press Enter to accept it). Developing the
#     UI against a real sample project is the common case, so silently serving
#     ctxforge itself is surprising;
#   * a non-interactive run (CI, a pipe) takes the default without prompting.
# The target project owns its own ctxforge.config.json, so the config travels
# with the project.
set -eu

# Always run from the repository root, wherever make was invoked.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

# Resolve the served project: an explicit argument, else ask at a terminal,
# else this repository.
project="${1:-}"
if [ -z "$project" ] && [ -t 0 ] && [ -t 2 ]; then
	printf 'Which project should the dev UI serve? [%s]: ' "$root" >&2
	read -r answer || answer=""
	project="$answer"
fi
[ -n "$project" ] || project="$root"
case "$project" in
	/*) ;;
	*) project="$root/$project" ;;
esac

# Reclaim this project's dev ports before starting, so an interrupted run does
# not fail with "port already in use". Qdrant and Docker are never touched.
sh "$root/scripts/kill.sh" "$project"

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

# Start the local Qdrant when the served project enables it. It is optional: a
# disabled vector index keeps the SQLite brute-force path, so this stays a
# no-op (and no Docker is required) unless the project opts in.
qdrant_enabled=$(CTXFORGE_CFG="$project/ctxforge.config.json" node -e 'const fs=require("fs");let e=false;try{e=!!(JSON.parse(fs.readFileSync(process.env.CTXFORGE_CFG,"utf8")).qdrant||{}).enabled}catch{};process.stdout.write(e?"1":"0")' 2>/dev/null || echo 0)
if [ "$qdrant_enabled" = "1" ]; then
	if command -v docker >/dev/null 2>&1; then
		echo "Starting Qdrant (docker compose up -d qdrant)..."
		docker compose up -d qdrant >/dev/null 2>&1 || echo "warning: could not start Qdrant; the server will degrade to SQLite" >&2
	else
		echo "warning: qdrant.enabled is set but docker is not installed; the server will degrade to SQLite" >&2
	fi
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

# UI: Vite with live reload, pointed at the backend port.
cd web
CTXFORGE_API_PORT="$port" npm run dev
