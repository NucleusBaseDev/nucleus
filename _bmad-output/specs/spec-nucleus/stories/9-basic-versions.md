---
title: 'Basic versions'
type: 'feature'
created: '2026-11-27'
status: 'done'
baseline_commit: '4cd477d2f329095f3f83781881078dd6f0aa0daa'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Pages and issue descriptions autosave in place, so there is no way back to an earlier state. When another writer wins a conflict, the user's edits survive only until a reload. v0 needs saved versions, a history to restore from, and agent writes that are always versioned before MCP lands (CAP-17).

**Approach:** A `history` module creates versions only by declared policy (AD-11):
- `⌘S`
- every write by an agent actor
- restores
- a `pre_write` version before an agent write or a restore when the current state has none
- `KeepAsVersion` when a write is rejected as stale

Pages and issues get a History panel to preview and restore versions. Versions older than retention are pruned by the one background scheduler (AD-25).

## Boundaries & Constraints

**Always:**
- **Storage (org file):** `version(id, org_id, item_kind ('page'|'issue'), item_id, number, kind ('save'|'agent'|'pre_write'|'kept_unsaved'|'restore'), author_id, author_label, client, revision, content_revision, snapshot (compressed JSON: tree + attributes), created_at)`.
  - Numbers are per item, increasing and never reused.
  - Page attributes are `name` and `folderId`; issue attributes are `title` and `statusId`.
- **Policy** (one `History()` per command, applied by the pipeline's versions hook, never by handlers):
  - `history.SaveVersion{itemKind, itemId}` (⌘S) snapshots the current state. If the state is unchanged since the last version (same `revision`), it returns the existing version with `details.unchanged`.
  - Any write by an `agent` actor that changes an item records an `agent` version after the write, labelled `User (Client)`. No agent adapter exists yet (MCP is story 10); this is proven with an agent-kind actor in Go tests.
  - Before an agent write or a restore, if the item's current state has no version, a `pre_write` version is recorded, attributed to the item's last writer.
  - Autosaves (`kb.UpdatePageContent`, `issues.UpdateDescription` by users) and field commands are never versioned.
- **KeepAsVersion:** `history.KeepAsVersion{itemKind, itemId, baseContentRevision, content}` inserts a `kept_unsaved` version holding the tab's tree, at that base. It never changes the item, bumps no counter, and skips the stale check (AD-11).
- **Restore:** `history.RestoreVersion{itemKind, itemId, versionId}` is decomposed per AD-11:
  - one strict content write (against the current `content_revision`), plus one field command per differing attribute;
  - each runs through its own handler and constraints;
  - fields that fail (a name now taken, a status deleted) are skipped and listed in the result's `skipped`;
  - a page restore never moves the page.

  It records a `restore` version (and a `pre_write` version if needed). Restore is undoable by restoring the previous version.
- **Retention and pruning:**
  - `version_retention` defaults to 3 days. In v0 it is an instance constant read from config, with no settings UI.
  - `internal/jobs` is the single scheduler (AD-25): one job at a time, idempotent jobs. It prunes versions past retention hourly and at startup, and never prunes the current state.
  - The same scheduler also prunes `command_results` older than 7 days (AD-13, deferred from story 1) and expired sessions.
- **Queries:**
  - `GET /api/v1/o/{orgId}/{pages|issues}/{id}/versions` lists `{id, number, kind, authorLabel, createdAt}`, cursor-paginated, newest first.
  - `GET …/versions/{versionId}` returns the snapshot for preview.
  - Both are authorized through `access`.
- **Client:**
  - `⌘S` (and the "⌘S Save version" text in the Save status) saves a version. The status briefly reads "Version {n} saved", which is also announced politely. An unchanged state reads "No changes since version {n}".
  - **History panel:** a right-side panel on pages and on the issue view (DESIGN History panel). It lists rows with mono version number, author label and relative time. Selecting a row previews that version read-only in the main column. "Restore" restores it and reports any skipped fields. Empty state: "No saved versions yet. `⌘S` saves one."
  - **Stale path (AD-17):** when a content write comes back `stale_revision`, the client first sends `KeepAsVersion` with the local tree. The notice then reads "This page changed. {Actor label} saved a newer version." with Reload. After Reload it says "Your edits were kept as version {n}." "Copy my text" stays as a secondary action. The persisted conflict store is cleared once the kept version is acknowledged.
  - An outbox entry replayed at startup that is found stale becomes `KeepAsVersion` (AD-16).
- Commands that create versions declare `History()` and an `Inverse()` where AD-34 defines one.

**Never:** No activity feed, revert-from-activity, undo toast, trash, SSE, retention settings UI, or MCP adapter (later stories). No version diff view; preview only.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| ⌘S | edited page, ⌘S | version 1 (`save`); status "Version 1 saved" | N/A |
| ⌘S unchanged | ⌘S again without edits | no new version; "No changes since version 1" | N/A |
| Autosave | typing for minutes | no versions created | N/A |
| Agent write | agent-kind actor updates content of an item with no versions | `pre_write` v1 (last writer) then `agent` v2 labelled `Vipin (Client)` | N/A |
| Stale + keep | tab B saves; tab A autosave rejected | A sends KeepAsVersion → `kept_unsaved` vN; notice; after Reload "Your edits were kept as version N" | KeepAsVersion fails → notice still offers Copy my text |
| Restore page | restore v1 after renaming page | content and name restored; `restore` version recorded; folder unchanged | name now taken → content restored, name listed in `skipped` |
| Restore issue | restore v1 after status change | description, title, status restored | status deleted → skipped |
| Prune | versions older than 3 days | removed at the next job run; newest state never removed | job crash → rerun is safe |
| Cross-org | another org's version id | — | `not_found` |
| Replay | same `commandId` for SaveVersion | same version, no second row | N/A |

</frozen-after-approval>

## Code Map

- `internal/history/` (new) -- version store port, policy hook implementation registered with the pipeline (like revisions/derived registries in `internal/pipeline/`), commands SaveVersion/KeepAsVersion/RestoreVersion, queries; restore dispatches the owning modules' commands through the pipeline (no import of kb/issues internals — use registered command names).
- `internal/pipeline/steps.go` -- versions hook (`PreWrite`, `Record`) exists as a no-op; wire `History()` policies; the actor kind (`user`/`agent`) must be on `access.Actor`.
- `internal/jobs/` (new) -- scheduler with registered idempotent jobs; started from `cmd/nucleus/main.go`; existing session sweep moves here.
- `internal/store/sqlite/migrations/org/0006_versions.sql`, `internal/store/sqlite/history.go`; compression with stdlib `compress/flate` or `gzip`.
- `internal/adapter/http/api.go` -- version routes; `internal/archtest` -- `history`, `jobs` edges per the spine diagram (jobs → pipeline, ports).
- `web/src/data/` -- versions queries, SaveVersion/KeepAsVersion/Restore commands; stale path in `kb.ts`/`issues.ts`; `web/src/features/history/` (new) panel and preview; `PageScreen.tsx`, `IssueScreen.tsx` -- History entry and ⌘S.

## Tasks & Acceptance

**Execution:**
- [x] `internal/history` + migration + routes + pipeline policy wiring.
- [x] `internal/jobs` scheduler + pruning jobs (versions, command_results, sessions).
- [x] Go tests -- every server matrix row, policy per command kind, agent-actor versions, restore decomposition with skipped fields, prune idempotency, cross-org.
- [x] Web -- ⌘S, History panel + preview + restore, KeepAsVersion stale path and startup replay; vitest.
- [x] Playwright (desktop + phone-touch) -- ⌘S and announcement, unchanged ⌘S, history list/preview/restore for a page and an issue, two-tab stale → kept version after reload.

**Acceptance Criteria:**
- Given two tabs editing one page, when the second tab's save is rejected and the user reloads, then their edits exist as a version they can preview and restore.
- Given a page restored to version 1, then a new `restore` version exists and restoring the version before it brings the content back.

## Verification

**Commands:**
- `make lint && make test` -- clean
- `make build && make e2e` -- history specs pass on desktop and phone-touch

## Implementation Notes

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | blind, edge | A rolled-back sub-command still counts as bumped, so later writes skip their revision bump | high | `Call.bumped` not restored on `RollbackToSavepoint` | patch |
| 2 | blind | Restore has no stale guard; an outbox-replayed restore overwrites everything written since | high | `RestoreCommands` uses the revision read at execution | patch: send the previewed `revision`, refuse `stale_revision` |
| 3 | blind, edge | Undo of an agent write or restore fails `not_found` once its target version is pruned | low | FR-68 accepts pruning past retention; failure must be graceful | patch: clear "version expired" message |
| 4 | blind, edge | Pruning keeps only `MAX(number)`, which can be `kept_unsaved`; versions of deleted items kept forever | medium | the newest real state can be pruned | patch: also keep newest non-kept version; prune orphans |
| 5 | blind, edge, vg | One bad org file stops pruning for later orgs and blocks startup | medium | `eachOrgWrite` returns on first error; startup jobs fatal | patch: log and continue; startup pruning non-fatal |
| 6 | blind, edge | Typing during an in-flight restore is silently lost; J/K mid-restore applies it to the next item | medium | editor stays editable; `onRestored` discards pending | patch |
| 7 | blind, edge | Bad cursor returns 404 | low | direct | patch (400) |
| 8 | blind, edge | Expired-version copy hard-codes "3 days" and shows for any error | low | retention configurable | patch |
| 9 | blind, edge | KeepAsVersion accepts a base above current or 0 fallback | low | direct | patch; volume cap rejected (editors only, retention-bound) |
| 10 | blind | Agent path unreachable in production | false | MCP is story 10; spec states it is proven in Go tests | reject |
| 11 | blind | Kept-version notice lost on a browser reload before Reload | medium | in-memory only | patch: persist until dismissed |
| 12 | blind | History list doesn't refresh on others' changes | low | needs live updates (SSE), not in v0 | defer |
| 13 | blind, edge | A restore that changes nothing still bumps and records | low | direct no-op result | patch |
| 14 | blind, vg | Untested: retention parsing, job wiring, panicking job, agent label serialization, agent issue writes, pre_write author with another user, trashed-item versions, instance-file command-result prune | medium | listed paths unverified | patch (trashed-item test needs a direct trash fixture) |
| 15 | edge | Agent writes affecting several items or trashing get incomplete versions | medium (unverified) | no agent adapter, move/trash tools arrive with MCP | defer |
| 16 | edge | `RowsAffected` error ignored on instance prune | low | direct | patch |
| 17 | edge | Invalid env retention blocks a valid flag | low | direct | patch |
| 18 | edge | Save/Restore waiter never settles after repeated 5xx | medium | queue marks failed without `rejected` | patch |
| 19 | edge | History and ⌘S available for an unsaved issue | low | direct | patch |
| 20 | edge | `reloadFromServer` uses an uncached key after restore | low | direct | patch |
| 21 | edge | `relativeTime` NaN and unknown kind labels | low | direct | patch |
