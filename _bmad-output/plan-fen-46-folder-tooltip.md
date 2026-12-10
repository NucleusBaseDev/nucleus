---
title: 'Fix folder tooltip dismissal and hover'
type: bugfix
ticket: ''
created: '2026-12-10'
status: built
baseline_revision: 'fd06a05fb02d76cbdf6c6a3a9dd2c15cd913b65d'
route: oneshot
route_source: auto
risk: low
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Folder tooltips disappear while hovered or focused and do not follow the documented interaction.

**Approach:** Follow the confirmed tooltip pattern: delay opening, preserve the tooltip for hover or focus and while the pointer is over it, and dismiss on Escape. Preserve accessible names, tree navigation and page-tooltip behavior.

**Success signal:** Folder tooltips follow these rules in browser regression tests without regressing page tooltips.

</frozen-after-approval>

## Implementation Notes

Oneshot: one established tree interaction and its focused browser coverage. Generalize the existing page tooltip state machine in `web/src/features/kb/KbTree.tsx`, keeping folders eligible and pages eligible only when clipped. Avoid competing simultaneous tooltips; remove the folder native title. Keep page tooltip selectors where useful. Make the tooltip surface hoverable in `web/src/features/kb/kb.css`. Extend `web/e2e/content-layout.spec.ts` for delay, independent focus and hover, pointer transfer, Escape, mixed rows, accessible names and navigation. Follow `EXPERIENCE.md` and existing design tokens.

The existing tooltip state machine now handles both folders and clipped pages; folder rows no longer use native titles. Added focused browser coverage. The final full gate passed with a Firefox retry tracked in FEN-48; an earlier check had the same WebKit retry. Standard screenshots show the page but do not display an open folder tooltip.

After CI exposed an Escape conflict between tree tooltips and inline rename, the tooltip lets rename inputs handle Escape. The focused tree and tooltip tests passed 30 repeated runs across desktop browsers; the full gate passed with 728 browser tests and 68 skipped.

## Plan Change Log

## Review Triage Log

- Medium, patched: removed the remaining native title from the folder-name span; the browser test checks both row and name.
- Medium, patched: a slow pointer crossing the gap could lose the tooltip; an invisible hover bridge and a regression test keep it available.

## Verification

- `scripts/dev.sh check --only build` and `scripts/dev.sh shots` for the affected UI.
- `scripts/dev.sh check` for all gates before shipping.
