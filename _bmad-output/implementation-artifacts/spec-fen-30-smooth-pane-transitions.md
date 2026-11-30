---
title: 'Smooth pane transitions with [ and ]'
type: 'bugfix'
created: '2026-11-30'
status: 'done'
baseline_commit: 'fe684a0d0c17bb42626c48c9bc13c842c2c56704'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The left and right panes toggle abruptly with `[` and `]`, making the surrounding layout jump.

**Approach:** Animate the corresponding pane and its surrounding layout smoothly when it opens or closes. Pointer toggles share the same behavior.

## Boundaries & Constraints

**Always:** Preserve shortcut eligibility, saved visibility, panel contents, responsive behavior and accessibility. Honor reduced motion with an immediate final state. Follow the existing motion guidance: content expansion around 260 ms with a calm spring-like feel.

**Never:** Change data or shortcut assignments, or introduce a redesign.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Left pane | `[` on desktop, open or closed | Rail and content move smoothly to the opposite state | Repeated toggles reverse cleanly |
| Right pane | `]` on an issue or page, open or closed | Pane and content move smoothly to the opposite state | Repeated toggles reverse cleanly |
| Reduced motion | Either shortcut with reduced motion enabled | Final state appears immediately | Hidden controls are not focusable |
| Narrow or phone | Pane toggled at responsive widths | Existing stacked or dialog behavior remains usable | No horizontal overflow or hidden interactive controls |

</frozen-after-approval>

## Code Map

- `web/src/ui/AppFrame.tsx`, `web/src/ui/frame.css` — desktop navigation is hidden immediately by the `hidden` attribute and `display: none`; phone navigation is a separate dialog. Preserve its focus and dialog behavior.
- `web/src/features/issues/IssueScreen.tsx`, `web/src/features/issues/issues.css` — issue side content is conditionally mounted and grid tracks switch immediately; narrow containers stack the panel.
- `web/src/features/kb/PageScreen.tsx`, `web/src/features/links/links.css` — page side content and grid have the same abrupt behavior; preserve history and backlink states.
- `web/src/ui/usePanelShown.ts`, `web/src/ui/shortcuts.ts` — canonical persisted visibility and shortcut filtering; retain their contracts.
- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md` — approved motion timing and reduced-motion behavior; DESIGN.md in the same directory governs the existing visual language.

## Tasks & Acceptance

**Execution:**
- [x] `web/src/ui/AppFrame.tsx`, `web/src/ui/frame.css` — animate the desktop rail and content layout while immediately removing closed controls from keyboard and accessibility interaction.
- [x] `web/src/features/issues/IssueScreen.tsx`, `web/src/features/issues/issues.css`, `web/src/features/kb/PageScreen.tsx`, `web/src/features/links/links.css` — animate right pane and content transitions for issue and page views, including narrow layouts, without losing existing behavior.
- [x] Relevant `web/e2e` tests — verify keyboard and pointer transitions, rapid toggles, reduced motion, and responsive behavior.

**Acceptance Criteria:**
- Given an issue or page, when either bracket shortcut toggles its pane, then opening and closing are smooth and content adjusts without abrupt layout jumps.
- Given a closed pane, when navigating by keyboard, then its controls are unavailable.
- Given reduced motion, when either pane toggles, then it reaches its final state immediately.

## Implementation Notes

- Desktop panels remain mounted and inert when closed; layout and opacity transitions honor reduced motion. Existing phone navigation remains a dialog.
- Web lint, 251 unit tests, build, and content-layout browser tests (13 passed, 3 phone skips) passed. Premium audit reported 178 pre-existing repository-wide findings, mostly archived mockups.
- After review fixes, full lint, Go tests, 251 frontend tests, build and browser suite (310 passed, 26 skipped) passed. Browser tests cover intermediate motion, reversal, focus, reduced motion and narrow layouts.

## Spec Change Log

## Review Triage Log

- Medium: focus could remain in a newly inert pane; fixed by moving it to the corresponding toggle.
- Medium: permanent clipping could hide open-pane content; fixed by restoring visible overflow after opening.
- Medium: hidden backlinks initiated a query; fixed by disabling the query while hidden.
- Medium: motion, reversal, responsive and reduced-motion coverage did not demonstrate the requested behavior; added geometry and state assertions for both views and the rail. The three review layers independently identified this gap.

## Verification

- Run the project lint, tests, build and applicable browser tests; exercise both pane states, rapid toggling, narrow widths and reduced motion.
- Run the Frontend Design Premium audit and report any pre-existing or unresolved findings.
- After verification, commit and push, take a verified production backup, and deploy the committed build using the project's documented procedures.
