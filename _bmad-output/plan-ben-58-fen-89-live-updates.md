---
title: 'Authorized live updates and draft preservation'
type: feature
ticket: ''
created: '2026-12-13'
status: built
baseline_revision: 'fa2dd12ba864bc910f163ef201d4ea9bc34c6926'
route: full
route_source: auto
risk: high
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: ['_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md', '_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md']
warnings: []
deferred: []
---

<intent-contract>

## Intent

BEN-58 and FEN-89 keep organization tabs current while protecting each editor's working tree. Deliver committed invalidations over SSE and use the existing queue and version history to keep conflicting drafts.

## Boundaries & Constraints

Respect AD-15 through AD-17. Reuse the existing session and grant checks. Keep content out of both event streams. Preserve history polling and durable queued work.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected output | Error handling |
| --- | --- | --- | --- | --- |
| FR-66 | External edit | Content revision increases | Announce the change and pause autosave | Retain draft on failed keep, offer Retry |
| NFR-7 | Connected tabs | Committed write | Notify within about two seconds | Resume a retained cursor or resync |
| CAP-23 | Access changes | Revocation | Drop inaccessible events | Close stream on session or org loss |

</intent-contract>

## Code Map

- `internal/pipeline/steps.go` supplies per-item and instance outbox hooks.
- `internal/adapter/http/api.go` supplies browser-session authentication.
- `web/src/data/kb.ts` and `web/src/data/issues.ts` own editor bases and stale writes.
- `web/src/data/history.ts` queues KeepAsVersion.

## Tasks & Acceptance

- [ ] Implement bounded transactional event storage in `internal/store/sqlite/events.go` and the instance and org migrations.
- [ ] Implement filtered stream delivery in `internal/events/visibility.go` and `internal/adapter/http/events.go`.
- [ ] Refresh affected caches in `web/src/data/live.ts`. Preserve the active page or issue description until Reload.
- [ ] Verify grants, replay, delivery, resync, draft preservation, and retry in focused Go and web tests.

When an external change arrives, an open editor shall retain its own tree until the user reloads. When a local version cannot be saved, the editor shall retain the draft and offer Retry. A tab's own writes shall never cause a changed notice.

## Implementation Notes

The parent session wires the shared route, shell, and application composition and handles the independent batch review.

## Plan Change Log

## Review Triage Log

## Design Notes

Each cursor contains independent instance and organization positions. One stream per tab coalesces repeat invalidations. A stale editor uses the existing persistent conflict queue.

## Verification

- `go test ./internal/adapter/http -run LiveEvents`
- `cd web && npm test -- live.test.ts`

## Auto Run Result

Status: built

- Transactional outboxes stream committed invalidations through the browser session. Delivery, replay, revocation, lost-scope resync and shutdown are covered by the HTTP integration test.
- Live reads preserve open drafts and use the existing authenticated queries. A delayed read triggers a follow-up fetch. Retrying a refused draft version keeps the editor open until preservation succeeds.
- The batch passed lint, unit, build and browser gates. The targeted HTTP run measured 564 ms from request to delivered event.
