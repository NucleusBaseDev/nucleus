---
title: 'BEN-67 reduce sign-in lockout abuse'
type: feature
ticket: ''
created: '2026-12-24'
status: built
baseline_revision: '76122d3719df5702668b781332e2f8954d492447'
route: oneshot
route_source: pinned
risk: high
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** Five wrong passwords for a known username lock its real owner out for 15 minutes, as often as an attacker repeats them.

**Approach:** A browser that has signed in as a user is remembered by a random cookie of its own for that user, stored only as a hash in `instance.db`, and has its own limit for that username. Every other browser shares the per-username limit, so distributed guessing stays capped at 5 failures in 15 minutes. The per-client limit stays.

- Only a successful sign-in or root set-up writes the row, in the session's transaction, with the hash set by the adapter.
- A remembered browser's failures and successes never touch the shared key. A cookie that is missing, malformed, unknown, expired or another user's uses the shared limit. A store error refuses the attempt.
- A browser is forgotten after 180 days without a sign-in, past 20 per user, on a password change (others only) and on a reset. A deactivated user's browsers don't count.
- `unlock-signin` clears the shared key and every remembered browser's key of the username.
- Accepted risk: during an attack, a sign-in from a new browser can still be locked out.

</intent-contract>

## Implementation Notes

- One session implemented this from the owner's detailed design, with no implementing subagent.

## Verification

**Commands:**
- `go test ./internal/org ./internal/store/sqlite ./internal/adapter/... ./internal/archtest ./cmd/nucleus` -- expected: pass
- `scripts/dev.sh go-lint` -- expected: no findings

## Auto Run Result

Status: built

- **Summary:** remembered browsers with their own sign-in limit, migration `0014_user_browsers`, and the security and operating documents.
- **Files:** `internal/org/browsers.go`, `internal/store/sqlite/browsers.go`, `internal/adapter/http/signin.go` and `ratelimit.go`, the sign-in, set-up, change-password and reset commands, their tests, and the documents.
- **Review:** none, no lenses launched. `nucleus-reviewer` reviews the batch.
- **Verification:** the Go tests of the packages above, `internal/archtest`, `internal/adapter/mcp` and `cmd/nucleus`; Go lint; the API type check; `web/e2e/auth.spec.ts`. All passed.
- **Residual risks:** a new browser can be locked out during an attack (accepted).
- **Not committed:** the main session ships the batch.
