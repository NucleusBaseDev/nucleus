---
title: 'FEN-135 Instance backup tab'
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: 'dc636fb4f47ef33ae1f1a7473ed6dca955589964'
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

Root needs a way to request a local or S3-compatible backup and check its progress, even before creating an organization. Add a Backup tab to the existing Instance settings.

## Boundaries & Constraints

Use the existing request helpers and settings visual tokens. Keep unsaved credentials solely in the form, out of the query cache and outbox. Server implementation and docs belong to the main session.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error handling |
|---|---|---|---|---|
| FR-83 | First visit | No S3 config | Local selected, S3 disabled | Offer retry if load fails |
| FR-83 | Save S3 | Labelled HTTPS endpoint, region, bucket, optional prefix and password inputs | Show saved state, clear secrets, allow S3 selection | Require a pair or both blank to retain existing pair |
| FR-83 | Start backup | Local or configured S3 | Show pending and poll while running, including when returning | Show failure and allow retry |

</intent-contract>

## Code Map

- web/src/data/client.ts has getJSON and postRaw. Reuse the latter's request path with a method option and JSON body, preserving prepareWrite and checkEpoch.
- web/src/features/settings/LevelSettingsScreen.tsx limits the instance choice to root. Use the existing Radix Tabs and mount the panel on selection.
- web/src/features/auth/NoOrg.tsx offers Manage users. Add Instance settings for root beside it.
- web/src/features/settings/PasswordScreen.test.tsx demonstrates App with mock fetch.

## Tasks & Acceptance

- [x] web/src/data/client.ts — implement direct GET /api/backup, PUT /api/backup/s3 and POST /api/backup/runs. All return {s3?: {endpoint, region, bucket, prefix?, hasCredentials}, run?: {destination:'local'|'s3', status:'running'|'completed'|'failed', setName?:string, error?:string}}. PUT includes endpoint, region, bucket, optional prefix, and accessKey and secretKey when supplied. POST includes destination.
- [x] web/src/features/settings/Backup.tsx, LevelSettingsScreen.tsx and web/src/features/auth/NoOrg.tsx — implement the matrix with inline status and retry, including the completed set name. Use existing styles or scoped additions in settings.css.
- [x] web/src/features/settings/Backup.test.tsx — exercise the workflow with mocked fetch including visibility, credentials retention, completion and retry.

When root has no organization, the app shall offer Instance settings. When a non-root opens settings, the app shall hide Backup. When a backup runs, the app shall disable Start backup.

## Implementation Notes

The panel reads status on mount and polls at one-second intervals during a run. It resets the destination to Local on acceptance and disables edits while running. The screenshot harness gained a backup target for visual checks.

## Plan Change Log

## Review Triage Log

## Verification

Run cd web && npm test -- src/features/settings/Backup.test.tsx and check all tests pass.

## Auto Run Result

Status: built

Root can request and follow a local or S3 backup from Instance settings.

- web/src/data/client.ts extends raw writes for JSON and exports backup requests.
- web/src/features/auth/NoOrg.tsx links root to settings before setup.
- web/src/features/settings/LevelSettingsScreen.tsx mounts the Backup tab.
- web/src/features/settings/Backup.tsx and settings.css implement the workflow.
- web/src/features/settings/Backup.test.tsx covers visibility, request payloads, retries and polling.
- tools/dev/subcmds.go and tools/dev/shots/shots.spec.ts register a backup screenshot.

Review: none, no lenses launched.

All three focused Vitest tests passed. Scoped Oxlint, Stylelint and git diff --check passed. Live server integration and screenshot capture remain with the main session.
