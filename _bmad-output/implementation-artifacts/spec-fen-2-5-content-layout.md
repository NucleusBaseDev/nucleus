---
title: 'FEN-2–7: Content names, layout and history'
type: 'feature'
created: '2026-11-29'
status: 'done'
baseline_commit: 'ca59bfd614fcf74ce8b1354d94518e70e07c6ce9'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Long names overflow, side panels consume space, tables are restricted to the prose column, history lacks comparisons, and an editing focus box is distracting. The owner requested the Frontend Nucleus issues be delivered together.

**Approach:** Implement FEN-2 through FEN-7 in one coordinated change and one commit. Run tests only after all implementation changes are made, then push the commit.

## Boundaries & Constraints

**Always:** Page titles, folder names and issue titles have a maximum of 50 Unicode characters on UI, API and MCP write paths. Existing names longer than 50 are migrated to their first 50 characters. On a sibling-name collision, keep the first name and append `1`, `2`, and so on to later names, shortening the prefix by the suffix's digit count and skipping occupied names. Preserve all items. Page titles wrap even for long unbroken words. A truncated folder name is available in full on hover, keyboard focus and to assistive technology. The left rail and right panel can be independently hidden and restored with accessible buttons and Cmd+Option+Shift+L/R on macOS or Ctrl+Alt+Shift+L/R elsewhere; Cmd/Ctrl+B remains bold. Page backlinks/history and issue attributes/history are included. Wider tables use available main-content width and scroll horizontally if needed, without widening normal prose or the outer viewport. History compares a selected page or issue version to current by default and can compare with another selected version. Remove the green box around title and content while typing while preserving a visible, usable keyboard focus indication and the pointer-focus preference. Preserve unsaved editor state and mobile usability.

**Never:** Lose or merge existing items during migration; overwrite unrelated user data; deploy without a separate request. Do not run tests until all six issue changes are implemented.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
| --- | --- | --- | --- |
| Name boundary | 50 / 51 Unicode characters | 50 accepted, 51 refused on all write paths | Clear validation message |
| Existing names | Name longer than 50; siblings collide | First keeps 50; later names use the next available numeric suffix, with the prefix shortened to fit | Preserve item identity and relationships |
| Heading and folder | Long unbroken page title or truncated folder name | Title wraps; full folder name is available on hover/focus | No outer horizontal overflow |
| Panel controls | Toggle left/right independently, with buttons or shortcuts | Main content expands and each hidden panel can be reopened | No editor shortcut conflict |
| Wide table | Page or issue with a table wider than prose | Table uses available area; excess scrolls within table | Main layout stays within viewport |
| Version comparison | Page or issue history | Compare selected version with current by default or another selected version | Handle empty or unavailable versions without mutation |
| Typing | Page or issue title or body | No surrounding green box while typing; keyboard focus remains usable | Preserve pointer preference and other control focus indicators |

</frozen-after-approval>

## Code Map

- `internal/kb/commands.go`, `internal/kb/kb.go`, `internal/issues/commands.go`, `internal/issues/issues.go` — server-side NFC/rune validation for all adapters.
- `internal/store/sqlite/migrations/org/`, `internal/store/sqlite/migrate.go` — per-org migration; folder/page sibling names are case-folded unique, and issue names are not. Recompute with `kb.FoldName`; preserve IDs, links and versions.
- `internal/kb/versions.go`, `internal/issues/versions.go` — restore of old versions can contain prior long names; preserve valid history and reconcile safely.
- `web/src/data/kb.ts`, `web/src/data/issues.ts` — matching client validation and messages.
- `web/src/features/kb/PageScreen.tsx`, `web/src/features/kb/KbTree.tsx`, `web/src/features/kb/kb.css` — wrapping title input and folder tree; issue title provides an autosizing pattern. Full names already exist as accessible row labels.
- `web/src/ui/AppFrame.tsx`, `web/src/ui/frame.css`, `web/src/ui/shortcuts.ts`, `web/src/features/issues/IssueScreen.tsx`, `web/src/features/issues/issues.css`, `web/src/features/links/links.css` — separate desktop/phone navigation and page/issue side panels; shortcut helper currently rejects modifiers.
- `web/src/editor/editor.css`, `web/src/editor/nodes/TableView.tsx` — readable editor column and existing horizontally scrollable table wrapper.
- `web/src/features/history/HistoryPanel.tsx`, `web/src/features/history/useVersioning.ts`, `web/src/data/history.ts` — version selection, read-only previews and restore.
- `web/src/ui/shell.css`, `web/src/editor/editor.css`, `web/src/features/kb/kb.css`, `web/src/features/issues/issues.css` — current focus styles, including FEN-1's pointer preference.

## Tasks & Acceptance

**Execution:**
- [x] Server validators and SQLite org migration — enforce 50-character names and safely migrate existing names, including versions and collisions.
- [x] Client name validators, page title and folder tree — align limits, wrap titles, and expose full truncated folder names accessibly.
- [x] App frame, page and issue views — implement independent panel controls and shortcuts across desktop and phone without discarding edits.
- [x] Editor layout and table node view — let tables fill main content and scroll locally while preserving prose width.
- [x] History view — show page and issue differences against current or another chosen version without changing restore behavior.
- [x] Editor and title focus styles — remove the green editing-area box while maintaining an accessible focus indication.
- [x] Update the project UX/spec documentation to reflect these owner decisions.
- [x] Add meaningful tests for the matrix, then run lint, complete tests, build and browser checks only after all six changes are complete.

**Acceptance Criteria:**
- Given an existing org with overlength names, when migrated, then names comply with the approved collision policy and all items remain distinct.
- Given a focused page or issue editor, when the panel shortcuts are used, then panel visibility changes without breaking Cmd/Ctrl+B or unsaved content.
- Given a narrow viewport or both sidebars hidden, when viewing a wide table, then normal content remains readable and the table stays usable without page-level overflow.
- Given a page or issue history, when comparing versions, then additions, removals and changes reflect the selected pair without changing either version.
- Given a user typing in a page or issue title or body, then no green box surrounds the editing area and keyboard focus remains usable.

## Implementation Notes

Existing short sibling names are reserved during migration, so migration never changes a name already within the limit to make room for a shortened one. Historical snapshots remain byte-for-byte unchanged; restoring an old overlength name applies the new limit at the restore boundary. History comparison preserves unchanged lines for large documents and reports formatting changes on affected spans.

## Spec Change Log

## Review Triage Log

| Lens | Finding | Verdict and disposition |
| --- | --- | --- |
| Blind | Existing short name reserved ahead of older long name | Low; preserve already-valid sibling names to avoid changing unrelated data. |
| Blind | Truncation can leave invalid trailing invisible characters | Medium; trim consistently with normal name validation. |
| Blind | Changed mark attributes omitted | Medium; comparison reports changed mark attributes. |
| Blind | Structure changes hidden when text changes | Medium; report structure independently. |
| Blind | Editing bold text falsely reports formatting change | Medium; align shared text and compare actual marks. |
| Blind | Stale comparison selection can compare a version with itself | Medium; fall back to current when preview and comparison coincide. |
| Blind | Older versions unavailable in comparison picker | Medium; provide a load-older control. |
| Blind | Large-document diff reports unchanged lines as changes | Medium; match unchanged lines using bounded work. |
| Blind | Folder tooltip clips within scrolling tree | Medium; render tooltip outside the scrolling container. |
| Edge | Preview selected as comparison gives misleading result | Medium; same synchronized comparison fix. |
| Edge | Structure changes omitted alongside other changes | Medium; same independent structure check. |
| Edge | Mark attribute changes overlooked | Medium; same mark comparison fix. |
| Edge | Large comparison replaces all lines | Medium; same bounded matching fix. |
| Verification | Page/issue diff direction not asserted | Medium; added addition/removal assertions. |
| Verification | Left-panel keyboard shortcut not exercised | Medium; added shortcut and edit-preservation coverage. |

## Verification

After the implementation was complete, `make lint`, `make test` (Go and 165 Vitest tests), and `make build` passed. The complete Playwright suite passed with 194 tests passed and 14 skipped across desktop and phone-touch. The phone typing latency p95 was 17.1 ms against a non-blocking 16 ms goal and a 50 ms guard.
