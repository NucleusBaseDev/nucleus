---
title: 'BEN-54, FEN-84, FEN-86: user page templates; show and edit Home purpose'
type: feature
ticket: ''
created: '2026-12-13'
status: built
baseline_revision: '5a58e377beda76eb424eef60d63112fe842b043a'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: [multiple-goals, oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** BEN-54, FEN-84, FEN-86; PRD FR-35, FR-36; AD-4, AD-12, AD-14, AD-20, AD-23

**Problem:** Users cannot mark pages as templates or start a new page from one (FR-36; the spine fixes it as the `is_template` page field, new pages copy the tree with fresh block ids). Home's folder purpose (FR-35) can be set by agents but the web never shows or edits it.

**Approach:** Add an `is_template` page column and a `kb.SetPageTemplate` field command, a `templateId` on `kb.CreatePage` that copies the template's tree with fresh block ids, a `Reader.Templates` list, a GET route and MCP tools `kb_set_template`, `kb_list_templates` and `templateId` on `kb_create_page`. In the web: a "Use as template" toggle in a page row's ⋯ menu, a "Template" badge on tree rows, a picker behind a folder's "New page" (Blank page + the workspace's templates), and Home's purpose shown under the Knowledge heading with "Edit purpose…" in a Home ⋯ menu reusing `PurposeDialog`.

## Boundaries & Constraints

**Always:**
- Every write goes through `pipeline.Dispatch`; `kb.SetPageTemplate` is a field command (last write wins, AD-12), Editor on the page, usable by users and agents.
- Create from template: the actor needs Editor on the target folder (existing) AND read on the template (`access.CanRead`, else `not_found`, naming nothing). The template must be live, flagged `is_template`, and in the same workspace as the target folder.
- The copy gets a fresh id for every block; same-page section links and page links pointing at the template are rewritten to the new page (and to the new heading ids). The original template is never changed. The new page is an ordinary page (not a template, no tag of its own).
- Name: the request's name, or the template's name when none is given; collisions follow the existing rule (`conflict` `name_taken`); the web picks the next free name with the existing `uniqueName` + `autoName` retry. No " (copy)" suffix.
- Files: a copied `nucleus://file/<id>` (image or attachment) is served through the new page to anyone who can read it, under the existing internal/files rule (the item's current content references the file). Verify with a test; do not change internal/files.
- Non-AI (AD-14): agents get `non_ai` when using a template that is (or is under a folder) tagged Non-AI, and `kb_list_templates` omits such templates for agents; `kb_set_template` on a Non-AI item is refused by the existing guard.
- UI keeps DESIGN.md tokens; read-only users see no template toggle, no picker, no Home ⋯ menu, but do see badges and Home's purpose.
- Keep the uncommitted file-upload work (BEN-53/FEN-81/FEN-82) intact: edit shared files surgically, never stash, revert, reset or check out.

**Never:**
- No commit, push, deploy or issue status change; don't run the full `dev check`.
- No built-in templates; no templates across workspaces; no palette "New page" picker (palette and the empty-Home buttons keep creating blank pages).
- No paste-as-Markdown or Mermaid work (a later build).
- Don't change internal/files serving rules or the upload code.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| T1 | Mark/unmark | Editor runs `kb.SetPageTemplate {pageId, isTemplate:true}` then `false` | row `isTemplate` true then false, in tree, page read, MCP entries; revision bumps once per change, none for a no-op | read-only `forbidden`; stranger `not_found` |
| T2 | List | workspace with 2 templates, 1 plain page | `GET /api/v1/o/{org}/w/{ws}/templates` and `kb_list_templates` list the 2 (id, name, folderId, folder path), sorted by path then name | unreadable KB `not_found` |
| T3 | Create from template | `kb.CreatePage {pageId, folderId, templateId}` (no name) | new page named like the template, content equal except every block id is new; template unchanged | — |
| T4 | Self links | template has a link to its own heading | the copy's link points to the new page and its new heading id | — |
| T5 | Not a template / trashed / other workspace | templateId of a plain page, a trashed template, a template in another workspace | `validation` reason `not_template` / `not_found` / `validation` reason `template_workspace` | nothing created |
| T6 | Both sources | templateId with content or markdown | `validation` (existing "both contents" style, reason `template_content`) | — |
| T7 | Unreadable template | actor cannot read the template | `not_found` | names nothing |
| T8 | Name taken | template name already used in the folder, no name given | `conflict` `name_taken`; web retries "Name 2" | — |
| T9 | Uploaded file | template content holds `nucleus://file/<id>` image | files.Reader serves the file through the new page to a reader of the new page; not to a stranger | — |
| T10 | Agent and Non-AI | agent uses a Non-AI (or under Non-AI folder) template; agent lists | `non_ai`; list omits it (users still see it) | — |
| T11 | Picker | folder ⋯ → New page, workspace has templates | dialog: "Blank page" then templates; choosing one creates the page, opens it with the template's content | refusal: row shows failed state with Retry/Discard, page shows error text, announced |
| T12 | No templates | folder ⋯ → New page, none in workspace | blank page created directly (unchanged); dialog's list, if it empties while open, says "No templates in this workspace." | — |
| T13 | Home purpose | Home has purpose "Team handbook" | muted text under the Knowledge heading for every reader; editors get Home ⋯ → "Edit purpose…" (PurposeDialog) to set, edit, clear; kept after reload | failure shows under the purpose line with Retry/Discard and is announced; readers have no ⋯ |

</intent-contract>

## Code Map

Backend:
- `internal/store/sqlite/migrations/org/0019_files.sql` -- last org migration (upload work). Add `0020_page_templates.sql`: `ALTER TABLE page ADD COLUMN is_template INTEGER NOT NULL DEFAULT 0;` (check how migrations are listed/embedded in `internal/store/sqlite/migrate.go` and any migration-count test).
- `internal/kb/kb.go` -- `PageMeta` (add `IsTemplate bool json:"isTemplate"`), command name consts (add `CmdSetPageTemplate = "kb.SetPageTemplate"`), `Port` (add `SetPageTemplate(ctx, id string, on bool) error`). File already has upload edits: edit surgically.
- `internal/store/sqlite/kb.go` -- `pageCols`/`scanPageMeta` (add `is_template` after tag), the explicit page SELECT in `KBStore.Page` (~line 430), `InsertPage` (stays 0), new `SetPageTemplate` via `p.exec`. Grep the package for other `FROM page` scans of PageMeta.
- `internal/kb/commands.go` -- `CreatePage` (~line 452): add `TemplateID string json:"templateId,omitempty"`; `createPage` handler; `init()` registers commands; `MoveFolder.MoreTargets` pattern. `livePage`, `checkID`, `cleanName`, `invalid`, `conflict`, `notFound`, `contentResult`, `c.Wrote`.
- `internal/kb/tags.go` -- `SetFolderPurpose` is the model for a field command; `NonAIGuard.Check` (~line 200) for the template Non-AI check (add a small `sourced` interface implemented by `*CreatePage` returning the template page id).
- `internal/kb/skills.go` -- `Reader.Skills` is the model for `Reader.Templates` (tree walk, Non-AI chain for agents, `access.CanRead` per page, sorting by `FoldName`).
- `internal/doc/tree.go` -- `Doc`, `Node`, `walkBlocks`, `NewID`, `AssignIDs`; `internal/doc/refs.go` -- `TypePageLink` (attr `pageId`), `TypeSectionLink` (attrs `pageId`, `blockId`). Put the copy function in a NEW file `internal/doc/copy.go` (markdown_in.go and replace.go carry upload edits).
- `internal/adapter/http/api.go` -- route list (~line 110, `get(mux, ...)`), `getTree` handler as model. Add `GET /api/v1/o/{orgId}/w/{wsId}/templates` → `{"templates": [...]}`.
- `internal/adapter/mcp/kb.go` -- `pageEntry`/`newPageEntry` (add `IsTemplate bool json:"isTemplate,omitempty"`), `kb_create_page` (add `templateId`; `name` optional when templateId is given), `kb_set_folder_purpose` as model for `kb_set_template`; `skill_list` (grep) as model for `kb_list_templates` (a `reads` tool). `internal/adapter/mcp/mcp.go` header comment lists tools.
- Tests to extend: `internal/kb/kb_test.go` (`newEnv`, `page`, `must`, `reason`, `doc`, `TestRegisteredRoles`, `addWorkspace`), `internal/kb/tags_test.go` (`guarded`, `agent`), `internal/adapter/mcp/tools_test.go` (`checkTools` read/write lists line ~32), `internal/adapter/mcp/matrix_test.go` (`commandCases` ~line 660, `readCases` ~line 913, `toolCases` ~line 1003 — every command, GET route and tool needs an entry), `internal/files/files_test.go` (`newEnv`, `upload`, `e.r.Meta`; add a new file `internal/files/template_test.go` in package `files_test` instead of editing it), `internal/doc` new `copy_test.go`.

Web:
- `web/src/data/client.ts` -- `PageMetaJSON` (add `isTemplate: boolean`); add `getTemplates` only if the web uses it (it need not: the tree has every page's flag).
- `web/src/data/kb.ts` -- `KbData.createPage` (add `templateId` option; payload without content when set), `kb.CreatePage` handlers (~line 668: apply must not seed pageContent for a template create; acked must refetch/invalidate the page's content query), `pageQuery` (~line 395: for a queued template create, wait until it is acked, then read from the server; if it failed, throw its error), field-command helper `field(...)` (~line 724) for `kb.SetPageTemplate`, `kbErrorCopy` (add copy for `not_template`, `template_workspace`), `Unset` type (`isTemplate` absent on optimistic rows).
- `web/src/data/kbHooks.ts` -- `TreeModel`/`buildTree`: add `templates()` (pages with `isTemplate`, sorted by path then name) or compute in the picker.
- `web/src/features/kb/KbTree.tsx` -- row render (TagBadge next to name), `RowMenu` + `Item` type (add `checked?: boolean` → `DropdownMenu.CheckboxItem` so the toggle is a `menuitemcheckbox`), page items list (~line 470), folder "New page" item (~line 463), rejected-event listener (~line 158, skip Home id so the rail owns Home errors).
- `web/src/features/kb/context.ts` -- `useKbActions.newPage` (keep for blank; add `newPageFrom(folderId, template)` using `uniqueName(template.name, siblings)` + `autoName` + `templateId`), and a way to open the picker when the workspace has templates.
- `web/src/features/kb/KbRail.tsx` -- Knowledge head (~line 58): "+" menu "New page" (Home) goes through the picker; add the Home ⋯ button and purpose line.
- `web/src/features/kb/PurposeDialog.tsx` -- reuse as is.
- `web/src/features/kb/TagBadge.tsx`, `web/src/features/kb/kb.css` (`.kb-head`, `.kb-empty` muted text, `.tree-badge`) -- style models.
- `web/e2e/kb-helpers.ts` (`firstOrg`, `cmd`, `createPage`, `createFolder`, `openRail`, `row`, `uniq`, `readTree`), `web/e2e/tags.spec.ts` (menu helpers), `web/e2e/grants.spec.ts` (reader sign-in, `org.GrantRole`), `web/e2e/files.spec.ts` (upload helpers, `uploaded-image` test id), `web/e2e/trash.spec.ts`/`today.spec.ts` (`org.CreateWorkspace` via `cmd`).

## Tasks & Acceptance

**Execution:**
- [x] `internal/store/sqlite/migrations/org/0020_page_templates.sql`, `internal/store/sqlite/kb.go`, `internal/kb/kb.go` -- column, scan, Port method, `IsTemplate` -- storage for the flag.
- [x] `internal/doc/copy.go` + `internal/doc/copy_test.go` -- `CopyTree(d *Doc, fromPageID, toPageID string)` (or equivalent): fresh id for every block, rewrite page/section links whose `pageId` is the source page to the new page and mapped heading ids; tests for fresh unique ids, unchanged text, self links remapped, other pages' links untouched.
- [x] `internal/kb/commands.go` / `internal/kb/templates.go` (new file preferred) -- `SetPageTemplate` command (register Editor), `CreatePage.TemplateID` handling (validation order: ids, both-sources check, template read access, live, flagged, same workspace, name default, idempotency, name taken), `Reader.Templates`, Non-AI guard hook in `tags.go` -- the domain rules.
- [x] `internal/kb/templates_test.go` -- T1, T3–T8, T10 including access (a user granted only on another workspace gets `not_found`), revision bump, template unchanged, `TestRegisteredRoles` entry.
- [x] `internal/files/template_test.go` -- T9: upload an image to a template page, put it in its content, create from the template, `Reader.Meta/Open` through the new page as a reader succeeds and as a stranger is `not_found`.
- [x] `internal/adapter/http/api.go` (+ an `api_test.go` case if similar routes are tested there) -- templates route (T2).
- [x] `internal/adapter/mcp/kb.go`, `mcp.go`, `tools_test.go`, `matrix_test.go` -- `kb_set_template` (changes), `kb_list_templates` (reads), `kb_create_page` `templateId`; descriptions say what each does, that a template is an ordinary page, that the copy takes the template's name unless `name` is given, and that Non-AI templates are not offered to agents; tests for T2, T3 through MCP, T10.
- [x] `web/src/data/client.ts`, `web/src/data/kb.ts`, `web/src/data/kbHooks.ts` + `web/src/data/kb.test.ts` -- data layer for template flag and template creates; vitest for optimistic flag toggle and rollback, template create payload, pageQuery waiting for the ack and erroring on refusal.
- [x] `web/src/features/kb/TemplatePicker.tsx` (new) -- Radix Dialog "New page in {folder}": a list of buttons, "Blank page" first, then templates (name, muted folder path); focus starts on "Blank page"; Escape/Cancel closes and focus returns to the row; empty-list text "No templates in this workspace."; choosing creates and opens the page; a component test if the repo pattern allows (`StorageNotice.test.tsx`).
- [x] `web/src/features/kb/KbTree.tsx`, `context.ts`, `KbRail.tsx`, `kb.css` -- template toggle (menuitemcheckbox "Use as template", announced "{name} is now a template" / "{name} is no longer a template"), "Template" badge (small text badge, DESIGN tokens, included in the row's `aria-describedby`), picker behind folder and Home "New page" when templates exist, Home purpose line (`data-testid="home-purpose"`) and Home ⋯ button (`aria-label="More actions for Home"`) with "Edit purpose…".
- [x] `web/e2e/templates.spec.ts` (new) -- in a NEW workspace created via `org.CreateWorkspace` (so shared-workspace specs never see templates or the Home purpose): mark a page as template from the ⋯ menu (badge shows, stored flag true), unmark; folder ⋯ New page → picker → template → new page opens with the template's text and an uploaded image that loads, template unchanged; Home ⋯ → Edit purpose… set, shown, kept after reload, cleared; a read-only user sees the purpose and badge but no Home ⋯, no "Use as template".
- [x] `README.md`, `ARCHITECTURE-SPINE.md` (implementation note: templates and the Home purpose UI), `DESIGN.md` (template badge and Home purpose line under components.kb-tree / rail Knowledge), `EXPERIENCE.md` (KB tree row: toggle, badge, picker, Home purpose and its menu, error copy) -- docs.

**Acceptance Criteria:**
- WHEN an editor toggles "Use as template" on a page row, the system shall store the flag and show or hide the row's "Template" badge, without changing the page otherwise.
- WHEN a user with templates in the workspace chooses a folder's "New page", the system shall offer "Blank page" and every template they can read, and choosing a template shall create and open a page with the template's content and name (next free name on collision).
- WHEN Home has a purpose, the system shall show it under the Knowledge heading to every reader, and editors shall set, edit and clear it from Home's ⋯ menu, kept after reload.
- IF a user cannot edit the KB, THEN the system shall show no template toggle, picker or Home menu.
- WHEN an agent calls `kb_list_templates`, `kb_set_template` or `kb_create_page` with `templateId`, the system shall apply the same access and Non-AI rules as the web.

## Implementation Notes

## Plan Change Log

## Review Triage Log

### 2026-12-13 — Review pass
- verdicts: 6 findings — high 0, medium 3, low 3, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Non-AI guard read an unreadable template, so agents got non_ai instead of not_found — guard now checks the source only when the actor can read it; agent test added.
  - `[medium]` `[patch]` Repeat by pageId failed after the template was renamed, unmarked or trashed (AD-13) — existing-page check moved before the template checks; test added.
  - `[medium]` `[patch]` Web copy create depended on the template, so a failed template command blocked it forever and Discard dropped it — templateId is a dep only while the template create is queued; vitest added.
  - `[low]` `[patch]` Template toggles showed in activity with no field — changedFields and FIELD_WORDS entries added with tests.
  - `[low]` `[patch]` The + button hit area covered part of Home ⋯ — Home ⋯ raised with position relative and z-index 1.
  - `[low]` `[patch]` Home error could carry over to another workspace — error stored with its Home id and shown only for it.

## Design Notes

- One field command for both directions: `{orgId, pageId, isTemplate: bool}`; a no-op returns the row unchanged (like `setFolderPurpose`).
- Template content is read inside the write transaction with `Port.PageContent`, parsed with `doc.ParseJSON`, copied, then `doc.MarshalJSON`; store it with `InsertPage`, call `c.Wrote(...)` so derived links and search update (AD-24).
- Non-AI for templates lives in `NonAIGuard` (agents only): check the template page's own tag and its folder chain with the existing `chain` helper. `Reader.Templates` skips, for agents only, templates whose page or any folder above is Non-AI.
- Web template create through the same command queue (offline-safe): optimistic tree row as today, no optimistic content; the page screen shows its loader until the server's copy arrives.
- "New page" opens the picker only when the workspace has at least one template the user can see; otherwise it creates a blank page directly, so existing flows and specs are unchanged.

## Verification

**Commands:**
- `go test ./internal/kb/... ./internal/doc/... ./internal/files/... ./internal/store/sqlite/... ./internal/adapter/... ./internal/archtest/...` -- expected: all pass
- `go vet ./internal/...` and `gofmt -l internal` -- expected: clean
- `cd web && npx vitest run src/data/kb.test.ts src/data/kbHooks` (plus any new component test) -- expected: pass
- `cd web && npx tsc -b --noEmit` (or the repo's typecheck script) and `npx eslint src/features/kb src/data` -- expected: clean
- `make build` then `scripts/dev.sh e2e templates.spec.ts` (one e2e run at a time), then `scripts/dev.sh e2e tags.spec.ts kb.spec.ts grants.spec.ts` -- expected: pass
- `scripts/dev.sh check --only build` then `scripts/dev.sh shots` -- expected: rail with badge, picker and Home purpose look right in both themes

## Auto Run Result

Status: built

Summary: page templates (is_template flag, kb.SetPageTemplate, kb.CreatePage templateId with fresh block ids, Reader.Templates, GET templates route, MCP kb_set_template, kb_list_templates, kb_create_page templateId) and the web template toggle, badge and picker; Home purpose line and Home ⋯ "Edit purpose…". Quick review: 6 findings, all patched. Verification after patches: Go tests (kb, doc, files, store/sqlite, adapter, archtest, history), vet and gofmt clean; vitest 54 files / 433 tests passed; lint and typecheck clean; make build; e2e templates, tags, kb, grants: 76 passed, 8 skipped.
