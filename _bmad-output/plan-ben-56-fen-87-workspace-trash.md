---
title: Workspace trash for pages, folders and issues
type: feature
ticket: ''
created: '2026-12-13'
status: built
baseline_revision: 'fa2dd12ba864bc910f163ef201d4ea9bc34c6926'
route: full
route_source: auto
risk: high
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: [DESIGN.md, _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md, _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md]
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem** — BEN-56 and FEN-87 cover missing workspace item recovery and permanent removal under FR-21, FR-69 and AD-28.

**Approach** — Use the existing trash units, transactional history commands and Settings trash patterns for a workspace screen.

## Boundaries & Constraints

**Always** — Preserve independent units, check permissions on every request, and require a signed-in browser to purge.

**Never** — Expire trash or expose MCP restore and purge. Container trash stays in Settings.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-69 | Restore | Folder with subtree | All members return together | Block if parent trashed or name taken |
| FR-69 | Restore | Original folder purged | Item returns to Home | Report conflicts |
| FR-21 | Editor | Item trashed by another | Item hidden | Refuse direct writes |
| FR-69 | Purge | Authorized admin | Delete content, history, links and search rows for unit | Roll back partial writes |

</intent-contract>

## Code Map

- `internal/history/containers.go` provides ClearTrashUnit and the existing container contract.
- `internal/store/sqlite/trash.go` provides transactional helpers and container cleanup patterns.
- `web/src/features/settings/TrashSettings.tsx` has the confirmation dialog and row layout.

## Tasks & Acceptance

**Execution**

- [x] `internal/history/workspace_trash.go` and `internal/history/history.go` define authorized listing and restore/purge commands.
- [x] `internal/store/sqlite/workspace_trash.go` implements unit queries, restore and cleanup.
- [x] `internal/adapter/http/workspace_trash.go` serves the session query.
- [x] `web/src/data/trash.ts` and `web/src/features/trash/WorkspaceTrashScreen.tsx` implement list and actions.
- [x] `internal/store/sqlite/workspace_trash_test.go` and frontend tests cover edge cases.

**Acceptance Criteria**

- FR-69 — When an authorized user opens workspace trash, the screen shall identify each manageable unit and who trashed it.
- FR-69 — When restore succeeds, the screen shall display the resulting location.
- FR-69 — When an admin chooses permanent deletion, the dialog shall identify what will be lost.
- FR-69 — When the list is empty or a request fails, the screen shall announce the state.

## Implementation Notes

The existing unit stamp identifies all affected rows. A parent purge relocates independently trashed children to Home or detaches nested issues within the same transaction. Restore still checks the parent's status and the live sibling name constraint. UserOnly guards both commands (FR-64). An admin must administer the workspace to purge. A KB or project editor can recover their own deletions.

## Plan Change Log

## Review Triage Log

## Design Notes

Use an item and its unit ID for commands so stale confirmations cannot purge a newer trash unit.

## Verification

- `go test ./internal/store/sqlite -run Trash` verifies workspace and container lifecycles.
- Run the focused Vitest file for workspace trash.

## Auto Run Result

Status: built

The history, storage, HTTP, web data and view changes listed above implement the workspace trash lifecycle. Permission matrix cases, focused storage tests, screen tests and a browser scenario cover the new behavior. Container confirmation is shared through TrashSettings.tsx and activity names the restore action. The main session owns routing, documentation, browser execution and independent batch review.

Verification passed for the SQLite trash tests and the MCP permission matrix. Vitest passed 5 tests across the workspace trash and activity suites. Targeted Oxlint passed. The browser scenario awaits the integrated binary. The session's agent capacity was allocated to the batch builders, so the implementation ran directly with review delegated at batch level.
