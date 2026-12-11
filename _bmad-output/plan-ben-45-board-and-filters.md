---
title: 'Board view, filter/sort/group and list restore (tasks 26–28)'
type: feature
ticket: 'BEN-45'
created: '2026-12-11'
status: built
baseline_revision: '53dee690c6494c00e2553c8fdd3d791e0b97ab49'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups/key-board.html
  - _bmad-output/plan-ben-40-issue-attributes.md
  - _bmad-output/plan-ben-43-sub-issues-and-links.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Traces:** FR-40, FR-46, FR-47, NFR-6; Nucleus issues FEN-66, BEN-45, FEN-67, FEN-68

**Problem:** A project's issues are only a status-grouped list with no board, no filtering, sorting or other grouping, and Back from an issue restores only scroll.

**Approach:** The server filters, sorts, pages and counts groups for the project's issue list (BEN-45) and MCP `issue_list` takes the same filters. The web keeps the view (list or board, filters, sort, group) in the project route's search params, remembered per project, so Back and J/K follow the current view. A board view shows one column per group value; dragging a card (or its "⋯" → Move to…) changes the grouped attribute.

## Boundaries & Constraints

**Always:**
- Filters: status, type, assignee (incl. unassigned), priority, label, due date (`overdue`, `today`, `week`, `none`, `any`), title text; values within one filter OR, filters AND. Sort by number (default, newest first), title, status, type, priority, assignee (by username), due date, created, updated; ascending or descending; ties broken by number descending so pages are stable. Group by status (default), type, assignee, priority, label, or none.
- Server list: `GET /api/v1/o/{org}/projects/{id}/issues` takes the filters/sort; its cursor encodes the sort key and number; with `group` it returns `groups: [{value, count}]` over the whole filtered set. Unknown filter values → `validation` with `reason` and `valid`. Title text is case-insensitive substring with `%`/`_` escaped.
- MCP `issue_list` accepts the same filters and sort (names or ids, like the setters).
- Board (EXPERIENCE Board card, DESIGN Board & list): columns in the group's order with counts; empty columns stay as drop targets; Done column (status grouping) shows the last 7 days and "Show all done · N"; cards: key (+ "↳ PARENT-KEY" for sub-issues), priority, title, labels, assignee avatar, due date (overdue tint). Pointer drag (mouse and touch) with drop line; card "⋯" menu (button, `Shift+F10`, long-press) → Move to… picker; a failed write snaps the card back with the reason in place. Cards open the full-screen issue view. Phone: status tabs + one column at a time with the next peeking, page dots.
- Moving a card between groups writes the grouped attribute: status, type, priority, assignee (incl. Unassigned); label grouping replaces the source label with the target label and keeps the others, "No label" removes the source label (owner, 2026-12-11). An issue with several labels appears in each of its label columns.
- List/board switch remembered per project (localStorage); filters/sort/group live in the route search params and are also remembered per project; active filters show a count pill and "Clear"; "No issues match these filters" + "Clear filters" when filtered to empty. Filters update as the user types (debounced ≤150 ms).
- FEN-68: Back from an issue restores the list or board with its scroll, filters, sort and grouping; J/K step through the current filtered and sorted order; an issue opened from a direct URL goes Back to the project's default view.
- NFR-6: measure list filter latency on a 1000-issue project in a Go benchmark; record anything over 100 ms in the latency exceptions register (KB) rather than blocking.
- Keyboard operable; DESIGN tokens; read-only users see the board with no drag and no move menu.

**Never:**
- Manual ordering (Move up/down within a column): file a Backlog issue instead.
- Saved views, list nesting of sub-issues under parents (file a Backlog issue for the nesting if it is not trivial).
- New npm dependencies for drag and drop.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-47 | Combined filters | status=Todo,In progress & label=Bug & q="login" | only matching issues, paginated, stable | — |
| FR-47 | Sort + pages | sort=due asc, 3 pages | no issue repeated or skipped across pages | — |
| FR-47 | Group counts | group=assignee with filters | counts per assignee over the whole filtered set, Unassigned included | — |
| FR-47 | Bad filter | status=Nope | refused | `validation` reason `status`, `valid` list |
| FR-46 | Drag status | card Todo → Done | status Done; counts update | refused write: card returns, reason shown |
| FR-47 | Drag label | grouped by label, card with Bug+UI dragged Bug → Docs | labels UI+Docs | — |
| FR-40 | Back | filtered board, scrolled, open card, Back | same view, filters, scroll, focus on the card | — |

</frozen-after-approval>

## Code Map

- `internal/issues/issues.go`, `reader.go` -- `ListQuery{Statuses, Types, Assignees, Priorities, Labels, Due, Text, Sort, Desc, Group}`; `Reader.Issues(ctx, a, org, project, q, cursor, limit)` validates names/ids against the project catalog and members; result adds `Groups []GroupCount`.
- `internal/store/sqlite/issues.go` -- build the WHERE/ORDER from ListQuery with bound args only (no string-built values); keyset cursor on (sort key, number); group count query (`GROUP BY` value; labels via `issue_label`); assignee sort through a VALUES table of (user_id, username rank) passed by the reader. Index review: `issue (project_id, number)` exists; add indexes only if the benchmark needs them.
- `internal/adapter/http/api.go` -- parse query params (`status`, `type`, `assignee`, `priority`, `label` repeatable; `due`, `q`, `sort`, `dir`, `group`).
- `internal/adapter/mcp/issues.go` -- `issue_list` params.
- `web/src/data/client.ts`, `issues.ts`, `issuesHooks.ts` -- view state type; list query keyed by (project, view); local rows (optimistic, pending) filtered and sorted client-side with the same rules so new/changed rows land correctly; `groupIssues` generalised to any group field.
- `web/src/router.tsx`, `web/src/features/issues/route.ts` -- project route `validateSearch` for view, filters, sort, group; remembered per project; Back from an issue navigates to the remembered search.
- `web/src/features/issues/ProjectScreen.tsx` -- view switch (Board/List segment), FilterBar (Filter menu, sort, group, text box, Clear), list grouped by the chosen field.
- `web/src/features/issues/BoardView.tsx` (new) + `board.css` -- columns, cards, pointer drag, drop line, "⋯" menu, done foot, phone tabs and dots.
- `web/src/features/issues/IssueScreen.tsx` -- J/K order from the current view.
- `web/e2e/board.spec.ts`, `web/e2e/filters.spec.ts`; `tools/dev/shots` add a `board` screen.
- Docs: EXPERIENCE (board, filters rows), DESIGN only if a new atom, PRD FR-46/47/40 Built notes, README `issue_list` params.

## Tasks & Acceptance

**Execution:**
- [x] server list query, cursor, group counts, validation, benchmark; tests per matrix row
- [x] HTTP + MCP params; tests
- [x] web data: view state, keyed lists, client-side filter/sort for local rows, grouping
- [x] route search + per-project memory; Back and J/K
- [x] FilterBar + list grouping
- [x] BoardView with drag, keyboard move, done foot, phone layout
- [x] e2e + shots + docs; file Backlog issues for manual ordering (and list nesting if not done)

**Acceptance Criteria:**
- WHEN a user drags a card to another column on desktop or phone, the attribute shall change and the card shall stay there after reload.
- WHEN a user types in the filter text box, the list or board shall update without a page reload.

## Verification

**Commands:**
- `go test ./internal/...` -- pass, benchmark recorded
- `cd web && npx vitest run` -- pass
- `scripts/dev.sh e2e web/e2e/board.spec.ts web/e2e/filters.spec.ts` -- pass

## Review Triage Log

Pass 1 (quick): medium 4, low 7 (4 patched, 2 rejected), false 1 (rejected).

| Finding | Verdict | Route | Evidence |
|---|---|---|---|
| Cursor re-reads the sort key; edits between pages skip/repeat rows | medium | patch | cursor holds sort.dir.number; store subquery reads the live key |
| Group counts stale after a move on incomplete lists | medium | patch | counts from server `groups`, no invalidate or local adjust |
| Phone sideways touch on a card drags instead of swiping columns | medium | patch | `touch-action: pan-y` on movable cards; EXPERIENCE says swipe moves a column |
| Phone tabs not a keyboard tablist | medium | patch | every tab a tab stop, no arrows, no tabpanel |
| Phone drag e2e uses mouse only | low | patch | `drag()` drives page.mouse on phone |
| MCP issue_list lacks `today` | low | patch | HTTP takes `today`; MCP does not |
| sanitizeView new object each render | low | patch | memo dependency changes every render while stale |
| Docs don't cite FEN-107/FEN-108 | low | patch | EXPERIENCE "Not yet built" without keys (issues exist) |
| Back from a direct URL uses the remembered view | false | reject | the view is remembered per project, so that is the project's default view |
| Label/member named "none" can't be filtered by name | low | reject | rare; ids work; fix adds syntax |
| Duplicate label-grouped cards share focus/error | low | reject | first card focused; cosmetic |
