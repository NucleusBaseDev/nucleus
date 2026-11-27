---
title: 'Install and sign-in'
type: 'feature'
created: '2026-11-27'
status: 'done'
baseline_commit: '6b302c2a053a3e545487115f2afb41edfdd2514d'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Anyone who can reach the server can use it: there is no root account, no sign-in and nowhere to put content. v0 needs root set up safely on first start, a sign-in that protects every later route, and a first organization, workspace and KB to hold pages and issues (CAP-1, CAP-2).

**Approach:**
- **Root setup:** root is claimed with a one-time setup token printed at start, or with `NUCLEUS_ROOT_PASSWORD`. Until then every route except setup returns `unavailable`.
- **Sign-in:** username and password, hashed with argon2id. Sessions are server-side, with a CSRF synchronizer token on commands and in-memory rate limiting. The login page and the first-run wizard follow `mockups/key-login.html` and `mockups/key-first-run.html`.
- **Writes:** every write is a registered command through `pipeline.Dispatch`: root setup, sign-in, sign-out, create org (with its first workspace and KB) and set org mode. `access.Can` runs on each; v0 is root-only, with no role-granting UI.

## Boundaries & Constraints

**Always:**
- **Root and the setup token:**
  - Root is a user named `root` in `instance.db`, created by migration with no password.
  - On `serve`, if root has no password:
    - If `NUCLEUS_ROOT_PASSWORD` is set (at least 12 characters), that becomes root's password.
    - Otherwise a 256-bit setup token is printed once to stdout and kept in memory only. It is accepted exactly once (constant-time compare), then discarded.
  - Once root has a password, the env var is ignored (a warning is logged if it differs), and no setup token is accepted.
- **Gate:** while root has no password, every `/api/v1/*` route except the session and setup routes returns AD-18 `unavailable`, and the SPA shows root setup. `/healthz` and static assets stay open.
- **Passwords:** argon2id (`golang.org/x/crypto`), m = 19 MiB, t = 2, p = 1, 16-byte salt, PHC string; at least 12 characters. Verification costs the same for unknown usernames (a dummy hash) and for deactivated users.
- **Sessions** (AD-33):
  - Ids are 256-bit random values; only their SHA-256 is stored.
  - Sessions last 30 days, sliding, with a 14-day idle expiry. `last_seen` is written through `sideeffect` at most once a minute (AD-30).
  - The cookie is `nucleus_session`: HttpOnly, SameSite=Lax, Path=/, and Secure when served over TLS.
  - A fresh session id is issued at every sign-in.
  - Sign-out deletes the session.
- **Secrets never stored in plain text:**
  - The adapter generates the session secret and passes only its hash in the command payload, so neither command results nor logs ever hold a secret.
  - Passwords reach handlers but are never stored, logged or kept in command results. The idempotency payload hash covers the password field only as its hash.
- **CSRF:** `GET /api/v1/session` returns `{setupRequired, user?, csrfToken?}`. `POST /api/v1/cmd/<module>.<Command>` requires the `X-CSRF-Token` header to equal the session's token (constant-time). Exempt: sign-in and root setup, which have no session yet; they require `Origin` to match the host when present.
- **Rate limiting:** in memory, per username and per client IP, applied before `Dispatch`. 5 failures in 15 minutes lock that key for 15 minutes. Over the limit the response is `rate_limited` with `details.retryAfterSeconds`. A successful sign-in clears the username key.
- **Audit:** sign-in, failed sign-in and sign-out are instance commands with an anonymous actor that write audit rows (AD-30). A failed sign-in commits its audit row and returns `unauthenticated`. Root setup is audited too.
- **HTTP:**
  - `POST /api/v1/cmd/<module>.<Command>` takes the body `{commandId, payload}` and dispatches it. The actor comes from the session; there is no anonymous actor except on the exempt commands.
  - Errors use the AD-18 shape.
- **Orgs:** `org.CreateOrg{orgId, name}` follows the AD-2 ordered, idempotent cross-file steps:
  - The org file is created first and holds the org row and its first workspace: same name as the org, KB enabled, Home folder created.
  - The `org_registry` row comes last.
  - Startup quarantines an org file that has no registry row.
  - Org names are 1–80 characters, unique case-insensitively.
  - `org.SetOrgMode{orgId, mode: solo|team}` stores FR-6's choice.
- **Screens:**
  - Login page per DESIGN Login: split hero, Light/Dark/System switch, username and password fields with reveal, "Sign in to Nucleus" with the special glow, the inline error slot, and the rate-limit countdown.
  - Sign-in success transition, then the branded loader.
  - Root setup (token, password, confirm) and the wizard: organization (with "Skip for now"), then Just me / A team.
  - The no-organization state with "Create organization".
  - After sign-in or the wizard, the app lands on `/o/<orgId>` (a placeholder home in the shell linking `/editor`) or on the no-org state. Sign-out sits in the shell.
- All copy follows EXPERIENCE.md's draft copy. Accessibility per EXPERIENCE Authentication and Live regions: autocomplete, paste allowed, focus moves, polite announcements. Reduce-motion is honored.

**Never:** No user creation UI, roles or grants UI, password change, deactivation, email sign-in or sign-up (later stories). No HTTPS (story 12). No settings cascade: the org mode is a plain org attribute.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| First start | empty data dir, no env | token printed once; `/api/v1/*` → `unavailable`; SPA shows setup | N/A |
| Setup | right token + 12-char password ×2 | root password set, session created, wizard step 2 | wrong/used token → `validation` ("That setup token isn't valid…"), mismatch handled client-side |
| Token reuse | same token again | — | `validation` ("already used") |
| Env password | `NUCLEUS_ROOT_PASSWORD` on first start | no token printed; setup endpoint refuses | short env password → serve exits with an error |
| Sign-in | root + right password | session cookie, `csrfToken`, land on `/o/<id>` or no-org state | wrong password or unknown user → `unauthenticated`, same timing, audit row |
| Rate limit | 6th failure for a username or IP within 15 min | — | `rate_limited` with `retryAfterSeconds`; UI countdown |
| CSRF | command without/with wrong `X-CSRF-Token` | — | `forbidden` |
| Expiry | session idle > 14 days or older than 30 days | treated as no session | `unauthenticated` |
| Create org | name "Vipin's space" | org file + registry row + first workspace + KB Home; mode step | duplicate/empty name → `validation` |
| Crash mid-create | org file exists, no registry row, restart | file quarantined; retry with same `commandId` succeeds | N/A |
| Sign-out | signed in | session deleted; cookie cleared; next request `unauthenticated` | N/A |

**Decision (owner, 2026-11-27):** sign-in and root setup leave the password and the setup token out of the idempotency payload hash entirely: no password- or token-derived value is stored anywhere except root's argon2id hash. This replaces the "covers the password field only as its hash" rule above.

**Decision (agent, recorded for the owner):** the first workspace is created with the org, named the same as the org, with its KB enabled; it is renamable once workspace settings exist.

</frozen-after-approval>

## Code Map

- `internal/pipeline` -- add a `public` minimum role (anonymous allowed) for sign-in and setup only; `Envelope` already carries `Actor`.
- `internal/access` -- `Actor` gains anonymous and root constructors; `Can` stays root-bypass plus `public`.
- `internal/org/` (new) -- users, sessions, setup, orgs, workspaces, KB Home; commands registered in `init`; ports implemented in `store/sqlite`.
- `internal/sideeffect/` (new, AD-30) -- background writer for `last_seen`.
- `internal/store/sqlite/migrations/{instance,org}/0002_*.sql` -- users, sessions, audit_log, org_registry columns; org, workspace, kb, folder (Home).
- `internal/adapter/http/` -- session middleware, setup gate, CSRF, rate limiter, `/api/v1/session`, `/api/v1/cmd/*`.
- `cmd/nucleus/main.go` -- setup-token and env-password startup, blank-import `internal/org`.
- `internal/archtest` -- edges for `org` and `sideeffect` per the spine diagram.
- `web/src/data/` -- session query, command client (CSRF header, UUIDv7 `commandId`); `web/src/features/auth/` -- login, setup, wizard, no-org; `web/src/router.tsx` -- guards.

## Tasks & Acceptance

**Execution:**
- [x] Migrations and `internal/org` -- schema, commands, queries, argon2id, sessions -- CAP-1/CAP-2 core.
- [x] `internal/sideeffect` -- sink and writer -- AD-30.
- [x] HTTP adapter -- gate, session, CSRF, rate limit, command route -- AD-18/AD-33.
- [x] `cmd/nucleus` -- token/env startup, quarantine on start -- FR-3, AD-2.
- [x] Web -- login, setup, wizard, no-org, sign-out, guards -- FR-82, first-run.
- [x] Go tests -- every matrix row, argon2 params, constant-time paths, no secret in `command_results` or logs.
- [x] Playwright -- setup → wizard → home; sign-out → sign-in; wrong password; rate-limit countdown; skip org → no-org → create; desktop and phone-touch, light and dark.

**Acceptance Criteria:**
- Given a fresh data dir, when the full e2e flow runs, then root ends signed in on `/o/<orgId>` with one workspace and a KB Home folder.
- Given any command route, when called without a valid session and CSRF token, then it fails without running a handler.
- Given `instance.db` after the e2e flow, when searched for the password or a raw session id, then neither is found.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- new auth specs pass on desktop and phone-touch

## Implementation Notes

- Sign-out is dispatched with the session's actor (CSRF-checked), not the anonymous actor: the Boundaries say both "sign-out … anonymous actor" and "no anonymous actor except on the exempt commands"; the second won so the audit row names who signed out.
- The CSRF token is derived from the session id (SHA-256 with a fixed prefix), so it is never stored; `GET /api/v1/session` returns it.
- `org.InitRootPassword` (root-only) is the registered command behind `NUCLEUS_ROOT_PASSWORD`, dispatched by `serve` as root.
- "Manage users" on the no-org state is omitted: there is no Instance settings › Users yet (Never: no user-creation UI).
- Per the owner decision, sign-in, root setup, `org.InitRootPassword` and `org.RecordSignInLimited` implement `pipeline.NoStoredResult`: no idempotency lookup, hash or stored result. Passwords never enter a payload: the adapter checks (`Reader.CheckSignIn`) or hashes (`PrepareNewPassword`) them before Dispatch, outside the write transaction, and the outcome reaches the handler through the context.
- Rate-limited sign-ins are audited as `sign_in_rate_limited` (no details). `org.InitRootPassword` and `org.RecordSignInLimited` are internal: the HTTP adapter answers `not_found`.
- Stored times use a fixed-width UTC format so text order is time order.
- Playwright: the shared server starts with `NUCLEUS_ROOT_PASSWORD` and specs run signed in (`e2e/global-setup.ts`); auth specs start their own server per test (`e2e/fresh-server.ts`).

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 0 | owner | Fast SHA-256 of the password stored as part of the idempotency payload hash | high | spec rule; offline guessing far cheaper than argon2id | patch per owner decision (secrets out of the hash entirely) |
| 1 | blind | Retrying sign-in or setup with the same `commandId` can never succeed | medium | a fresh session hash enters the payload hash each attempt; a replay would set a cookie for a session that doesn't exist | patch: auth commands store no replayable result; the client never reuses ids |
| 2 | blind, edge | Concurrent sign-ins bypass the 5-attempt limit | high | check before Dispatch, failure recorded after | patch: reserve atomically before Dispatch |
| 3 | blind | argon2id runs inside the instance write transaction | high | every sign-in (including unknown users) blocks all instance writes for one derivation; anonymous spam becomes a write outage | patch: derive outside the write transaction |
| 4 | blind | Setup token printed on the same stdout as JSON logs | low | spec says stdout; single-use and invalid once root is set | reject |
| 5 | blind, edge | No reverse-proxy support (client IP, Secure cookie, Origin) | low | story 12 serves HTTPS directly with autocert; no proxy in the deployment | defer |
| 6 | blind | Anyone can keep root locked out (per-username lock); rejections not audited | medium | NFR-9 asks for per-username limiting, so the lock design is the spec's; auditing rejections is direct | patch: audit rate-limited attempts; lock design deferred |
| 7 | blind | Failed sign-in audit stores the username as typed (may be a pasted password) | medium | `SignIn.AuditDetails` | patch: store the username only when it matches a user |
| 8 | blind | Expired sessions never deleted | low | table grows; old hashes kept | patch: sweep expired at startup and on sign-in |
| 9 | blind, edge | `CreateOrg` on an existing id re-seeds; a retry with a different name diverges registry and file names | medium | `createOrg` seeds when the registry row exists | patch |
| 10 | blind | `SetOrgMode` doesn't bump `revision` or check the registry | medium | declares `MutatesItem` but leaves `revision` unchanged | patch (audit kind: rejected, FR-71 lists no org-mode event) |
| 11 | blind, edge, vg | Limiter memory unbounded; sweep untested | medium | locked keys can't be swept | patch: cap with eviction, add test |
| 12 | blind | `Reader.Org` scans the registry | low | a handful of orgs in v0 | reject |
| 13 | blind | Env password stays in the environment; wrong `token_used` reason; >1 MiB body is `validation`; package globals | low | first three are direct; globals are a refactor | patch first three, reject globals |
| 14 | vg | Sink flush on stop untested | medium | the test asserts nothing after cancel | patch |
| 15 | vg | Quarantine of WAL/SHM/`files/` unpinned | medium | test checks only the `.db` file | patch |
| 16 | vg | End of lockout not verified in the UI | low | direct fake-timer test | patch |
| 17 | edge | Missing or non-string username shares one limiter key | low | direct validation | patch |
| 18 | edge | Origin with a default port refused | low | no default-port origins without a proxy | reject |
| 19 | edge | Wizard Back then a renamed org silently keeps the old name | low | direct: show the created name read-only on Back | patch |
| 20 | edge | `password_long` shows the token error | low | direct copy branch | patch |
| 21 | edge, vg | RFC3339Nano text order isn't time order | medium | `TouchSessions` guard and `ORDER BY created_at` compare strings | patch: fixed-width format |
| 22 | edge | Sink drops a batch when `TouchSessions` fails | low | direct re-queue | patch |
| 23 | edge | First unknown-user sign-in pays two derivations | low | direct: warm the dummy hash at start | patch |
| 24 | edge | Expired session leaves the user in the shell with "no access" | medium | no global handling of `unauthenticated` | patch: redirect to /login |
| 25 | edge | No branded error view when session or orgs fails to load | low | direct errorComponent | patch |
| 26 | edge | Sign-out failure navigates to /login and bounces back | low | direct | patch |
| 27 | edge | Previous user's cached org shown after a new sign-in | low | direct cache clear | patch |
| 28 | edge | Missing `retryAfterSeconds` makes the countdown NaN | low | direct default | patch |
| 29 | edge | Claims: gate scope, public commands outside the CSRF AC, writes outside Dispatch | false | the spec exempts session/setup reads and sign-in/setup from CSRF; AD-30 and AD-2 sanction the sink and the ordered org-file step | reject |
