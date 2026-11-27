---
title: 'Basic issues'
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

## Spec Change Log

## Review Triage Log
