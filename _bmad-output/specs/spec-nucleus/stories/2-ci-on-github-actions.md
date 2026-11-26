---
title: 'CI on GitHub Actions'
type: 'chore'
created: '2026-11-26'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Story 1's checks (lint, type checks, Go and front-end tests, the architecture test, the build, Playwright desktop and phone-touch) only run when someone runs `make` by hand, so a red tree can be committed unnoticed.

**Approach:** One GitHub Actions workflow, `.github/workflows/ci.yml`, that runs on every push to `main` and every pull request on `ubuntu-latest`, with Go from `go.mod` and Node 24, and runs `make lint`, `make test`, `make build` and `make e2e` (AD-26). No secrets. Latency tests in CI are coarse regression guards only; none exist yet, so none run. Pushing waits until the owner adds remote `origin`.

</frozen-after-approval>

## Implementation Notes
- Added `.github/workflows/ci.yml`: one `ubuntu-latest` job running `make lint`, `make test`, `make build`, `make e2e`; Go from `go.mod`, Node from `web/.nvmrc` (new, `24`); uploads the Playwright report on failure.
- `Makefile`: `PLAYWRIGHT_INSTALL_FLAGS` (CI sets `--with-deps` for Chromium's system libraries); `make lint` now also runs `go mod tidy -diff`.
- Action versions are the current majors (checkout/setup-go/setup-node/upload-artifact `@v7`), looked up from GitHub releases.
- Not yet run on GitHub: needs remote `origin`, which the owner adds when asked.

## Review Triage Log

- Latency comment on the wrong line, describing nothing that exists — low, real; moved to the Playwright step and worded as future. Patched.
- `cancel-in-progress` cancels runs on `main` — medium; two quick pushes would leave a commit without a result. Patched: cancel only on pull requests.
- Playwright browser not cached — low; speed only, and caching adds a step. Rejected.
- Node version not pinned in the repo — low; CI and local could drift. Patched: `web/.nvmrc` + `node-version-file`.
- `PLAYWRIGHT_INSTALL_FLAGS` undocumented — low; one comment. Patched.
- Report upload warns when an earlier step fails — low; one line. Patched: `if-no-files-found: ignore`.
- Actions on mutable major tags, no Dependabot — low; no secrets and `contents: read`; pinning and Dependabot add upkeep. Rejected.
- `go.mod`/`go.sum` drift unchecked — low; one line. Patched: `go mod tidy -diff` in `make lint`. gofmt scope is fine: all Go code lives in `cmd` and `internal`.
- No manual trigger — low; one line. Patched: `workflow_dispatch`. `merge_group` rejected: no merge queue.
- e2e depends on step order — low; `make e2e` already fails with a clear "run make build first". Rejected.
