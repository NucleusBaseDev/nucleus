---
title: 'Widen content when the left pane closes'
type: 'feature'
created: '2026-11-30'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Closing the left navigation frees space, but issue and page content stays at its narrower maximum width when the right pane remains open.

**Approach:** Apply FEN-9's expanded 960px maximum to issue and page content when either pane is closed; restore the 720px maximum when both are open. Keep the existing 500ms motion, reduced-motion behavior, responsive constraints and right-pane behavior.

</frozen-after-approval>

## Implementation Notes

- The existing frame visibility attribute expands the readable column on both issues and pages; right-pane grid geometry remains independent. Stacked side panes retain their previous width limit.
- Build, typecheck, CSS lint and four focused desktop/phone browser checks passed. The premium audit still reports 178 existing repository-wide findings.

## Review Triage Log

- Medium: expanded column could widen the stacked side pane; fixed by retaining its 720px maximum.
- Medium: both panes closed were not explicitly checked; added assertions to both desktop flows. Reopening navigation with the right pane open is covered by the return to 720px state.
