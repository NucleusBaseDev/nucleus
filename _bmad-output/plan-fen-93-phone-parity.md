---
title: 'FEN-93 Phone feature parity'
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: '32fb8bab65c2651cd85c50c1de48b1310204f915'
route: full
route_source: auto
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/planning-artifacts/prds/prd-nucleus-2026-11-24/prd.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

FEN-93 and FR-81 require a usable phone route through every shipped v1 web feature. The Pixel 7 project runs many mouse clicks and skips keyboard-only tests. Record what is covered and close the gaps with genuine touch checks.

## Boundaries & Constraints

Keep the existing Playwright projects, design tokens, desktop interactions and AD-26. Only FR-1, FR-2 and FR-84 are exceptions. Cover the web-visible effects of agent or server work. Track unfinished v1 capability against existing issues per owner decision without building new unshipped features. Read production Nucleus FEN-93 and linked Post-v0 tasks and Open issue order via MCP for evidence. Do not change issues, commit, ship, run full gates, or deploy. Others share the checkout. Preserve all FEN-92 and FEN-94 edits and coordinate changes to shared files. Report security or schema concerns without changing them.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Observable result | Failure |
|---|---|---|---|---|
| FR-81 | Navigate and edit | Tap phone controls | Destinations, edits and focus are usable | Dismissal restores focus |
| FR-81 | Limited access | Open navigation as reader | Granted destinations remain usable | No write affordance |

</intent-contract>

## Code Map

- web/playwright.config.ts Pixel 7 phone-touch. web/e2e/test.ts and kb-helpers.ts provide shared test setup and entry helpers. Existing board.spec.ts and editor.spec.ts have actual touch checks.
- web/e2e/phone-frame.spec.ts exercises FEN-92 using clicks. palette.spec.ts and shortcuts.spec.ts skip phones. web/src/features/kb/KbLayout.tsx mounts Palette and ShortcutList. Inspect workspace avatar sheet and features/palette/state for touch entry.
- web/src/features/settings/ contains Backup and ThemeEditor, underrepresented in e2e. Use fresh-server.ts for isolated mutations.

## Tasks & Acceptance

- [x] In web/e2e/ convert representative actionable steps from each mapped workflow to genuine taps for phone-touch while preserving desktop clicks. Reuse a small explicit activation helper for mechanical changes. Avoid broad monkey patches. Add phone coverage for gaps including appearance, branding, backup, admin and palette.
- [x] In web/src/features and web/src/ui fix missing touch entry points, reachability, focus or phone layout problems exposed by acceptance. Verify phone-sized layout and focus with assertions.
- [x] In planning-artifacts/ux-designs alongside EXPERIENCE.md write PHONE-PARITY.md mapping each FR to named spec and observable acceptance, or remaining work and existing issues. Update README.md, DESIGN.md, EXPERIENCE.md and ARCHITECTURE-SPINE.md with the relevant contract and ongoing coverage rule.
- When a shipped web action is exercised on a phone, the check shall perform real touch input and assert its result.
- When a new web capability lands, its inventory entry shall identify its phone-touch check.
- When a user opens or dismisses phone navigation, relevant controls and focus shall remain reachable.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

Use full route for cross-feature coverage over 100 lines. Allow keyboard input for entering text and explicit keyboard contracts while proving touch activation.

## Verification

Run scripts/dev.sh e2e web/e2e/phone-frame.spec.ts --project phone-touch --repeat 1 and targeted phone-touch specs for affected workflows via dev e2e. Use the build-only command if needed for the embedded binary. Wait per AGENTS.md. Report exact results and limitations. Parent handles plan updates, review and full gates.

## Auto Run Result

Status: built

- Added the avatar palette entry in AccountAppearance.tsx and shortcut dismissal focus restoration in ShortcutList.tsx.
- Added touch activation in web/e2e/test.ts and workflow specs and helpers, including new phone-frame, grants, settings and agent-write checks.
- Added PHONE-PARITY.md and linked the ongoing requirement from README, DESIGN, EXPERIENCE and ARCHITECTURE-SPINE.
- Review: none, no lenses launched. The batch owns review, commits and full gates.
- Verification: 9/9 phone-touch checks passed across phone-frame, settings and grants after correcting a backup locator. git diff --check passed. Broader focused run interrupted without confirmed results, pending batch gates.
- Residual risks: physical devices unverified. FR-9 account deactivation remains unshipped per the scope of BEN-32 and FEN-33. Keyboard contracts may need an attached keyboard. The parent has the remaining drawer helper follow-up.
