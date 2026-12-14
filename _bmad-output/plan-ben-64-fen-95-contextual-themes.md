---
title: BEN-64 and FEN-95 contextual themes
type: feature
ticket: ''
created: '2026-12-14'
status: in-progress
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
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem** Administrators need an inherited theme that follows users as they navigate.
**Approach** Resolve one validated theme through existing settings and apply the selected appearance with DESIGN tokens.

## Boundaries & Constraints

**Always** Follow FR-72 and FR-73 and AD-6. Use only bundled fonts and authorized same-origin images. The main session owns persistence, authorization, reference checks and signed-in instance theme reads.
**Never** Change access rules, migrations, branding (BEN-65, FEN-96), editor (FEN-97), or personal preferences (BEN-66, FEN-98, FEN-99).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|---|
| FR-72 | Override | Admin sets a theme at each scope | HTTP and MCP show nearest source | Parent lock refuses child writes |
| FR-72 | Clear | Remove local setting | Return inherited theme, or built-ins at instance | Existing permission checks apply |
| FR-73 | Invalid theme | Protected color, URL or unknown token | No write | Validation refusal |
| FR-73 | Navigation | Switch scope or appearance | Apply only current variant | Use built-ins on failure |

</intent-contract>

## Code Map

- internal/settings/cascade.go handles Register, Normalize, Resolve and generic commands. Existing MCP settings tools use that registry. Main session hooks settings.ThemeImages(value json.RawMessage) []string after normalization. Export KeyTheme. Keep other changes intact, do not commit, stage or ship. Run only tests near these changes.
- web/src/features/kb/KbLayout.tsx knows openedProject, page and route workspace. LevelSettingsScreen knows chosen scope. Shell covers standalone signed-in pages. web/src/data/settings.ts supplies useLevelSettings and invalidates settings queries.
- web/src/ui/theme.ts updates html data-theme. tokens.css defines token names, typography, spacing and radii. Cover surfaces are .ws-card and .project-head.

## Tasks & Acceptance

**Execution**
- [ ] internal/settings/theme.go and theme_test.go register theme on all Levels and test variants, validation and inheritance. Update internal/adapter/mcp/settings.go help and targeted HTTP/MCP cascade tests.
- [ ] web/src/ui/contextTheme.ts and contextTheme.test.ts define tokens and test variants, image paths, contrast, resets and presets. Bundle font assets with licenses in web via pinned Fontsource packages or vendored files.
- [ ] web/src/ui/ContextTheme.tsx, web/src/data/settings.ts, web/src/features/kb/KbLayout.tsx, web/src/features/settings/LevelSettingsScreen.tsx and shell routes apply the resolved theme, excluding it from template rows. Cover signed-in standalone contexts using GET /api/v1/theme (EffectiveSetting). Update CSS for compact desktop and image placement.
- [ ] README.md and the architecture spine document settings format and rendering.

**Acceptance Criteria**
- FR-72 When a setting changes through either adapter, subsequent reads shall show its source and lock.
- FR-73 When the variant or scope changes, the UI shall remove stale overrides and apply the new tokens without animation.
- FR-73 When rendering images, the UI shall request only /api/v1/theme-assets/{id} with a canonical UUIDv7.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

One theme is a whole override. Optional preset is nucleus, deeper, graphite, ink, obsidian, slate or warm-charcoal, each paired with Nucleus Light. Optional light and dark objects allow only accent (#RRGGBB), font (system, inter, source-sans-3, ibm-plex-mono), density (airy, compact), radius (0–32 integer px), cover and background (asset IDs). Derive accent variants with contrast checks, scale smaller corners and preserve touch-min.

## Verification

- go test ./internal/settings/... and targeted adapter tests must pass.
- In web run npm test -- src/ui/contextTheme.test.ts and verify safe token derivation.
