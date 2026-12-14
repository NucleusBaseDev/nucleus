---
title: FEN-92 Phone navigation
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
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem** — Phone users must open navigation to reach top-level destinations. The avatar currently offers only appearance and safe mode.

**Approach** — Complete the phone frame below 600px with four bottom links and a floating New issue action, expand the header avatar sheet and keep the workspace drawer.

## Boundaries & Constraints

**Always** — Reuse existing permissions, routes, accessible Radix dialogs and design tokens. Preserve desktop behavior and existing account controls.

**Never** — Change backend, security, schema, or issue records.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-80 | New issue | Current project editable | Open quick add | Hide for lack of permission |
| FR-81 | Drawer or account sheet | Escape | Return focus to opener | Navigation hands focus to destination |

</intent-contract>

## Code Map

- web/src/ui/AppFrame.tsx owns phone header and drawer. web/src/ui/frame.css styles phone and desktop.
- web/src/features/kb/KbLayout.tsx owns organization context. web/src/features/kb/KbRail.tsx has OrgPill, WorkspaceMenu and RailFooter permission gates and links.
- web/src/ui/AccountAppearance.tsx has AccountSheet with Radix Dialog. Shell also uses this outside an organization.
- web/src/features/palette/AppCommands.tsx and web/src/features/issues/route.ts handle quick add and remembered projects.

## Tasks & Acceptance

**Execution**
- [x] web/src/ui/AppFrame.tsx and frame.css plus web/src/features/kb/KbLayout.tsx — integrate phone-only navigation with active links, FAB and focus management.
- [x] web/src/ui/AccountAppearance.tsx and web/src/features/kb/KbRail.tsx — reuse switchers, destination permissions and personal links in the avatar sheet.
- [x] web/e2e/phone-frame.spec.ts — test phone routes, dialogs, creation and desktop boundary.
- [x] README.md, DESIGN.md, EXPERIENCE.md and ARCHITECTURE-SPINE.md — document behavior and shared routing.

**Acceptance Criteria**
- FR-80 When below 600px the workspace shall fill the width with header avatar and Today, Projects, Knowledge and Search bottom links.
- FR-81 When viewing an issue or page the corresponding link shall be current.
- FR-81 When opening the avatar the user shall have organization and workspace switchers, Activity, permitted Trash and Settings and personal actions.
- FR-81 When opening the drawer on any workspace screen users shall retain access to the project picker and permitted knowledge tree.
- FR-80 When at least 600px wide users shall retain desktop navigation.

## Implementation Notes

The Projects tab returns to the current, remembered or first visible project. Without a project it opens the drawer. Knowledge uses WorkspaceHome. The workspace account passes the history entry into AccountSheet so standalone usage remains router-independent.

## Plan Change Log

## Review Triage Log

## Design Notes

Others share this checkout. Preserve their edits. Run focused tests only. Do not commit, ship or deploy.

Maintain a single source for permissions. Keep the workspace drawer for the project picker and KB tree. Use 44px minimum targets and reserve space for the tab bar.

## Verification

- `scripts/dev.sh e2e web/e2e/phone-frame.spec.ts --project phone-touch --repeat 1` and the same command with desktop should pass.

## Auto Run Result

Status: built

The phone workspace now has a bottom bar, project quick add and account destinations alongside the existing drawer.

- AppFrame.tsx and frame.css position the header, content, actions and dialogs.
- PhoneNavigation.tsx provides route links and project quick add.
- KbLayout.tsx mounts the phone controls and handles Knowledge access for the empty state.
- AccountAppearance.tsx, KbRail.tsx and WorkspaceMenu.tsx share switchers, settings and account actions.
- phone-frame.spec.ts covers responsive navigation, permissions, creation and focus.
- README.md, ARCHITECTURE-SPINE.md, DESIGN.md and EXPERIENCE.md describe the frame.

Review: none, no lenses launched.

Verification passed on the build-only gate, both browser commands above (four tests each), AccountAppearance.test.tsx (six tests) and git diff --check. The batch owner handles wider regression checks and the commit.
