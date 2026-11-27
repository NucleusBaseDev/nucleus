---
title: 'Basic issues'
type: 'feature'
created: '2026-11-27'
status: 'done'
baseline_commit: '96630e2d24cdf03054af45810d0d31e10e0d0da0'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The owner can write pages but cannot track a single to-do. Every to-do should be a first-class issue with a key, a status and a full description (CAP-10, CAP-11 basics).

**Approach:**
- **Server:** an `issues` module provides projects with an immutable key prefix and the default statuses and types. Issues are created instantly and idempotently, get `PREFIX-N` keys, change status, and have a description edited in the story 4 editor under the same `content_revision` rules as pages.
- **Client:** reuses the story 6 data layer and frame for a project issue list with optimistic quick-add and the full-screen issue view (`mockups/key-board.html` list section, `mockups/key-issue.html`).

## Boundaries & Constraints

**Always:**
- **Storage (org file):**
  - `project(id, org_id, workspace_id, name, key_prefix, next_number, revision, created_by, …)`. `key_prefix` is 2–10 characters: uppercase A–Z and 0–9, starting with a letter. It is unique in the org and never changes. The number counter never reuses a number.
  - `status(id, org_id, project_id, name, category, rank)` and `issue_type(id, org_id, project_id, name, rank)`.
  - `issue(id, org_id, project_id, number, title, description (doc JSON), status_id, type_id, priority, revision, content_revision, created_by, created_at, updated_at)`.
  - Categories are `backlog`, `unstarted`, `started` and `done`.
  - A new project gets the statuses Backlog (backlog), Todo (unstarted), In progress (started), Review (started) and Done (done), and the types Task, Bug and Feature. Ids are created server-side, deterministic from the project id so replays match.
- **Commands** (through `Dispatch`):
  - `issues.CreateProject{projectId, workspaceId, name, keyPrefix}` needs `admin`. A prefix clash returns `conflict` `prefix_taken`.
  - `issues.CreateIssue{issueId, projectId, title, statusId?, typeId?}` needs `editor`.
    - The title is trimmed, 1–500 characters. Defaults are the first `unstarted` status and the first type, and priority `none`.
    - It returns `{id, key, number, …}`. Replaying the same `commandId` or `issueId` returns the same issue and key, and never uses a second number.
  - `issues.SetStatus{issueId, statusId}` and `issues.SetTitle{issueId, title}` are field commands: last write wins, no stale check (AD-12).
    - An unknown status returns `validation` with `details.valid: [{id, name, category}]` (FR-59).
  - `issues.UpdateDescription{issueId, baseContentRevision, content}`: same validation, canonicalization, stale and no-op rules as `kb.UpdatePageContent`.
  - Every write bumps `revision` through the story 6 revision hooks.
- **Queries** (authorized through `access`, cursor-paginated where they are lists):
  - `GET /api/v1/o/{orgId}/w/{wsId}/projects`
  - `GET /api/v1/o/{orgId}/projects/{projectId}/issues`: the issue rows plus the statuses and types
  - `GET /api/v1/o/{orgId}/issue/{KEY}` by key (case-insensitive)
- **Client data:** rows go in `issueRow`/`issueDetail`, and `issueList(project, view)` holds ids (AD-16). Writes go through the queue.
  - A create shows at once with a pending key `PREFIX-…` (faint, on the pending stripe, "Saving"). The key fills in on confirmation, announced as "Created {KEY} {title}".
  - A refused create stays as a failed row with Retry and Discard ("Couldn't save {title}.").
  - A refused status change snaps back with an inline reason.
- **Screens:**
  - **Rail project dropdown** (DESIGN Frame): this workspace's projects, ending with "New project". The new-project dialog asks for a name and a prefix (suggested from the name, editable, validated live).
  - **Project list** at `/o/<orgId>/p/<KEY>`:
    - Grouped by status in category order, then status rank. Newest first within a group. Empty groups collapse to one line.
    - Rows show: status icon (category shape), mono key, title, type.
    - Quick-add field at the top: `C` focuses it, Enter creates, and focus stays for the next entry.
    - A row's status icon opens a status menu.
  - **Issue view** at `/o/<orgId>/issue/<KEY>`, full screen (EXPERIENCE Issue view):
    - **Top bar:** Back with an `Esc` cap, plus "{n} / {total} in {project}" and J/K. Back and `Esc` return to the list and restore its scroll position.
    - **Main column:** key line, title (display style, edited inline as SetTitle), mono meta (created date and author), and the description in the story 4 editor with autosave and the stale notice.
    - **Attribute sidebar:** Status (menu; `S` opens it), Type (read-only), Priority "None", Assignee "Unassigned".
    - **Phone:** attributes become a sideways row of 44 px chips.
  - **Completion:** moving to a done-category status plays the calm celebration on the status icon (pulse, then the glowing done tick). Under reduce motion it shows the settled state.
  - Single-key shortcuts (`C`, `S`, `J`, `K`) never fire while typing or in a menu.
- After sign-in, `/o/<orgId>` still opens the KB landing; the rail links to the projects.

**Never:** No board, filters, sort or group controls, Today, assignee, priority, labels, due dates, sub-issues, comments, links, trash, or status/type management (later stories). No moving issues between projects. No prefix editing.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| New project | "Build", prefix BLD | project with 5 statuses, 3 types; dropdown lists it | `prefix_taken` / invalid prefix → inline message |
| Quick-add | type "Fix login", Enter | row appears instantly as `BLD-…`, then `BLD-1` | refused → failed row with Retry/Discard |
| Replay create | same `commandId` after a lost response | same issue, same key; counter not advanced again | N/A |
| Two creates | two issues in flight | keys BLD-1, BLD-2 in server order; never reused | N/A |
| Status change | Todo → Done from the row menu | icon updates at once; done celebration | unknown status → `validation` with valid values; snap back |
| Open issue | Enter on a row / deep link `/o/x/issue/bld-1` | full-screen view; title focused heading | unknown key → not-found state |
| Back | `Esc` in issue view (not typing) | list with prior scroll restored | N/A |
| J/K | in issue view | next/previous issue in the list order; position updates | ends do nothing |
| Description stale | two tabs edit one description | second save gets the stale notice | as pages |
| Cross-org | another org's issue id or key | — | `not_found` |

</frozen-after-approval>

## Code Map

- `internal/issues/` (new) -- commands, queries, ports; reuse the kb pattern (`internal/kb/commands.go`, `reader.go`) and the revision hooks in `internal/pipeline/revisions.go`; content validation via `internal/doc`.
- `internal/store/sqlite/migrations/org/0004_issues.sql`, `internal/store/sqlite/issues.go` -- storage, unique `(org_id, key_prefix)` and `(project_id, number)`.
- `internal/adapter/http/api.go`, `cmd/nucleus/main.go` -- routes and wiring; `internal/archtest` -- `issues` edges.
- `web/src/data/` -- extend `kb.ts`/`queue.ts` patterns into `issues.ts`; `web/src/features/issues/` (new); `web/src/features/kb/KbRail.tsx` -- add the project dropdown; `web/src/editor/Editor.tsx` -- reuse for descriptions.
- `web/src/ui/` -- status icons (category shapes), announcer, shortcut guard.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/issues` + migration + routes -- server matrix.
- [ ] Go tests -- every server matrix row, prefix validation and immutability, counter never reused across replays and concurrent creates, cross-org isolation.
- [ ] `web/src/data/issues.ts` + vitest -- optimistic create, key fill-in, failed row, status snap-back.
- [ ] Rail dropdown, new-project dialog, project list, issue view, completion, shortcuts.
- [ ] Playwright (desktop + phone-touch) -- create project, quick-add 3 issues, status change with celebration (and reduce-motion), open via Enter and deep link, J/K, Esc back restores scroll, description autosave survives reload.

**Acceptance Criteria:**
- Given a project, when the owner quick-adds an issue, then it is visible before the server answers and shows its `PREFIX-N` key once confirmed.
- Given the same create sent twice, then exactly one issue exists.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- issue specs pass on desktop and phone-touch

## Implementation Notes

- Tables: `project` (with `next_number`, `trash_unit_id`, `updated_at`), `status`, `issue_type`, `issue` (with `status_changed_at`, `done_at` per AD-22). `key_prefix` is unique per org including trashed projects; `(project_id, number)` is unique. Default ranks are `a0`…`a4`.
- Status and type ids are UUIDv7s derived from the project id (its timestamp, sha256 bits), so a replayed `CreateProject` gives the same ids. Replaying a create with the same `projectId`/`issueId` returns the existing row; reusing the id elsewhere is `conflict` `id_taken`.
- `CreateIssue` lists the project in `Affects()`, because its counter changed. Its result is the issue row with `key`. `SetStatus` to the current status, `SetTitle` to the same title and an identical description are all no-ops that bump nothing.
- Prefixes must already be uppercase on the server (the client uppercases them). Keys are parsed case-insensitively on reads.
- Project list reads include `openCount`. Issue lists are newest first, with the cursor being the last number. The client loads every page.
- Client: `IssuesData` (`web/src/data/issues.ts`) registers on the KB layer's single queue (`kbFor(qc).issues`). Description conflicts share the outbox conflict store under the `issue:` prefix. `CreateProject` goes through the queue but is not shown until confirmed; a refusal discards it and appears inline in the dialog.
- Status icons take their shape and colour from the category only, so Review shows the started glyph (DESIGN D5 still open).
- There is no `web/src/ui/commands` registry yet. Shortcuts use `ui/shortcuts.ts`, and the single-key switch is not built (no avatar-menu setting yet).

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | blind | Issue opened from the list or J/K can show its description loading forever | high | `setIssue` seeds `issueKey` (issues.ts:246), the same key `issueByKeyQuery` uses (:323), so the fetch that seeds `issueDetail` never runs | patch + e2e via row click and J/K |
| 2 | blind, edge, vg | `openCount` wrong after status changes into/out of Done; double count when a refetch lands before the create ack | medium | only the create ack adjusts it | patch: derive from cached rows |
| 3 | blind, edge | New-project dialog hangs offline; a dismissed dialog navigates later on ack | medium | waiter never settles on retries and survives unmount | patch |
| 4 | blind | Client loads every page of a project before rendering | low | fine at v0 sizes; on-demand loading belongs with the board/list story | defer |
| 5 | blind | `useOrgIssuesVersion` is O(n²) while a list loads | medium | hashes every issues query on each cache event; one event per row | patch: version counter |
| 6 | blind | Malformed cursor returns 404 but a bad limit 400 | low | direct | patch (400) |
| 7 | blind | Role mapping untested; targets carry no workspace id | low | v0 has only root; grants come later | defer |
| 8 | blind | Trash, `too_large` and page-size caps untested | low | tests only; trash arrives later, `too_large` and caps are direct | patch (`too_large`, cap) |
| 9 | blind | Constraint mapping matches SQLite error text; status/type inserts unmapped | low | direct use of extended result codes | patch |
| 10 | blind, edge | Project colours shift as projects are added; ordering by id, not creation | low | direct: hash of project id for colour; order by `created_at, project_id` | patch |
| 11 | blind | Project/issue writes have no audit or undo | false | versions and activity come in later stories; FR-71 audit lists no project events | reject |
| 12 | blind | DB doesn't enforce status/type belonging to the issue's project; `priority` unchecked | low | handlers enforce it; a composite FK is direct in a new table | patch |
| 13 | blind, edge | J/K stops at unsaved rows; position counts them | low | direct: skip keyless rows | patch |
| 14 | blind | `escapeAllowed` comment contradicts code | low | direct | patch |
| 15 | blind | Other authors shown as "someone" | low | v0 is root-only | reject |
| 16 | edge | Create-project replay with a different name returns success | low | direct `id_taken` | patch |
| 17 | edge | Replayed issue create after its project is trashed says `id_taken`, not `not_found` | low | no trash in v0 | reject |
| 18 | edge | `too_large` description shows "Try again" | low | direct copy | patch |
| 19 | edge | Client title trim misses U+0085 that Go trims | low | direct | patch |
| 20 | vg | Project-list paging never tested | medium | no test produces a second page | patch |
| 21 | vg | Stale description surviving a restart untested | medium | the `issue:` restore branch never runs in tests | patch |
