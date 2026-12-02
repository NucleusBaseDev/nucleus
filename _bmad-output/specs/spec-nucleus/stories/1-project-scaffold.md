---
title: 'Project scaffold'
type: 'feature'
created: '2026-11-26'
status: 'done'
baseline_commit: 'fef30aae3b38b4a7d749b198b863adc56d6237d7'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** There is no code yet. Every later story needs the one binary, the embedded web app, the single write path and the storage layout the spine fixes, or each story will invent its own.

**Approach:** Create the Go module and `cmd/nucleus` (`serve`, `version`), a Vite React-TS app in `web/` embedded into the binary, `pipeline.Dispatch` with its command registry and org/instance step tables, `store/sqlite` with `instance.db` plus per-org files, and a Go architecture test that fails on any import edge not in the spine's diagram (AD-1..AD-3, AD-26, AD-27).

## Boundaries & Constraints

**Always:**
- Source tree exactly as spine §Source tree; packages are short lowercase nouns.
- `database/sql` and `modernc.org/sqlite` imported only under `internal/store/sqlite`. `pipeline` never imports a domain module.
- Every SQLite file: `journal_mode=WAL`, `synchronous=FULL`, `foreign_keys=ON`, `busy_timeout`; one write connection serialized with `BEGIN IMMEDIATE`; a small read pool; org files open on first use, close after idle, `cache_size` capped.
- `Dispatch` opens one transaction on `cmd.File()` and never writes a second file (AD-2). Handlers are invoked only by `Dispatch`.
- Idempotency (AD-13): result + payload hash stored per `command_id` in the command's file; replay returns the stored result; mismatched hash returns `validation`.
- Errors use the AD-18 `{code, message, details}` shape and code set.
- `CGO_ENABLED=0`; `go.mod` says `go 1.27.4` (GOTOOLCHAIN=auto fetches it); lockfile committed. Logs: `log/slog` JSON, one line per dispatched command with the fields in Conventions.
- Startup config from flags/env only: data dir, listen address, memory limit (`GOMEMLIMIT`).

**Never:**
- No domain features (users, sign-in, KB, issues), no SSE, no MCP, no HTTPS/autocert — later stories.
- No external network calls at runtime; no CDN assets in the web app.
- No global `fetch` outside `web/src/data` (oxlint); no literal colors outside `web/src/ui/tokens.css` (stylelint).

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| First start | empty data dir | creates `data/instance.db`, `data/orgs/`, runs migrations, serves on `127.0.0.1:7070` | N/A |
| Health | `GET /healthz` | `200 {"status":"ok"}` | N/A |
| App route | `GET /`, `GET /o/x/page/y` | embedded `index.html` (SPA fallback) | unknown `/api/*` → `404` AD-18 JSON `not_found` |
| Dispatch org cmd | registered org command | step order per AD-1 org table, one commit on that org file | handler error → rollback, nothing stored |
| Replay | same `command_id`, same payload | stored result, handler not re-run | N/A |
| Mismatched replay | same `command_id`, different payload | `validation` | N/A |
| Unregistered | command name not in registry | `validation` | N/A |
| Denied | `access.Can` false | `forbidden`/`not_found` per AD-4 | handler not run |
| Bad import | a package adds a forbidden edge | architecture test fails naming the edge | N/A |

**Decisions:** Go module path is `github.com/NucleusBaseDev/nucleus` (owner's future remote). Spec kept whole at ~1,650 tokens (owner choice).

</frozen-after-approval>

## Code Map

- Repo has no code yet; only `_bmad*`, `.claude`, `.agents`, `.gitignore`. Nothing existing to reuse or preserve.
- Spine `ARCHITECTURE-SPINE.md` lines 24–67 (layers + import diagram = the architecture test's edge table), 71–105 (AD-1..AD-3), 349–370 (AD-26, AD-27), 462–508 (conventions, stack versions), 583–603 (source tree).

## Tasks & Acceptance

**Execution:**
- [x] `go.mod`, `Makefile` -- module, pinned deps; targets `web`, `build` (Vite → `internal/adapter/http/dist`, then `go build`, version from git tag), `test`, `lint`, `e2e` -- one build entry point.
- [x] `cmd/nucleus/main.go` -- `serve` and `version` subcommands, flags/env (`--data`/`NUCLEUS_DATA_DIR`, `--listen`/`NUCLEUS_LISTEN`, `--memory-limit`/`NUCLEUS_MEMORY_LIMIT`), graceful shutdown, `data/.lock` -- binary shell.
- [x] `internal/pipeline/` -- `Command` interface (File, Target, Action, Affects, MutatesItem, History, Inverse, Audit), registry with minimum role per command, `Dispatch` with both step tables; steps not yet backed by a module (guards, revision, versions, outbox, activity, derived) are explicit no-op hook interfaces in their table position -- AD-1.
- [x] `internal/access/` -- `Actor`, roles, `Can(actor, action, target)` with root bypass only -- AD-4/AD-5 seam; real grants arrive with story 5.
- [x] `internal/store/sqlite/` -- file manager (instance + per-org, pragmas, writer/reader pools, idle close), embedded migrations per file kind, `command_results` table in both, `org_registry` in instance, implements pipeline ports -- AD-3, AD-27.
- [x] `internal/adapter/http/` -- ServeMux, `/healthz`, `/api/v1` 404 JSON, embedded `dist/` with SPA fallback, request id + panic recovery -- thin adapter.
- [x] `web/` -- Vite React-TS app (React, TanStack Query/Router, radix-ui, motion per spine), placeholder shell, `src/data/client.ts` (only `fetch`), `src/ui/tokens.css`, oxlint + stylelint rules, Vite proxy for `/api`, `/mcp`, `/events`, `/healthz`, vitest -- client skeleton.
- [x] `web/playwright.config.ts`, `web/e2e/smoke.spec.ts` -- `desktop` and `phone-touch` projects against the built binary -- AD-26.
- [x] `internal/archtest/arch_test.go` -- loads the import graph, fails on any edge outside the spine diagram and on `database/sql` outside `store/sqlite` -- AD-26.
- [x] Tests: `pipeline` (step order, replay, mismatch, unregistered, denied, rollback, one-file), `store/sqlite` (pragmas set, org file opened lazily and closed on idle, migrations idempotent), `adapter/http` (healthz, SPA fallback, api 404).

**Acceptance Criteria:**
- Given a clean checkout, when `make build` runs, then one static binary embeds the web app and `./bin/nucleus version` prints the version.
- Given the binary running, when Playwright runs, then the smoke test passes in both `desktop` and `phone-touch`.
- Given a test that adds `internal/kb` → `internal/store/sqlite`, when the architecture test runs, then it fails naming that edge.

## Design Notes

Ports without `database/sql`: `pipeline.Store` opens a `pipeline.Tx` for a `FileRef`. `Tx` exposes idempotency methods and `Port(key) any`; `store/sqlite` registers a factory per module key, and a module type-asserts to its own port interface. Domain modules thus get SQL behind interfaces they define, and `pipeline` stays domain-free.

## Verification

**Commands:**
- `make lint` -- go vet, oxlint, stylelint, `tsc --noEmit` clean
- `make test` -- Go tests (incl. architecture test) and vitest pass
- `make build && make e2e` -- binary builds; Playwright desktop + phone-touch pass

## Implementation Notes

- **Extra import edge `main -> store/sqlite`.** The spine diagram shows no arrow from `cmd/nucleus` to storage, but someone has to open the store. `main` is treated as the composition root, and the architecture test allows this one edge. All other edges are exactly the diagram's arrows. PORT and "module query interfaces" are read as imports of `pipeline` or a domain module.
- **The architecture test checks diagram edges on non-test imports only.** The `database/sql` / `modernc.org/sqlite` ban covers test files too. Reason: `store/sqlite`'s Dispatch integration test needs `access.Actor`, and that edge exists only in test code. Packages not in the spine source tree fail the test. AC3 was confirmed by adding a real `internal/kb/kb.go` that imports `store/sqlite`: the test failed naming `internal/kb -> internal/store/sqlite`.
- **`access` types live in `access`.** `pipeline.Command.Target()` returns an `access.Target`. `Dispatch` builds an `access.Action{Name, MinRole}` from the registry, so `pipeline` -> `access` is the only direction.
- **Idempotency.** The payload hash includes the command name, actor identity and kind, and canonical re-marshalled command JSON, so whitespace and key order do not count as a mismatch. The lookup precedes authorization, but a matching replay is returned only after current authorization and actor-kind checks; revoked access cannot retrieve a stored result. A replay never runs the handler again.
- **Org files.** `Begin` on a missing org file returns `not_found`; org ids must be lowercase UUIDs, which keeps them from naming paths. `CreateOrgFile` (the first AD-2 step of create org) creates and migrates the file plus `orgs/<id>/files/`. Registry rows and startup reconciliation are left to the org story.
- **Schema version is `PRAGMA user_version`.** A file newer than the binary returns `unavailable` (AD-21).
- **Panics return HTTP 500 with code `unavailable`.** AD-18 has no internal-error code.
- **`make build` runs `vite build` with `emptyOutDir`, then re-creates `dist/.gitkeep`.** The binary is stamped from `git describe --tags --always --dirty`; with no tags yet, that is the commit hash.
- **Tuning defaults (deferred numbers):** idle close 5m, `cache_size` 2 MiB, read pool 4, `busy_timeout` 5s.

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | blind, edge, vg | Replay by a different actor returns the stored result with no access check | medium | `dispatch.go` lookup precedes `Can`, as AD-1 orders; hash covers name+payload only | patch: actor in payload hash |
| 2 | blind, vg | Non-`*Error` cause never logged | medium | deferred log has only `outcome`; `AsError` discards the cause | patch |
| 3 | blind | Missing `/missing.js` gets 200 index.html | medium | `spa()` falls back for any path; stale hashed assets after deploy become MIME errors | patch |
| 4 | blind | TS `strict` missing | medium | no `strict` in `web/tsconfig*.json` | patch |
| 5 | blind | Build output and test artifacts not ignored | false | root `.gitignore` (baseline commit) ignores `bin/`, `dist/*` with `!.gitkeep`, `test-results/`, `playwright-report/` | reject |
| 6 | blind | `syscall.Flock` breaks Windows | false | spine build targets are linux/amd64, linux/arm64, darwin/arm64 only | reject |
| 7 | blind | `serve -h` exits 1 | low | `flag.ErrHelp` reaches `run` as an error; direct correction | patch |
| 8 | blind, edge | `parseBytes` overflow | low | real, but needs absurd input; fix adds a guard | reject |
| 9 | blind, edge | No `IdleTimeout`; second signal can't force exit | low | only `ReadHeaderTimeout` set; `stop()` deferred only; both one-line | patch |
| 10 | blind | Manager mutex held during org open/migrate | low | real; few orgs in v0; per-entry guard adds complexity | reject |
| 11 | blind | `Manager.Read` gives no consistent snapshot | medium | `fn` gets a bare `*sql.Conn` (`manager.go:139`); multi-query reads will diverge in module queries | patch |
| 12 | blind | `MutatesItem`/`History` unused | low | declared per AD-1/AD-11 for later steps; checking them adds branches | reject |
| 13 | blind | No test that every code maps to an HTTP status | low | map is complete today; a loop test is a direct addition | patch |
| 14 | blind, edge | Panic after a partial write corrupts the response | low | no handler writes before panicking yet; wrapper adds complexity | reject |
| 15 | blind | No security headers | low | AD-33 envelope belongs to the sign-in/HTTPS stories; localhost only, no cookies yet | reject |
| 16 | blind | Light theme unreachable; Shell `ok` ignores `data.status` | low | placeholder shell, replaced by later stories | reject |
| 17 | blind | `command_results` never pruned; `time.Parse` error dropped | low | pruning is an AD-25 job, not yet present; the dropped error is a direct fix | patch (parse error only) |
| 18 | vg | Instance-file idempotency SQL never runs in a test | medium | only `fakeTx` exercises instance dispatch | patch |
| 19 | vg | `serve` lock/memory wiring untested | low | only `lockDataDir` is tested directly; test addition only | patch (lock case) |
| 20 | vg | Embedded app verified only by `make e2e` | low | story 2's CI runs build + Playwright on every push | reject |
| 21 | edge | `command_id` not canonicalized | medium | `uuid.Parse` accepts upper-case/braced/urn forms; lookup compares raw strings, so a replay re-runs the handler | patch |
| 22 | edge | UUID variant bits unchecked | low | only the version nibble is checked; one condition | patch |
| 23 | edge | `Target().OrgID` may differ from `File().OrgID` | medium | authz on org A, write in org B's file; AD-3 forbids cross-org data | patch |
| 24 | edge | Dispatch logs `ok` when a handler panics | low | defer sees nil err on panic; rare, debugging only | reject |
| 25 | edge | Trailing data after the JSON payload accepted | low | `dec.Decode` reads one value only; direct check | patch |
| 26 | edge | Nil guard in `Hooks.Guards` panics | false | programmer error fails loudly, which is correct | reject |
| 27 | edge | Negative `user_version` panics | low | needs a corrupted file | reject |
| 28 | edge | Data dir with `?`/`#` breaks the DSN | low | `dsn()` concatenates the raw path; escaping is direct | patch |
| 29 | edge | Org file deleted between stat and open is recreated | low | narrow race with no caller deleting files | reject |
| 30 | edge | Non-EWOULDBLOCK flock errors misreported | low | rare; message only | reject |
| 31 | edge | `/api` (no slash) serves the SPA | low | only `/api/` routed; one line | patch |
| 32 | edge | Non-GET SPA request gets a plain-text 405 | low | `nethttp.Error` used, not the AD-18 shape; direct | patch |
| 33 | edge | `WriteError(nil)` panics | false | programmer error; no caller passes nil | reject |
| 34 | edge | Arch test misses build-tagged files | low | no build-tagged files exist | reject |
| 35 | edge | Failed vite build leaves `dist/` without `.gitkeep` | low | rare; next `make web` restores it | reject |
| 36 | edge | `client.ts` abort during `res.json()`, custom abort reasons, unknown codes, empty 2xx | low | edge paths with no current caller beyond `/healthz` | reject |
| 37 | edge | Shell crashes on non-JSON 200 | low | `/healthz` always returns JSON | reject |
| 38 | edge | oxlint fetch override covers all of `src/data/**` | false | AD-26 and the spec ban fetch outside `web/src/data`, which is what the override does | reject |
