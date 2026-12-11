---
title: 'Sub-issues and typed issue links (tasks 24–25)'
type: feature
ticket: 'BEN-43'
created: '2026-12-11'
status: built
baseline_revision: 'a28a7f41299b9b35bc56b30b53f04c5f187b3c3c'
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
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/plan-ben-40-issue-attributes.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Traces:** FR-42, FR-43, FR-59, AD-28, AD-29; Nucleus issues BEN-43, FEN-64, BEN-44, FEN-65

**Problem:** Issues cannot be broken into sub-issues or linked to each other with a type, so a user or agent cannot record structure (parent/child) or dependencies (blocks, duplicates, relates to).

**Approach:** A parent on the issue row (same project, any depth, cycles refused), with the AD-28 `subIssues` trash choice made real. Typed issue→issue links as explicit rows in the `links` module's one table, stored once in canonical direction with the inverse computed on read (AD-29). Web: Parent in the sidebar, a Sub-issues section and a Links section on the issue view.

## Boundaries & Constraints

**Always:**
- Parent: same project only; a parent that is the issue or any of its descendants is refused `validation` reason `cycle`; another project's issue `validation` reason `parent_project`. `issues.SetParent` is a field command (AD-12), Editor, versioned (`parentId` attribute) and in activity (`parent`).
- Reading an issue lists its live sub-issues (key, title, status) in number order; trashed ones hidden.
- MCP creates sub-issues: `issue_create` and `issue_create_many` take an optional `parent` (key); each created issue is checked like SetParent.
- Trash (AD-28): `history.TrashItem` on an issue with live sub-issues needs `subIssues`; `trash` stamps every descendant into the unit; `detach` clears each direct sub-issue's parent in the same command (listed in `Affects()`); for a non-Admin, `trash` needs every descendant's `created_by` to be the actor. Today TrashItem is Admin-only (BEN-29 widens it): implement the created_by rule in the stamp so it holds when widened, with a unit test.
- Typed links: types `blocks`, `duplicates`, `relates`; stored once in canonical direction (`blocks`/`duplicates` as given, `relates` ordered by lower id); reads return `blocks`/`is blocked by`, `duplicates`/`is duplicated by`, `relates to` at each end. A self link, or a second link of the same type between the same two issues (either direction for `relates`), is refused (`validation` reason `self`, `conflict` reason `link_taken`). Links to trashed issues are hidden and return on restore. Link commands list both issues in `Affects()`, need Editor on both, and write activity on both issues (`links`).
- `links` stays free of `issues` and `org` imports; `issues` stays free of `links` (arch test).
- UI keeps DESIGN tokens; keyboard operable; refusals show their reason in place.

**Never:**
- Board "↳ parent" hint, list nesting/expand (commit 3, FEN-66/67).
- Restoring single trashed issues in the UI (not built yet anywhere).
- Changing who may trash (BEN-29).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-42 | Set parent | A.parent = B (same project) | A listed under B's sub-issues with status | — |
| FR-42 | Cycle | B.parent = A while A.parent = B, or A.parent = A | refused | `validation` reason `cycle` |
| FR-42 | Other project | A.parent = issue of another project | refused | `validation` reason `parent_project` |
| AD-28 | Trash with children, no choice | trash B with live sub-issue A | refused | `validation` reason `sub_issues` |
| AD-28 | detach | trash B, `subIssues: detach` | A has no parent, B trashed alone | — |
| AD-28 | trash | trash B, `subIssues: trash` | B and all descendants in one unit | non-Admin with a descendant created by someone else: `forbidden` |
| FR-43 | Link | A blocks B | A shows "blocks B", B shows "is blocked by A" | — |
| FR-43 | Self / duplicate | A blocks A; A relates B twice / B relates A | refused | `validation` `self` / `conflict` `link_taken` |
| FR-43 | Trashed end | B trashed | link hidden at A; back on restore | — |

</frozen-after-approval>

## Code Map

- `internal/store/sqlite/migrations/org/0016_sub_issues_links.sql` -- `issue.parent_id TEXT` + index `(parent_id)`; `link.link_type TEXT` (NULL for existing rows; CHECK in blocks/duplicates/relates) — rebuild `link` table if CHECK widening needed; unique index on `(source_id, target_id, link_type)` for explicit issue links; `activity` unaffected.
- `internal/issues/issues.go`, `commands.go` -- `Issue.ParentID`; `CmdSetParent`; `setParent` with ancestor walk via Port `Ancestors`/`Issue`; `createIssue`/`createIssues` take `parent` (key or id).
- `internal/issues/trash.go` -- `issueTrash.Stamp` implements sub-issue handling: Port `LiveChildren(id)`, `Descendants(id)`; `detach` → `SetParent(child, "")` and returns them as extra affected items; `trash` stamps descendants; created_by check for non-Admin (`access.RoleOn` < Admin on the issue).
- `internal/history/trash.go` -- already validates `subIssues`; make sure Affects includes detached children (from `pipeline.Trashed.Items`).
- `internal/issues/versions.go` -- `parentId` attribute + restore subcommand.
- `internal/issues/reader.go` -- `IssueView.SubIssues []IssueSummary{ID,Key,Title,StatusID}`, `Parent` summary.
- `internal/links/links.go`, `commands.go`, `reader.go` -- `CmdLinkIssues`, `CmdUnlinkIssues` (pairCmd-like, both issues); `IssueLinks` read adds `Typed []TypedLink{LinkID, Type (as seen from this issue), Issue IssueSummary}`; Store `TypedLinks(issueID)` live ends only.
- `internal/store/sqlite/links.go`, `issues.go` -- queries and port methods above.
- `internal/history/activity.go` -- `issues.SetParent` → `parent`; `links.LinkIssues`/`UnlinkIssues` → `links` (activity rows for both affected issues).
- `internal/adapter/mcp/issues.go` (+ links tools file) -- `issue_set_parent` (parent key or empty), `issue_link` (from key, type, to key), `issue_unlink` (link id or same triple); `issue_get` returns `parent`, `subIssues`, `links`; `issue_create(_many)` `parent`; `issue_trash` passes `subIssues`.
- Matrix/tool tests in `internal/adapter/mcp`.
- `web/src/data/client.ts`, `issues.ts` -- types; `setParent`; sub-issue create with parent; link/unlink via commands; query for typed links (`/issues/{id}/links` already exists — extend).
- `web/src/features/issues/IssueScreen.tsx` -- sidebar Parent (after Due date) using FilterPicker of the project's issues (excluding self and descendants known), cycle refusal shown in place; Sub-issues section under the description (status icon, key, title, add-sub-issue inline input); Links section (grouped by type, add: type select + issue search by key or title, remove ×). Back from a sub-issue goes to its parent, one level per press (route state `issueTrail`: the keys walked through Sub-issues).
- Trash dialog on the issue (if an issue trash action exists in UI; otherwise via the MCP path only) — check `web/src` for an issue trash control; if none exists, add "Move to trash" in the issue's ⋯ with the sub-issues question (Yes offered to non-Admin only when they created the whole set).
- `web/e2e/subissues-links.spec.ts`; docs: EXPERIENCE Issue view, PRD FR-42/43 Built notes, ARCHITECTURE-SPINE AD-28/29 Built notes, README tools.

## Tasks & Acceptance

**Execution:**
- [x] migration + store
- [x] issues: parent command, create with parent, trash stamping, versions, reader; unit tests per matrix row
- [x] links: typed commands, reader, tests
- [x] activity + MCP tools + tests
- [x] web data + IssueScreen sections + parent picker + trash choice + back-to-parent
- [x] e2e + docs

**Acceptance Criteria:**
- WHEN an agent creates issues with `parent`, reading the parent shall list them with their status.
- WHEN a user presses Back on a sub-issue opened from its parent, the parent shall open; pressing Back again shall go to the project list.

## Design Notes

- Typed links share `link` with `origin = explicit`, `source_kind = target_kind = issue`, `link_type` set; issue→page explicit links keep `link_type` NULL.
- Inverse words: `blocks`↔`is blocked by`, `duplicates`↔`is duplicated by`, `relates`↔`relates to` (both ends).

## Verification

**Commands:**
- `go test ./internal/...` -- pass
- `cd web && npx vitest run` -- pass
- `scripts/dev.sh e2e web/e2e/subissues-links.spec.ts` -- pass

## Review Triage Log

Pass 1 (quick): high 1, medium 3, low 3, false 0. All routed to patch (localized fixes inside the change).

| Finding | Verdict | Route | Evidence |
|---|---|---|---|
| Web hierarchy and trash descendants from the paginated list cache | high | patch | `IssueViewJSON.parent/subIssues` unused; trash dialog hides the choice when the cache lacks children, server refuses `sub_issues` |
| Detach leaves no version or activity on sub-issues | medium | patch | Activity records only the primary item for TrashItem; record versions only the root |
| Typed links share `Truncated` and the page groups' MaxLinks | medium | patch | `typed` sets IssueLinks.Truncated read as linkedPages.truncated |
| DESIGN.md lacks Links section and trash dialog | medium | patch | DESIGN Issue view → Main lists Sub-issues, Linked pages, Activity only |
| Reverse-link refusal names the viewed issue | low | patch | rejectTyped names toIssueId, the viewed issue for reverse relations |
| Trash-all rule skips the root's creator | low | patch | PRD FR-42: "created every issue in the set" |
| issue_unlink by linkId returns empty type/to | low | patch | out.To/out.Type copied from empty input |
