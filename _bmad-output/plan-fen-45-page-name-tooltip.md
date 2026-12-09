---
title: 'Show full clipped page names in the tree'
type: feature
ticket: ''
created: '2026-12-09'
status: built
baseline_revision: '6d4c360c725ef9823cf08c081096f297583c9f21'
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

**Problem:** Clipped page names in the knowledge tree are difficult to read in full.

**Approach:** Reveal the complete name using the existing tree tooltip on mouse hover and keyboard focus only when the page name is clipped. Keep the full accessible name and existing folder behavior.

**Success signal:** A clipped page name is revealed on hover and focus; an unclipped page has no unnecessary tooltip; existing tree navigation continues to work.

</frozen-after-approval>

## Implementation Notes

Oneshot: a small change in an established interaction and its focused browser coverage.

- Reused the folder tooltip for clipped page labels, preserving folder behavior and the full accessible name.
- Added browser coverage for hover, focus and fitting names, and updated the experience contract.
- Build and both page screenshots passed; full check passed (lint, unit, build, e2e).
- Owner chose to leave FEN-46 for later. Page tooltips now track pointer and keyboard focus independently, allow hovering the tooltip, delay opening and dismiss on Escape.
- Final `dev check`: lint passed; Go 895 passed, 2 skipped; Vitest 347 passed; build passed; browser tests 727 passed, 1 flaky, 68 skipped. The flaky WebKit retry is tracked as FEN-47.

## Plan Change Log

## Review Triage Log

- Medium, patch: pointer leave or blur could hide a page tooltip while the other trigger remained active; the page tooltip now tracks both triggers independently.
- Medium, patch: the reused tooltip had no delay, Escape dismissal or hoverable surface. The page tooltip now has those behaviors; the existing folder issue is tracked separately as FEN-46 at the owner's direction.
- Medium, patch: prefer the most recently activated pointer or focus trigger, exclude folders, dismiss removed page rows, let open menus handle Escape first, and reset dismissal when leaving a page. Focused browser checks cover these cases.
- Medium, patch: keep tooltip-hover state when keyboard focus changes; let listboxes and text composition receive Escape before the tooltip. Focused browser checks cover the interaction.

## Verification

- `scripts/dev.sh check --only build` and `scripts/dev.sh shots` for the affected UI.
- `scripts/dev.sh check` for all required gates before shipping.
