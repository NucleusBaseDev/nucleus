---
title: 'Install and sign-in'
type: 'feature'
created: '2026-11-27'
status: 'ready-for-dev'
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
- [ ] Migrations and `internal/org` -- schema, commands, queries, argon2id, sessions -- CAP-1/CAP-2 core.
- [ ] `internal/sideeffect` -- sink and writer -- AD-30.
- [ ] HTTP adapter -- gate, session, CSRF, rate limit, command route -- AD-18/AD-33.
- [ ] `cmd/nucleus` -- token/env startup, quarantine on start -- FR-3, AD-2.
- [ ] Web -- login, setup, wizard, no-org, sign-out, guards -- FR-82, first-run.
- [ ] Go tests -- every matrix row, argon2 params, constant-time paths, no secret in `command_results` or logs.
- [ ] Playwright -- setup → wizard → home; sign-out → sign-in; wrong password; rate-limit countdown; skip org → no-org → create; desktop and phone-touch, light and dark.

**Acceptance Criteria:**
- Given a fresh data dir, when the full e2e flow runs, then root ends signed in on `/o/<orgId>` with one workspace and a KB Home folder.
- Given any command route, when called without a valid session and CSRF token, then it fails without running a handler.
- Given `instance.db` after the e2e flow, when searched for the password or a raw session id, then neither is found.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- new auth specs pass on desktop and phone-touch

## Implementation Notes

## Spec Change Log

## Review Triage Log
