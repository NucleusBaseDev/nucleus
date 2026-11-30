---
title: 'Outline the Nucleus SVG wordmark'
type: 'bugfix'
created: '2026-11-30'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '38362af1dfcc6961f0bf917f44f4094ee991b11c'
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The previous SVG lockup still rendered NUCLEUS with SVG `<text>`, so the lettering remained font-dependent instead of being a true vector outline as requested.

**Approach:** Replace wordmark text with actual SVG path geometry in the logo options reference and the app's matching lockups. Preserve the appearance, visual identity, theme behavior, accessible Nucleus name and loader animation. Test and deploy the correction.

## Boundaries & Constraints

**Always:** All 32 reference rail/login lockups and the shared app lockup use path-based letters with no SVG text element; keep the eight reference marks, Core N shape, mark-and-word spacing, light/dark/forced-color behavior, unique IDs, contrast, and loader pulse/reduced-motion behavior. Provide an accessible label independent of visual lettering. Use locally available Inter Display Black outlines (SIL OFL 1.1) or an equivalent redistributable face close to the existing system-font look; include the license and attribution with derived outlines. Keep browser-tab text as ordinary UI text. Ensure reference and app geometry remain synchronized and do not rely on a runtime font or network.

**Never:** Rasterize, change the standalone app icon, remove content or rename the brand, use hidden SVG text as a substitute for outline paths, or add font dependencies to the runtime.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Reference | Eight concepts in both themes and sizes | Each mark-and-wordmark SVG has path-based lettering and no `<text>` | Original mark geometry, colors, masks, and layout remain intact |
| Product | Standard, login and loader lockups | NUCLEUS is rendered as vector outlines, centered and unclipped | A screen reader gets one accessible Nucleus name; decorative loader remains hidden |
| Theme | Light, dark, forced colors, reduced motion, multiple instances | Wordmark follows existing ink tokens, Core N and pulse behavior remain correct | Gradients and masks do not collide |

</frozen-after-approval>

## Code Map

- `web/src/ui/Logo.tsx`, `web/src/ui/logo.css` -- single shared app lockup currently has `<text className="wordmark">`; replace with the outlined geometry, preserving variant bounding boxes and `aria-label`.
- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups/logo-n-options.html` -- 32 `<text class="wm">` logo wordmarks; replace with matching outlined vector path(s), preserving all eight N variants. Tab labels are unrelated normal text.
- `_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md`, `.memlog.md` -- clarify that lockup wordmark is outlined, record correction via the memlog script. Include attribution for any font-derived vector shapes with the OFL license.
- `web/src/ui/Logo.test.tsx`, `web/e2e/auth.spec.ts`, `web/e2e/smoke.spec.ts` -- replace text-node assumptions with checks of visible path outlines, no text descendants, nonempty geometry, accessible name, bounds, colors and loader motion; compare the app and all reference lockups for the same lettering geometry.

## Tasks & Acceptance

**Execution:**
- [x] Generate a reusable outlined wordmark, include necessary attribution and apply it to all app and reference lockups.
- [x] Update design context and relevant unit/browser checks, including path geometry and absence of SVG text.
- [x] Run strict design audit, lint, tests, build and CI-mode desktop/phone E2E, then deploy with the previously authorized script.

**Acceptance Criteria:**
- Given the logo options reference or app, when inspecting a combined lockup, then NUCLEUS consists of path geometry rather than text, and the lockup retains an accessible name.
- Given different themes or simultaneous lockups, when displayed, then the mark and wordmark remain visible, unclipped, isolated and correctly themed.
- Given the loader under normal or reduced motion, when displayed, then its existing animation contract is unchanged.

## Implementation Notes

Seven Inter Display Black glyph outlines are placed with uniform scaling and variant-specific spacing. The generator and font hash are documented in `web/scripts/generate-wordmark.py`; the complete license is distributed with the app and embedded in the reference. All 16 light and 16 dark reference lockups use paths and no SVG text. The strict audit, lint, Go and 252 frontend unit tests, build and CI-mode E2E passed (323 passed; 27 skipped).

## Spec Change Log

## Review Triage Log

- Fixed: nonuniform scaling would distort glyphs; each glyph now uses the same uniform scale with variant-specific spacing.
- Fixed: the reference HTML now includes the font license as well as the app's license file.
- Fixed: browser checks verify independent glyph fingerprints, light/dark contrast, path bounds for the loader, and the absence of SVG text.
- Verified: screenshot comparisons show both light and dark examples and retain the established lockup layout.

## Verification

Compare original and updated lockups visually in a real browser. Run the installed strict Frontend Design Premium auditor, `make lint`, `make test`, `make build`, and CI-mode `make e2e`.
