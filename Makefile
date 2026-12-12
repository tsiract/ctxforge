.PHONY: dev kill check build build-go web web-dev contributor test lint release clean
GO ?= go
NPM ?= npm

dev:
	$(MAKE) kill
	$(MAKE) check
	$(MAKE) build

# The current workflow starts no background processes.
kill:
	@echo 'No Context Forge development processes to stop.'

check: lint test

# The Go binary embeds internal/webui/dist, so the UI is built first.
build: web build-go

build-go:
	mkdir -p build
	$(GO) build -trimpath -o build/ctxforge ./cmd/ctxforge

# Build the Svelte UI into internal/webui/dist for embedding.
web:
	@if [ ! -d web/node_modules ]; then echo 'Installing web dependencies...'; cd web && $(NPM) install --no-audit --no-fund; fi
	cd web && $(NPM) run build

# Run the Vite dev server (proxies /api to ctxforge dev on :7717).
web-dev:
	cd web && $(NPM) run dev

# Interactive: ask which AI tool you use, install the ctxforge-analyze skill for
# it, and keep that tool's directory out of version control.
contributor:
	@sh scripts/contributor.sh

test:
	$(GO) test ./...

lint:
	@test -z "$$($(GO)fmt -l $$(find cmd internal skills -name '*.go'))" || (echo 'Run gofmt'; exit 1)
	$(GO) vet ./...

release: web
	mkdir -p build/release
	@set -e; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${target%/*}; arch=$${target#*/}; suffix=''; [ "$$os" != windows ] || suffix='.exe'; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -o build/release/ctxforge-$$os-$$arch$$suffix ./cmd/ctxforge; \
	done

clean:
	rm -rf build web/node_modules
