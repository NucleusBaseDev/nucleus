---
title: 'AIO-26, AIO-37: deploy only a clean, green origin/main commit, and reuse its web build'
type: feature
ticket: ''
created: '2026-12-17'
status: built
baseline_revision: 'f0da18c35b93573b328fe86465b4f56cecc1aacc'
route: full
route_source: auto
risk: high
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: ['AGENTS.md']
warnings: [multiple-goals, oversized]
deferred: []
---

<intent-contract>

## Intent

**Problem:** `dev deploy` (`tools/dev/deploy.go`) builds whatever the checkout holds (other agents' uncommitted work, `-dirty` version), checks neither CI nor that the commit is on `origin/main`, shows no plan before the backup, and always reruns `npm ci` and the web build.

**Approach:** Resolve one commit on `origin/main`, gate on its CI run, read the running version from the VM and print the plan, then build that commit in a temporary clean `git worktree` under the user cache folder, reusing a web build kept in the cache folder for that exact commit (written by deploy's own web build, and by `dev check`'s build gate when its tree is clean). Backup, upload, install, health check and rollback stay as they are; the last lines give new version, previous version, backup set and CI run.

## Boundaries & Constraints

**Always:** Go standard library only; works on macOS, Linux and Windows (`filepath`, `git worktree`, no local shell); no hosts, domains or personal details in code or test data; nothing installed on the VM; refusals before the backup return `errStopped` (exit 3); the temp worktree is removed on success, failure and Ctrl-C (deferred cleanup under the existing `catchInterrupt`).

**Never:** change `remote/install.sh` or `remote/rollback.sh`; deploy from a PR branch; run a real deploy, SSH or `gh` in tests (stub `gh` and the VM version read); touch `nucleus-run`, `nucleus-issue`, `nucleus-fix` skills (AIO-38); AIO-34 (rollback after schema upgrades).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| R1 | default ref | checkout dirty, on another branch | plan uses `origin/main`'s sha after `git fetch origin main` | — |
| R2 | `--ref` reachable | commit that is an ancestor of `origin/main` | that commit is planned | — |
| R3 | `--ref` unreachable | commit only on a local branch | refused | `errStopped`, says not on origin/main |
| R4 | unknown ref | `--ref nosuch` | refused | `usageError` |
| C1 | CI success | stub run 5 completed/success | plan line `CI: run 5 success` | — |
| C2 | CI missing / in progress / failure | stub `[]`, `in_progress`, `failure` | stops before VM read and backup, says why | `errStopped` |
| C3 | `--no-ci` | any | prints a line starting `warning: CI skipped` | — |
| P1 | plan | running = older commit, 2 commits with keys | `deploying <old>..<new>: 2 commit(s)`, `issues: AIO-1, BEN-2` | — |
| P2 | already running | running version = new short sha | refused unless `--force` | `errStopped` |
| P3 | unknown running | VM prints nothing / `dev` / unknown sha | `deploying none..<new>` or `<v>..<new>: commit count unknown` | — |
| W1 | worktree cleanup | build fn succeeds / fails | worktree dir gone, `git worktree list` shows only the checkout | — |
| S1 | stamp reuse | cache holds clean stamp for sha | prints `reusing web build from <short>`, copies dist, build fn not called | — |
| S2 | other commit | stamp for another sha only | prints `building web`, builds, keeps it | — |
| S3 | dirty stamp | stamp `clean:false` | rebuilds | — |
| S4 | missing / unreadable stamp | no stamp.json, or invalid JSON | rebuilds | — |

</intent-contract>

## Code Map

- `tools/dev/deploy.go` -- `cmdDeploy` (flags, config, `catchInterrupt`), `deploy()` (backup, build, scp, install, health, rollback). Restructure here.
- `tools/dev/check.go:208-257` -- `webDeps`, `webBuild` (Vite writes `internal/adapter/http/dist`, `.gitkeep` restored), `goBuild` (stamps `git describe --tags --always --dirty`; run with root = worktree). Build gate task `{label: "npm run build", run: webBuild}` at ~line 125.
- `tools/dev/ci.go` -- `findRun(root, sha, wait, deadline, every)` already takes a sha; `gh` is a stubbable var; `githubAccount()` (config.go) sets the account.
- `tools/dev/notes.go` -- `issueKeys(log)` from `git log --format=%s a..b`.
- `tools/dev/backup.go` -- `backup()` returns the local set folder (set name = `filepath.Base`), `catchInterrupt`, `config.remote` (last output line).
- `tools/dev/evidence.go` -- `evidenceDir()` pattern (env override, else `os.UserCacheDir()/nucleus/...`), `copyFile`.
- `tools/dev/main.go` -- usage line for deploy.
- Tests: `tools/dev/dev_test.go` helpers `gitRepo`, `commit`, `git`, `writeFile`, `TestShip` (bare origin pattern); `tools/dev/changes_test.go` `stubCI(t, status, conclusion)`.

## Tasks & Acceptance

**Execution:**
- [x] `tools/dev/webcache.go` (new) -- `webStamp{Commit, Clean, BuiltAt}`; `webCacheDir()` (`NUCLEUS_WEB_CACHE_DIR`, else `<user cache>/nucleus/web-build`); `cachedWebBuild(cache, commit) (dist string, ok bool)` (needs `stamp.json` that parses, names the commit, `clean:true`, and a `dist/` folder); `saveWebBuild(cache, commit, dist, clean, now)` (copy to a `.tmp-` folder in cache, stamp written last, rename to `<commit>`, keep the 3 newest); `copyTree`; `webBuildFor(wt, commit, cache, build, log, out)` prints `==> reusing web build from <short>` or `==> building web`; `keepCheckWebBuild(root, w)` for the build gate. Commit must match `^[0-9a-f]{40,64}$` before it is used as a path.
- [x] `tools/dev/check.go` -- build gate task runs `webBuild` then keeps the result via `keepCheckWebBuild` only when HEAD and a clean `git status --porcelain` are the same before and after the build; a keep error prints a note and never fails the gate.
- [x] `tools/dev/deploy.go` -- flags `--ref` (default `origin/main`), `--no-ci`, `--force`, `--plan` (print plan, stop, exit 0); `planDeploy(root, opts, running func() (string, error), out)`; `resolveRef`; `ciGate`; `runningCommit`; `withWorktree(root, sha, fn)`; `deploy()` = plan, build in worktree (web via `webBuildFor`, then `goBuild` linux/amd64, refuse if worktree not clean), backup, scp from worktree, install, health, rollback; success ends with lines `deployed: <v>`, `previous: <v|none>`, `backup: <set>`, `ci run: <id|skipped>`.
- [x] `tools/dev/deploy_test.go` (new) -- unit tests for every matrix row (git repos with bare origin, `stubCI`, stub running func, fake build fn).
- [x] `tools/dev/main.go` -- deploy usage line.
- [x] `README.md` -- Deploy section and Dev tool table row for `dev deploy` flags, CI gate, plan, clean worktree, web build reuse.

**Acceptance Criteria:**
- WHEN `dev deploy` runs from a dirty checkout or another branch, the system shall build and deploy `origin/main`'s commit with a version that has no `-dirty`.
- WHEN CI for the commit is missing, running or not `success`, the system shall exit 3 before the backup and say why; WHEN `--no-ci` is given it shall continue after a warning line.
- WHEN the plan is ready, the system shall print the running version, commit count, issue keys and CI run id before the backup.
- WHEN a kept web build stamp names the exact commit and a clean tree, the system shall print `reusing web build from <commit>` and skip `npm ci` and the web build; otherwise it shall print `building web`.

## Implementation Notes

- Implemented by a subagent from this plan; parent added `webcache.go` to `gateRunnerFiles` (changes.go) and did the KB, skill and skill-page docs.
- `keepCheckWebBuild` takes `(root, commit)`; the gate wrapper is `keptWebBuild(webBuild)`. Worktree parent is the package var `deployBuildDir` for tests.

## Plan Change Log

## Review Triage Log

## Design Notes

- Order: plan (fetch, ref, CI, VM version) → build → backup → upload. Building before the backup keeps a failed build from costing a backup and keeps the backup closest to the install; nothing on the VM changes before the backup either way.
- Running version: `cfg.remote("if [ -x /usr/local/bin/nucleus ]; then /usr/local/bin/nucleus version; fi")`; empty = none. `runningCommit(root, v)`: strip `-dirty` (dirty never counts as the same commit), take the hex after `-g` in `tag-N-gHEX`, accept only `^[A-Za-z0-9][A-Za-z0-9._-]*$`, resolve with `git rev-parse --verify --quiet <v>^{commit}`.
- Count and keys: `git log --format=%s <running>..<new>` → `issueKeys`. Plan block:
  ```
  ==> plan: deploying 1a2b3c4..5d6e7f8: 2 commit(s)
    issues: AIO-1, BEN-2
    CI: run 5 success
  ```
- Worktree: `os.MkdirTemp(<user cache>/nucleus/deploy, "build-")`, `git worktree add --detach <dir> <sha>`; cleanup `git worktree remove --force`, `os.RemoveAll`, `git worktree prune`. Build log stays `test-results/dev/deploy-build.log` in the checkout.
- `dev check` keeps its web build only when clean so a `dev ship` (clean, rebased tree) leaves a stamp for the pushed commit; a dirty check writes nothing.

## Verification

**Commands:**
- `cd tools/dev && go test ./ && go vet ./ && gofmt -l .` -- expected: tests pass, no vet or gofmt output.

## Auto Run Result

Status: built

- Summary: dev deploy resolves an origin/main commit, gates on CI, prints the plan, builds in a temp clean worktree reusing a kept web build, then backup/upload/install/health/rollback; dev check keeps clean web builds.
- Files: tools/dev/{deploy.go,webcache.go,deploy_test.go,check.go,changes.go,main.go}, README.md, .agents/skills/nucleus-deploy/SKILL.md (+ synced copy).
- Review: none, no lenses launched (nucleus-reviewer reviews the batch).
- Verification: go test ./ (tools/dev) ok, go vet and gofmt clean; real worktree build of f0da18c built then reused the web build.
- Residual risks: SSH and gh live path unverified until the next owner-requested deploy. Not committed (orchestrator commits the batch).
