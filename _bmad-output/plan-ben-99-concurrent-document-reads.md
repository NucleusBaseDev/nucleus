---
title: 'Assess concurrent Markdown read memory'
type: chore
ticket: ''
created: '2026-12-26'
status: built
baseline_revision: 'd39f4ce285343ce060cf1be6c39b2eaf0d4e3dcb'
route: oneshot
route_source: auto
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

Sixteen simultaneous reads of large pages or issues may consume more than half of the server's 600 MiB Go memory limit. Measure peak heap through the MCP server with 2 MiB stored trees of many small nodes. If the peak exceeds 300 MiB, bound concurrent large Markdown conversions with cancellable waiting, let small reads proceed immediately, and repeat the measurement. Include sections and pages read as part of a folder.

</intent-contract>

## Implementation Notes

The oneshot route fits because the read paths can reuse the existing document capacity check. Only a few call sites and focused regression checks are needed.

The SQLite-backed MCP test server handled 16 simultaneous calls to each of `kb_read_page` and `issue_get` in separate groups. Each stored tree contained 2,097,106 bytes of empty paragraphs with distinct block IDs. A one-off Go test overlay sampled `runtime.MemStats.HeapAlloc` every millisecond and at completions after a forced collection, with `GOMEMLIMIT=600MiB`. The Go SDK clients ran in the same process. Across three runs the peaks in MiB were 480.3, 463.3, 483.8 for pages and 477.4, 477.6, 476.2 for issues.

The readers in `internal/kb/reader.go` and `internal/issues/reader.go` share the four validation slots in `internal/doc/validation_slots.go`. Each slot covers parsing through rendering. Each folder page releases its own slot. This bounds conversion and leaves the raw JSON of queued reads resident. The same workload then peaked at 164.9, 158.3, 166.0 MiB for pages and 178.2, 165.3, 162.8 MiB for issues.

The regression in `internal/doc/validation_slots_test.go` saturates the slots, reads a small page and checks cancellation for full pages, folders, issues and both section paths. All five large reads bypassed the limit on the original code. The README and architecture spine document the limit.

## Plan Change Log

## Review Triage Log

## Verification

Run the 16-reader workload through the SQLite-backed MCP test server with a 600 MiB Go memory limit and record peak heap before and after any fix. Run the focused Go tests for affected readers and document capacity.

## Auto Run Result

Status: built

The two readers now share capacity with write validation. The implementation notes list the changed files and measurements. BMAD review was set to none, with no lenses launched. The batch has its own review.

All six workload groups completed on each version. The new regression failed on all five affected paths against the original readers. The updated readers passed `go test ./internal/doc ./internal/kb ./internal/issues -run 'Markdown|Section|FolderPages|AcquireValidation|LargeTree' -count=1`. The measured peaks cover individual page and issue requests. Folder batches can hold several raw documents while waiting.
