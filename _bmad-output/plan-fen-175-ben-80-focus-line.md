---
title: 'FEN-175 and BEN-80 keyboard focus line'
type: bugfix
ticket: ''
created: '2026-12-19'
status: built
baseline_revision: '349cb146e368ee17becd68c65af254f8b829f0ec'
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
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/.working/focus-line.src.html
warnings: []
deferred: []
---

<intent-contract>

## Intent

The old dot marks clicks and shortcuts and competes with controls. Use the approved style 1 focus line during navigation and retire the personal preference across the stack.

## Boundaries & Constraints

Keep focus restoration, existing shortcut eligibility, selection semantics and theme colors. The owner approved a migration to remove existing values. Preserve all other keys and previous migrations. The main session owns the updated UX documents, mockup source and replacement ADR for FEN-26.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected result | Edge case |
| --- | --- | --- | --- | --- |
| FEN-175 | Navigation | Tab, Shift+Tab, arrows | 1.5px focus-ring outline following corners with a 2px gap | Rail, tree, list and menu rows use -1.5px offset. Forced colors use Highlight |
| FEN-175 | Clear | Pointer down or other key | No line, including shortcuts and restored issue focus | Large areas, editor body and headings stay clear |
| FEN-175 | Issue navigation | J or K | Matching next or previous arrow flashes accent for about 300ms | Reduced motion skips transitions |
| BEN-80 | Upgrade | Existing database | Remove obsolete user values | Keep all other preferences |

</intent-contract>

## Code Map

- `web/src/App.tsx`, `web/src/ui/FocusDot.tsx`, `web/src/ui/focusDot.css`, `web/src/ui/shell.css` own modality and global styling. Replace positioned dot with CSS, including wrapped fields and row links.
- `web/src/features/issues/ProjectScreen.tsx` restores issue rows. `IssueScreen.tsx` binds the existing next and previous commands and arrow buttons.
- `internal/store/sqlite/migrations/instance/0004_user_settings.sql` defines user_settings with a key column. Add migration 0013.
- `internal/settings/settings.go` owns Reader.User and SetPointerFocus. Keep time zone and single-key shortcuts.

## Tasks & Acceptance

- [x] Update the focus and issue files above and remove editor selection dots in `web/src/editor/editor.css`. When navigating, all controls, cards, tabs, rows and the avatar shall follow the matrix in both themes.
- [x] Remove the control and query in `web/src/features/settings/AccessibilityScreen.tsx` and `web/src/data/preferences.ts`. When users visit Accessibility, only active preferences shall be shown.
- [x] Retire the settings command, route in `internal/adapter/http/api.go` and `internal/adapter/mcp/matrix_test.go` entries. Apply the migration, update store, HTTP and settings tests and remove obsolete references from the architecture spine, PRD and API docs.
- [x] Replace old dot assertions in `web/e2e/focus.spec.ts`, helpers and related specs. Verify navigation, clicks, shortcuts, large areas and migration isolation.

## Implementation Notes

The full route covers the UI, service and data migration together.

## Plan Change Log

## Review Triage Log

## Verification

- `go test ./internal/settings/... ./internal/adapter/http ./internal/adapter/mcp ./internal/store/sqlite`
- `scripts/dev.sh e2e web/e2e/focus.spec.ts --project desktop --repeat 1`

## Auto Run Result

Status: built

- App and shell styles track navigation, including wrapped fields and active menu options. Editor and avatar decorations no longer mark focus.
- IssueScreen, the router and project view preserve row focus and flash the active shortcut arrow across issue changes.
- Accessibility, preferences, settings service, HTTP routes and MCP matrix retire the preference. Instance migration 0013 removes only the retired key.
- The README, PRD and architecture spine describe the current behavior. The main session updated the UX documents.
- Verification passed for the four Go packages, including migration isolation, and the desktop focus spec. Focus and editor selection coverage passed across configured browser projects with the desktop rail scenario skipped on phones. The targeted Vitest checks and build passed.
- Review: none, no lenses launched. Batch review, full gates and the ADR belong to the main session.
