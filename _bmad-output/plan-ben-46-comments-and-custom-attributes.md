---
title: 'Issue comments with timeline, and custom attributes (tasks 29–30)'
type: feature
ticket: 'BEN-46'
created: '2026-12-11'
status: built
baseline_revision: '5db0de67a22a3d7e7e83a4ecf214b4ad039f8630'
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
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups/key-issue.html
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/plan-ben-40-issue-attributes.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Traces:** FR-48, FR-49, FR-59, AD-6, AD-28, AD-32; Nucleus issues BEN-46, FEN-69, BEN-47, FEN-70

**Problem:** Nobody can discuss an issue in Nucleus, its history of changes is only in the workspace feed, and organizations cannot add their own issue fields.

**Approach:** Flat, append-only comments on issues, shown with the issue's activity in one oldest-first timeline (API, MCP, issue view). Organization and workspace admins define typed custom attributes that every issue beneath them reads and writes in the sidebar, the API and MCP.

## Boundaries & Constraints

**Always:**
- Comments (AD-32): `issues.AddComment {issueId, commentId, markdown | content}`: Editor on the issue; body is a canonical `doc` tree (same strict check as descriptions, max 256 KiB); append-only (no edit). Adding or trashing writes activity on the issue (changed field `comments`) and bumps the issue's `revision` with no issue version and no `content_revision` change. Trash: `issues.TrashComment` allowed for the comment's author or an Admin on the issue (`admin_or_owner`), as a single-item trash unit (AD-28); trashed comments leave the timeline. Entries keep the author's label and, for agents, the client (`User (Client)`).
- Timeline: `GET /api/v1/o/{org}/issues/{id}/timeline?cursor&limit` and MCP `issue_timeline`: comments and the issue's activity entries merged oldest first, cursor-paginated (default 50, max 200), each entry `{kind: comment|event, at, actorLabel, actorKind, client, ...}`; activity events reuse the activity reader's access checks. MCP `issue_comment_add`, `issue_comment_trash`.
- Custom attributes (owner, 2026-12-11): types `text` (≤ 500 chars), `number` (finite, JSON number), `select` (one of 1–50 admin-defined options, each ≤ 30 chars), `date` (`YYYY-MM-DD`), `user` (a project member, as BEN-40). Defined at organization or workspace level by an Admin of that level; projects cannot define their own. At most 20 apply to any project (org + workspace combined; creating a 21st is `conflict` reason `limit`). Names 1–30 chars, unique case-ignored across the org's attributes plus that workspace's (a workspace attribute cannot reuse an org attribute's name: `validation` reason `name_taken`). Commands `issues.DefineAttribute`, `RenameAttribute`, `SetAttributeOptions` (select), `DeleteAttribute` (removes its values everywhere); activity on the org/workspace-level item is not required, but each command bumps nothing on issues.
- Values: `issues.SetAttribute {issueId, attribute (name or id), value}` (null or "" clears): Editor, field command (AD-12), validated by type (`validation` reason `attribute_value` with the type), versioned (attribute `custom` map) and in activity (changed field `custom:<name>`). `issue_get`/`issue_list` and the API return `custom: {name: value}` plus the applicable definitions.
- Record an ADR (nucleus-kb): definitions live in their own table and merge org + workspace rather than resolving through the AD-6 override cascade.
- UI: Activity timeline section on the issue view (DESIGN Timeline, Comment composer, agent comment styling), comment box with the editor's formatting (`⌘↵` posts), long timelines load older entries in pages; "Trash comment" for own comments and admins. Settings: an "Issue attributes" section on organization and workspace settings (FEN-52 layout) to add, rename, edit options and delete, with the 20 cap shown; the sidebar shows the applicable attributes after Parent with an input per type; invalid values shown in place.
- DESIGN tokens; keyboard operable; read-only users see the timeline and values without inputs.

**Never:**
- Comment threads, reactions, @mentions, editing comments (FR-48 out of scope).
- Locks on attribute definitions, project-level definitions, filtering/grouping by custom attributes (file Backlog if wanted).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-48 | Agent comment | MCP `issue_comment_add` | timeline shows it with "User (Client)"; issue revision +1, no version | — |
| FR-48 | Trash someone else's comment | Editor, not author | refused | `forbidden` |
| FR-48 | Timeline paging | 120 entries | 3 pages oldest first, no gaps or repeats | bad cursor `validation` |
| FR-49 | Workspace reuses org name | org has "Team", workspace defines "team" | refused | `validation` `name_taken` |
| FR-49 | Cap | 20 apply, define 21st | refused | `conflict` `limit` |
| FR-49 | Bad value | number attribute, value "abc"; select not an option | refused | `validation` `attribute_value` |
| FR-49 | Delete definition | attribute with values | values gone from every issue | — |

</frozen-after-approval>

## Code Map

- `internal/store/sqlite/migrations/org/0018_comments_attributes.sql` (number after commits 2–3) -- `comment (org_id, comment_id, issue_id, body, created_by, actor_label, actor_kind, client, created_at, trash_unit_id)`; `attribute_def (org_id, attr_id, level org|workspace, scope_id, name, type, options JSON, rank, created_by, created_at)`; `issue_attr (org_id, issue_id, attr_id, value JSON, PK(issue_id, attr_id))`; widen `trash_unit.root_kind` and `activity.item_kind` CHECKs only if needed (rebuild like 0013).
- `internal/issues` -- `comments.go` (AddComment, TrashComment, reads), `attributes.go` (definition commands, SetAttribute, validation by type), `versions.go` (`custom` attribute map), `reader.go` (custom values + definitions in list/view), `trash.go` (comment trashable).
- `internal/history` -- activity `changedFields` for the new commands; timeline merge: either a `history.Reader.ItemActivity(item, cursor)` plus merge in a small adapter-level function, or a reader in the adapter composing issues comments and history activity (the adapter may import both; modules must not).
- `internal/adapter/http/api.go`, `internal/adapter/mcp/issues.go` -- timeline route; MCP tools `issue_comment_add`, `issue_comment_trash`, `issue_timeline`, `attribute_list`, `attribute_define`, `attribute_rename`, `attribute_set_options`, `attribute_delete`, `issue_set_attribute`; matrix and tool tests.
- `web/src/data` -- timeline query (infinite), comment commands (optimistic append), attribute definitions and SetAttribute field command.
- `web/src/features/issues/Timeline.tsx` (new), `IssueScreen.tsx` (section + sidebar custom rows), `web/src/features/settings/IssueAttributes.tsx` (new) in `LevelSettingsScreen.tsx`.
- `web/e2e/comments.spec.ts`, `web/e2e/custom-attributes.spec.ts`; shots for `issue` and `settings` already exist.
- Docs: PRD FR-48/49 Built notes, ARCHITECTURE-SPINE AD-32/AD-6 Built notes, EXPERIENCE rows, README tools; ADR via nucleus-kb (done by the orchestrator).

## Tasks & Acceptance

**Execution:**
- [x] migration + store
- [x] comments: commands, trash, timeline read; tests per matrix row
- [x] custom attributes: definitions, values, validation, versions, reads; tests per matrix row
- [x] HTTP + MCP + tests
- [x] web: timeline and composer; settings section; sidebar inputs
- [x] e2e + docs

**Acceptance Criteria:**
- WHEN a user posts a comment, it shall appear at the end of the timeline at once and stay after reload.
- WHEN an organization admin defines a select attribute, every issue in every project of that organization shall show it in the sidebar.

## Verification

**Commands:**
- `go test ./internal/...` -- pass
- `cd web && npx vitest run` -- pass
- `scripts/dev.sh e2e web/e2e/comments.spec.ts web/e2e/custom-attributes.spec.ts` -- pass

## Review Triage Log

Pass 1 (quick): high 1, medium 5, low 4, false 0. All routed to patch.

| Finding | Verdict | Route | Evidence |
|---|---|---|---|
| Trashed comment unit can't be restored or purged | high | patch | RestoreItem/PurgeItem accept project/workspace only; PRD FR-48 says restorable |
| Timeline reads history's activity table from the issues store | medium | patch | plan Boundaries → Timeline: reuse the activity reader's access checks |
| Delete-definition test passes vacuously | medium | patch | value cleared by SetAttributeOptions before delete; one issue |
| Option case change clears values | medium | patch | NOT IN json_each case-sensitive; options match case-ignored |
| AddComment retry after trash conflicts | medium | patch | live-only lookup then id-used check counts trashed rows |
| Custom refusal shown under the last-set field | medium | patch | rejection carries no attribute id |
| Number strings via ParseFloat admit hex/underscores | low | patch | plan: finite JSON number |
| MCP issue_timeline has no limit | low | patch | plan: default 50, max 200 |
| Delete confirm uses btn-primary | low | patch | other destructive dialogs use btn-danger |
| Trashed workspaces count toward the cap | low | patch | applying counts unpurged trashed workspaces |
