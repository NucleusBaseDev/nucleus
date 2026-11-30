---
title: 'Make scrollable content discoverable'
type: 'feature'
created: '2026-11-30'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '608df9995d142ff8c0d908f9172b94d3787bd08c'
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Scrollable surfaces have no shared themed scrollbar, and the phone issue attribute row hides its scrollbar despite the design calling for a scroll indicator. This makes off-screen content difficult to discover.

**Approach:** Give application scrollbars a consistent, usable appearance in both themes and restore a visible indication of overflow on phone issue attributes, while retaining Nucleus's existing visual identity.

## Boundaries & Constraints

**Always:** Preserve the existing design system, semantic controls, phone chip scrolling, forced-colors support, keyboard access, and existing panel gutter geometry. Use existing theme tokens and shared styling.

**Never:** Change data, application workflows, or remove scrolling; do not hide scrollbars for appearance.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Overflow | A scroll container contains more content than fits | A visible and usable scrollbar indicates overflow in supported browsers | System scrollbars remain usable in forced colors |
| Phone attributes | Issue attributes extend beyond a narrow viewport | The row indicates horizontal overflow and all chips remain reachable | No controls are clipped |
| Theme | Light or dark theme is active | Scrollbar colors follow the active theme | System colors are used in forced colors |

</frozen-after-approval>

## Code Map

- `web/src/ui/shell.css` -- globally imported app shell; own the inherited scrollbar baseline here.
- `web/src/ui/tokens.css` -- runtime theme tokens; reuse existing semantic color tokens, with no copied hex literals.
- `web/src/features/issues/issues.css` -- `.attr-chips` currently sets `scrollbar-width: none`; remove that exception.
- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md` -- canonical visual design; record the scrollbar rule and token mapping without replacing the existing identity.
- `web/e2e/issues.spec.ts` and `web/playwright.config.ts` -- existing full-stack browser tests in desktop and phone projects; extend appropriate existing coverage.

## Tasks & Acceptance

**Execution:**
- [x] `web/src/ui/shell.css` and `web/src/features/issues/issues.css` -- implement a global themed scrollbar baseline and remove the hidden phone scrollbar.
- [x] `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md` -- record the durable scrollbar mapping and forced-colors behavior.
- [x] `web/e2e/` -- verify overflow, theme, and phone attribute scrolling in a browser.

**Acceptance Criteria:**
- Given an overflowing app surface, when rendered in either theme, then its scrollbar is visible and follows the active theme.
- Given forced colors, when an app surface overflows, then system scrollbar colors remain operable.
- Given a narrow issue view, when attribute chips overflow, then the user can discover and reach all chips.

## Implementation Notes

The phone row uses a persistent directional cue for systems with auto-hiding scrollbars. Its keyboard focusability follows actual overflow. Browser tests wait for pane state rather than assuming a shorter transition.

Premium strict audit was run; its default root scan reports 178 findings, 170 in non-product mockups and bundled skill HTML. Of the eight product-source findings, four are static-analysis false positives; three existing forms lack `noValidate`, and the native code-language select lacks an explicit ownership decision. These are outside this scroll change and remain open.

## Spec Change Log

## Review Triage Log

- Fixed: container hover and active styling incorrectly reacted to content interaction; fallback dimensions overrode platform sizing. Removed both.
- Fixed: one-pixel overflow was excluded from the cue and keyboard access; overflow is now measured separately from edge tolerance.
- Fixed: added browser checks for focus indication and resize-driven cue changes.
- Existing limitation: operating systems may auto-hide native overlay scrollbars outside the phone attribute row; no app-wide replacement scrollbar was introduced.
- Verification gap: actual WebKit fallback interaction remains untested by the Chromium-only browser suite.

## Verification

Run the relevant browser test and the repository checks: `make lint`, `make test`, `make build`, and `make e2e`.
