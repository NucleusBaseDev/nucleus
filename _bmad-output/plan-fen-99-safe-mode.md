---
title: 'FEN-99 personal safe mode'
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: '7a5057848c39c155c759926c02aed2e4e2cc8e16'
route: oneshot
route_source: auto
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: []
deferred: []
---

<intent-contract>

## Intent

Recover from unreadable themes with the persisted safe mode preference (FR-77, AD-6). Give the avatar menu and sheet a checked control, register a palette command and a modified keyboard shortcut, and announce active state. Keep the personal light/dark/system choice. Bypass custom tokens, covers, backgrounds and header logos at every level until switched off, when the current context returns.

</intent-contract>

## Implementation Notes

Oneshot because the appearance command, theme cleanup and palette registry already exist. Estimated under 100 lines of simple UI wiring.

The signed-in provider handles Ctrl/Command+Shift+L and the palette command. The shared theme read also covers the independent workspace card. Keep explicit settings previews available to administrators.

## Plan Change Log

## Review Triage Log

## Verification

Run the focused AccountAppearance Vitest file with the recovery controls and theme binding together.

## Auto Run Result

Status: built

- AccountAppearance.tsx, router.tsx, commands/catalog.ts and frame.css expose safe mode from signed-in screens, the keyboard and the palette.
- preferences.ts, settings.ts and ContextLogo.tsx bypass contextual rendering while preserving editor data.
- README.md, DESIGN.md, EXPERIENCE.md and ARCHITECTURE-SPINE.md document recovery.
- AccountAppearance.test.tsx covers all four controls and token and image restoration. All five tests passed with `cd web && npx vitest run src/ui/AccountAppearance.test.tsx`. Focused oxlint, stylelint and git diff whitespace checks passed.
- Review: none, no lenses launched. Batch review and browser verification remain with the main session.
