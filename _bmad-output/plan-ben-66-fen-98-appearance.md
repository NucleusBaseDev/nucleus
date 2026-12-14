---
title: Account appearance and safe mode preferences
type: feature
ticket: ''
created: 2026-12-14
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
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

BEN-66 and FEN-98 implement FR-76 personal appearance and FR-77 safe mode persistence. A browser choice cannot persist across devices. Store both settings by session user and keep the login control independent.

## Boundaries & Constraints

Always follow AD-6 and the existing session-only preference pipeline. Never change the schema or cascade. FEN-99 owns safe mode UX and rendering.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected | Error handling |
|---|---|---|---|---|
| FR-76 | New account or switch | No preferences | System | No previous choice while loading |
| FR-76 | Invalid appearance | Unknown value | Reject | No write |
| FR-77 | Safe mode | Boolean | Defaults off | Refuse anonymous callers |

</intent-contract>

## Code Map

- internal/settings/shortcuts.go and internal/adapter/http/shortcuts.go model personal preferences. internal/store/sqlite/settings.go supports boolean user_settings rows.
- web/src/data/preferences.ts and queries.ts own account query keys and session changes. web/src/ui/contextTheme.ts observes data-theme.
- web/src/features/kb/KbRail.tsx contains the rail button and account dropdown. web/src/ui/AppFrame.tsx owns the phone header.

## Tasks & Acceptance

- [x] internal/settings/appearance.go, internal/adapter/http/api.go and appearance.go, internal/store/sqlite/settings.go implement session reads and partial updates. Test through internal/adapter/http/appearance_test.go.
- [x] web/src/ui/theme.ts, ThemeSwitch.tsx, web/src/router.tsx and web/src/features/auth/Wizard.tsx apply account choice and preserve explicit wizard choices. Add focused UI tests.
- [x] web/src/features/kb/KbRail.tsx and web/src/ui/AppFrame.tsx provide desktop menu, phone sheet and rail. Document in README.md and planning contracts.

When the user saves either setting, later sessions shall return it only to that user. When System is active the rail and page shall follow device changes. When using login or wizard, all three choices shall remain available. When using desktop or phone, personal appearance shall update the same preference as the rail.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

Use the existing boolean table with explicit light and dark flags written together. No explicit flag means System. Safe mode is independent. Expose reusable read and update hooks for FEN-99. Keep existing batch edits intact. Others share this checkout. Do not commit, push, ship, run full gates, update issues or delegate further. Ensure legacy browser-only account choices cannot leak into login, including prepaint. Match test fixtures to the new behavior as necessary.

## Verification

Run go test ./internal/adapter/http -run Appearance and focused Vitest coverage for account changes and media events.

## Auto Run Result

Status: built

- The settings module, SQLite settings store and HTTP appearance routes implement session-scoped reads and atomic partial updates. The HTTP test covers defaults, invalid choices, authentication, isolation and later sessions.
- The preference hooks, route binding, theme switch, wizard, rail, frame and shell apply the account choice. The login initializer uses its own key. The account component test covers the menu, sheet, live System updates, wizard transfer and switching accounts. Updated smoke and issue browser fixtures.
- README and AD-6, DESIGN and EXPERIENCE document the account behavior.
- Review: none, no lenses launched.
- Verification passed for the focused Go command above, 11 Vitest cases in AccountAppearance.test.tsx and theme.test.ts, and git diff --check.
- Batch review and browser gates remain with the main session. FEN-99 applies safe mode.
