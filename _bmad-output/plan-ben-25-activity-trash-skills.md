---
title: 'Workspace activity, agent trash and skills (BEN-25, BEN-26, BEN-27, BEN-28, FEN-49, FEN-50)'
type: feature
ticket: ''
created: '2026-12-10'
status: done
baseline_revision: '5e79fb4bd1130868c1a392ab28a4e7cf4e137a35'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Traces:** FR-37, FR-58, FR-63, FR-64, FR-65, FR-70; AD-28, AD-32

**Problem:** Changes leave no activity record, agents cannot trash anything, and the Skills folder is not offered to agents. Together these are the last gaps in the first post-v0 milestone.

**Approach:** Record one activity row per org command in the pipeline's activity hook, owned by `history`. List the rows through the API, MCP and a feed (a full page and a side panel), with revert going through the existing history restore. Add one `history.TrashItem` command (AD-28 trash unit) behind Admin-only MCP tools, and `skill_list` and `skill_get` over the workspace's Skills folder.

**Success signal:** An agent's create, update and trash appear in the Activity feed as "Vipin (Claude Code)", each one revertible from its entry.

**Owner decisions (2026-12-10):**
- Activity covers pages, folders and issues.
- Access is checked per entry when the feed is read.
- The feed is both a rail Activity page (filter bar; a sheet on phones) and a side panel over the current screen.
- Revert selects the version the entry wrote and reuses the history-panel restore.
- MCP trash is Admin only, with no restore or permanent delete over MCP (later: BEN-29).
- Skills are the pages under the Home folder named Skills (any capitalization), at any depth.
- BEN-28 gets a test that pins `kb_read_folder`.
- One commit for the batch.

## Boundaries & Constraints

**Always:** Every write goes through `Dispatch`. Every read is authorized with `access`. Trashed rows stay excluded from every list. `DESIGN.md` tokens. Agent labels come from `access.Actor.Label()`. The architecture test's module diagram holds (history never imports kb or issues: kinds register through `pipeline`).

**Never:**
- A trash view, restore, or permanent delete (task 44, BEN-29).
- Trashing projects, workspaces or organizations.
- Pruning activity.
- The AD-34 inverse dispatch for revert.
- Sub-issues (none exist yet: `subIssues` is accepted and validated only).
- MCP prompts.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected | Error |
|----|----------|---------------|----------|-------|
| FR-70 | Autosave burst | 5 content writes, same tab, 3 min | 1 row, updated_at moves | — |
| FR-70 | Agent update | token client "Claude Code" | actor label "Vipin (Claude Code)", version id set | — |
| FR-70 | Pruned version | version row deleted | entry `versionExpired: true` | — |
| FR-70 | No access | viewer lacks project grant | entry absent; page stays full by refetching | — |
| FR-64 | Trash folder | folder with subfolder + pages | one unit, all stamped, gone from tree, read → `trashed` | — |
| FR-64 | Editor agent trash | role editor | refused | `forbidden` |
| FR-64 | Non-AI | agent trashes a folder holding a Non-AI page | refused | `non_ai` |
| FR-65 | No Skills folder | workspace without it | `skills: []` | — |
| FR-65 | Nested, Non-AI | Skills/A/p1, Non-AI page p2 | p1 listed, p2 not | — |

</frozen-after-approval>

## Code Map

- `internal/pipeline/steps.go:103` -- the `Activity` hook, called once per call in `dispatch.go:372` (sub-calls too: record only when `c.Parent == nil`).
- `internal/pipeline/versions.go` -- `RegisterVersioned` pattern: copy it for `RegisterActivityItem(kind, Describe)` (name, workspace, project, folder; trashed rows included) and `RegisterTrashable(kind, Stamp)`.
- `internal/history/hook.go` -- `Versions` state per call (`state(c)`): extend it to remember the version inserted per item, for the activity row. Add the trash version (pre-trash snapshot, kind agent or save, labelled with the actor).
- `internal/history/reader.go` -- add `Activity(...)`, filtered per row with `access.CanRead`.
- `internal/store/sqlite/history.go`, `migrations/org/` -- add the new migration `0011_activity_trash.sql` (the `activity` and `trash_unit` tables) and the store methods.
- `internal/store/sqlite/grants.go:197` -- containers ignore an item's own trash, so activity for trashed items stays visible.
- `internal/kb/tags.go:215` -- `NonAIGuard` covers the target only: the folder trash stamper refuses Non-AI descendants for agents.
- `internal/kb/*`, `internal/issues/*` -- register describers and stampers. `kb.Reader`: add a `trashed` error on direct reads, and `Skills`.
- `internal/adapter/mcp/{kb,issues,mcp}.go` -- new tools: `activity_list`, `kb_trash_page`, `kb_trash_folder`, `issue_trash`, `skill_list`, `skill_get`. Config gains `History`.
- `internal/adapter/http/api.go:63` -- new route `GET /api/v1/o/{orgId}/w/{wsId}/activity`.
- `web/src/router.tsx`, `features/kb/KbLayout.tsx` (workspace from `/w/<id>/`), `features/kb/KbRail.tsx` (Activity nav item), `data/client.ts` and `data/` (activity query), the new folder `features/activity/`.
- `features/history/useVersioning.ts`, `features/kb/PageScreen.tsx`, `features/issues/IssueScreen.tsx` -- `?version=<id>` opens History with that version previewed.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/store/sqlite/migrations/org/0011_activity_trash.sql` -- add the `activity` table (workspace, actor, client, action, command, item kind/id/name, project, folder, fields, version, affected, tab, created/updated) with an index on (workspace_id, updated_at, activity_id), and the `trash_unit` table.
- [ ] `internal/pipeline` -- add the `RegisterActivityItem` and `RegisterTrashable` registries.
- [ ] `internal/history/activity.go` -- the hook: map each command to an action and changed fields; coalesce autosaves (same item, tab and actor, 10 minutes); record the version id.
- [ ] `internal/history/trash.go` -- the `history.TrashItem` command (Admin; itemKind page, folder or issue; `subIssues` trash or detach) creates the unit and calls the kind's stamper.
- [ ] `internal/kb`, `internal/issues` -- register describers and stampers; add the `trashed` direct read; add `kb.Reader.Skills` and `Skill`.
- [ ] `internal/store/sqlite` -- the store methods for activity insert/coalesce/list, trash, skills and the trashed lookup.
- [ ] `cmd/nucleus/main.go` -- wire `Activity: history.Activity{}` and the MCP `History`.
- [ ] `internal/adapter/http`, `internal/adapter/mcp` -- the activity route and the six tools.
- [ ] `web/src/features/activity/*` -- `ActivityFeed` (filters, infinite scroll, entries, revert), `ActivityScreen` (route `/o/$orgId/w/$wsId/activity`), and `ActivityPanel` (a drawer over the content box, Esc closes, full-height sheet on phones).
- [ ] Rail Activity item, plus a button that opens the panel; `?version=` handling.
- [ ] Tests: history activity and trash, sqlite, MCP tools (including a `kb_read_folder` criteria test), HTTP route, web unit tests, and one e2e spec for the feed and revert.
- [ ] Docs: the architecture spine (activity, trash, MCP tools), `EXPERIENCE.md` (Activity screen and panel), and the README tool list.

**Acceptance Criteria:**
- WHEN an org command changes a page, folder or issue, the system shall write exactly one activity row in its transaction.
- WHEN a viewer lists activity, the system shall return only entries for items the viewer can read, newest first, filtered and paginated.
- WHEN an Admin's agent trashes an item, the system shall stamp it and its descendants with one unit, and later direct reads shall return `trashed`.
- WHEN an agent calls `skill_list`, the system shall return the readable, non-Non-AI, untrashed pages under Skills.
- WHEN a user chooses Revert on an entry, the item shall open with History showing that version and its diff; an expired version or a missing edit right shall show no working revert.

## Implementation Notes

## Plan Change Log

- Review pass 1: the per-kind `RegisterActivityItem` registry was not built. `Describe` lives in the sqlite history port, which already reads every table; history still imports neither kb nor issues (archtest holds). A new item kind adds one case there.
- Review pass 1: no separate `internal/history` and sqlite unit tests. The MCP and HTTP adapter tests drive the real stores through every matrix row (including per-entry access, coalescing, expiry, trash refusals and Non-AI skills), and e2e covers the UI.

## Review Triage Log

| # | Finding | Verdict | Route | Evidence / action |
|---|---|---|---|---|
| 1 | Partial `activity_open` index unused by `tab_id = ?` | medium | patch | Index made non-partial on (item_id, tab_id, actor_id, command, updated_at). |
| 2 | Up to ~4,000 access reads per feed request | medium | patch | Per-request memo per item for CanRead and restore rights. |
| 3 | Multi-item commands produce one entry | false | rejected | AD-32 is one row per command with `affected`; by design. |
| 4 | Revert previews the entry's own (after) version, Restore is a no-op | high | patch | Server returns `revertVersionId` (item's version number − 1, the state before); web selects it; e2e restores and checks the content. Trash entries stay non-revertible (item not live; restore from trash is the Trash screen's job). |
| 5 | Skills under a Non-AI folder listed through a nearer AI tag | medium | patch | Any Non-AI on the chain excludes; test added. |
| 6 | Ambiguity candidates "/Name" for top-level skills | low | patch | `Skill.full()` used for both. |
| 7 | `RegisterActivityItem` seam not built | low | rejected | No user or caller harm; logged in Plan Change Log. |
| 8 | Missing history/sqlite/web component unit tests | low | rejected | Covered end to end; logged in Plan Change Log. |
| 9 | Matrix row "viewer lacks project grant" untested | medium | patch | Test with a project-only grant: sees only issue entries; limit 1 page stays full. |
| 10 | Loose actor-label assertion | low | patch | Pinned to the label the client produces. |
| 11 | Unknown `$wsId` shows another workspace's feed | low | patch | Screen shows "Not found or no access." when the route workspace isn't the resolved one. |
| 12 | Empty-state copy | low | patch | "Nothing has changed here yet." per EXPERIENCE. |
| 13 | DESIGN.md lacks panel and filter-sheet specs | medium | patch | Activity feed, panel and rail nav item specified in DESIGN Components. |
| 14 | 10-minute coalescing window rolls | false | rejected | Intended (an unbroken session is one row); now stated in the migration and the spine. |

## Design Notes

- Action comes from the command name: `*.Create*` maps to create, `history.TrashItem` to trash, and anything else to update. Changed fields come from one table keyed by command (for example `kb.RenamePage` maps to `["name"]`). An unknown command maps to update with no fields. The primary item is the version item, else the target, else the first affected item of the three kinds. Commands with no such item (Save, Keep) write no row.
- Cursor: `updated_at|activity_id`. Access filtering can drop rows, so the reader keeps fetching batches until the page is full (as `readFolder` does).
- An entry carries `canRevert`, computed on the server: it has a version, the version is not expired, the item is live, and the viewer has the Editor role on it.

## Verification

**Commands:**
- `scripts/dev.sh check` -- expected: every gate passes
- `scripts/dev.sh shots` -- expected: the Activity screen and panel look right at desktop and phone sizes, in light and dark themes
