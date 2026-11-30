---
title: 'Render Nucleus logo lockups as SVG'
type: 'feature'
created: '2026-11-30'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '76d316d9933e8960b3e6fb79fc7ba75dd0542df6'
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The logo-and-Nucleus wordmark lockups in the logo options reference and app are composed of a mark SVG alongside HTML text; the user wants each whole lockup to be SVG.

**Approach:** Render each mark and wordmark together in one SVG in the reference and application, preserving the established appearance, accessibility and theme behavior, then test and deploy.

## Boundaries & Constraints

**Always:** Preserve the selected Core N geometry, theme tokens, mark-to-wordmark spacing, layout, text readability, unique gradient and mask IDs, branding sizes, accessible name, and loader core animation and reduced-motion behavior. Keep all eight mockup concepts and light/dark examples intact. Record the decision in the design spine and memlog. Use real vector SVG; text may remain accessible SVG text. Maintain existing contextual text in browser-tab examples.

**Never:** Rebrand or change icon-only/favicon/PWA assets; rasterize the logo; duplicate visible and accessible names; introduce external font or network dependencies.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Reference | Eight concepts, light/dark rail/login examples | Each mark+wordmark pair is one SVG and looks like its original | No broken gradient or mask references |
| App | Navigation, setup, login, and loader | Each logo-plus-wordmark lockup is one SVG with the original variant sizes | Text does not clip or overflow |
| Accessibility | Normal and forced colors, reduced motion, multiple lockups | One accessible Nucleus name; theme colors and unique IDs; loader remains hidden from AT and announces loading separately | No duplicate announcements or cross-instance ID collisions |

</frozen-after-approval>

## Code Map

- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups/logo-n-options.html` -- 32 logo+wordmark examples, 8 concepts × light/dark × rail/login; each is currently SVG then `.wm` span. Preserve individual mark geometry, shared masks and gradients; tab labels are separate UI text.
- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md` and `.memlog.md` -- canonical design and user decisions; record SVG lockup in visual spine and use the memlog script. The user's decision has already been logged.
- `web/src/ui/Logo.tsx` and `logo.css` -- `Logo` is the standalone 48u Core N; `Lockup` currently wraps it and HTML text. Reuse geometry and unique IDs, make one SVG lockup, preserving standalone Logo.
- `web/src/features/auth/Login.tsx`, `web/src/features/auth/auth.css` -- login has independent 32px mark + 19px wordmark; migrate to shared SVG variant.
- `web/src/ui/BrandedLoader.tsx`, `loader.css` -- independent 36px mark + 24px wordmark; migrate, preserving dot/halo animation and Loading live announcement.
- `web/src/ui/Logo.test.tsx`, `web/e2e/smoke.spec.ts`, `web/e2e/auth.spec.ts` -- existing tests. Extend for single SVG, multiple instances and theme/accessibility; browser-check rail, login, loader, narrow viewport and mockup.

## Tasks & Acceptance

**Execution:**
- [x] Convert all reference mark-and-wordmark lockups to single SVGs without changing concept artwork.
- [x] Implement shared single-SVG lockup across app instances and retain distinct typography/spacing variants.
- [x] Update visual spine and add meaningful component/browser verification.
- [x] Run strict premium audit, lint, tests, build and full desktop/phone E2E; deploy with existing documented script after checks pass.

**Acceptance Criteria:**
- Given a mockup rail or login lockup, when inspected, then its mark and wordmark share one SVG and the light/dark appearance remains faithful.
- Given the app rail, login, wizard, loader or error surface, when rendered, then each combined lockup is one SVG, does not clip, and has the correct accessible behavior.
- Given multiple lockups or forced-color/reduced-motion settings, when rendered, then gradients remain isolated and accessibility/theme/motion behavior works.

## Implementation Notes

All 32 reference lockups and app lockup variants are single inline SVGs. The Core N gradient and mask have unique IDs per app instance. The SVG wordmark adjusts spacing rather than distorting glyphs. Browser comparison verified the reference mark's glow and tested responsive layout, forced colors and loader motion. Strict audit returned zero findings; lint, 252 frontend unit tests, Go tests, build, and CI-mode browser suite passed (323 passed, 27 skipped).

## Spec Change Log

## Review Triage Log

- Corrected reference glow scaling and documented the loader's existing 12px gap exception. The named lockup rule is now linked from the brand description.
- Added browser checks for actual app and reference text bounds, all 32 reference marks and their resolvable paint references, multiple gradient/mask IDs, forced-color mark/halo, and normal/reduced loader motion.
- The combined reference lockups use the reference page's shared paint definitions and styles, as did the original marks; this change does not claim each inline element is a standalone downloadable SVG file.
- The requested UX review found broader pre-existing design-contract issues. They are recorded in `validation-svg-lockup.md` and are outside this logo conversion.

## Verification

Run the installed Frontend Design Premium strict auditor, `make lint`, `make test`, `make build`, and CI-mode `make e2e`. Exercise reference and application lockups at narrow and desktop widths in light/dark/forced-colors as applicable.
