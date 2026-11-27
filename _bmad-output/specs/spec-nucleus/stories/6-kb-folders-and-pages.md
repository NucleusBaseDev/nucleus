---
title: 'KB folders and pages'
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

## Spec Change Log

## Review Triage Log
