---
title: 'FEN-97 preview and safely customize themes'
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: '7a5057848c39c155c759926c02aed2e4e2cc8e16'
route: full
route_source: auto
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

FR-75. Give administrators a Theme tab at every level with a local draft and an isolated preview before applying the whole theme.

## Boundaries & Constraints

Always honor the server's permissions and locks. Never change protected tokens or the settings API.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-75 | Draft | Local edits | Preview either appearance without changing the shell | Keep edits for retry |
| FR-75 | Low contrast | Custom accent below AA | Show ratio, hex, one-click correction and option to proceed | Announce warning |
| FR-75 | Restricted | Locked or view only | Show source and prevent edits | Surface save failures |

</intent-contract>

## Code Map

web/src/features/settings/LevelSettingsScreen.tsx owns the level picker, permissions and Branding. Reuse web/src/data/settings.ts mutations, web/src/ui/contextTheme.ts token generation and web/src/data/themeImages.ts for uploads. Images belong to one scope.

## Tasks & Acceptance

- [x] web/src/features/settings/LevelSettingsScreen.tsx and ThemeEditor.tsx plus CSS — add accessible tab and paired controls with preview, actions, warnings and locks.
- [x] web/src/features/settings/ThemeEditor.test.tsx — exercise the matrix, presets and reset actions.
- [x] Document in README, architecture spine and UX guides.

When choosing a preset the editor shall reset both modes. When editing, controls shall cover accent, font, density, radius, cover and background. When discarding, saved values shall return. When applying, only the selected level shall change. When reverting, the inherited or instance default shall return in one action. Shipped presets shall pass AA.

## Implementation Notes
The preview resets typography, radius and spacing locally. Inherited images remain at their original scope. Clear restores the built-in default at instance and inheritance elsewhere.

## Plan Change Log

## Review Triage Log

## Design Notes

Use Radix tabs and preview popover with a nested data-theme, resetting inherited typography and corner tokens. Pair each dark preset with Nucleus Light. Delay image uploads until Apply.

## Verification

Run cd web && npm test -- ThemeEditor.test.tsx and verify the editor interactions and contrast.

## Auto Run Result

Status: built

LevelSettingsScreen.tsx, ThemeEditor.tsx, themeEditor.css and tokens.css provide paired controls, scoped drafts, modal previews, lock handling and one-action reset. ThemeEditor.test.tsx covers the matrix and checks the worst contrast on box, card and menu. README, architecture spine, DESIGN and EXPERIENCE describe the flow.

Review: none, no lenses launched. All 11 focused Vitest tests passed. Targeted Oxlint passed. Browser checks and batch gates remain with the main session.
