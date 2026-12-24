#!/bin/sh
# `make kill`: reclaim the ports this development workflow binds — the API, Web
# and e2e ports — so an interrupted `make dev`, `make e2e` or `ctxforge serve`
# can start again without a "port already in use" error.
#
# It is port-scoped, not name-scoped: whatever listens on those ports is stopped,
# with one exception — anything Docker owns is left alone, because Docker
# publishes container ports through its own forwarders and freeing our
# development ports must never disturb it. This script never stops Docker, never
# touches the Qdrant container or its port, and deliberately does not run
# `docker compose down`. A name pass for air, the dev binary and the Vite server
# follows, for a process that was started but has not bound its port yet.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

# Which project owns the ports: the same argument `make dev` takes, else this
# repository. Its ctxforge.config.json names the ports; the built-in defaults
# match internal/config.
project="${1:-$root}"
case "$project" in
	/*) ;;
	*) project="$root/$project" ;;
esac
cfg="$project/ctxforge.config.json"

# read_port KEY DEFAULT — print the configured port, else the default. It never
# reads the "qdrant" block: that port belongs to the database, not the workflow.
read_port() {
	CTXFORGE_CFG="$cfg" KEY="$1" DEF="$2" node -e '
		const fs = require("fs");
		let v;
		try { v = JSON.parse(fs.readFileSync(process.env.CTXFORGE_CFG, "utf8"))[process.env.KEY]; } catch {}
		process.stdout.write(String(v || process.env.DEF));
	' 2>/dev/null || printf '%s' "$2"
}

api_port=$(read_port port 7717)
web_port=$(read_port webPort 5173)
e2e_port=$(read_port e2ePort 7718)

stopped=0

# kill_port PORT LABEL — stop every process listening on PORT, except Docker's.
kill_port() {
	if [ -z "$1" ]; then
		return 0
	fi
	if ! command -v lsof >/dev/null 2>&1; then
		return 0
	fi
	for pid in $(lsof -nP -iTCP:"$1" -sTCP:LISTEN -t 2>/dev/null || true); do
		if [ "$pid" = "$$" ]; then
			continue
		fi
		cmd=$(ps -o command= -p "$pid" 2>/dev/null || true)
		case "$cmd" in
		*docker* | *vpnkit* | *qemu*)
			echo "left port $1 alone (pid $pid): it belongs to Docker"
			continue
			;;
		esac
		kill "$pid" 2>/dev/null || true
		echo "freed port $1 ($2, pid $pid)"
		stopped=1
	done
}

kill_port "$api_port" "ctxforge server"
kill_port "$web_port" "vite dev server"
kill_port "$e2e_port" "e2e server"

# Name pass: the air watcher rebuilds and restarts the server it supervises, so
# stopping only the child would let it come back; and the Vite server can be
# alive before it has bound its port.
if pkill -f 'air -- serve' 2>/dev/null; then
	echo "stopped air (backend watcher)"
	stopped=1
fi
if pkill -f 'build/ctxforge serve' 2>/dev/null; then
	echo "stopped ctxforge dev server"
	stopped=1
fi
if pkill -f 'node.*vite' 2>/dev/null; then
	echo "stopped vite dev server"
	stopped=1
fi

if [ "$stopped" -eq 0 ]; then
	echo "No Context Forge development processes to stop."
fi
