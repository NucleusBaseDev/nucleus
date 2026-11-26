---
title: 'Editor'
type: 'feature'
created: '2026-11-26'
status: 'draft'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Nucleus has a document model but no way to write in it. Delivery gate 2 needs proof, in production code, that typing stays smooth on a 10,000-word page and that what the editor produces is exactly the `internal/doc` tree (CAP-5).

**Approach:** One continuous TipTap 3 editor in `web/src/editor`. Its node, attr and mark names and shapes are exactly the `internal/doc` registry's, so the editor's JSON is a valid doc tree. It has a `/` insert menu for every FR-24 block, a floating formatting toolbar, a smooth animated caret, and block handles only where UX P3 allows them. It is styled per DESIGN.md "Editor & KB" and `mockups/key-kb-editor.html`. The editor runs on a proof page until pages exist (story 6). Browser-produced fixtures are checked by the Go converter, and a Playwright test measures typing latency.

## Boundaries & Constraints

**Always:**
- **Schema parity:** every block carries a canonical UUIDv7 `id` (npm `uuid`). New, split and pasted blocks get fresh ids, and duplicate ids are re-issued in one transaction. List and task items always start with a paragraph. Empty paragraphs are allowed.
- **Blocks from `/`:** paragraph, heading 1–3, bullet, numbered and check list, quote, divider, table, code block, callout (5 GitHub types), toggle. Links: URL links via the toolbar and `⌘⇧K`, plus Markdown shortcuts (`# `, `- `, `1. `, `[] `, `> `, triple backtick, `---`).
- **Rendered and kept, not inserted:**
  - image (renders an https or `nucleus://file` src; no upload yet)
  - attachment (card)
  - video embed (16:9 player for YouTube, Vimeo and Loom; a pasted allowlisted link becomes an embed)
  - page link, section link and issue reference (chips showing the stored `text`)
- **No chrome while reading or typing:**
  - The toolbar appears only on a non-empty text selection (Bold, Italic, Link, Code, Highlight; ARIA toolbar, `Alt+F10`). The Issue button is hidden until story 8.
  - Shortcuts: `⌘B`, `⌘I`, `⌘E`, `⌘⇧H`, `⌘⇧K`.
  - Block handles only on table, image, code block, attachment and video embed (on hover or when focus is inside). A handle is focusable and draggable, with a menu of Move up, Move down and Delete.
  - Text blocks never show a handle and move with `Alt+↑/↓`.
  - Tables: add, remove and reorder rows and columns.
- **Code block:** language picker, Copy, exact whitespace, highlighting with `syntax-*` tokens (lowlight, a small common-language set, bundled).
- **Toggle:** chevron with `aria-expanded`, Enter or Space toggles. **Check box:** click or Space.
- **Caret:** a 2px accent bar that glides to each new position (typing, arrows, click, line changes) and never delays input or lags the text. It moves instantly under reduce-motion. The native caret is hidden only while the custom one is shown.
- **Styling:** tokens only, readable width `spacing.readable-width`, light and dark, phone layout below 600 px.
- **Server state:** none yet. AD-16 still applies: no `fetch` outside `web/src/data`.

**Never:** No saving to the server, no autosave, no versions or `⌘S` (stories 6 and 9). No uploads, no page or issue pickers (story 8), no Mermaid rendering, no paste endpoint (FR-28 HTML paste comes with pages). No collaborative editing.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Insert | `/` then type `tab`, Enter | table inserted at caret, focus in first cell | Esc closes menu, `/` stays as text |
| Parity | each FR-24 block made in the browser | exported JSON passes Go `ParseJSON` and round-trips through `ToMarkdown`/`FromMarkdown` unchanged minus ids | Go test names failing fixture |
| Ids | Enter splits a paragraph; paste duplicates blocks | every block id unique and UUIDv7 | N/A |
| Load | stored doc JSON from story 3 corpus | renders every block and inline type; `getJSON()` equals input | N/A |
| Typing | 10,000-word page, type 200 chars | p95 keystroke → paint ≤ 16 ms on a dev laptop; CI asserts a coarse ≤ 50 ms guard | test reports p50/p95 |
| Reduce motion | `prefers-reduced-motion: reduce` | caret jumps, toggles open instantly | N/A |
| Phone | phone-touch project | toolbar and slash menu usable by touch; no horizontal scroll | N/A |

**Decision (owner, 2026-11-26):** until pages exist, the editor lives on a proof page at `/editor` inside the shell. It keeps its content in this browser's local storage (key `nucleus.editor-proof`) and is seeded on first open with a sample document showing every block. It is replaced by real pages in story 6.

</frozen-after-approval>

## Code Map

- `internal/doc/registry.go`, `tree.go` -- the schema the editor must mirror (type names and attrs in story 3 Implementation Notes). Do not change it, except to fix a proven parity bug, with a corpus case.
- `testdata/corpus/*.json` -- canonical trees to load as editor fixtures.
- `web/src/ui/tokens.css` -- tokens, including `syntax-*`, `code-surface`, `selection`; no literal colors elsewhere.
- `web/src/router.tsx`, `web/src/ui/Shell.tsx` -- add the proof route if chosen.
- `web/e2e/` and `web/playwright.config.ts` -- desktop and phone-touch projects.

## Tasks & Acceptance

**Execution:**
- [ ] `web/package.json` -- add `@tiptap/*` 3.35.0 (core, react, pm, starter-kit plus needed table and task extensions), `lowlight`, `uuid` 14.0.3.
- [ ] `web/src/editor/schema/*.ts` -- one extension per doc type, with attrs matching the registry, and a block-id plugin.
- [ ] `web/src/editor/Editor.tsx`, `SlashMenu.tsx`, `Toolbar.tsx`, `BlockHandle.tsx`, `Caret.ts`, `editor.css` -- the editor surface.
- [ ] `web/src/editor/nodes/*View.tsx` -- callout, toggle, code block, image, attachment, video embed and reference chips.
- [ ] `web/src/features/editor-proof/EditorProof.tsx`, `web/src/router.tsx` -- `/editor` proof page with local-storage persistence and the sample seed.
- [ ] `web/e2e/editor-fixtures.spec.ts` -- builds each block through the UI and writes `testdata/corpus/browser/*.json`.
- [ ] `internal/doc/browser_test.go` -- runs those fixtures through `ParseJSON`, `ToMarkdown` and `FromMarkdown`.
- [ ] `web/e2e/editor.spec.ts` -- insert, toolbar, handles, `Alt+↑/↓`, table ops, toggle/check keys, reduce-motion, ids; desktop and phone-touch.
- [ ] `web/e2e/typing-latency.spec.ts` -- 10k-word page; reports p50/p95; enforces the CI guard.
- [ ] `web/src/editor/*.test.ts` -- vitest for the id plugin and the doc ↔ editor JSON mapping.

**Acceptance Criteria:**
- Given every corpus tree, when loaded and read back, then the JSON is unchanged.
- Given the editor focused while typing, then no toolbar, handle or border shows.
- Given a text block, when hovered, then no handle appears. Given a code block, when hovered or focused, then its handle appears.

## Verification

**Commands:**
- `make lint && make test` -- clean, including the Go browser-fixture test
- `make build && make e2e` -- editor and typing-latency specs pass on desktop and phone-touch

## Implementation Notes

## Spec Change Log

## Review Triage Log
