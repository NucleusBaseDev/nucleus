---
title: 'Agents trash and restore under the web rules'
type: feature
ticket: ''
created: '2026-12-24'
status: built
baseline_revision: 'e1483030bccdd8764594662649b302144a14fca9'
route: full
route_source: auto
risk: high
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: [_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md, _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md]
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** `history.TrashItem` is Admin only for everyone, although AD-4 and the PRD let an Editor trash what they created, and no agent can restore anything.

**Approach:** Build the documented admin-or-owner rule in the command for users and agents alike, open restore to agents for units their user trashed, and add the smallest MCP surface to find and restore them.

## Boundaries & Constraints

**Always:** One rule in the command for users and agents. The Non-AI guard covers the item, its folder chain and everything that comes back with it. Each trash and restore writes one activity entry labelled "User (Client)".

**Never:** Permanent delete by an agent. Project, workspace or organization trash or restore over MCP. A schema change.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| AD-4 | Editor trashes own page, folder, issue | user or agent | trashed as one unit | none |
| AD-4 | Editor trashes another's item | user or agent | nothing changes | `forbidden` `created_by` |
| AD-4 | Editor's folder holds others' items | user or agent | nothing changes | `forbidden` `created_by` with count |
| AD-28 | Issue with sub-issues, `trash` | a descendant by someone else | nothing changes | `forbidden` `sub_issues` |
| AD-4 | Editor trashes a project or workspace | user or agent | nothing changes | `forbidden` |
| BEN-29 | Agent restores its user's unit | any role that still edits | item and what went with it return | none |
| BEN-29 | Admin's or root's agent, another's unit | unit id | nothing changes | `forbidden` `trashed_by` |
| BEN-29 | Editor's agent, another's unit | unit id through MCP | unit not revealed | `not_found` |
| AD-14 | Trash or restore under Non-AI | item, folder chain or a descendant | nothing changes | `non_ai` |
| AD-28 | Parent in the trash, name taken | restore | nothing changes | `conflict` |
| AD-28 | Folder deleted for good | restore its page | returns to Home | none |
| AD-13 | Already restored; replayed command id | restore | `not_found`; the first result | none |
| BEN-29 | Any permanent delete | agent of root, an Admin, an Editor | nothing changes | `forbidden` |

</intent-contract>

## Code Map

- `internal/history/trash.go`, `workspace_trash.go`, `containers.go` -- the commands and the workspace trash read
- `internal/kb/trash.go`, `tags.go`; `internal/issues/trash.go`, `comments.go` -- ownership rules and the Non-AI guard
- `internal/store/sqlite/kb.go`, `comments.go`, `workspace_trash.go` -- reads behind them
- `internal/adapter/mcp/activity.go`, `comments.go` -- the tools
- `web/src/features/issues/IssueScreen.tsx` -- the only "Move to trash" in the web app for content

## Tasks & Acceptance

**Execution:**
- [x] `internal/access/access.go` -- `AdminOrOwner`, the one admin_or_owner check
- [x] `internal/history`, `internal/kb`, `internal/issues`, `internal/store/sqlite` -- the trash and restore rules
- [x] `internal/adapter/mcp` -- `trash_list`, `trash_restore`, accurate descriptions
- [x] `web/src/features/issues` -- offer the menu to an Editor on their own issue
- [x] documents and tests for every matrix row

**Acceptance Criteria:**
- BEN-29: WHEN an Editor's agent trashes an item its user may trash in the web app, the system shall trash it.
- BEN-29: WHEN an agent trashes or restores, the system shall write one activity entry labelled with the user and client.

## Implementation Notes

- Implemented in the planning session, without a second agent: the investigation was already in its context.
- `history.TrashItem` registers at Editor; the kind's stamp checks the creator, and containers check Admin in the handler.
- Units are found by id over MCP, so `trash_restore` reads the unit first: `not_found` when the user can't see it, `forbidden` when an Admin's agent may not restore it.
- Agents are refused `history.RestoreItem`, `org.RestoreOrg`, `org.TrashOrg` and `history.TrashItem` on a container: no tool offers them, and the commands now say so.
- Purging a folder stamps the Non-AI tag on what it moves to Home from under a Non-AI folder.

## Verification

**Commands:**
- `go test ./internal/history ./internal/kb ./internal/issues ./internal/access ./internal/adapter/... ./internal/store/sqlite ./internal/archtest` -- expected: pass
- `scripts/dev.sh go-lint` and `scripts/dev.sh api-types --check` -- expected: pass

## Auto Run Result

Status: built

- Summary: Editors and their agents trash what they created; agents restore only what their user trashed; no agent deletes permanently.
- Files changed: the Code Map, plus `internal/access`, `internal/org/trash.go`, `internal/adapter/mcp/trash.go` (new), the README, the PRD, the architecture, `DESIGN.md` and `EXPERIENCE.md`.
- Review: none, no lenses launched
- Verification: the Go packages above, `go-lint`, `api-types --check`, the issue and trash vitest files, and `web/e2e/trash.spec.ts` pass.
- Residual risks: the tree has uncommitted BEN-81 work, so nothing was committed here.
