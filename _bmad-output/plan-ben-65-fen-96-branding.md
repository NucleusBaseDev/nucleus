---
title: BEN-65 and FEN-96 organization, workspace and project branding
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
context: [AGENTS.md, web/src/ui/ThemeBinding.tsx, internal/settings/theme_assets.go]
warnings: []
deferred: []
---

<intent-contract>

## Intent

Admins need names and scoped logos. People need an accessible current context in the shared header. Reuse settings, creation invariants and the batch's authorized WebP path.

## Boundaries & Constraints

**Always:** FR-73/74, AD-4/6/20. Preserve all concurrent changes. Existing admin checks and pipeline, settings provenance and locks, local assets, DESIGN tokens, keyboard focus and announced errors. The owner approved the full features and design. Use independent scope logos and a parent project-logo policy, off until allowed.
**Never:** No new schema, external URLs, access model changes, project renames, commits, issue mutations, full gates or deployment. Other builders own theme editing and personal preferences. Do not revert their edits.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|---|
| FR-74 | Rename | Admin changes org or workspace | List and detail reflect trimmed name | Refuse duplicate or empty names |
| FR-74 | Logo | Admin and scoped image | Current setting returns own logo | Refuse wrong scope or non-admin |
| FR-74 | Parent permission | Workspace enables then disables project logos | Accept then suppress project logo | Deny blocked writes |
| FR-73 | Upload | Large raster | Resize proportionally and send WebP | Report decoding or permission failure |

</intent-contract>

## Code Map

- internal/org/commands.go uses maxOrgNameLen, case-fold uniqueness and instance registry. internal/org/reader.go Org currently uses seed file name, Orgs uses registry. Use registry as canonical, retain seed for creation recovery. Workspace changes live in org DB. Check cache consumers.
- internal/settings/cascade.go List, Resolve, At.prepare and internal/store/sqlite/theme_assets.go validateThemeImages cover reads, all command adapters and scope checks. Preserve ancestor permission for themes only. Theme accent is already resolved by ThemeBinding.
- web/src/features/settings/LevelSettingsScreen.tsx has a generic template filter and settings controls. web/src/features/kb/KbLayout.tsx knows openedProject and workspace, ui/AppFrame.tsx handles phone and desktop. web/src/ui/contextTheme.ts applies --theme-cover. DESIGN and EXPERIENCE specify current logo and accent, view-only states and accessible settings.

## Tasks & Acceptance

**Execution:**
- [x] internal/org/commands.go, reader.go and internal/store/sqlite/org.go implement admin rename commands with active scopes and canonical reads.
- [x] internal/settings/cascade.go and internal/store/sqlite/{settings,theme_assets}.go implement own logo setting, parent permission checked in transaction and hidden when denied, validate asset ownership. Update registry counts and MCP documentation where needed.
- [x] web/src/data/themeImages.ts export uploadThemeImage(at: SettingsAt, file: File, kind: 'logo' | 'cover' | 'background'): Promise<string> and themeImageError(error: unknown): string for both builders. Use canvas WebP, max 2 MiB, POST raw with X-CSRF-Token to /api/v1/theme-assets and scope query, response {id}.
- [x] web/src/features/settings/LevelSettingsScreen.tsx add branding, rename, upload, remove and policy with cache invalidation. Preserve concurrent theme rows.
- [x] web/src/features/kb/KbLayout.tsx and web/src/ui/AppFrame.tsx show context logo or accessible fallback with accent. Render covers only on workspace cards (WorkspaceMenu.tsx) and project overview headers (ProjectScreen.tsx), preserving legibility and correct scope.
- [x] internal/adapter/http/branding_test.go and web/src/data/themeImages.test.ts cover matrix. Add focused UI coverage. Update README.md and planning-artifacts architecture, DESIGN and EXPERIENCE under _bmad-output. Append decisions and checks to this plan.

**Acceptance Criteria:**
- FR-74 WHEN an authorized admin opens org or workspace settings, the UI shall offer name and logo editing.
- FR-74 WHEN the parent disallows project logos, the editor shall omit project logo editing.
- FR-74 WHEN context changes, the header shall display that workspace or project logo and accent, with a named fallback for absent or failed images.
- FR-73 WHEN an upload fails, the form shall expose an actionable error.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Verification

- go test ./internal/adapter/http -run Branding
- go test ./internal/settings/...
- cd web && npm test -- src/data/themeImages.test.ts

## Auto Run Result

Status: built

- internal/org and internal/store/sqlite implement canonical registry and workspace renames.
- internal/settings, store and MCP settings implement scoped logos and the cascading parent policy.
- web/src/data/themeImages.ts handles WebP conversion and scoped uploads. Branding, ContextLogo, KbLayout, AppFrame and WorkspaceMenu expose editing, context and scope-specific covers. README, architecture, DESIGN and EXPERIENCE describe these behaviors.
- Review: none, no lenses launched. Main batch owns review and commit.
- Focused org, settings and HTTP Branding tests passed. Five themeImages and ContextLogo tests passed. Targeted Oxlint, Stylelint and git diff --check passed.
- Main session owns extra duplicate and empty name HTTP cases, safe mode integration, browser verification and full gates. Asset lifecycle remains with the shared upload service.
