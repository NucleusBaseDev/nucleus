---
title: 'BEN-110: old and new values in activity'
type: feature
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '7fd09999379ecdd109a3f97011e1010448c9a4b1'
route: oneshot
route_source: pinned
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** Activity stores only the names of changed fields, so history can say "changed the status" but not from what to what.

**Approach:** Handlers record each field's old and new value as text beside `changedFields`, in the write's transaction. A new nullable column keeps them; older rows have none. A value that names an item with its own permissions keeps the item's id, and each reader withholds it when the viewer can't open that item now.

</intent-contract>

## Implementation Notes

- The baseline tree holds the uncommitted work of BEN-108 and BEN-109, as the owner's session expects. Nothing is committed here.
- Built in the session itself (oneshot): the harness allows a subagent only when the user asks for one, and the investigation was already done here.
- `pipeline.FieldChanges` is embedded by the kb and issues commands, like `ContentWrites`: neither module may import history.
- Labels store what was added and removed, not both whole lists.
- An issue can't move between projects today, so no command writes `project`; the readers already check such a value.

## Plan Change Log

## Review Triage Log

## Verification

**Commands:**
- `go test ./internal/pipeline/... ./internal/history/... ./internal/issues/... ./internal/kb/... ./internal/store/... ./internal/adapter/... ./internal/archtest/... ./tools/apitypes/...` -- expected: pass
- `scripts/dev.sh go-lint` -- expected: no findings

## Auto Run Result

Status: built

- Summary: activity rows keep the old and new value of each changed field (`changes`), returned by the web API, `issue_timeline` and `activity_list`, and withheld per reader.
- Files: `internal/pipeline/changes.go` (types and recorder), `internal/history/withhold.go` (read check), `internal/history/activity.go` (storing), migration `0025_activity_changes.sql`, the kb and issues commands, both adapters, the generated web types, README, architecture and PRD.
- Review: none, no lenses launched.
- Verification: the Go packages above, the Go lint, the web type check and two web test files pass.
- Not committed: the owner's session ships the batch.
- Residual risks: a permanent delete leaves an item's name in the stored values of other items' rows; no reader returns it.
