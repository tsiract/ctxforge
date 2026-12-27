.PHONY: install dev ctxforge kill check gate build build-go web web-dev web-test web-coverage e2e contributor test lint lint-web audit-web fmt deadcode vuln tools release clean qdrant-up qdrant-down
GO ?= go
NPM ?= npm

# The toolchain `make install`/`make tools` builds lands in directories that are
# not necessarily on the caller's PATH: the pinned Go tools go into GOBIN
# (($(go env GOPATH)/bin unless GOBIN is set) and, when Node comes from nvm, npm
# lives under ~/.nvm. Two things make the gates work in the same shell that ran
# `make install`, before the terminal is reopened:
#   * the Go tools are invoked by absolute path, because GNU Make execs a simple
#     command (one with no shell metacharacter) directly and that lookup does not
#     see a PATH the makefile exported; and
#   * PATH is exported with both directories prepended, so the recipes that do
#     go through the shell — and the scripts they call (dev.sh, kill.sh) — find
#     npm, node and air.
GOBIN := $(shell $(GO) env GOBIN 2>/dev/null)
ifeq ($(strip $(GOBIN)),)
GOBIN := $(shell $(GO) env GOPATH 2>/dev/null)/bin
endif
NVM_NODE_BIN := $(lastword $(sort $(wildcard $(HOME)/.nvm/versions/node/*/bin)))
export PATH := $(GOBIN):$(if $(NVM_NODE_BIN),$(NVM_NODE_BIN):)$(PATH)

# Release identity: stamp the git ref (the tag when HEAD is tagged, otherwise the
# branch) and the short commit hash into the binary so `ctxforge --version`
# reports the exact build it came from, e.g. "main-1a2b3c4".
GIT_HASH := $(shell git rev-parse --short HEAD 2>/dev/null)
GIT_REF := $(shell git describe --tags --exact-match 2>/dev/null || git rev-parse --abbrev-ref HEAD 2>/dev/null)
VERSION_PKG := github.com/tsiract/ctxforge/internal/cli
LDFLAGS := -X $(VERSION_PKG).buildRef=$(GIT_REF) -X $(VERSION_PKG).buildHash=$(GIT_HASH)

GOLANGCI_LINT ?= $(GOBIN)/golangci-lint
DEADCODE ?= $(GOBIN)/deadcode
GOVULNCHECK ?= $(GOBIN)/govulncheck
AIR ?= $(GOBIN)/air

# Quality-gate tools, pinned for deterministic results. `make tools` installs
# exactly these versions into GOBIN ($(go env GOPATH)/bin by default).
# golangci-lint must be recent enough to analyse a go1.26 module; v2.1.6 was
# built with go1.24 and refuses the module's Go version. `lint` runs gosec as
# one of its linters, so no separate security binary is needed. `air` powers
# the backend hot-reload in `make dev`.
TOOLS := \
	github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 \
	golang.org/x/tools/cmd/deadcode@v0.54.0 \
	golang.org/x/vuln/cmd/govulncheck@v1.11.0 \
	github.com/air-verse/air@v1.61.7

# Prepare this machine for the development workflow. Detects what is already
# installed and installs only what is missing: git, make and curl (the workflow
# itself), Go (the binary and the pinned tools), Node.js + npm via nvm (the
# Svelte UI), tesseract (the default image→text OCR engine) and — optionally —
# Docker + Compose (a local Qdrant). It is idempotent, never upgrades what it
# did not install, and never runs project code. Docker is optional: the default
# retrieval path uses SQLite. The local LLM and the paid vision OCR are
# configured in the app, not installed here.
#   make install
install:
	@sh scripts/install.sh

# Development: run the ctxforge backend (serve) and the Vite UI together with
# live reload. Ctrl+C stops both. This is how you develop the tooling UI; the
# `ctxforge` binary itself is the distribution artifact that runs `ctxforge
# serve` alone.
#
# PROJECT selects which project the backend serves (and whose
# ctxforge.config.json owns the port). With PROJECT set, `dev` serves that
# directory silently; with no PROJECT it asks at a terminal, defaulting to this
# repository (press Enter), and falls back to this repository when not
# interactive:
#   make dev                       # serve ctxforge itself (the default)
#   make dev PROJECT=/path/to/app  # develop the UI against another project
#
# `dev` always reclaims the served project's dev ports first (scripts/kill.sh,
# which never touches Docker or Qdrant), then starts the services the served
# project needs: when its ctxforge.config.json enables qdrant, docker compose
# brings Qdrant up; otherwise only the backend and the Vite UI start.
dev:
	@sh scripts/dev.sh $(PROJECT)

# Run a ctxforge command straight from source, exactly like the built binary:
#   make ctxforge ARGS="extract --tag laravel"
#   make ctxforge ARGS="version"
ctxforge:
	$(GO) run ./cmd/ctxforge $(ARGS)

# Reclaim the ports this development workflow binds — the API, Web and e2e ports
# from the served project's ctxforge.config.json — so an interrupted `make dev`,
# `make e2e` or `ctxforge serve` can start again without a "port already in use"
# error. It is port-scoped, but never touches Docker or the Qdrant container:
# Docker's port forwarders and Qdrant are left running, and it never runs
# `docker compose down`. Pass PROJECT= to target another project's ports.
#   make kill                      # free ctxforge's own ports
#   make kill PROJECT=/path/to/app # free another project's ports
kill:
	@sh scripts/kill.sh $(PROJECT)

# Start / stop the local Qdrant from docker-compose.yml (persistent storage
# under .qdrant/, gitignored). Qdrant is optional: with "qdrant": {"enabled":
# true} in ctxforge.config.json the server uses it, otherwise it uses SQLite.
qdrant-up:
	docker compose up -d qdrant
	@echo 'Qdrant gRPC on 127.0.0.1:6334; set "qdrant": {"enabled": true} in ctxforge.config.json'

qdrant-down:
	docker compose down

# Everyday gate: static checks (Go + TypeScript) + Go tests + frontend unit tests.
check: lint lint-web test web-test

# Full quality gate: static checks, dead code, vulnerabilities, Go tests and
# frontend unit tests. `lint` runs gosec (the Go SAST gate); `lint-web` runs the
# type-aware ESLint, Prettier and svelte-check checks for the frontend.
gate: lint deadcode vuln lint-web test web-test

# The Go binary embeds internal/webui/dist, so the UI is built first.
build: web build-go

build-go:
	mkdir -p build
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/ctxforge ./cmd/ctxforge

# Build the Svelte UI into internal/webui/dist for embedding.
web:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) run build

# Run the Vite dev server alone (the backend is `ctxforge serve`, which reads
# its host/port from the shared root ctxforge.config.json). `make dev` runs both
# this and the backend together; use this only when the backend already runs
# elsewhere.
web-dev:
	cd web && $(NPM) run dev

# Interactive: ask which AI tool you use, install the ctxforge-analyze skill for
# it, and keep that tool's directory out of version control.
contributor:
	@sh scripts/contributor.sh

# Install the pinned quality-gate tools into GOBIN.
tools:
	@for t in $(TOOLS); do echo "go install $$t"; $(GO) install $$t || exit 1; done

test:
	$(GO) test ./...

# Run frontend unit tests (Vitest + jsdom + @testing-library/svelte).
web-test:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) run test

# Run frontend unit tests with coverage report.
web-coverage:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) run test:coverage

# Run Playwright e2e tests against the embedded SPA + real API. Builds the Go
# binary and starts `ctxforge serve` on the shared ctxforge.config.json e2ePort
# (set CTXFORGE_E2E_PORT to override). Requires `npx playwright install` once.
e2e:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) run e2e

# Format the Go tree in place (gofmt + gofumpt + goimports, per .golangci.yml).
fmt:
	$(GOLANGCI_LINT) fmt

# Static analysis (Go): gofmt/gofumpt/goimports, govet, staticcheck, errcheck,
# unused, misspell and gosec (security/SAST), configured in .golangci.yml.
lint:
	$(GOLANGCI_LINT) run ./...

# Static analysis (frontend): type-aware ESLint (with the security rules),
# Prettier formatting and svelte-check type checking. Deterministic — it uses
# the committed eslint.config.js / .prettierrc.json / tsconfig.json, and fails
# on any finding.
lint-web:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) run lint
	cd web && $(NPM) run format:check
	cd web && $(NPM) run check

# Dependency audit (frontend): fail on high or critical advisories from the npm
# advisory database. Kept out of `gate` because it needs network access; CI runs
# it on every change.
audit-web:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) ci --no-audit --no-fund; fi
	cd web && $(NPM) audit --audit-level=high

# Report functions that are unreachable from the CLI and MCP entry points.
# -test counts test-only helpers (e.g. Server.Local, cli.Run) as reachable.
# Some npm packages ship a Go helper under web/node_modules (e.g. flatted); it is
# frontend JavaScript tooling, not our source, so it is excluded from the scan —
# otherwise the gate reports dead code in a third-party dependency.
deadcode:
	$(DEADCODE) -test $$($(GO) list ./... | grep -v '/web/node_modules/')

# Scan for reachable vulnerabilities in the module graph.
vuln:
	$(GOVULNCHECK) ./...

release: web
	mkdir -p build/release
	@set -e; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${target%/*}; arch=$${target#*/}; suffix=''; [ "$$os" != windows ] || suffix='.exe'; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/release/ctxforge-$$os-$$arch$$suffix ./cmd/ctxforge; \
	done

clean:
	rm -rf build web/node_modules
