---
title: 'BEN-7: prepare bounded bulk Markdown outside the writer'
type: 'refactor'
created: '2026-12-03'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: 'a1c184ad6934bc98f14b50e0aa81636a7e93ab05'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Bulk issue creation still performs its main Markdown parsing inside the organization write transaction, which can delay unrelated writes.

**Approach:** Prepare main Markdown parses outside that writer for batches whose aggregate Markdown source is at most 8 MiB; larger internal requests continue through the existing path and retain their current acceptance behavior. This is an incremental improvement, not a complete solution to BEN-7.

## Boundaries & Constraints

**Always:** Preserve atomic batch behavior, item order and refusals, replay, access and guards, result/error precedence, warnings, stable IDs, reference visibility and evolving same-batch references. Recheck authorization, guards and replay in the final transaction, and resolve references against its current state. Bound aggregate prepared source and concurrent preparations, including scans performed only for preparation; make slot waiting cancellable and clean up slots/transactions on failure or panic. Do not reject a previously valid batch merely because it exceeds the preparation threshold. Keep the established per-item and aggregate work limits.

**Never:** Claim all Markdown parsing or all bulk inputs have a hard time/heap bound, assume context can cancel active Goldmark parsing, change externally visible results or add a new endpoint. Do not change single-item behavior.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Bulk parse | Authorized batch with Markdown source totaling at most 8 MiB pauses in main parsing | Another same-org write completes; final batch uses prepared parses and commits atomically | Invalid items retain the existing refusal/rollback result |
| Above threshold | Direct internal batch above 8 MiB combined source | Existing transaction path and acceptance/error behavior remain unchanged | No new limit error or partial commit |
| Replay or race | Replay, guard change, or another write commits during preparation | Current access and replay are rechecked; no duplicate or partial writes | Existing authorization and validation behavior applies |
| References | Repeated Markdown or later items refer to an issue created earlier in the batch | Each item resolves references against its current transactional state | Unreadable/unresolved references retain prior behavior |
| Limits and capacity | Invalid Markdown, work limit, full slots, canceled waiter or panic | Prior validation/refusal behavior and work limits remain; bounded preparations release capacity | No leaked permit or transaction |

</frozen-after-approval>

## Code Map

- `internal/pipeline/{command,dispatch,versions}.go`: single-item preparation probes through the real handler then rolls back before parsing; bulk uses `pipeline.Sub` with a shared transaction and re-decoded child commands. The probe sentinel must propagate without becoming an item refusal.
- `internal/issues/{bulk,prepare,markdown}.go`: bulk validates aggregate work, iterates in order, and resolves later references to earlier items. A cheap aggregate-byte admission check must not scan/parse unbounded inputs before acquiring capacity.
- `internal/doc/{prepare,markdown_in,replace}.go`: existing two-slot, request-scoped prepared AST cache; conversion retains reference resolution under the final transaction. Reuse duplicate source safely without caching reference results.
- `internal/doc/preparation_real_command_test.go`, `internal/issues/bulk_test.go`, `internal/pipeline/preparation_rollback_test.go`: existing contention, replay, guard, failure, batch and cleanup tests.

## Tasks & Acceptance

- [x] Implement bounded bulk preparation and final transactional checks for eligible requests, with transparent legacy-path fallback over 8 MiB and no added concurrency-unbounded preparation scans.
- [x] Preserve conversion results, evolving references for duplicate or distinct Markdown, bulk refusals, order and atomic rollback, replay and permissions. Preserve existing single-item behavior.
- [x] Add deterministic real-batch tests for each matrix row, including same-org writer progress, one parse per unique source, repeated input whose reference becomes resolvable during the batch, stale guard/replay races, invalid and oversized/fallback behavior, capacity cancellation and cleanup.
- [x] Record the remaining bulk-above-threshold, toggle, validation and other conversion limitations; leave BEN-7 open.

## Implementation Notes

`CreateIssues` inspects at most 100 source lengths and opts into preparation only when Markdown totals at most 8 MiB. Eligible batches use the existing rollback-only transaction probe, then acquire the shared preparation permit; distinct inputs are parsed once and cached by exact source for the final transaction. The final per-item conversion resolves references against the transaction's evolving state. Larger batches keep the existing transaction path and acceptance behavior. The preparation helper also enforces the source budget after acquiring capacity; no unbounded input-content scan was added before capacity.

The full Go suite, affected-package race tests, lint and build passed. Tests exercise real same-organization contention, duplicate and distinct sources with references becoming resolvable during the batch, guard/replay races, invalid and aggregate-work refusal, exact byte admission, above-threshold legacy behavior, cancellation and panic cleanup. After the full suite, the duplicate-source test was strengthened to include two distinct Markdown inputs and passed separately under the race detector.

Batches above 8 MiB, toggle-summary parsing, validation reparses and other conversion work can still hold the writer. Goldmark parsing is not cancellable once active, and the source budget and concurrency cap do not impose a strict AST-heap or wall-time limit. BEN-7 remains open.

Review follow-up added real-batch tests for ordered refusal details, a child guard change, panic cleanup after earlier probe writes, and retaining a permit until the final transaction finishes. Those tests passed under the race detector; the subsequent combined `make test lint build` passed, including all Go tests and 327 frontend tests.

## Spec Change Log

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: batch prepares Markdown from items later refused before conversion | low: an invalid batch can do extra work, but preparation is limited by two slots and 8 MiB and an authorized caller can submit equivalent valid work; filtering dynamic validation without changing batch semantics would add complexity. | reject |
| Blind: direct helper over-limit waits for capacity before falling back | low: the actual bulk command checks its input lengths before invoking the helper; the hypothetical direct helper call is not an externally exposed command. | reject |
| Blind: refusal test does not assert all ordered item details | medium: preserving per-item codes, IDs and details is a user-visible bulk contract; the existing test checks only the top-level reason. | patch |
| Blind: child guard or readability change during preparation untested | medium: child authorization and reference visibility are separately checked within the final transaction; a targeted race demonstrates they use current state. | patch |
| Blind: parser panic is only tested directly, not after earlier batch-item probe work | medium: a real batch with an earlier item tests that the probe leaves no partial write and frees the writer after a panic. | patch |
| Blind: exact 8 MiB tested only by admission helper | low: admission boundary is tested directly and real below/above-threshold command paths are tested; a full 8 MiB integration test adds cost without a distinct expected behavior. | reject |
| Verification: capacity retention through the final transaction untested | medium: a premature release would allow prepared batches to accumulate while waiting for the writer despite existing slot-wait tests. | patch |

## Verification

- Full `go test ./...`, affected-package race tests, and appropriate lint/build checks pass.
