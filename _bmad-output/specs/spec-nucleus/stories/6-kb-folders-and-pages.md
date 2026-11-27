---
title: 'KB folders and pages'
type: 'feature'
created: '2026-11-27'
status: 'done'
baseline_commit: '746142ae3f4e215baad83b10e8953af2357f5857'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The editor only writes to one browser's local storage, and the KB created in story 5 holds nothing. To dogfood, the owner needs real pages in folders, kept on the server, autosaved, and safe from overwriting newer content (CAP-7, CAP-16).

**Approach:**
- **Server:** a `kb` module whose commands create, rename and move folders and pages, and update page content. Each runs through `pipeline.Dispatch`, with AD-10 revision and `content_revision` checks and bumps. A content write against an old `content_revision` is rejected as `stale_revision`, and the rejection carries the latest content.
- **Client:** builds the AD-16 data layer (row caches, id lists and one command queue backed by IndexedDB) and the desktop app frame: a floating rail holding the KB tree, plus the content box (`mockups/key-kb-editor.html`).
- **Pages:** each opens in the story 4 editor at `/o/<orgId>/page/<pageId>` and autosaves. The `/editor` proof page goes away.

## Boundaries & Constraints

**Always:**
- **Storage (org file):**
  - `folders(id, org_id, workspace_id, parent_id, name, revision, created_by, created_at, updated_at)`. Home is the root, with no parent.
  - `pages(id, org_id, workspace_id, folder_id, name, revision, content_revision, content (doc JSON), created_by, created_at, updated_at)`.
  - Names are 1–200 characters, trimmed, with no `/` (it is the path separator for AD-9 page paths). Names are unique case-insensitively among sibling folders, and among the pages of one folder. A folder and a page may share a name.
- **Commands** (minimum role `editor`; root bypass):
  - `kb.CreateFolder{folderId, parentId, name}`, `kb.RenameFolder{folderId, name}`, `kb.MoveFolder{folderId, parentId}` (refuses Home, and moves into itself or a descendant, as `conflict`).
  - `kb.CreatePage{pageId, folderId, name, content?}`, `kb.RenamePage{pageId, name}`, `kb.MovePage{pageId, folderId}`.
  - Creates are idempotent by client id (AD-13). Field commands are last-write-wins with no stale check (AD-12). Name clashes return `conflict` with `details.reason = "name_taken"`.
  - `kb.UpdatePageContent{pageId, baseContentRevision, content}`: the server validates and canonicalizes with `doc.ParseJSON`/`Validate` (invalid → `validation` with the doc path). If the base doesn't match, it returns `stale_revision` with `details{contentRevision, content}`. Otherwise it stores the content and bumps both `revision` and `content_revision`.
  - Every write bumps `revision` (AD-10), implemented as the pipeline's revision hooks for kb items.
- **Queries:** `GET /api/v1/o/{orgId}/w/{wsId}/tree` (folders plus page metadata, no content) and `GET /api/v1/o/{orgId}/pages/{pageId}` (metadata + content + both counters). Each is authorized through `access`.
- **AD-16 client data layer:**
  - Data layer (`web/src/data`):
    - Rows are cached once each (`folder`, `pageMeta`, `pageContent`), and `tree(workspace)` holds ids only.
    - One command queue: FIFO per org, at most one command in flight per target, and a command that depends on an unacknowledged create waits for it.
    - Pending content writes to one page are coalesced into the newest tree. The base is taken at send time from the last acknowledged `content_revision`.
    - Commands persist in an IndexedDB outbox (`idb`) until acknowledged. Network errors and 5xx retry with the same `commandId`. Other rejections roll back the optimistic change, except a rejected create, which stays as a failed row offering Retry or Discard.
    - Sign-out clears the cache and the outbox.
  - Autosave: about 600 ms after the last edit, and immediately on `pagehide`. The Save status reads "Saved · {time}", "Saving…" or "Offline — will retry".
- **Stale content:** when a content write comes back `stale_revision`, autosave pauses for that page. A notice offers "Reload" (load the latest content, discarding local edits) or "Copy my text" (copy the local Markdown-free text to the clipboard). KeepAsVersion comes in story 9.
- **Frame and tree** (DESIGN Frame & navigation, Editor & KB; EXPERIENCE KB tree, focus management):
  - Desktop: the floating rail (org pill, workspace card, collapsible Knowledge header with the tree, footer with sign-out) beside the content box.
  - Tree rules:
    - Folders come first, then pages, each group sorted alphabetically without regard to case. Several folders can be open at once.
    - The open page is shown by accent text and icon, and its folder by an accent open-folder icon. No row ever gets a fill.
    - "New page" and "New folder" are available from a folder's "⋯" menu and from the Knowledge header.
    - Rename works inline (F2 or the menu).
    - Drag shows a drop line. "Move to…" in the menu is the keyboard and touch alternative.
    - The tree is one roving tab stop: arrow keys, Enter, Home/End, type-ahead.
  - Below 600 px the rail is a sheet opened from a header menu button, and the content box fills the screen.
- **Page screen:** location path (mono, "{workspace} / {folder}"), the page name as the display title (editing it renames the page), the editor, and the Save status at top right.
- After sign-in, `/o/<orgId>` opens the workspace's most recently updated page, or an empty state with "New page".
- `/editor` redirects to `/o/<orgId>`.

**Never:** No trash or delete, no templates, Skills, `purpose`, AI or Non-AI tags, versions, `⌘S`, backlinks or live updates (SSE): these are later stories. No KeepAsVersion. No server-side Markdown.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Create page | "New page" in a folder | row appears instantly; editor opens; key confirmed by server | rejected → failed row with Retry/Discard |
| Duplicate name | rename page to a sibling's name (any case) | — | `conflict` `name_taken`; inline message; name reverts |
| Autosave | type, wait | one `UpdatePageContent` with base = last ack; status "Saved · now" | network down → "Offline — will retry", same `commandId` retried |
| Stale | content changed by another tab, then autosave | — | `stale_revision` with latest; autosave paused; notice with Reload |
| Coalesce | many edits while a save is in flight | exactly one follow-up write carrying the newest tree | N/A |
| Move folder | drag folder A into its own child | — | `conflict`; tree unchanged |
| Reload mid-save | edit, close tab within 600 ms | content saved (pagehide flush / outbox replay on next open) | N/A |
| Invalid content | tree failing `doc.Validate` | — | `validation` with path; nothing stored |
| Replay | same `commandId` resent | stored result, no second create | N/A |

</frozen-after-approval>

## Code Map

- `internal/kb/` (new) -- commands, queries, ports; registers in `init`; uses `doc` for validation. Must not import `org` internals: workspace/KB lookup through an `org` query interface or `access` target.
- `internal/pipeline/steps.go` -- revision check/bump hooks are no-ops today; kb implements them for its items via an interface the pipeline calls (no domain import into pipeline).
- `internal/store/sqlite/migrations/org/0003_kb.sql` -- folders exist from story 5 (Home); add pages and missing columns.
- `internal/adapter/http/api.go` -- add the tree and page read routes.
- `internal/archtest/arch_test.go` -- `kb` edges per the spine diagram.
- `web/src/data/` -- extend the existing client into the AD-16 queue and caches; `web/src/editor/Editor.tsx` -- reuse as is.
- `web/src/features/editor-proof/` -- remove; keep its sample doc only if useful for tests.
- `web/src/features/kb/` (new) -- rail, tree, page screen; `web/src/ui/` -- frame components.
- `mockups/key-kb-editor.html` -- visual reference.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/kb` + migration + revision hooks + read routes -- server side of the matrix.
- [ ] Go tests -- every server matrix row, cross-org isolation (another org's page is `not_found`), idempotent creates, cycle refusal.
- [ ] `web/src/data` queue, outbox, caches -- AD-16 with vitest for coalescing, per-target ordering, retry with same id, rollback, failed-create row.
- [ ] Rail, tree, page screen, phone sheet, `/editor` redirect -- per DESIGN/EXPERIENCE.
- [ ] Playwright (desktop + phone-touch) -- create/rename/move folders and pages, drag drop line, "Move to…", keyboard tree, autosave + reload persists, stale notice via a second tab, offline retry.

**Acceptance Criteria:**
- Given a signed-in root, when they create a folder and a page, type, and reload, then the tree and the content are unchanged.
- Given two tabs on one page, when both edit, then the second save gets the stale notice and nothing is overwritten.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- KB specs pass on desktop and phone-touch

## Implementation Notes

- Tables keep story 5's singular naming: `folder` (extended in `0003_kb.sql` with `workspace_id`, `name_fold`, `updated_at`) and a new `page`. Both also carry `name_fold` (sibling uniqueness, case-insensitive) and `trash_unit_id` (for the later `NotTrashed` predicate).
- Every kb command payload carries `orgId`, which picks the org file (like `org.SetOrgMode`).
- Revision steps: `pipeline.RegisterRevisions(kind, …)` plus the `ContentWrite` / `ContentChanger` command interfaces; kb registers `folder` and `page`. Creates insert revision 0, so the bump makes the first stored revision 1. Results implement `pipeline.Finalizer`, so they report the bumped counters.
- Home cannot be renamed either (`conflict`, reason `home`).
- Client queue: FIFO, at most one command in flight per target, waits on unacknowledged targets named in `deps`. Commands that never reach the server (network, 5xx) retry with the same id; `unauthenticated` pauses the queue and keeps the outbox for the same user. Another user's leftover outbox entries are deleted at start. A default-named create ("Untitled", "New folder") that hits `name_taken` retries with the next number.
- A stale rejection whose latest content equals the tree this tab sent counts as saved (a replay whose first answer was lost).
- Editor e2e specs now open real pages; `web/e2e/sample-doc.ts` keeps the proof page's sample.

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | blind, edge | Writes ignore a disabled KB or trashed workspace that reads enforce | medium | write handlers look up only the row | patch |
| 2 | blind | Losing a check-then-insert race returns a raw 500 | low | writes to one org file are serialized (one writer, `BEGIN IMMEDIATE`), but mapping UNIQUE failures to `name_taken` is direct | patch |
| 3 | blind, edge | Idempotent create with the same id but a different payload returns the old row; a trashed id hits the primary key (500) | medium | `createFolder`/`createPage` | patch (`conflict` `id_taken`) |
| 4 | blind, edge | Name folding misses Unicode normalization; migration folds with SQLite `lower()`; invisible format-only names accepted | medium | `foldName` is `ToLower`; backfill differs from Go | patch |
| 5 | blind | Client name rules miss control characters; copy wrong for `name_control` | low | direct | patch |
| 6 | blind, vg, edge | "Own write landed" check compares canonical server content to the client tree | medium | server canonicalizes (`Validate`), so a tab's own write can show as stale and pause autosave | patch: compare after canonicalizing, or have the server mark replays |
| 7 | blind | Stale-conflict local edits live only in memory | medium | a reload or crash loses them; outbox promises no lost write | patch: persist the conflicted local tree in IndexedDB until resolved |
| 8 | blind | No multi-tab coordination of the shared IndexedDB outbox | medium | every tab replays every entry and deletes others' | patch: per-tab ownership with Web Locks; orphaned entries adopted only when their tab is gone |
| 9 | blind, edge | Entries queued before `start()` keep `userId ''` on disk and get deleted after reload | medium | `queue.ts:99` | patch |
| 10 | blind, edge | Outbox write errors silent; 5xx retried forever, blocking the target | medium | `persist` swallows errors; no attempt cap | patch |
| 11 | blind, vg | Untested: cross-workspace move, migration backfill on existing org files, kb row missing | medium | backfill can write NULL into `NOT NULL workspace_id` and abort the migration | patch (COALESCE + tests) |
| 12 | blind | UI ignores role (read-only users see editable pages) | low | v0 has only root; grants come with multi-user | defer |
| 13 | blind | KB writes have no audit, history or undo | false | versions are story 9 and activity/undo come after v0; FR-71's audit list has no page events | reject |
| 14 | blind, edge | Cycle check fails open after its bound; one query per level | medium | `commands.go:324-334` | patch (error at bound; recursive CTE) |
| 15 | blind | Identical content still bumps `content_revision`; no size limit | medium | needless stale conflicts in other tabs; unbounded body and stale details | patch (skip bump on identical tree; `too_large` above a limit) |
| 16 | vg | IndexedDB outbox never exercised (reload test passes via keepalive) | medium | no test touches `idbOutbox` | patch |
| 17 | vg, edge | Keepalive limit counts UTF-16 units, not bytes | medium | non-ASCII pages exceed 64 KiB and the closing save fails | patch |
| 18 | edge | Tree with no Home returns an empty `homeFolderId` | low | direct guard | patch |
| 19 | edge | Rejected field command's rollback chain broken (`prev` undefined, not persisted) | medium | `kb.ts:533-541` | patch |
| 20 | edge | Pagehide flush when the content write is blocked behind an in-flight one | low | relies on the IndexedDB put; covered by rows 16–17 | patch with row 16 |
| 21 | edge | Page from another workspace shown with `workspaces[0]` | low | v0 has one workspace; direct fix | patch |
| 22 | edge | Disabled KB shows a load error instead of an off state | low | direct | patch |
| 23 | edge | Dropping a folder onto its descendant announces a move the server refuses | low | direct client guard | patch |
| 24 | edge | Move dialog with no other folders has nothing focused | low | direct | patch |
| 25 | edge | Landing compares `updatedAt` as strings and includes pending rows | low | direct | patch |
| 26 | edge | `/editor` proof content becomes unreachable | low | the owner was told the proof page goes away in story 6 | reject |
