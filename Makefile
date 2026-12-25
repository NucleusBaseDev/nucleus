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
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
DIST    := internal/adapter/http/dist
BIN     := bin/nucleus

export CGO_ENABLED := 0
export GOTOOLCHAIN := auto

.PHONY: all web build test coverage race vuln lint storybook e2e

all: build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	cd web && $(NPM) ci
	@touch $@

web: web/node_modules/.package-lock.json
	cd web && $(NPM) run build
	@touch $(DIST)/.gitkeep

build: web
	$(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/nucleus

# vitest opens the stories in Chromium.
test: web/node_modules/.package-lock.json
	$(GO) test ./...
	cd web && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	cd web && $(NPM) test

# The app's Go tests and vitest, with coverage: fails below .coverage.json.
coverage: web/node_modules/.package-lock.json
	$(GO) run ./tools/dev coverage

# -short leaves out the timing tests, which fail under the detector's
# overhead. The detector needs cgo and a C compiler.
race:
	CGO_ENABLED=1 $(GO) test -race -short -timeout 25m ./...

# govulncheck asks the first go in PATH for its version, outside this module:
# an older one there makes it refuse the standard library.
vuln:
	PATH="$$($(GO) env GOROOT)/bin:$$PATH" go run $(GOVULNCHECK) ./...

lint: web/node_modules/.package-lock.json
	$(GO) mod tidy -diff
	$(GO) vet ./...
	$(GO) run ./tools/dev go-lint
	$(GO) run ./tools/dev quarantine
	@out=$$(gofmt -l cmd internal tools); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) run ./tools/dev sync-skills --check
	$(GO) run ./tools/dev api-types --check
	$(GO) run ./tools/dev licences --check
	$(GO) run ./tools/dev private-details
	cd web && npx oxlint --deny-warnings
	cd web && npx stylelint "src/**/*.css"
	cd web && node scripts/check-stories.ts
	cd web && $(NPM) run typecheck

# Storybook as static files, in web/storybook-static: never in the binary.
# `make test` opens every story; this shows that Storybook can build them.
storybook: web/node_modules/.package-lock.json
	cd web && $(NPM) run build-storybook

# Playwright (desktop, phone-touch, firefox, webkit) against the binary from
# `make build`. dev quarantine then decides from the JSON report: a test that
# passed only on retry fails unless .flaky-quarantine.txt lists it.
e2e: web/node_modules/.package-lock.json
	@test -x $(BIN) || { echo "$(BIN) missing: run make build first"; exit 1; }
	cd web && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) $(E2E_BROWSERS)
	@rm -f test-results/e2e.json
	@code=0; (cd web && NUCLEUS_E2E_OUT=../test-results npx playwright test $(addprefix --project=,$(E2E_PROJECTS))) || code=$$?; \
		$(GO) run ./tools/dev quarantine --report test-results/e2e.json --exit $$code
