---
title: 'BEN-7: prepare single-item Markdown outside the writer'
type: 'refactor'
created: '2026-12-03'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '8d9ea585ef92ed160af21229517e3f1772fa5ff1'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Expensive incoming Markdown parsing holds the organization writer and delays unrelated writes. Existing complexity estimates do not prove a time bound for every input.

**Approach:** Move the main incoming Markdown parse for single-page and single-issue writes outside the writer, preserving existing behavior. This is an incremental improvement; bulk writes and other conversion/validation parsing remain unchanged and BEN-7 remains open.

## Boundaries & Constraints

**Always:** Preserve authorization and visibility, replay and existing-item behavior, validation/error order, revision checks, warnings, reference resolution, stable block IDs and existing limits. Resolve references against current transactional data and recheck authorization, replay and revision after preparation. Bound concurrent preparation and its retained memory using the existing single-input size limit; honor cancellation while waiting and release permits on all exits. Preparation errors surface at the original conversion point. Preserve existing bulk behavior and atomicity.

**Never:** Claim a hard CPU or wall-time bound, assume context cancels Goldmark parsing, change the result contract, create a new endpoint, or claim BEN-7 is complete. Do not alter unrelated work.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Slow parse | Authorized single page or issue create/update pauses in its main parse | A competing write to the same organization completes; the original rechecks current state | Failure leaves no partial write |
| Replay or race | Existing command replay, existing item, or competing content change during preparation | Same replay, validation and stale revision behavior as before | No duplicate write or leaked content |
| Invalid and unauthorized | Invalid fields, target, Markdown, or no access | Existing error precedence is preserved; unauthorized calls avoid parsing | No writes and no leaked slots |
| Content | Edited old tree, references, warnings, or toggles | Same canonical output, reference visibility, warnings and stable IDs | Invalid input produces the prior error |
| Capacity | Parsing capacity is full or a request is canceled | Number and retained size of active preparations are bounded; a waiter can cancel | Release permits and preflight transactions even on errors or panics |
| Bulk | Atomic bulk issue create | Continue using its existing behavior and limits without prepared single-item ASTs | Preserve per-item refusals and rollback |

</frozen-after-approval>

## Code Map

- `internal/pipeline/{dispatch,command,versions}.go`: dispatch opens a transaction before replay, access, guards and revisions; subcommands are re-decoded in the parent transaction. Any preflight must close on panic and handle rollback failure.
- `internal/doc/{markdown_in,sections,replace,tree}.go`: normalize and parse the main input AST; conversion resolves references and preserves IDs. Toggle-summary and validation reparsing remain under the writer and out of this increment.
- `internal/kb/{commands,markdown}.go`, `internal/issues/{commands,markdown,bulk}.go`: single create/update paths, validations before conversion, transactional resolver behavior and unchanged bulk semantics. Avoid applying preparation to `pipeline.Sub` in an already-held transaction.
- `internal/doc/*test.go`, `internal/kb/*test.go`, `internal/issues/*test.go`, `internal/pipeline/*test.go`: corpus, real database tests, revision, replay and permission checks. The earlier full-bulk attempt's review is documented in `spec-ben-7-prepare-markdown-outside-writer.md`.

## Tasks & Acceptance

- [x] Implement safe bounded single-item preparation and final transactional rechecks; avoid preparing commands whose earlier validation or existing-item result already decides them, and clean up preflight transactions on panic and rollback failure.
- [x] Reuse each prepared AST in the four actual single page/issue create/update paths without leaking across requests, retaining transactional reference resolution and error ordering; leave bulk and its nested subcommands unchanged.
- [x] Add deterministic tests for all matrix rows and all four real entry points. Prove actual AST reuse and same-org writer progress, real stale-update and replay races, earlier-error precedence, denied/canceled requests, edited old-tree parity and reference permissions. Ensure blocked goroutines and hooks clean up on failed assertions.
- [x] Record the incremental scope and remaining bulk, toggle, validation and non-cancellable parser limitations; leave BEN-7 in progress.

## Implementation Notes

Single page and issue creates/updates run their normal pipeline and handler up to the original Markdown conversion point. If conversion is required, the probe transaction rolls back before waiting for one of two process-wide preparation slots; the original command is decoded again and all replay, authorization, guards and revision checks run in the final transaction. Early validation failures, existing-item success and replays complete in the first transaction without waiting for a slot. Rollback also runs on panic; a rollback error prevents preparation. The prepared AST remains request-local and reference resolution runs in the final transaction. Only one Markdown input, at most the existing 4 MiB limit, can be prepared per slot. Bulk commands retain their original path and atomic behavior.

Goldmark parsing is not cancellable once started, and its parser does not expose a separate AST-allocation ceiling. The single-input byte limit and two slots bound admitted source size and concurrency rather than a strict heap-byte ceiling. Bulk parsing, toggle-summary parsing, old-tree/inline validation reparsing and the remainder of conversion still run under the writer; this does not establish a wall-clock bound and BEN-7 remains open.

Verification: the full Go suite, affected-package race tests and `make lint build` passed. Real SQLite-backed tests cover all four single commands, main-parser reuse, a concurrent same-organization write, real page/issue stale revisions and replay races, early invalid/existing-item outcomes and bulk behavior with preparation slots full, unauthorized and canceled requests. Additional tests cover rollback failure and panic, prepared/unprepared edited-content and reference-resolution parity, warnings and IDs.

Review follow-up: rollback failures are reported as unavailable; real database tests use production history and Non-AI guards and cover a guard change during preparation, changed and unreadable references, invalid-input precedence, panic permit cleanup, and test-goroutine cleanup. Focused race tests and the combined `make test lint build` passed after the follow-up, including 327 frontend tests.

## Spec Change Log

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: rollback failure can be hidden by an existing pipeline error | medium: `errors.Join` preserves the original `*pipeline.Error`, and `AsError` returns that code even if rollback also failed. | patch |
| Blind: abandoned bulk-inclusive notes are present tense | low: the new note already says the implementation was reverted, but marking the older account historical prevents confusing the attempted implementation with current code. | patch |
| Blind: real-command fixture omits production guards and history hooks | medium: replay/stale checks use real storage but do not exercise actual guard and pre-write behavior in the probe/final transactions. | patch |
| Blind: authorization guard is not changed during preparation | medium: a test should demonstrate the final transaction refuses a command whose relevant guard changed while parsing. | patch |
| Blind: real-test cleanup restores the hook after a timeout without ensuring completion | medium: cleanup times out and restores a process-global hook even if a dispatch is still running, permitting test interference. | patch |
| Blind: bulk test covers success but not rollback or references | low: bulk has not changed and existing bulk tests cover atomic refusal and later references; additional slot-saturation variants would duplicate unchanged behavior. | reject |
| Blind: deferred Markdown errors lack real-dispatch precedence coverage | medium: helper-only oversized test does not verify real earlier/stale errors against prepared oversize or complexity failures. | patch |
| Blind: parser panic does not have permit-release coverage | medium: a leaked process-wide permit would reduce capacity after a recovered panic; the defer exists but needs behavioral verification. | patch |
| Blind: reference change during preparation untested | medium: fixed resolvers do not prove that final conversion reads current transactional target state. | patch |
| Edge: synthetic contention test cleanup does not join parser | medium: cleanup releases the parser but does not wait for the dispatch before resetting the shared hook. | patch |
| Edge: prepared reference permissions are not directly tested | medium: fixed nil/permissive resolvers do not prove a real inaccessible reference remains inaccessible. | patch |
| Verification: reference state changes during preparation not tested | medium: independent confirmation of the real-transaction reference race gap. | patch |

## Verification

- Full `go test ./...`, focused race tests, and appropriate lint/build checks pass.
