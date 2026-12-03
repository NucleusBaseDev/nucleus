---
title: 'BEN-7: prepare stored document validation outside the writer'
type: 'refactor'
created: '2026-12-03'
status: 'done'
route: 'dispatch'
review_loop_iteration: 1
baseline_commit: '7325fba0b5aed3660130eb35ba23e9e40c7cf98a'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Single Markdown updates still parse and canonicalize the existing document while holding the organization writer, potentially delaying other writes.

**Approach:** Prepare bounded old-document validation outside the writer for single page and issue Markdown updates, then recheck current transactional state before reuse. This is incremental; JSON writes, stale-result rendering, other validation/conversion and bulk fallback remain, so BEN-7 stays open.

## Boundaries & Constraints

**Always:** Preserve authorization, visibility, replay, guard and revision checks, malformed-stored-data and input error precedence, canonical content, warnings, references and block IDs. Bound the number and size of stored snapshots retained while waiting or preparing, acquire capacity before retaining a copy, and use the existing fallback for oversized legacy/corrupt rows without a new rejection. Re-read current old bytes in the final transaction and reuse prepared data only on exact byte equality; a stale or changed document must never use another snapshot. Keep bulk and JSON write behavior unchanged. Clean up transactions, snapshots and permits on cancellation, errors and panic.

**Never:** Hold a writer or read transaction during prepared old-tree canonicalization; oversized legacy rows may use the existing transaction path. Do not expose a new network API, cache resolved references, mutate stored input, change results or claim a hard CPU/heap/time bound or completion of BEN-7. Goldmark is not cancellable once started.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Slow old tree | Single page or issue Markdown update pauses during old-tree canonicalization | Another same-org write completes; original later rechecks current state | No partial write |
| Concurrent change | Old bytes or revision change between capture and final write | Preserve replay, authorization and stale behavior; never reuse a different snapshot | Roll back on refusal |
| Invalid and legacy | Malformed old tree, invalid new Markdown, earlier guard errors, or legacy oversized stored bytes | Preserve existing result and error order; oversized row follows previous path | No new size rejection |
| Capacity | Slots full, cancellation or panic during snapshot/parse | Bounded retained snapshots; released permits and transactions | Waiter can cancel; no leak |
| Content | Old tree has IDs, references, toggles, warnings and mark variations | Same canonical result and stable IDs as previous conversion | Inaccessible references stay inaccessible |

</frozen-after-approval>

## Code Map

- `internal/pipeline/{dispatch,command}.go`: existing rollback-only first probe, bounded Markdown preparation, fresh final transaction, re-decode and rollback error/panic handling. Avoid holding transactions through canonicalization or retaining unbounded copies before capacity.
- `internal/doc/tree.go`: `ParseJSON` decodes, structurally validates and then canonicalizes with Goldmark; `validator.blocks` can mutate its scratch tree. Structural errors precede canonicalization; split carefully without reusing scratch state as canonical data.
- `internal/kb/markdown.go`, `internal/issues/markdown.go`: old JSON is parsed before the current preparation seam; only single Markdown updates are in scope. Existing revision checks and result ordering live in the pipeline and handlers.
- Existing prepared-conversion and real SQLite tests in `internal/doc/preparation_real_command_test.go`, `internal/doc/prepare*_test.go`, `internal/pipeline/preparation_rollback_test.go` and KB/issues packages cover replay, stale/guard races and parity.

## Tasks & Acceptance

- [x] Preserve early old-tree structural validation/error precedence while moving expensive canonicalization out of the writer. Capture old bytes only after a bounded permit; fall back without a new rejection or redundant second structural probe for oversized legacy rows.
- [x] Reuse request-local prepared old trees only after exact final stored-byte comparison and all current authorization/replay/guard/revision checks. Check cancellation immediately before non-cancellable old parsing. Handle changed snapshots, transaction failures and panics without leaks or stale content.
- [x] Add deterministic real page/issue tests proving both writer progress and actual old-tree reuse, plus stale/replay/guard races including replay found in the second probe, exact-byte mismatch, malformed-old versus invalid-new precedence, oversized fallback, dispatch-level cancellation/permit cleanup, and noncanonical old-tree/ID/inaccessible-reference/dropped-attachment-warning parity.
- [x] Record remaining in-writer parsing and non-cancellable parser limitations; leave BEN-7 in progress.

## Implementation Notes

Single Markdown update probes run JSON decoding and structural validation at the existing error point without canonicalization. After the first probe rolls back, the dispatcher acquires the shared preparation permit and reruns a short probe to capture at most 2 MiB of old bytes; it rolls back before canonicalizing the captured tree and preparing the new Markdown. The final transaction rechecks replay, access, guards and revision and reuses the request-local tree only if the current stored bytes match exactly. Larger legacy rows are not copied for preparation and retain the old final-transaction parsing path. Both probes re-decode commands and propagate rollback failures; permits are released on errors and panic.

Real SQLite tests cover page and issue writer progress during paused old canonicalization, stale revisions, exact-byte mismatch without a revision bump, malformed-old precedence under full capacity, oversized legacy fallback, guard changes, concurrent replay, panic, cancellation and rollback failure. Unit tests cover structural-error parity and prepared/legacy canonical output, IDs and warnings. `go test -race ./internal/doc ./internal/kb ./internal/issues ./internal/pipeline -count=1` and `make test lint build` passed, including all Go and 327 frontend tests. JSON structural validation, stale-result rendering, JSON writes, bulk and oversized-old fallback still perform work in a transaction. Goldmark is non-cancellable once active and no hard time or heap bound is claimed; BEN-7 remains open.

Iteration 1 detects oversized old content in the first probe without retaining it and bypasses the redundant snapshot probe. It checks cancellation before old-tree parsing. Focused tests now observe real page/issue cache reuse, second-probe replay, dispatcher permit cleanup, malformed-old precedence with oversized new Markdown, and noncanonical old-tree plus unresolved-reference/attachment-warning parity. The full `make test lint build` and affected-package race suite passed after these changes.

Final review follow-up keeps the original dispatcher context when preparation fails, avoiding a cancellation panic. New real tests cover cancellation during incoming parsing, actual malformed-old log causes, snapshot growth and corruption races, a second-probe Begin failure, and bounded permit cleanup. Focused race tests and the subsequent combined `make test lint build` passed, including all Go and 327 frontend tests. The cross-organization structural-validation and real revocable-grant checks remain recorded in `deferred-work.md`.

Iteration 1: the initial probe records only whether stored bytes exceed the snapshot limit, without retaining them. Oversized records use ordinary Markdown preparation directly and skip the redundant second structural probe; eligible records acquire capacity before the second probe copies the old bytes. Cancellation is checked immediately before old parsing. Real page/issue tests observe that matching old JSON is parsed exactly once, and cover cancellation and replay found in the second probe, permit release, noncanonical old-tree/reference/warning parity, and malformed-old precedence even for oversized new Markdown. A synthetic dispatcher test verifies the oversized path begins only its first and final transactions. The complete `make test lint build` and `go test -race ./internal/doc ./internal/kb ./internal/issues ./internal/pipeline -count=1` passed, including 327 frontend tests. The first structural validation across separate organization writers is not covered by the preparation semaphore; this pre-existing work remains a limitation requiring separate assessment.

## Spec Change Log

- Review iteration 1: avoid the redundant second old-tree structural probe when the first probe determines the stored row exceeds the snapshot limit; check cancellation immediately before old-tree parsing and strengthen actual reuse, second-probe replay, dispatch cancellation and noncanonical/reference/warning parity coverage. On this Mac, a 2,200,144-byte HTML-block JSON fixture took 8.63 ms / 21.2 MB for the prior two parses versus 11.02 ms / 31.8 MB for two structure checks plus a parse, over three iterations; ordinary text fixtures improved but are not a universal bound. KEEP first-probe error ordering, bounded snapshots and concurrency, final byte comparison/authorization/replay/revision, legacy acceptance, snapshot cleanup and existing tests. Reviewed snapshot: `/private/tmp/nucleus-ben7-oldtree-review-6rrwz9z5.diff`.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: canceled context can enter non-cancellable old parse | medium: cancellation after snapshot rollback but before ParseJSON still spends work and holds a permit. | bad_spec |
| Blind: second structural probe can increase legacy fallback work | medium: a valid 2.2 MB HTML-block fixture measured two old parses at 8.63 ms versus two structural checks plus one parse at 11.02 ms. | bad_spec |
| Blind: structural scratch validation is not gated across organizations | maybe-false (medium if harmful): first-pass structural work predates this change as part of ParseJSON; a separate concurrency benchmark and supported multi-org threat model would settle whether additional gating is needed. | defer |
| Blind: parity fixture is already canonical | medium: it does not test the new split on valid noncanonical old JSON. | bad_spec |
| Blind: inaccessible references and dropped-attachment warnings untested | medium: preserving their behavior is part of the conversion contract. | bad_spec |
| Blind: malformed-old test checks only broad unavailable code | medium: a separate storage error could satisfy the test; strengthen the causal assertion and oversized-new-input precedence. | bad_spec |
| Blind: dispatcher permit release on old-parse cancellation untested | medium: the helper test releases manually and cannot demonstrate dispatcher cleanup. | bad_spec |
| Blind: replay found during second probe untested | medium: the added early return must return the committed result and release the permit. | bad_spec |
| Verification: real page/issue final updates might reparse matching old trees | medium: helper pointer tests do not detect an integration path that bypasses the cache. | bad_spec |
| Blind iteration 2: canceled preparation can replace context with nil and panic | medium: `PrepareWithSnapshot` can return nil on later cancellation, while deferred dispatch logging dereferences the assigned context. | patch |
| Blind iteration 2: repeated structural validation adds work for eligible HTML trees | low: it adds an outside parse and transaction; in a three-iteration 2,000,144-byte HTML fixture, writer-side two parses measured 10.55 ms / 12.43 MB versus two structure checks at 7.12 ms / 12.42 MB. Eliminating the second check needs additional state handling for a workload without demonstrated writer regression. | reject |
| Blind iteration 2: malformed-old test only checks unavailable | medium: an unrelated failure can satisfy the same public code; verify the actual dispatch log cause. | patch |
| Blind iteration 2: real access changes during old preparation untested | maybe-false (medium if incorrect): actual non-root grants do not exist in v0; a real permission-revocation scenario requires that feature. | defer |
| Blind iteration 2: permit-reacquisition test can hang | medium: the test uses contexts without deadlines, hiding a leaked permit behind the overall test timeout. | patch |
| Blind iteration 2: content growing beyond snapshot limit between probes untested | medium: a second-probe size recheck protects the bounded snapshot and needs a controlled race test. | patch |
| Blind iteration 2: second-probe Begin failure permit release untested | medium: capacity is already held when the second transaction begins, so failure cleanup needs explicit coverage. | patch |
| Blind iteration 2: changed malformed stored bytes after capture untested | medium: a changed malformed row must fail rather than use the earlier valid prepared tree. | patch |
| Edge iteration 2: inaccessible-reference parity does not use real revocable grants | maybe-false (medium if incorrect): v0 lacks real non-root grants; settle this after grants exist. | defer |
| Verification iteration 2: oversized content appearing between probes not verified | medium: independently confirms the second-probe size-race gap. | patch |

## Verification

- Full `go test ./...`, affected-package race tests and appropriate lint/build checks pass.
