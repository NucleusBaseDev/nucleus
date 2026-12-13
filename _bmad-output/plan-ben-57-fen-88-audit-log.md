---
title: 'Root audit log'
type: feature
ticket: ''
created: '2026-12-13'
status: built
baseline_revision: 'fa2dd12ba864bc910f163ef201d4ea9bc34c6926'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: ['_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md', '_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md']
warnings: []
deferred: []
---

<intent-contract>

## Intent

Root needs a paginated view of recorded security and administration events. Use the instance audit log with a session-bound HTTP read and a root-only main navigation entry, as the owner chose.

## Boundaries & Constraints

Keep authorization on the server. Expose only safe event context. Keep credential identifiers, password material and raw audit details private.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected output | Error handling |
| --- | --- | --- | --- | --- |
| FR-71 | Root | Current session | Time, actor, event, target and pagination | Empty state when no events exist |
| BEN-57 | Other actor | Missing session or non-root | Refuse access | Session or access message |
| FEN-88 | Network error | Initial or subsequent load fails | Allow retry | Announce error |

</intent-contract>

## Code Map

- `internal/org/reader.go` provides the root-only TrashedOrgs pattern.
- `internal/store/sqlite/org.go` provides OrgStore and AuditHook.
- `internal/adapter/http/api.go` owns session routes and pageParams.
- `web/src/data/client.ts` owns getJSON and session expiry.

## Tasks & Acceptance

- [x] Add the projection to `internal/org/audit.go` and `internal/store/sqlite/audit.go`.
- [x] Serve it in `internal/adapter/http/audit.go` and cover permissions in `internal/adapter/mcp/matrix_test.go`.
- [x] Add `web/src/data/audit.ts` and `web/src/features/audit/AuditScreen.tsx` with accessible loading, error, empty and pagination states.
- [x] Test the route and UI. The integrating session owns the shared navigation, route registration and docs.

When root opens the log, it shall show sign-ins and failures, token events, grants and revocations, root organization access and permanent deletions. When records span pages, advancing shall preserve stable order and omit duplicates. When a user lacks the root role, the application shall hide navigation and refuse the read.

## Implementation Notes

The read uses the same root browser check as instance trash. The SQLite projection selects known context fields, hiding raw details, token identifiers and credential material. Audit navigation and the HTTP route are integrated in the shared batch.

## Plan Change Log

## Review Triage Log

Self-review found two presentation issues. Successful sign-ins now show the identified actor. Token events identify the token by its stored display name and owner. The batch reviewer covers the integrated changes.

## Design Notes

Use the monotonically increasing audit ID for cursor pagination. Resolve actor names through the users table. Project an explicit set of fields from the existing audit details.

## Verification

- `go test ./internal/adapter/http -run Audit`
- `cd web && npm test -- AuditScreen`

## Auto Run Result

Status: built

The root audit read and screen support newer and older pages. The HTTP route test checks the FR-71 event families and covers permanent deletion of both an item and an organization. The route test, permission matrix, three screen tests, focused web lint and TypeScript checks passed. The batch browser suite covers the navigation path in `web/e2e/audit.spec.ts`.
