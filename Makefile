.PHONY: dev kill check build test lint release clean
GO ?= go

dev:
	$(MAKE) kill
	$(MAKE) check
	$(MAKE) build

# The current workflow starts no background processes.
kill:
	@echo 'No Context Forge development processes to stop.'

check: lint test

build:
	mkdir -p build
	$(GO) build -trimpath -o build/ctxforge ./cmd/ctxforge

test:
	$(GO) test ./...

lint:
	@test -z "$$($(GO)fmt -l $$(find cmd internal skills -name '*.go'))" || (echo 'Run gofmt'; exit 1)
	$(GO) vet ./...

release:
	mkdir -p build/release
	@set -e; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${target%/*}; arch=$${target#*/}; suffix=''; [ "$$os" != windows ] || suffix='.exe'; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -o build/release/ctxforge-$$os-$$arch$$suffix ./cmd/ctxforge; \
	done

clean:
	rm -rf build
