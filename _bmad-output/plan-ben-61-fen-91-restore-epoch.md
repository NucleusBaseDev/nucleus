---
title: 'BEN-61 and FEN-91 restore integrity and client invalidation'
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: 'dc636fb4f47ef33ae1f1a7473ed6dca955589964'
route: full
route_source: auto
risk: high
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

BEN-61 and FEN-91 implement AD-21 for FR-83 and FR-84. A partial restore must remain offline. A successful restore creates a durable boundary that prevents clients from replaying changes into earlier data.

## Boundaries & Constraints

**Always** preserve the exclusive serve and restore lock, online read-only backup, existing session and token data, legacy unversioned sets after validation, per-file checks and manifest layout.
**Never** implement later Markdown export or BEN-62 pruning here. Avoid unrelated changes and commits.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected | Failure |
|---|---|---|---|---|
| BEN-61 | Snapshot | active and trashed registry | FULL snapshots and checked blobs | reject missing files |
| BEN-61 | Restore | legacy or v1 set | fresh epoch and timestamp | reject invalid or future schema |
| BEN-61 | Interrupt | partial copy | durable marker | refuse serve and backup |
| FEN-91 | Reconnect | queued edits from earlier epoch | invalidate and reload | reject stale writes before dispatch |

</intent-contract>

## Code Map

- internal/store/sqlite/backup.go validates hashes and schemas, VACUUMs and copies the set. manager.go opens databases and migrations/instance currently ends at 0011. Registry currently permits active and trashed only.
- cmd/nucleus/main.go holds .lock and builds httpadapter.Config. internal/adapter/http/server.go wraps routes and events.go owns the two-number cursor.
- web/src/data/client.ts owns fetch and live.ts owns EventSource. kb.ts constructs the durable queue. outbox.ts combines IndexedDB and localStorage.

## Tasks & Acceptance

- [x] internal/store/sqlite/backup.go and manager.go plus migrations/instance implement manifest version, validation, marker ordering, directory durability and epoch metadata. Test interrupted restore and set validation in backup_test.go.
- [x] cmd/nucleus/main.go and internal/adapter/http/{server,events}.go enforce epochs. Test headers, stale writes and reconnect in HTTP and CLI tests.
- [x] web/src/data/{client,live,outbox,queue}.ts and app startup fence stale tabs, discard cache and durable commands and reload. Test queued edits in Vitest.
- [x] README.md and planning documents record recovery, protocol and browser behavior.

When restore finishes, the next serve shall expose the new UUIDv7 on every API response including errors.
When a cursor belongs to another epoch, events shall return resync.
When any tab observes changed data via API or SSE, it shall drop prior durable edits across tabs before replay and reload with a fresh cache.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

Use Manager.DataEpoch(ctx) (string, time.Time, error) with zero restored time before restore. Use X-Nucleus-Data-Epoch and epoch.instance.org SSE IDs. Keep the original epoch of a stale tab until reload. Guard against late writes to durable storage.

## Verification

Run focused go test ./internal/store/sqlite ./internal/adapter/http ./cmd/nucleus and focused Vitest tests for the epoch guard. Expect all checks to pass.

## Auto Run Result

Status: built

- SQLite backup, manager, migrations and backup tests implement durable marker ordering, registry and blob validation, versioned and legacy sets, and epoch rotation.
- Command startup and HTTP server and events handlers expose the epoch and refuse stale requests. CLI and events tests verify refusals and resync.
- Web client, epoch, outbox, queue, KB, live updates, app entry and save-on-leave hook discard stale drafts and reload. Epoch tests exercise reconnect and multiple tabs.
- README, architecture and UX documents describe recovery and client behavior.
- Review: none, no lenses launched. Batch review remains with the parent session.
- Passed go test ./internal/store/sqlite ./internal/adapter/http ./cmd/nucleus and all six tests in web/src/data/epoch.test.ts. git diff --check passed.
- Untagged legacy edits are adopted only before the first restore. If storage cannot be read, records may remain on disk until accessible. Epoch filtering protects against replay.

### Batch review follow-up

Backup now observes the instance file before the restore marker to close the empty-directory race. API requests capture shared state before sending. Cleanup targets the outgoing epoch and legacy entries so late responses and successive restores preserve newer drafts. The focused SQLite backup and restore checks, eight epoch tests and changed-file Oxlint passed.
