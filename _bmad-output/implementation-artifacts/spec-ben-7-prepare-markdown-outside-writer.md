---
title: 'BEN-7: prepare main Markdown parse outside the organization writer'
type: 'refactor'
created: '2026-12-03'
status: 'draft'
route: 'dispatch'
review_loop_iteration: 1
baseline_commit: '8d9ea585ef92ed160af21229517e3f1772fa5ff1'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous completion of retrospective issues">

## Intent

**Problem:** Expensive Markdown parsing currently holds the organization write transaction, blocking unrelated writes. Existing parser-work estimates reduce known cases but do not guarantee a bound for every input.

**Approach:** Prepare the main incoming Markdown parse without holding the organization writer, then apply it under the existing transactional checks. This is an incremental improvement: other conversion and validation parser paths remain and BEN-7 stays open until those paths are addressed.

## Boundaries & Constraints

**Always:** Preserve authorization and data visibility, replay/idempotency behavior, validation/error order, revision checks, warnings, reference resolution, stable block IDs, atomic bulk semantics and existing size/work limits. Resolve references and use current data within the final transaction; recheck authorization, replay and revisions after preparation. Bound preparation concurrency, avoid expensive parsing for anonymous/unauthorized calls, honor cancellation while waiting, and release permits even on failure. Preparation errors must surface only at the original conversion point, after earlier existing errors and replay checks. Do not expose a new network endpoint or change the result contract.

**Never:** Assume a Go context stops a running Goldmark parse; claim a hard CPU/time guarantee or that this completes BEN-7. Do not resolve bulk references on a stale snapshot, bypass transaction checks, or alter unrelated work.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Slow parse | Authorized page or issue Markdown create/update or bulk create is paused in main parsing | Another write to the same organization can complete before parsing resumes | The paused command later commits or fails through normal checks |
| Replay or race | A replay exists, or another write commits while parsing | Replay, authorization and revision semantics match existing behavior; final transaction uses current state | No duplicate write or leaked content |
| Invalid input | Markdown invalid, target invalid, revision stale, or batch contains invalid items | Preserve existing error ordering and per-item bulk results | No partial commit |
| References and content | Existing blocks, warnings, toggle summaries or issue/page references, including earlier items in the same bulk | Equivalent canonical content, reference permissions, warnings and stable IDs | Unresolved references behave as before |
| Capacity | Unauthorized request or all parse slots are busy | Unauthorized requests do not consume parser capacity; waiting requests can cancel | No leaked slot; active non-cancellable parses remain bounded in number |

</frozen-after-approval>

## Code Map

- `internal/pipeline/dispatch.go`: decodes/hashes commands, then begins a write transaction before replay lookup, authorization, guards and revisions; preparation requires careful preflight and final rechecks without changing result ordering. `internal/pipeline/versions.go` marshals and re-decodes subcommands, so parent-only transient fields do not survive bulk writes.
- `internal/doc/markdown_in.go`: normalizes source and runs `mdParser.Parse`, then converts with transactional resolvers; source and AST must stay paired. `internal/doc/sections.go`, `replace.go`, `tree.go` enforce limits, matching and validation. Additional toggle-summary and validation reparses are not solved by moving the main parse.
- `internal/kb/{commands,markdown}.go`, `internal/issues/{commands,markdown,bulk}.go`: five affected paths, reference access checks, old content and atomic item refusal semantics. Existing bulk `MarkdownWork` aggregates a per-batch budget. Later batch items can refer to earlier created items.
- `internal/pipeline/dispatch_test.go`, `internal/doc/*test.go`, `internal/kb/*test.go`, `internal/issues/*test.go`: existing golden corpus, replay, permission, stale-write and batch tests; use deterministic synchronization instead of performance-only timing assertions.

## Tasks & Acceptance

- [ ] Introduce a bounded, cancellable-wait preparation path for authorized Markdown commands before their long-running main parse would hold the writer. Preserve replay handling and recheck all transactional authority and revision conditions.
- [ ] Reuse the prepared main parse across page create/update, issue create/update and each applicable bulk subcommand without cross-request leakage or changing conversion warnings, reference resolution, block ID preservation or error ordering.
- [ ] Bound both concurrent preparation work (including bulk cost scans) and aggregate prepared input/AST memory; preserve accepted request behavior and existing bulk atomicity when limits are reached.
- [ ] Ensure preflight transactions are released on every exit, including panics, and handle rollback errors without proceeding as if the writer was released. Preserve early command validation and existing-entity behavior when preparation would otherwise be skipped or wait.
- [ ] Add deterministic tests for the matrix, including writer progress while parsing is blocked, actual reuse without a second main parse, all five entry points, unauthorized and canceled requests, real update stale/replay races, invalid/bulk rollback, same-batch references, duplicate Markdown resolved at different points, and edited-content equivalence with the existing Markdown corpus. Ensure test hooks and blocked goroutines always clean up on failures.
- [ ] Document the improvement and its remaining validation/toggle parsing and CPU-bound limitations; leave BEN-7 in progress until those are addressed.

## Implementation Notes

The full bulk-inclusive approach was not completed: an atomic batch requires access to all prepared items, and the reviewed in-memory design could retain excessive aggregate AST memory for previously accepted batches. The implementation was reverted to the committed baseline. An independently scoped single-item increment is being pursued; this bulk-inclusive intent and its constraints remain open.

Historical, reverted iteration 1: the dispatcher performed a short replay, access and guard preflight, released the organization writer, then prepared Markdown under a two-slot process-wide limit. The permit stayed held through the final transaction. The dispatcher rechecked replay, access, guards and revisions in the final transaction. Prepared input was carried by request context, including bulk subcommands; parsing errors were cached and reported only where conversion normally ran. Resolution and ID matching used current transactional data. This describes the reverted attempt, not the current implementation.

Historical verification of the reverted iteration 1: the full Go suite, affected-package race tests, lint and build passed. Deterministic tests paused the incoming-parse seam, exercised writer progress, replay and stale revision races, permission/capacity cancellation, corpus parity, and later bulk references and rollback. These results do not validate the current single-item implementation. Go's parser remains non-cancellable once running. Toggle-summary parsing, inline canonicalization/validation, old-tree parsing, and other conversion work still occur with the writer held; no hard wall-time bound has been established and BEN-7 remains open.

Historical follow-up to reverted iteration 1: a SQLite-backed real `kb.CreatePage` test was added and passed under the race detector after the full suite; it paused the main parse while a competing same-organization folder creation committed. This result applies only to the reverted attempt.

## Spec Change Log

- Review iteration 1: bound bulk estimator work and retained prepared inputs/ASTs; preserve earlier invalid-command and existing-entity outcomes while waiting for capacity; ensure preflight cleanup on panic and handle rollback failure. Expand real-entry-point tests to prove every path uses the prepared parse, cover real stale updates, edited-content and duplicate-text evolving references, and clean up blocked test goroutines. Avoid an unbounded preflight scan, keeping all batch ASTs indefinitely, silently ignoring rollback failure, or proving only a synthetic command. KEEP the external main-parse writer release, bounded cancellable waits, request isolation, final authorization/replay/revision checks, transactional reference resolution, bulk atomicity, error ordering and known residual parser limitations. The reviewed snapshot is `/private/tmp/nucleus-ben7-review-mxaktps2.diff`.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: bulk work estimator runs before a slot | medium: `CreateIssues.Prepare` scans up to 100 inputs before `doc.PrepareMarkdown` acquires the process-wide slot, so concurrent bulk estimators are not bounded. | bad_spec |
| Blind: bulk preparation can retain many large ASTs | medium: request capacity bounds the number of batches, not their aggregate trees; fenced content can avoid the aggregate work charge, and direct pipeline callers are not constrained by HTTP body limits. | bad_spec |
| Blind: early invalid/existing commands may wait for or perform parsing | medium: name and entity checks occur inside the handler, after preparation, so canceled waiting can replace their previous result and valid replays by entity ID can do unnecessary work. | bad_spec |
| Blind: rollback error is ignored | medium: the store interface can report rollback failure; continuing cannot assume safe release, even though the current SQLite implementation releases its manager reference. | bad_spec |
| Blind: blocked test goroutine is not released on assertion failure | medium: a failing assertion before `close(resume)` leaves a parser and process-wide slot blocked; later tests may hang. | bad_spec |
| Blind: corpus parity tests mostly identical old/new trees | medium: tests do not establish parity of matching edited blocks, dropped attachments or changed references. | bad_spec |
| Blind: real stale page/issue update not exercised | medium: revision test uses a synthetic hook; a real content update can expose integration errors. | bad_spec |
| Blind: duplicate bulk Markdown and changing references not exercised | medium: identical Markdown uses one AST and resolution can change between bulk items; existing batch test uses distinct strings. | bad_spec |
| Edge: panic in preflight leaks a transaction | medium: rollback is not deferred after Begin, and a recovered panic can leave the writer and store reference open. | bad_spec |
| Edge: blocked parsing test lacks failure cleanup | medium: independently confirms the test leak above. | bad_spec |
| Verification: real page conversion reuse not observed | medium: equivalence and writer-progress tests would pass even if conversion fell back to parsing a second time. | bad_spec |
| Verification: four remaining command entry points lack contention/reuse checks | medium: independently implemented preparation methods could regress without the current page-only real command test noticing. | bad_spec |

## Verification

- `go test ./...` and targeted race tests for affected packages pass; run lint and build if code changes require them.
