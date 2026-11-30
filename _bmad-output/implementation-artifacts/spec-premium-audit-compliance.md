---
title: 'Make the product design audit pass'
type: 'feature'
created: '2026-11-30'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '599802f6a94e6f92132a59e59b394583462e37c6'
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The strict Frontend Design Premium audit scans non-product artifacts and the app has unresolved form, control, and design ownership findings. The earlier UI work therefore did not pass the requested audit.

**Approach:** Configure a truthful product-wide audit, record existing design and behavior ownership, and resolve the source findings with accessible, functional controls. Pass the unmodified installed strict auditor against all application source, without disabling rules or hiding files.

## Boundaries & Constraints

**Always:** Keep Nucleus's established design and behavior spines authoritative; preserve data and editing semantics, keyboard operation, theme tokens, accessible names and status selection. Keep all `web/src` in the audit. Audit scope may exclude mockups and bundled agent skills because they are not product source. Preserve unknown code languages and plain-text storage. Supply real browser verification for changes.

**Never:** Suppress findings, use inert dummy handlers, remove working features, or falsely claim the audit proves overall accessibility. Do not modify the installed auditor or introduce competing token values.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Audit | Full `web/src`, valid product-admin manifest and actual ownership | Unmodified strict auditor exits 0 with zero findings | Missing evidence and new findings fail the audit |
| Language | Known, plain text, or unknown stored code language | Authored themed picker opens, retains current value, changes it by keyboard and pointer, and preserves unknown values | Read mode remains a label |
| Status | Issue or project row status menu | Existing Radix menu opens and changes status using pointer and keyboard | Existing failure recovery stays intact |
| Attachment | Download unavailable pending file uploads | Disabled action and its reason are visible and understandable | No fake action |
| Forms | Existing link, toolbar and quick-add flows | Application validation remains in charge and entries remain usable | Existing inline errors persist |

</frozen-after-approval>

## Code Map

- `premium-ui.json` -- new auditor manifest: product-admin profile; source roots `web/src`; accurate authored select ownership, contracts, and project commands.
- `DESIGN.md` -- root entry pointing to the maintained `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md` visual spine and `web/src/ui/tokens.css`; do not duplicate values.
- `UX-CONTRACT.md` -- canonical UI map and concise evidence-backed behavior ownership; use EXPERIENCE.md and existing implementation/tests; do not invent unsupported features.
- `web/src/editor/nodes/CodeBlockView.tsx`, `web/src/editor/editor.css` -- replace native language picker with the established Radix radio-menu pattern; design spine demands a token-styled component layer. Radix Select's viewport injects an inline style blocked by this product's CSP and attempts to hide its scrollbar. Preserve empty plain-text and unknown language values without collisions or data loss.
- `web/src/features/issues/StatusMenu.tsx`, `IssueScreen.tsx`, `ProjectScreen.tsx` -- two valid Radix trigger buttons are statically misclassified; let the shared menu own the real Radix trigger and forward trigger properties and children without changing behavior.
- `web/src/editor/nodes/AttachmentView.tsx` -- unavailable action currently uses `aria-disabled`; make a truly disabled control with the reason visibly available, preserving explanation.
- `web/src/features/edit/ItemTitle.tsx`, shared stylesheet -- title textarea already auto-grows and disables resize in both variants; make a genuine shared resize-none class explicit.
- `web/src/editor/LinkPicker.tsx`, `web/src/editor/Toolbar.tsx`, `web/src/features/issues/ProjectScreen.tsx` -- mark forms noValidate while preserving application validation.
- `web/e2e/editor.spec.ts`, `web/e2e/issues.spec.ts`, `web/e2e/links.spec.ts`, `web/e2e/editing-layout.spec.ts` -- existing browser coverage; extend for picker popup, keyboard, unknown values, attachment explanation, and form behavior as needed.

## Tasks & Acceptance

**Execution:**
- [x] Add truthful audit manifest and maintained design/UX entry points.
- [x] Implement authored language selector and accessible unavailable attachment state.
- [x] Preserve status menu behavior while resolving static trigger recognition; add form ownership and explicit textarea styling.
- [x] Add meaningful automated coverage and run strict audit, lint, tests, build, and full desktop/phone E2E.

**Acceptance Criteria:**
- Given the full app source, when the installed strict audit runs using the checked-in configuration, then it reports zero findings and exits 0.
- Given existing issue, editor, and form flows, when users operate them by keyboard or pointer, then their behavior remains intact in light and dark themes.
- Given a narrow screen, when the language menu opens, then its choices remain readable, scrollable and selectable and Escape restores focus.

## Implementation Notes

Radix Select's viewport injects an inline stylesheet disallowed by the product's CSP. The existing Radix radio-menu pattern supplies the authored selection behavior without that injection. The configured audit scans all application source and does not claim full deletion-flow coverage for this v0 slice.

The initial full E2E run passed but its generated code fixture revealed lost text. Clicking an empty code block now establishes the editor caret; the fixture checks the original first line and CI-mode E2E verifies the corpus remains unchanged. The final strict audit had zero findings; lint, tests, build, and CI-mode E2E all passed (321 passed, 27 skipped).

## Spec Change Log

## Review Triage Log

- Fixed: the selected language was absent from the trigger's accessible name; it now includes the current value.
- Fixed: long unknown language values were clipped in both surfaces; menu options now wrap.
- Fixed: the unavailable attachment explanation could overflow narrow cards; it has a wrapping row and remains visible. Its disabled button is intentionally not a tab stop, while the explanation is available as visible and screen-reader text.
- Fixed: the code-block fixture now uses the real menu; keyboard tests cover both status triggers and focus restoration.
- Fixed: validation instructions are portable; generated audit evidence is retained outside the checkout with its run-specific root.
- Fixed: browser tests cover narrow attachment geometry, long options, selected accessible names, status keyboard selection and code-language persistence.
- Fixed: clicking an empty code block after changing its language could leave no DOM caret and discard initial typing; selection is established before focusing, with desktop and phone regression coverage.

## Verification

Run the installed Frontend Design Premium `audit_project.py` against the current checkout in strict mode, followed by `make lint`, `make test`, `make build`, and `make e2e`; retain the JSON audit output as run evidence. Exercise the changed popup in the browser in both themes and at a narrow viewport.
