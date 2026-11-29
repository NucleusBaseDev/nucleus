---
title: 'FEN-19–24: Inline page diff, one top row, panel memory and L/R shortcuts'
type: 'feature'
created: '2026-11-30'
status: 'done'
baseline_commit: '0eb0d5d4e266c6c0051efa438ed7210a4fec67b1'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The version diff is a code-like box of text lines with unclear formatting notes; Edit and Back are boxed unlike Save version; panels reopen on every item and use four-key shortcuts; the toggles sit a row above the other buttons and are unevenly inset with always-visible scrollbars; issue buttons are left aligned.

**Approach:** Show the whole page with Confluence-style inline changes, and rework the top of issue and page views into one right-aligned row. One commit pushed to `origin/main`; no deploy.

## Boundaries & Constraints

**Always:**
- Diff view: the whole page as it normally renders, no box; removed content struck through on red, added underlined on green, in place; changed blocks marked in the margin; formatting-only changes on blue with the change in words ("Made bold") on hover and focus and to screen readers; a change count at the top; title changes in the title; status and folder changes as button-like chips with icons (not clickable); task ticks and link chips visible; "No differences." for equal versions; Diff/Preview switch and Compare menu kept; the live title is not shown twice.
- Edit, Done, Back and previous/next match Save version (no box, key cap first); focus indicators and 44px phone targets kept. Panel toggles stay icon buttons.
- Right pane and left navigation stay hidden or shown across pages, issues, J/K and reloads (per browser). Asking for History opens a hidden pane.
- `L` toggles navigation and `R` the pane, only outside edit mode, under the single-key guard (not while typing, in the tree, or with a menu or dialog open). The old combinations are removed. In edit mode only clicks toggle.
- Desktop: one sticky row at the top of the content box: navigation toggle, issue key or page path, then all buttons right aligned, ending with the pane toggle. Both toggles equally inset with overlay or classic scrollbars. Narrow windows shorten the position text and path. Phone keeps two rows.
- Keep read/edit behaviour, autosave, stale handling, keyboard operability and AA contrast in both themes.

**Never:** change server behaviour or stored versions; side-by-side diff; change-to-change navigation; deploy.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Word change | A word replaced in a paragraph | Old struck, new highlighted, rest plain | N/A |
| Formatting only | Text made bold | Blue, "Made bold" | N/A |
| Block add, remove | Paragraph, list item, row, image | Block marked; text struck or underlined; atoms tagged | N/A |
| Block settings | Task ticked, heading level | Margin mark and words | N/A |
| New block ids | Same text, ids rewritten | No change shown | N/A |
| Title, status, folder | Changed or deleted | Inline title; chips; "Unknown …" | Version gone: existing message |
| Equal | Same versions | "No differences." | N/A |
| Panels | Hide, then J/K, reload | Stays hidden | Storage unavailable: shown, still toggles |
| Keys | `L`/`R` reading, editing, typing | Toggle only when reading | N/A |

</frozen-after-approval>

## Code Map

Paths under `web/src/`.

- `features/history/VersionPreview.tsx`, `UnifiedDiff.tsx`, `versionDiff.ts`, `history.css`, `VersionPreview.test.ts` -- replaced diff view; keep the switch, compare menu, older-side ordering.
- `editor/Editor.tsx`, `editor/mapping.ts` (`docToEditor` keeps structure), `editor/nodes/ToggleView.tsx` (open set in storage) -- read-only editor renders the merged tree with decorations; no schema change.
- `ui/AppFrame.tsx`, `frame.css`, `ui/PanelToggle.tsx`, `ui/shortcuts.ts`, `features/edit/useEditMode.ts`, `EditButton.tsx`, `edit.css`.
- `features/issues/IssueScreen.tsx`, `issues.css`; `features/kb/PageScreen.tsx`, `kb.css`; `features/links/links.css`.
- `ui/tokens.css`, `ui/contrast.test.ts`; `web/e2e/` (`kb-helpers.enterEdit`, `editing-layout`, `content-layout`, `history`).

## Tasks & Acceptance

**Execution:**
- [x] Merged-tree diff with unit tests, and the inline diff view (FEN-19).
- [x] Text-style buttons (FEN-20); panel memory (FEN-21); `L`/`R` (FEN-22).
- [x] Frame top row, equal toggle inset, issue and page rows (FEN-23, FEN-24).
- [x] Browser tests for the matrix; update existing specs.
- [x] Design pass, UX spines, memlog.

**Acceptance Criteria:**
- Given any of FEN-19 to FEN-24, when checked on desktop and phone in both themes, then its criteria hold.

## Implementation Notes

- Implemented in the orchestrating session; subagents are used for the review layers, as the owner's approval described.
- The diff is a merged tree (`features/history/docDiff.ts`) shown by the read-only editor with decorations (`editor/diffMarks.ts`): no schema or server change. `UnifiedDiff.tsx` and `versionDiff.ts` are gone.
- The frame owns the desktop top row; screens portal into its three slots (`ui/topBar.ts`). The phone keeps each screen's own rows.
- Design pass (screenshots at 360 to 1440px, both themes, classic scrollbars): a toggle block's text changes went unmarked (a position shared by two marks was shifted twice; fixed with a test); margin bars drawn as shadows left hairlines (now real bars); the divider's "Added" tag was clipped; the formatting tooltip is anchored to the block so it stays on the page; key caps drop under 700px of box width and the buttons wrap under 480px.
- Row narrowing: position text and path shorten first; an issue key is never shortened.

## Spec Change Log

## Review Triage Log

Verdict, then evidence and route. Verified by scratch tests, code reading and browser runs.

- Blind 1, tables break when the header row changes or a cell is rewritten: medium; reproduced three cells under two headers; patched (cells pair by id, content, then position).
- Blind 2, long block lists with new ids show false changes: medium; the over-limit branch replaced the whole middle; patched (split at items found once on each side).
- Blind 3, one long block shows as replaced: medium; reproduced 3389 characters removed for two word edits; patched with the same split.
- Blind 4, a fully rewritten large page stalls the tab: low; 1.1s at 2000 blocks; patched (word sets cached, search reach bounded).
- Blind 5, text without spaces is not diffed by word: low; reproduced on a Chinese sentence; patched (`Intl.Segmenter`).
- Blind 6, screen readers hear no "added" or "removed": medium; only formatting had spoken words, the old view had them; patched (body and title).
- Blind 7, color alone for blocks without text, blue notes: low; read in the decorations and CSS; patched (note on empty blocks, note color follows the kind). Empty table rows keep a fill only: a row cannot hold a note.
- Blind 8, links and attributes not described: medium for links, the old view showed both addresses; patched. Image alt as removed plus added and generic notes for unknown attributes: low; rejected, atoms are tagged by the intent and no screen writes other attributes.
- Blind 9, tooltip not dismissable or hoverable: low; Esc on the focused words went Back; patched (Esc blurs, no gap). One tab stop per marked run and the spoken words in native copy: low; rejected, needs a new interaction layer.
- Blind 10, save errors clipped in the top row: medium; the buttons sat inside an element with hidden overflow; patched, browser test added.
- Blind 11, truncated path unreadable on hover: low; rejected, shortening is the intent, assistive technology reads it whole and the tree shows the location; a tooltip would be new interface.
- Blind 12, short pages scroll and other screens get a bar: medium; 24px of added height and an opaque strip on every screen; patched, browser test added.
- Blind 13a, no single-key switch: low, pre-existing; deferred. 13b, `aria-keyshortcuts` shown in edit mode: low; rejected, needs edit state in the toggle. 13c, a held key flaps the panel: low; patched.
- Blind 14, a version the schema rejects crashes the diff: low; the server validates every write against the same schema and the client ships with it, so only a stale tab after an upgrade could meet it; rejected, needs a new fallback view.
- Blind 15, issue left without a title while a version loads or fails: low; the title hid on selection; patched (hidden only once the version's title shows).
- Blind 16, stale docs and comments: low; patched.
- Gap 1, large comparisons untested: confirmed; patched with tests after the fix for Blind 2 and 3.
- Gap 2, retargeted links untested: patched with tests.
- Gap 3, redraw of an open diff untested: patched with a test.
- Gap 4, `R` on issues untested: patched in the panel memory browser test.
- Gap 5, scrollbar inset test passes without the rule: patched (asserts the gutter rule).
- Gap 6, phone touch sizes untested: patched with a phone test.
- Gap 7, settings notes untested: patched with a test.
- Gap other 1, long blocks rewritten: same defect as Blind 2 and 3; medium; patched.
- Gap other 2, changed chips look identical: medium; the chip box hid the line and fill; patched, browser test added.
- Gap other 3, added text in a done task struck through: medium; the done style reached the inserted text; patched, browser test added.
- Gap other 4, ragged cells: same defect as Blind 1; medium; patched.
- Edge 1, nested content grows the comparison exponentially: medium; reproduced 300ms at ten levels, doubling per level; patched, test at twenty levels.
- Edge 2, column and row changes together give ragged tables: medium; reproduced; patched (shown old table, then new).
- Edge 3, moved columns and header switches ragged: medium; same defects as Blind 1 and Edge 2; patched.
- Edge 4, unknown node crashes the diff: low; as Blind 14; rejected.
- Edge 5, empty and blank pages differ: low; reproduced "1 added"; patched.
- Edge 6, removed list items shift numbers: low; patched in CSS.
- Edge 7, emoji split: low; reproduced; patched with Blind 5.
- Edge 8, copying a merged code block: low; copy took both sides; patched (button hidden in a comparison).
- Edge 9, chips show stored labels: low; the page shows current names; patched (editor links passed to the comparison).
- Edge 10, `S` does nothing with the pane hidden: medium now that hidden is remembered; patched, browser test added.
- Edge 11, save error clipped: as Blind 10; patched.
- Edge 12, three-line row can cover a scroll target: low; only below 480px of desktop box; rejected, needs measured scroll padding.
- Edge 13, short pages scroll: as Blind 12; patched.
- Edge 14, link note without addresses: as Blind 8; patched.

## Verification

**Commands:**
- `make lint && make test && make build && make e2e` -- expected: all pass.
