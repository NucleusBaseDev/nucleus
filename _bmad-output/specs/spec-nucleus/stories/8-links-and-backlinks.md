---
title: 'Links and backlinks'
type: 'feature'
created: '2026-11-27'
status: 'done'
baseline_commit: '3c080b5babdbfb200782a78ca4b3bc2b919074b6'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Pages and issues are separate islands. The product's differentiator is that a page (a *Squats* reference page) shows the issues linked to it as its history, and an issue shows its pages (CAP-8).

**Approach:**
- **Links module:** a `links` module owns one link table (AD-29).
  - **Content links:** inline references in page content and issue descriptions (page link, section link, issue reference) are derived inside the same content write through the pipeline's derived-data step (AD-24).
  - **Explicit links:** issue→page links come from link commands.
- **Editor:** the `/` menu and the toolbar gain page and issue pickers. Chips render each target's current title, key and status.
- **Display:** pages get a Backlinks panel and issues a Linked pages section (`mockups/key-kb-editor.html` §1–4, `mockups/key-issue.html`).

## Boundaries & Constraints

**Always:**
- **Storage (org file):** `link(id, org_id, origin ('content'|'explicit'), source_kind, source_id, source_block_id?, target_kind ('page'|'issue'), target_id, target_block_id?, created_by, created_at)`.
  - Unique on `(source_kind, source_id, source_block_id, target_kind, target_id, target_block_id)` per origin.
  - Indexed by target.
  - All references are by id, so renaming or moving a page breaks nothing.
- **Content links:**
  - `links.ReplaceDerived(tx, source, set)` runs inside `kb.UpdatePageContent`, `kb.CreatePage` (with content), `issues.UpdateDescription` and `issues.CreateIssue`. It runs through the pipeline's Derived hook, not by `kb` or `issues` importing `links` internals.
  - It walks the doc tree for `pageLink`, `sectionLink` and `issueRef`. It touches only rows for blocks that changed (diff by block id) and leaves explicit links untouched.
  - A reference to an id that does not exist, or belongs to another org, is not stored as a link. It still renders as a broken chip.
- **Explicit links:** `links.LinkIssuePage{linkId, issueId, pageId}` and `links.UnlinkIssuePage{issueId, pageId}`.
  - Both need minimum role `editor` and list both ends in `Affects()`.
  - Creating an existing pair returns it (idempotent). Unlinking a missing pair succeeds with no change.
  - Typed issue↔issue links (FR-43) are out of this story.
- **Queries:**
  - `GET /api/v1/o/{orgId}/pages/{pageId}/backlinks` returns:
    - linked issues (from issue descriptions or explicit links), each with key, title, status (id, name, category), link date and origin;
    - pages that link here;
    - this page's outgoing links ("Links out").
  - `GET /api/v1/o/{orgId}/issues/{issueId}/links` returns pages this issue links to (content and explicit) and pages linking to it.
  - `GET /api/v1/o/{orgId}/titles` is the AD-24 client title index: for every accessible page `{id, name, path}`, and for every issue `{id, key, title, status category, projectId}`. It is cached, used by pickers and chips, and refreshed after this tab's own writes.
  - All are authorized through `access`, and filtered to the org.
- **Editor** (EXPERIENCE: Slash menu, Inline link chip / Inline issue chip, Link-to-issue picker):
  - `/` gains "Link to page" and "Link to issue". The toolbar's Issue button is now shown. Each opens a picker in place: filter as you type; ↑/↓ choose; Enter inserts the chip; Esc closes.
  - The issue picker covers the current org, all projects. Open issues come first; done issues come last, with their titles struck.
  - In the page picker, `→` on a page lists its headings and inserts a section link.
- **Chips:**
  - Chips show the current row from the title index: page name with its document glyph; issue status icon, mono key and title.
  - An issue in a done-category status gets a neutral chip with its title struck (its key is not struck).
  - A broken or missing target shows "Missing page" or "Missing issue".
  - Click, or Enter on a selected chip, opens the target. A section link scrolls to the heading.
- **Page screen:** a right side panel, "Backlinks N" (DESIGN Backlinks panel):
  - Issue cards (status icon, mono key, title, status pill) and page cards, sortable by link date (newest/oldest).
  - "Links out" below.
  - Done issues keep their place, with struck muted titles and the "Done" pill.
  - Below the readable-width breakpoint, and on phone, the panel moves below the page content.
- **Issue view:** a "Linked pages" section of chips, with incoming and outgoing links marked.
  - "Link page" opens the page picker and creates an explicit link. Each explicit link has a remove (×) control.
  - Content-derived links can't be removed here; they are edited in the description.
- **Client:** link writes go through the queue (optimistic, roll back on refusal). After a content save, this tab's own backlink and links queries are invalidated (there is no SSE in v0).

**Never:** No typed issue↔issue links, no hover previews, no SSE, no Markdown resolution of `nucleus://` paths beyond what `doc` already does, no MCP tools (stories 10 and 11), and no due dates (the field does not exist yet; cards omit it).

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Issue → page via description | issue description gets a page chip; save | page's Backlinks lists the issue with key, title, status | N/A |
| Page → page | page A links page B; save | B's Backlinks lists A; A's Links out lists B | N/A |
| Edit removes chip | chip deleted from content; save | link row gone; backlinks update in this tab | N/A |
| Explicit link | "Link page" on an issue | page Backlinks shows the issue (origin explicit) | refused → chip removed with reason |
| Autosave vs explicit | issue description autosaves | explicit links untouched | N/A |
| Rename / move page | rename or move a linked page | chips show the new name; links intact | N/A |
| Section link | `→` on a page, pick a heading | chip opens the page scrolled to that heading | heading gone → opens page top |
| Done issue chip | linked issue set to Done | chip neutral, title struck; backlink card struck with Done pill | N/A |
| Cross-org / bogus id | reference to another org's page | no link row; chip shows Missing | N/A |
| Idempotent link | same LinkIssuePage twice | one link | N/A |

</frozen-after-approval>

## Code Map

- `internal/links/` (new) -- table ownership, `ReplaceDerived`, link commands, backlink/links queries; registers its derived-data step for `page` and `issue` items with the pipeline (no domain import into pipeline; mirror the revision-hook registration in `internal/pipeline/revisions.go`).
- `internal/pipeline/steps.go` -- the Derived hook exists as a no-op; give it a registry by item kind like revisions.
- `internal/kb/commands.go`, `internal/issues/commands.go` -- content writes must expose the new tree to the derived step (via the `Call`/`Affects` items), not call `links` directly.
- `internal/doc/` -- a helper that lists inline references with their block ids (pure).
- `internal/store/sqlite/migrations/org/0005_links.sql`, `internal/store/sqlite/links.go`; `internal/adapter/http/api.go`; `cmd/nucleus/main.go`; `internal/archtest/arch_test.go` (edges for `links`).
- `web/src/editor/` -- SlashMenu items, Toolbar Issue button, picker component, chip node views (`nodes/` reference chips); `web/src/data/` -- title index, links/backlinks queries, link commands; `web/src/features/kb/PageScreen.tsx` -- Backlinks panel; `web/src/features/issues/IssueScreen.tsx` -- Linked pages.

## Tasks & Acceptance

**Execution:**
- [x] `internal/links` + derived hook registry + doc reference walker + migration + routes.
- [x] Go tests -- every server matrix row, only-changed-blocks derivation, explicit links survive autosave, cross-org isolation, title index access filtering.
- [x] Web data -- title index, backlinks/links queries, link commands with rollback; vitest.
- [x] Editor pickers and live chips; Backlinks panel; issue Linked pages.
- [x] Playwright (desktop + phone-touch) -- link a page from an issue description and see it on the page's Backlinks; page→page; explicit link and remove; rename keeps chips; done chip struck; section link scrolls.

**Acceptance Criteria:**
- Given a *Squats* page and two workout issues whose descriptions link it, when the page opens, then its Backlinks lists both issues with key, title and status.
- Given a linked page is renamed, when an issue with a chip to it is opened, then the chip shows the new name.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- link specs pass on desktop and phone-touch

## Implementation Notes

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | blind | Adding a chip to a block re-dates the other links in that block | medium | `ReplaceDerived` replaces all rows of a changed block with `now()`; drives the date sort | patch: diff per row |
| 2 | blind, vg | Existing content (stories 6–7) gets no link rows until saved again | medium | migration creates an empty table; Backlinks empty on upgraded data | patch: one-off backfill in the migration step |
| 3 | blind | Issue→issue content rows stored but never shown | low | future typed/mention links will read them; harmless | reject |
| 4 | blind | Section link to a deleted heading looks valid; renamed heading keeps old label; Links out lacks `targetBlockId` | medium | no existence check | patch |
| 5 | blind, edge | Second section link to the open page doesn't scroll | medium | one-shot `scrolled` flag, screen keyed by page only | patch |
| 6 | blind, edge, vg | New issue's chip shows Missing; clicking an un-indexed issue chip does nothing | medium | `useIndexedIssue` lacks the row fallback `useIndexedPage` has | patch |
| 7 | blind, edge | 1,000-row link cap silent and applied before filtering; title index unbounded | low | v0 sizes are far below; signal `truncated` is direct | patch (truncated flag; filter before limit) |
| 8 | blind | Explicit links can't be removed from the page side; origin not shown | low | spec puts removal on the issue view | reject |
| 9 | blind, edge | Unlink and undo fail once an end is hidden | low | no trash or KB disable yet; ItemExists check is direct | patch |
| 10 | blind | Every autosave refetches all link reads | medium | invalidates every backlinks/issueLinks query per save | patch: server reports whether links changed |
| 11 | blind | `ContentSource` holds one tree; helper code copied into kb and issues; `isUUIDv7` copied | low | shared pipeline helper is direct | patch |
| 12 | blind, vg | Test gaps: sleep-based clock, same-block add, missing heading, invalid description on create, Unlink over HTTP, origin both-links, in-tab invalidation for issue writes, toolbar Issue flow, Enter on chip | medium | listed paths unverified | patch |
| 13 | blind | Small: nil-error message, `link_taken` by string match, chip `onKeyDown` dead, heading filter folding, garbled comment | low | direct | patch |
| 14 | edge | `/titles` returns 200 for a missing or unreadable org | low | inconsistent with the other routes | patch |
| 15 | edge | Enter on a missing chip navigates | low | click is guarded | patch |
| 16 | edge | Toolbar Issue button on multi-block or code selection merges or drops blocks | medium | `insertContentAt` replaces the range | patch |
| 17 | edge | Heading fetch failure reads as "No headings" | low | direct | patch |
| 18 | edge | Link page pick silently no-ops when the page isn't cached | low | direct | patch |
| 19 | edge | CreateIssue replay with invalid description returns validation | low | check existence first | patch |
| 20 | builder | First `/` on a brand-new page doesn't open the menu; Enter in the `/` menu doesn't pick on Android | high | reported by the builder; e2e works around both | patch |
