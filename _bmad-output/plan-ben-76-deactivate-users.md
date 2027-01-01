---
title: 'BEN-76: deactivate and activate users'
type: feature
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '23009730b83ba03e5f3ae6b7bbd88f26c56f913f'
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

**Problem:** Nucleus stores a deactivated flag and sign-in, sessions and tokens already read it, but nothing sets it, so an account can't be closed (FR-9).

**Approach:** Whoever may reset a person's password may also deactivate and activate them, in Settings › Users, after one confirmation. Deactivating ends their sessions and live connections, revokes their access tokens for good, forgets their browsers and is audited. Their roles, name and assigned issues stay. They are no longer offered when assigning or adding members, and look deactivated where they still appear.

Limits: never an agent, never oneself (so never the last root user), no MCP tool, no schema change. Repeating it changes nothing and writes no second audit entry. Activating brings access back, not sessions or tokens.

</intent-contract>

## Implementation Notes

- Built in this session, without an implementing subagent: the session's rules allow one only when the owner asks. Hence the oneshot route although the change is larger than the route's usual size.
- One command with a flag, `org.SetUserActive`, like `org.SetOrgCreator`. It shares one rule with `org.ResetPassword` (`managedUser`), and the users list says where it holds (`canManage`).
- The account, role and token commands read the actor again inside their transaction (`pipeline.ActorRefresher`), so two people deactivating each other at once leave one, and a request already on its way can't leave a token or an account behind.

## Plan Change Log

## Review Triage Log

## Verification

**Commands:**
- `go test ./internal/org/... ./internal/issues/... ./internal/adapter/... ./internal/store/... ./internal/events/...` -- expected: pass
- `cd web && npx vitest run --project unit` on the changed files -- expected: pass
- `scripts/dev.sh e2e web/e2e/deactivate.spec.ts` -- expected: pass on desktop and phone-touch

## Auto Run Result

Status: built

- **Change:** `org.SetUserActive` deactivates and activates an account under the password reset's scope rule, with one confirmation in Settings › Users. It ends sessions, live connections, access tokens and remembered browsers, and is audited.
- **Files:** `internal/org` (command, actor re-read, lists), `internal/issues` (deactivated assignees), `internal/store/sqlite` (queries, event), `internal/adapter/mcp` (marks), `web/src/features/settings` (Users, dialog, Members), `web/src/features/issues` and `web/src/data` (names, filters, groups), `tools/dev` (screenshot screen, test area), docs.
- **Review:** none, no lenses launched; the batch is reviewed afterwards by `nucleus-reviewer`.
- **Verification:** the commands above passed, with `go-lint`, the web type check and lint, and the grants, attributes and filters browser specs. The full gates run before shipping.
- **Residual risks:** a content write already past its sign-in check when the account is deactivated may still finish.
- Not committed: the batch is committed once by the main session.
