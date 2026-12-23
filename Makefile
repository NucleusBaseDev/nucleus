# One build entry point. `make build` = Vite build into the embed dir, then a
# static Go binary with the version stamped from the git tag.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GO      ?= go
NPM     ?= npm
# Extra flags for `playwright install`; CI and fresh Linux hosts set --with-deps.
PLAYWRIGHT_INSTALL_FLAGS ?=
# Which Playwright projects `make e2e` runs (empty: all of them) and the
# browsers they need; CI runs one engine per job.
E2E_PROJECTS ?=
E2E_BROWSERS ?= chromium firefox webkit
DIST    := internal/adapter/http/dist
BIN     := bin/nucleus

export CGO_ENABLED := 0
export GOTOOLCHAIN := auto

.PHONY: all web build test lint e2e

all: build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	cd web && $(NPM) ci
	@touch $@

web: web/node_modules/.package-lock.json
	cd web && $(NPM) run build
	@touch $(DIST)/.gitkeep

build: web
	$(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/nucleus

test: web/node_modules/.package-lock.json
	$(GO) test ./...
	cd web && $(NPM) test

lint: web/node_modules/.package-lock.json
	$(GO) mod tidy -diff
	$(GO) vet ./...
	$(GO) run ./tools/dev go-lint
	@out=$$(gofmt -l cmd internal tools); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) run ./tools/dev sync-skills --check
	$(GO) run ./tools/dev private-details
	cd web && npx oxlint --deny-warnings
	cd web && npx stylelint "src/**/*.css"
	cd web && $(NPM) run typecheck

# Playwright (desktop, phone-touch, firefox, webkit) against the binary from
# `make build`.
e2e: web/node_modules/.package-lock.json
	@test -x $(BIN) || { echo "$(BIN) missing: run make build first"; exit 1; }
	cd web && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) $(E2E_BROWSERS)
	cd web && npx playwright test $(addprefix --project=,$(E2E_PROJECTS))
