---
title: 'FEN-1: Personal pointer focus highlighting'
type: 'feature'
created: '2026-11-29'
status: 'done'
baseline_commit: '630d071ce60c86d4fc0e9444c6bad7feae39eca1'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** FEN-1 reports that pointer clicks on fields and controls produce an unwanted highlight. Focus styles support keyboard accessibility, but the pointer-triggered visual treatment should be a personal choice.

**Approach:** Add a personal accessibility preference, off by default, to show a visible focus highlight after pointer interaction. Keep the keyboard focus indicator regardless of the setting. Persist the preference for the signed-in user and apply it across the app.

## Boundaries & Constraints

**Always:** Store the preference per account in `instance.db`, available across devices; existing users default to off. Derive the affected user from the authenticated session, never from a client-supplied user ID. Use the settings layer and the dispatcher for writes (AD-6 and AD-1), enforce session/CSRF and reject agent writes. Keyboard focus remains clearly visible, including in forced-colors mode. Do not remove selection, open, validation or active-state cues. Describe this accurately as focus highlighting, not a screen-reader toggle. Persisted changes and errors must be reflected accurately in the UI.

**Never:** Disable native screen-reader semantics or keyboard focus. Do not rely on localStorage as the authoritative preference or expose another user's settings. Do not deploy or change existing user data beyond a backwards-compatible migration.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
| --- | --- | --- | --- |
| Default | Existing or new user without a saved value | Setting is off; pointer focus does not add the optional highlight | Keyboard focus remains visible |
| Enable | Signed-in user enables pointer focus highlighting | Pointer-focused buttons and fields show a focus indicator; setting is saved | On write failure show an error and retain/recover the confirmed state |
| Return | User reloads or signs in on another device | Saved choice is restored for that user | If settings cannot load, preserve keyboard focus and communicate failure |
| Isolation | Different user or anonymous/agent request | No access to another user's preference; agent cannot write | Existing structured authorization errors |
| Input modality | Keyboard navigation, including after a pointer click | Focused control has a visible indicator | Forced-colors uses an accessible system color |

</frozen-after-approval>

## Code Map

- `web/src/ui/shell.css` — global `:focus-visible` and forced-colors outlines; preserve keyboard indicators.
- `web/src/features/auth/auth.css`, `web/src/features/issues/issues.css`, `web/src/features/kb/kb.css`, and other feature CSS — focus-within/focus-visible variants; distinguish focus from active/selected states.
- `web/src/features/kb/KbRail.tsx`, `web/src/features/settings/SettingsFrame.tsx`, `web/src/router.tsx` — avatar menu and existing personal settings screen pattern.
- `web/src/data/client.ts`, `web/src/data/queries.ts`, `web/src/App.tsx` — session, authenticated calls and app-wide preference initialization/reset.
- `internal/settings/` — not yet implemented; add the small AD-6 user preference interface and user-only command.
- `internal/store/sqlite/migrations/instance/`, `internal/store/sqlite/` — additive settings table and port implementation, one value per user and key.
- `internal/adapter/http/api.go`, `cmd/nucleus/`, `internal/archtest/arch_test.go` — authenticated query and wiring; enforce allowed architectural edges.
- `web/e2e/`, Go and Vitest suites — existing testing patterns for session, settings and focus.

## Tasks & Acceptance

**Execution:**
- [x] `internal/settings/`, `internal/store/sqlite/migrations/instance/`, `internal/store/sqlite/` — implement typed boolean user preference, default off, migration and dispatcher-backed own-user write.
- [x] `internal/adapter/http/`, `cmd/nucleus/` — expose authenticated preference read/write, wire settings and enforce actor and CSRF boundaries.
- [x] `web/src/features/settings/`, `web/src/features/kb/KbRail.tsx`, `web/src/router.tsx` — provide an accessible personal preference control and navigation.
- [x] `web/src/data/`, `web/src/App.tsx`, focus-related CSS — apply confirmed preference app-wide, distinguish pointer from keyboard focus and clear account-specific state on sign-out.
- [x] Relevant Go tests and `web/e2e/` — exercise persistence, user isolation, permission and failure cases, pointer and keyboard/forced-colors behavior.

**Acceptance Criteria:**
- Given a user with no saved preference, when they click a button or field, then optional pointer highlighting is off; when they navigate by keyboard, focus remains visible.
- Given a signed-in user, when they enable highlighting in personal settings and reload or sign in on another device, then the setting and pointer highlight remain enabled.
- Given a second user or agent, when they attempt to read or change another user's preference, then the operation is refused or scoped to their own user.
- Given a failed save or failed preference load, when the settings screen is used, then it accurately reports the error and keyboard focus remains visible.

## Implementation Notes

Added an instance-backed, user-only preference, authenticated read and personal settings control. Pointer focus is tracked separately from keyboard focus; errors leave the last write unconfirmed until it can be read again. Existing editor typing verification now expects the approved visible keyboard outline while continuing to forbid borders and shadows. A browser regression exposed mutation of ProseMirror's DOM during keyboard interaction; tracking the focused target from the document root avoids it.

## Spec Change Log

## Review Triage Log

| Lens | Finding | Verdict and disposition |
| --- | --- | --- |
| Blind | Pointer presses without a focus change hide keyboard focus | medium; fixed by tracking the pointer-focused control rather than every pointer press. |
| Blind | Modifier-key navigation does not restore keyboard modality | medium; fixed by handling key events regardless of modifiers. |
| Blind | Pointer suppression can override avatar open-state outline | medium; fixed by preserving open-state cues. |
| Blind | Opt-in highlights programmatically focused headings | medium; fixed by targeting the element that received pointer focus. |
| Blind | An old preference query can overwrite a successful save | medium; canceled competing queries before and after saving. |
| Blind | Failed save and recovery can present stale data as confirmed | medium; error state hides unconfirmed data and offers retry. |
| Blind | A preference load failure silently defaults off outside settings | low; the settings screen reports the error and offers retry; the app safely defaults off while preserving keyboard focus. |
| Blind | A stale session read can override session and CSRF state | medium; canceled reads during transitions and guarded token updates. |
| Edge | Stale session refetch can restore previous session | medium; same session-race fix, covered by regression tests. |
| Edge | Stale preference refetch can overwrite saved value | medium; same query-cancellation fix, covered by regression tests. |
| Verification | Editor focus styling lacked browser coverage | medium; added editor keyboard and pointer focus checks. |

## Verification

`make lint`, `make test` (full Go suite and 159 Vitest tests), and `make build` passed with a writable temporary Go build cache. The complete Playwright suite passed: 184 passed, 14 skipped across desktop and phone-touch. Pointer, keyboard, forced-colors, separate browser context, isolation, save/load failure and editor interactions were checked. The phone typing-latency p95 was 17.1 ms against the non-blocking 16 ms goal and 50 ms guard.
