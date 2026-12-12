---
title: 'Today and solo issue assignment'
type: feature
ticket: ''
created: '2026-12-12'
status: built
baseline_revision: 'c96a8d6b146dd6bb81968f201762a7d6850c5737'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 1
context:
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** People cannot start with a scoped list of assigned work due today or overdue, and solo issue creation does not assign the creator.

**Approach:** Deliver [BEN-49], [FEN-76], [FEN-77], and [BEN-50] as the requested batch. Success is a working Today flow through HTTP, MCP, and the UI, with solo creation behaving consistently across creation paths.

## Boundaries & Constraints

**Always:** Respect organization and project permissions, user identity and membership; exclude trashed and done-category issues. Compute dates server-side from the user's IANA time-zone preference; seed it from the browser at sign-in only if absent. Until then use UTC and display the fallback as `(UTC)` without changing structured date values. Today opens in the current workspace with expanded project groups each visit. Preserve deep links and the no-organization and access-denied flows. Follow the existing Today design and tokens.

**Never:** Expose inaccessible projects, cross-organization content or root as a project member; overwrite an existing time-zone preference on sign-in; change team-mode assignment; implement out-of-batch work.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- | --- |
| FR-50 | Today | Assigned, open, due today or earlier | Return grouped workspace/project context; overdue first | Unauthorized and trashed entries excluded |
| AD-22 | Date boundary | Browser-seeded zone or no preference | UI and MCP agree on server calendar date; UTC fallback labeled | Validate time zones, preserve existing preference |
| FR-50 | Scope | Workspace or all workspaces | Current organization and accessible projects only | Missing or inaccessible scope is refused safely |
| FR-50 | Interaction | Status changes to done; quick-add | Done disappears; quick-add creates assigned issue due server's today in selected project | Failed changes remain visible and recoverable |
| FR-51 | Sign-in | Normal entry or valid deep link | Open Today or the intended local destination respectively | Reject unsafe redirects; keep no-org flow |
| FR-6 | Create | Solo eligible creator, single or bulk | Persist creator assignment in initial issue and history | Preserve membership rules and idempotence |
| FR-6 | Create | Team mode or ineligible creator | Existing assignment behavior | No unauthorized assignment |

</frozen-after-approval>

## Code Map

- `internal/issues/reader.go`, `query.go`, `internal/store/sqlite/issues.go` — project and issue access filtering, query and pagination; done-today requires explicit exclusion.
- `internal/issues/commands.go`, `bulk.go`, `versions.go`, `internal/store/sqlite/issues.go` — shared single/bulk creation, member eligibility, persistence and initial version.
- `internal/settings/settings.go`, `internal/store/sqlite/settings.go`, `internal/store/sqlite/migrations/instance/` — settings-owned preferences; current boolean table cannot hold IANA strings. Agent reads must use the token owner's identity while preference writes stay user-only.
- `internal/adapter/http/api.go`, `internal/adapter/mcp/issues.go` — expose the same paginated Today query and add adapter/permission matrix coverage.
- `web/src/router.tsx`, `features/auth/Login.tsx`, `features/kb/KbLayout.tsx`, `KbRail.tsx`, `WorkspaceMenu.tsx`, `ProjectDropdown.tsx` — landing, deep links, workspace/KB independence and navigation.
- `web/src/data/issues.ts`, `issuesHooks.ts`, `features/issues/ProjectScreen.tsx`, `StatusMenu.tsx` — existing cache, issue creation, row and status controls to reuse.
- `internal/issues/*_test.go`, `internal/adapter/http/api_test.go`, `internal/adapter/mcp/tools_test.go`, `web/src/App.test.tsx`, `web/e2e/` — behavioral and access coverage.

## Tasks & Acceptance

**Execution:**
- [x] `internal/settings/`, `internal/store/sqlite/migrations/instance/` — add validated, atomic first-seed time-zone preference with UTC fallback and tests.
- [x] `internal/issues/commands.go`, `internal/store/sqlite/issues.go` — assign eligible solo creators atomically in single and bulk creation; cover agent, member, team and replay cases.
- [x] `internal/issues/`, `internal/adapter/http/`, `internal/adapter/mcp/` — implement shared, permission-filtered, paginated Today query and tests for time boundaries, scope, done, trash and access.
- [x] `web/src/router.tsx`, `features/auth/`, `features/kb/` — preserve safe sign-in destinations and provide Today navigation with or without KB.
- [x] `web/src/features/today/`, `web/src/data/` — implement scoped grouped screen, status and quick-add, empty/loading/error states, accessible controls and UTC fallback label.
- [x] `web/e2e/`, `web/src/` tests — cover the screen and route interaction, scope, quick-add, done and error cases.
- [x] `_bmad-output/planning-artifacts/`, `README.md` and tool descriptions as applicable — document final behavior, interfaces and UX.

**Acceptance Criteria:**
- FR-50: WHEN Today opens, the system shall show the user's assigned open issues due today or overdue, grouped by accessible workspace and project with overdue first.
- FR-50: WHEN the user creates an issue from Today, the system shall assign it to them and use the server's current calendar date.
- FR-51: WHEN a user signs in normally, the system shall open Today; WHEN following a valid deep link, it shall open that destination.
- FR-6: WHEN an eligible creator creates an issue in solo mode, the system shall assign it to that creator, including bulk and MCP creation.

## Implementation Notes

Rebased on updated main with the owner's approval, preserving Search and Today. Integrated Today quick-add with the current shortcut registry. Full `dev check`: lint pass; Go 975 passed, 2 skipped; Vitest 409 passed; build pass; E2E 809 passed, 79 skipped; no flaky warnings.

## Plan Change Log

## Review Triage Log

Review 1: 0 high, 3 medium, 0 low, 1 deferred.

- medium / defer: External changes do not refresh Today while it remains mounted. Cross-client live updates are separately planned in [BEN-58] and [FEN-89], outside the owner's selected section 5 batch.
- medium / bad_plan: The query has no date-boundary refresh, so an open screen can retain yesterday's date and results while the server uses the new date. The plan requires consistent server dates but omitted this lifecycle case.
- medium / bad_plan: Pending or failed Today creates are filtered by equality with the current date, hiding recovery controls after the date changes. The plan requires failed changes to remain recoverable but omitted this edge case.
- medium / bad_plan: The native project select omits the specified button/listbox interaction, project context in the input's accessible description, and phone sheet. The plan requires the existing Today design but did not specify this picker contract in its tasks.

Owner chose to fix the review findings in place rather than revert. The picker now has a labelled button and listbox, with a phone sheet and filter focus. Today refreshes by the server's next local midnight and on focus; unresolved creates stay recoverable when overdue or the Today read fails. Cross-client events remain tracked in [BEN-58] and [FEN-89].

Follow-up review: corrected response-latency handling at midnight, preserved retry and discard when project lists fail, displayed the stored date when the current date is unknown, scoped fallback creates to their saved workspace, and avoided duplicate fallback rows. The final follow-up review reported no findings.

## Design Notes

Reuse the shared issue-creation pipeline rather than branching by adapter. Keep Today in the existing data and route patterns. Bind the query to the actor, not a caller-selected assignee. Date-only values remain `YYYY-MM-DD`; `(UTC)` is presentation only. UI scope and collapse state reset on each visit per owner decision. `dev shots` has no Today screen; tracked separately as [AIO-24].

## Verification

- `scripts/dev.sh check` — every required gate passes; record exact summary.
- `scripts/dev.sh check --only build` and `scripts/dev.sh shots` — inspect applicable screenshots using supported screen options; note Today-specific gap [AIO-24].
- `scripts/dev.sh ci --wait` — report CI result for the shipped commit.
