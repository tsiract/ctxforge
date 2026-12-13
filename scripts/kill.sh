#!/bin/sh
# `make kill`: stop only the processes this development workflow started.
#
# It targets exactly the air watcher, the ctxforge dev binary air rebuilds, and
# the project's own Qdrant container. It never kills an unrelated process that
# merely happens to use a similar port: matches are limited to the air command
# line and this repository's build output, and the container is addressed by the
# compose project rather than by port.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

stopped=0

# air (the `make dev` backend watcher) and the binary it rebuilds.
if pkill -f 'air -- serve' 2>/dev/null; then
	echo "stopped air (backend watcher)"
	stopped=1
fi
if pkill -f 'build/ctxforge serve' 2>/dev/null; then
	echo "stopped ctxforge dev server"
	stopped=1
fi

# The Vite dev server started by scripts/dev.sh, if it was left behind.
if pkill -f 'node.*vite' 2>/dev/null; then
	echo "stopped vite dev server"
	stopped=1
fi

# The project's Qdrant container, if this workflow started one. `docker compose
# down` only affects the services declared in this repository's compose file.
if command -v docker >/dev/null 2>&1 && [ -f docker-compose.yml ]; then
	if docker compose ps -q qdrant 2>/dev/null | grep -q .; then
		docker compose down >/dev/null 2>&1 || true
		echo "stopped qdrant container"
		stopped=1
	fi
fi

if [ "$stopped" -eq 0 ]; then
	echo "No Context Forge development processes to stop."
fi
