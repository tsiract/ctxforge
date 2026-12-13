.PHONY: dev ctxforge kill check build build-go web web-dev contributor test lint fmt deadcode vuln tools release clean
GO ?= go
NPM ?= npm
GOLANGCI_LINT ?= golangci-lint
DEADCODE ?= deadcode
GOVULNCHECK ?= govulncheck

# Quality-gate tools, pinned for deterministic results. `make tools` installs
# exactly these versions into GOBIN ($(go env GOPATH)/bin by default).
# golangci-lint must be recent enough to analyse a go1.26 module; v2.1.6 was
# built with go1.24 and refuses the module's Go version.
TOOLS := \
	github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 \
	golang.org/x/tools/cmd/deadcode@v0.54.0 \
	golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Development: run the ctxforge backend (serve) and the Vite UI together with
# live reload. Ctrl+C stops both. This is how you develop the tooling UI; the
# `ctxforge` binary itself is the distribution artifact that runs `ctxforge
# serve` alone.
dev:
	@sh scripts/dev.sh

# Run a ctxforge command straight from source, exactly like the built binary:
#   make ctxforge ARGS="extract --tag laravel"
#   make ctxforge ARGS="version"
ctxforge:
	$(GO) run ./cmd/ctxforge $(ARGS)

# The current workflow starts no background processes.
kill:
	@echo 'No Context Forge development processes to stop.'

# Everyday gate: static checks + tests.
check: lint test

# Full quality gate: static checks, dead code, vulnerabilities and tests.
gate: lint deadcode vuln test

# The Go binary embeds internal/webui/dist, so the UI is built first.
build: web build-go

build-go:
	mkdir -p build
	$(GO) build -trimpath -o build/ctxforge ./cmd/ctxforge

# Build the Svelte UI into internal/webui/dist for embedding.
web:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) install --no-audit --no-fund; fi
	cd web && $(NPM) run build

# Run the Vite dev server alone (the backend is `ctxforge serve` on :7717).
# `make dev` runs both this and the backend together; use this only when the
# backend already runs in another terminal.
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

# Format the Go tree in place (gofmt + gofumpt + goimports, per .golangci.yml).
fmt:
	$(GOLANGCI_LINT) fmt

# Static analysis: gofmt/gofumpt/goimports, govet, staticcheck, errcheck, unused
# and misspell, configured in .golangci.yml.
lint:
	$(GOLANGCI_LINT) run ./...

# Report functions that are unreachable from the CLI and MCP entry points.
# -test counts test-only helpers (e.g. Server.Local, cli.Run) as reachable.
deadcode:
	$(DEADCODE) -test ./...

# Scan for reachable vulnerabilities in the module graph.
vuln:
	$(GOVULNCHECK) ./...

release: web
	mkdir -p build/release
	@set -e; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${target%/*}; arch=$${target#*/}; suffix=''; [ "$$os" != windows ] || suffix='.exe'; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -o build/release/ctxforge-$$os-$$arch$$suffix ./cmd/ctxforge; \
	done

clean:
	rm -rf build web/node_modules
