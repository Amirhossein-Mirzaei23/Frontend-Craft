# frontend-craft — build, test, release.
#
# The version comes from the plugin manifest by default, so the committed
# binary and the manifest cannot drift. `doctor` checks exactly that; a release
# built from a tag whose version differs from the manifest fails the check.

BINARY      := frontend-craft
PKG         := github.com/amirtlbyn/frontend-craft
CMD         := ./cmd/frontend-craft
HOSTOS      := $(shell go env GOOS)
HOSTARCH    := $(shell go env GOARCH)

VERSION     ?= $(shell sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' .claude-plugin/plugin.json | head -1)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE        ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS     := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.Date=$(DATE)

PLATFORMS   := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all build binaries test vet fmt fmt-check lint check doctor validate-evals release release-candidate clean

all: check

## build — the host binary into dist/. A local build is a development artifact
## and stays out of the committed release binaries in bin/.
build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-$(HOSTOS)-$(HOSTARCH) $(CMD)

## binaries — all four release platforms into bin/. These are committed on
## purpose: a plugin is a cloned directory, so the binary must be on disk.
binaries:
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		echo "building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' \
			-o bin/$(BINARY)-$$os-$$arch $(CMD) || exit 1; \
	done

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

## lint — the gate the project holds itself to. staticcheck is optional locally,
## mandatory in CI, which installs it.
lint: fmt-check vet
	@if command -v staticcheck >/dev/null 2>&1; then \
		staticcheck ./...; \
	else \
		echo "staticcheck not installed; skipping (CI installs it)"; \
	fi

check: fmt-check vet test build

## doctor — report the plugin's own wiring. This is the Phase 0 deliverable.
doctor: build
	./dist/$(BINARY)-$(HOSTOS)-$(HOSTARCH) doctor

validate-evals:
	go run ./evals -validate

runtime-package: binaries
	@mkdir -p dist
	npm pack --ignore-scripts --pack-destination dist

## release-candidate — build one immutable candidate directory and manifest.
## Qualification consumes this directory; publishing must not rebuild it.
release-candidate: binaries
	bun tests/release/build-candidate.ts

release:
	goreleaser release --clean

## clean — the release output only. The committed binaries in bin/ are not
## build artifacts; they are shipped with the plugin and stay in the tree.
clean:
	rm -rf dist
