---
title: 'FEN-8–16: Read-only editors, layout, names, version diff and timestamps'
type: 'feature'
created: '2026-11-29'
status: 'done'
baseline_commit: '89eb30626346bc694c9b76adc7072aae411759ae'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Nine open Frontend Nucleus issues: the issue view misaligns and wastes space when the right pane closes (FEN-8, FEN-9), editors are always editable (FEN-10), a refreshed issue draws a green box round its title (FEN-11), the Knowledge tree and project dropdown are poorly aligned and spaced (FEN-12, FEN-13), over-long names are typed and then discarded (FEN-14), the version comparison is unstyled and shows raw ids (FEN-15), and items show no exact created or updated time (FEN-16).

**Approach:** Deliver all nine in one coordinated front-end change following the updated UX spines (EXPERIENCE: Read and edit mode, Name fields, Version comparison, Item meta line, AI banner, KB tree, Project dropdown, Esc order; DESIGN: `readable-width-expanded`, `panel-toggle`, `edit-toggle`, `item-meta`, `version-diff`, `kb-tree.indent`). The owner chose to keep them together.

## Boundaries & Constraints

**Always:**
- Implement all nine before running tests; then run lint, Go and Vitest tests, build and Playwright (desktop and phone-touch), fix every failure and re-run until clean.
- Preserve unsaved editor state, autosave, stale-save handling, existing shortcuts, the pointer-focus preference, keyboard operability and phone parity. Colors and spacing come from tokens; new text and diff colors meet AA in every theme.
- FEN-8/9: content column 720px with the side panel shown, 960px hidden, left edge fixed, on issues and pages; all blocks in it share both edges; wide tables may still use the main width. Navigation and side-panel toggles are matching icon buttons (top left; right end of the top row) with Hide/Show accessible names, `aria-expanded` and today's shortcuts.
- FEN-10: titles and bodies open read-only. Edit button or `E` enters; focus goes to the body. Done or `Esc` (after menus, pickers, popovers close) leaves, saving title and body, focus to the Edit button; a further `Esc` on an issue goes back. A just-created page opens in edit mode, name selected. Another item or a reload starts read-only. Read mode: title is not a text field; no toolbar, slash menu, pickers or block handles; links, chips, toggles, copy, status change, linked pages, History and `⌘S` work. Task checkboxes stay tickable by pointer and keyboard and autosave; locked in version preview, during restore and while a stale notice pauses saving.
- FEN-10 banner: "Only AI is expected to change this page." on pages whose effective tag is AI (inherited too), in both modes; no right-hand note.
- FEN-11: screen headings that receive focus draw no box; focus still moves to them.
- FEN-12: tree root rows indent one step under the Knowledge header, each level one more; folder and page glyphs share a column per level. FEN-13: a one-step gap between project dropdown rows.
- FEN-14: page title, issue title, quick-add and tree rename never exceed 50, measured as the server measures (NFC code points, trimmed). Typing past is refused; paste inserts what fits without splitting a grapheme; error shown and announced, cleared on removal. IME composition is not broken. A valid name is never discarded on blur.
- FEN-15: preview opens on a one-column Git-style Diff replacing the preview, with a Diff/Preview switch and a styled "Compare with" menu; older side `−`, newer `+`, non-color cues; 3 context lines, other unchanged runs collapsed and expandable; title/name, status and folder shown by name ("Unknown status"/"Unknown folder"); formatting and structure changes and "No differences." kept.
- FEN-16: under issue and page titles "Created {date, time} · {author} · Updated {date, time}", browser locale and local time, minute precision, `<time datetime>`; Updated refreshes on confirmed saves; unconfirmed values omitted.
- Design pass (added by the owner, 2026-11-30): before the commit, use the `frontend-design` skill so the UI components on the screens these issues touch are well placed, within the existing design system, and update the documents to match.

**Never:** Change server behaviour, data model or migrate data; change project name limits; commit, push, deploy or edit Nucleus issues during implementation (done after review).

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Pane toggle | Toggle repeatedly, issue and page | Column 720↔960, same left edge, save row aligned with content | N/A |
| Open or refresh issue | Programmatic heading focus | No box; heading focused | N/A |
| Read mode | Typing, paste, drop, `/` | Title and body unchanged | N/A |
| Edit round trip | `E`, change title and body, `Esc` with a menu open, `Esc` again | Menu closes, then both saved and read-only; reload shows them | Invalid title shows its error |
| `E` while typing | `E` in input, editor, menu | Types normally | N/A |
| Checkbox | Tick in read mode; in preview | Saved after reload; locked in preview | Stale: locked |
| AI banner | Inherited AI tag; untagged | Shown in both modes; absent | N/A |
| Name limit | 51st character; paste past 50 with emoji and combining marks | Never exceeds 50; error | Clears on removal |
| Status diff | Changed or deleted status; moved page | Names, or Unknown; never ids | Version gone: existing message |
| Equal versions | Compare identical | "No differences." | N/A |
| Timestamps | Item edited after creation | Both times; Updated advances | Pending create omits unconfirmed |

</frozen-after-approval>

## Code Map

Paths are under `web/src/`.

- `features/issues/IssueScreen.tsx` -- top bar toggle, `issue-layout`, `IssueTitle` (blur commit, `maxLength` 1000), `IssueMeta`, heading focus, `Esc` = back via `useShortcuts`, `IssueDescription` (autosave, stale).
- `features/issues/issues.css` -- `.issue-heading:focus-visible` and `.project-title:focus-visible` boxes (FEN-11); `.issue-main > :not(...)` caps most blocks at readable width while `.issue-description` spans the column (cause of FEN-8); sidebar grid. Check `features/settings/` headings too, and the `:focus` rules in `ui/shell.css`.
- `features/kb/PageScreen.tsx`, `kb.css` -- `PageTitle`, `page-top` (toggle text collides with save status), `page-col`, tree styles, `.menu`, `.project-menu-list`, `.notice` geometry for the banner. Pages show no meta line today.
- `features/kb/KbRail.tsx`, `KbTree.tsx`, `treeUi.ts` -- Knowledge header, tree rows, rename input (`maxLength` 400, `nameProblem` on commit), `takeTitleFocus` marks a new page, tag inheritance.
- `features/issues/ProjectScreen.tsx` -- quick-add input. `ProjectDropdown.tsx` -- rows.
- `data/kb.ts` `nameProblem`, `data/issues.ts` `titleProblem` -- reuse their measure. Row `createdAt`/`updatedAt`/`createdBy` already arrive and refresh from command acks.
- `editor/Editor.tsx` -- `readOnly` already toggles editability and hides toolbar, slash menu, picker. `editor/schema/taskItem.ts` reverts changes when not editable; `editor/keys.ts` handles Space. Other node views in `editor/nodes/` must honour read-only.
- `ui/shortcuts.ts` -- `useShortcuts` guard suits `E`, ignores keys inside editors, so leaving edit mode needs its own handling; `usePanelShortcut` unchanged. `ui/AppFrame.tsx`, `frame.css` (`.frame-rail-toggle`), `ui/icons.tsx`.
- `features/history/VersionPreview.tsx`, `versionDiff.ts`, `history.css` -- native select, raw `statusId`/`folderId`; reuse `diffLines`; `StatusMenu.tsx` shows the Radix menu pattern; `VersionPreview.test.ts`.
- `ui/tokens.css` -- add `--spacing-readable-width-expanded`; stylelint forbids literal colors elsewhere.
- `web/e2e/*.spec.ts` -- specs that type on open must enter edit mode first; `content-layout.spec.ts` uses the old toggle names.

## Tasks & Acceptance

**Execution:**
- [x] Layout column, panel toggles (FEN-8, FEN-9).
- [x] Edit mode on issue and page screens, task checkboxes, AI banner (FEN-10).
- [x] Heading focus (FEN-11); Knowledge tree and project dropdown (FEN-12, FEN-13).
- [x] One shared capped-name behaviour on the four fields (FEN-14).
- [x] Unified diff, compare menu, names (FEN-15).
- [x] Shared meta line on issues and pages (FEN-16).
- [x] Vitest and Playwright tests for every matrix row; update existing specs.
- [x] `README.md` where it describes affected behaviour.

**Acceptance Criteria:**
- Given any of the nine issues, when checked on desktop and phone, then its behaviour above holds.
- Given a folder tree three levels deep, when shown in the rail, then each level aligns on its own column.

## Implementation Notes

- Read and edit mode lives in `features/edit/` (`useEditMode` owns the `Esc` order; `ItemTitle` serves both titles and commits on blur, leaving edit mode, `⌘S`, unmount and `pagehide`, the last with keepalive). The editor takes `readOnly`, `tickable`, `live`, `focusRequest` and `onExit`.
- An invalid title on Done or `Esc` still leaves edit mode: the body is saved, the stored title stays and the error shows. `Esc` in a title now saves; `Esc` in the tree rename still cancels.
- Entering edit mode from a version preview returns to the current item. Check boxes are locked during a stale pause in both modes. `E` also works from a focused check box. Web links in read-only text open in a new tab, and read-only text refuses drops.
- The navigation toggle is named "Hide navigation" / "Show navigation"; the phone header button stays "Open navigation".
- Light-theme diff marks use `accent-ink` and a darker red instead of DESIGN's `accent-text` and `danger`, which measure below 4.5:1 on the row fills; `ui/contrast.test.ts` checks both themes.
- The page title now renders at DESIGN's display-page size (a later rule had reset it to the browser's heading size).
- The folder-tooltip test in `content-layout.spec.ts` failed under `--repeat-each` on the baseline commit too; it now lets the scroll event pass before focusing.

- Overwrite found during implementation and fixed in review: a by-key read of an issue changed elsewhere moved the acknowledged revision under a cached tree, so a write from the old text replaced the newer one unnoticed (present before this change, one tick away in read mode). `data/issues.ts` now holds the newer read in `incoming`; the view adopts it when it has no edits of its own, otherwise the save is refused as stale.
- Design pass: an item bar (key or location; save state, Edit, Save version, History) shared by issues and pages and sticky at the top of the box; both panel toggles in the box's top corners; the issue top bar regrouped; the side panel moves below the content under an 800px view (issues had no such rule and squeezed the text to about 100px at a 900px window; pages stacked it at common laptop widths); asking for History opens a hidden panel; the AI banner sits under the item bar; the meta line wraps between its parts; small phones keep the action buttons on one line.
- Found by repeating the browser tests: when the server numbered a new page's taken name ("Untitled 2"), the title lost its selection and typing appended to it. `ItemTitle` now keeps a just-created name selected until the field is touched.

## Spec Change Log

## Review Triage Log

| Lens | Finding | Verdict and disposition |
| --- | --- | --- |
| Gap | Guard against taking a newer description over unsaved edits untested | medium; patched: browser test holds the read, ticks, expects the stale notice; fails without the guard. |
| Gap | Comparing with a newer version never tested | medium; patched: test selects version 1, compares with 2. |
| Gap | Entering edit mode during a preview untested | medium; patched: page and issue test. |
| Gap | ⌘S title save tested on issues only | low; patched: page test. |
| Gap | Title left by history navigation untested | medium; patched: goBack test. |
| Gap | Tree rename removed without blur untested | low; patched: viewport-switch test. |
| Gap | Read-mode editor role not asserted | low; patched: role test. |
| Gap | Section-link tests pass with the heading under the sticky bar | medium; patched: bounding-box test. |
| Gap | Pasted line breaks in titles untested | low; patched: paste test. |
| Gap | Older issue read untested | low; patched: unit step. |
| Gap | Refused rename after ⌘S stays in the field and is resent | medium, confirmed in ItemTitle commit; patched: a sent draft is dropped. |
| Gap | Memlog records design-pass entries twice | low, confirmed; patched by an appended correction (the log is append-only). |
| Gap | Edit-mode deferral of a newer read has no coverage | medium; patched: browser test, fails without the guard. |
| Blind | Read mode lets relative and protocol-relative links navigate the app tab | medium, confirmed: anchors had no handler beyond http(s); patched and tested. |
| Blind | Newer description remounts the editor during edit mode; refused adoption not retried | medium for the remount, patched before triage and tested. Retry claim false: a queued write on the old base is refused as stale, which clears the waiting copy. |
| Blind | Pages reopened from cache show old text | medium; deferred: pageQuery staleTime Infinity predates this change and a write is refused as stale. |
| Blind | Sent title draft stays dirty and can overwrite a newer name | medium, confirmed; patched with the dropped draft. |
| Blind | ⌘S with an invalid title fails silently | medium, confirmed; patched: the explicit save reports it. |
| Blind | Titles not saved when the tab is hidden | medium, confirmed; patched and tested. |
| Blind | AI banner on an AI item under a Non-AI folder | low; rejected: the spec follows the effective tag the server reports, the setup contradicts itself and the fix adds an ancestor walk. |
| Blind | Side panel toggle scrolls out of reach | medium, confirmed; patched: sticky corner on both screens, tested. |
| Blind | Panel visibility forgotten between items | low; deferred: local state since FEN-4. |
| Blind | Diff omits tick state, chip labels and attachment details | medium; deferred: docText predates this change; ticks show as a structure change. |
| Blind | Same-named folders read as no change | low, confirmed; patched: folder path. |
| Blind | Contrast test can assert nothing | low; patched: requires the box surface. |
| Blind | Spines still describe a width toggle | low, confirmed; patched: marked not built. |
| Blind | Memlog duplicated entries and old spec name | low, confirmed; patched by the appended correction. |
| Blind | Unused focusable prop | low, confirmed; patched: removed. |
| Edge | No Intl.Segmenter in older Firefox stops the app loading | medium; patched: code-point fallback, unit tested. |
| Edge | Newer description arrives while editing | medium; patched before triage and tested. |
| Edge | Hidden tab discarded loses a typed title | medium; patched with the visibility save. |
| Edge | Title and body both unsent at pagehide send one behind the other | low; rejected: needs a title typed within 600 ms of a body edit, the write is kept in the outbox, and reordering adds complexity. |
| Edge | ⌘S or preview with an invalid title is unexplained | medium; patched with the reported explicit save. |
| Edge | Refused ⌘S rename resent on leaving | medium; patched with the dropped draft. |
| Edge | Read-only non-http links navigate the app | medium; patched with the link handler. |
| Edge | Unmatched tree type-ahead e enters edit mode | medium, confirmed; patched: the tree takes the key, tested. |
| Edge | Held Escape leaves edit mode and then goes back | low; rejected: needs a held key, fix adds a guard. |
| Edge | E during a restore does not focus the body | low; rejected: a restore lasts a moment, fix adds a guard. |
| Edge | Compare menu label when the chosen version disappears | low; rejected: needs pruning during a comparison, the body already says it is unavailable. |

Patches were applied in the orchestrating session rather than by the step-03 subagent, whose context predates the design pass.

## Verification

**Commands:**
- `make lint && make test && make build && make e2e` -- expected: all pass.

Final run (2026-11-30), on the committed code: `make lint`, `make test` (Go packages and 213 Vitest tests) and `make build` passed; `make e2e` passed with 277 tests and 19 device-specific skips on desktop and phone-touch. The editing-layout, content-layout, history and KB specs also passed four repeated runs (488 passed, 32 skipped) before the final run. Typing latency p95: 17.2 ms desktop, 15.8 ms phone (goal 16 ms, guard 50 ms).

