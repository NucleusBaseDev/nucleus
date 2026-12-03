---
title: 'BEN-7: prepare toggle summaries outside the writer'
type: 'refactor'
created: '2026-12-03'
status: 'done'
route: 'dispatch'
review_loop_iteration: 2
baseline_commit: 'bfaaea61d66338dd3a0e5a70c9540f3ddd3b2fb3'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Prepared Markdown still reparses toggle summaries while the organization writer is held, potentially delaying unrelated writes.

**Approach:** Prepare reachable toggle-summary syntax with the existing main Markdown parse before the writer is reacquired, and resolve its references only during final transactional conversion. This is an incremental fix; BEN-7 stays open for other parsing and conversion paths.

## Boundaries & Constraints

**Always:** Preserve existing canonical content, warnings, literal fallback behavior, block IDs, validation/error order, replay, authorization, reference visibility and atomic bulk behavior. Resolve references with the current final-transaction resolver each time, including duplicate source across bulk items and target changes during preparation. Respect existing preparation capacity and byte admission; limit retained fragment work and prepare only summaries the existing converter can actually visit. Preserve fallback behavior for batches over the threshold and non-prepared callers. Honor cancellation while waiting for capacity and clean up on failure/panic.

**Never:** Cache resolved references or converted mutable document nodes; assume context interrupts Goldmark, change external contracts, or claim a hard time/heap bound or that BEN-7 is complete.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Summary parse | A prepared page or issue write pauses during actual summary parsing | Another same-org write completes and final conversion reuses prepared syntax | Original transaction checks still apply |
| Variants | Empty/default, inline, separate, nested, malformed, non-paragraph and stray summaries | Same canonical output, warnings and IDs as existing conversion | Invalid input keeps prior error |
| References | Target changes during preparation, or duplicate batch inputs refer to an earlier item | Resolve each summary against current transaction, with visibility checks | Unresolved/inaccessible references remain as before |
| Bounds | Repeated or discarded summaries, full slots, cancellation, parser panic or batch above threshold | No excessive preparation of discarded syntax; capacity and legacy fallback remain correct | No leaked permit or partial write |

</frozen-after-approval>

## Code Map

- `internal/doc/markdown_in.go`: `parsedMarkdown`, `prepareMarkdown`, `blockList` and `inlineMarkdown`; summary selection depends on marker pairing and directive/toggle traversal. Source bytes must remain paired with each syntax tree.
- `internal/doc/prepare.go`: bounded request-local preparation and batch cache, including 8 MiB admission. `internal/doc/replace.go` converts with the live resolver and matches IDs inside the final transaction.
- `internal/doc/preparation_real_command_test.go`, `preparation_bulk_command_test.go`, `prepare_test.go`, golden corpus: real transaction, reference, reuse, panic and parity test patterns. Only reuse prepared syntax, never resolved nodes or warnings.

## Tasks & Acceptance

- [x] Prepare only reachable summary fragments under the existing preparation limits, preserve legacy fallback and conversion semantics, and use the live resolver and warning collector in every final conversion.
- [x] Avoid materializing a second full document merely to discover summaries. Documents without toggles should not pay for another full conversion, and discovery should avoid unrelated decoding or inline processing even when toggles exist. Verify cost with representative no-toggle prose and HTML inputs.
- [x] Ensure malformed or unclosed marker sequences cannot make discovery rescan the same siblings quadratically, and honor cancellation promptly during the scanner's own traversals and streamed validity checks.
- [x] Add deterministic tests for the matrix: pause actual summary parsing on a real write while another write succeeds, prove no reparse under the final transaction including nested summaries and quote/list containers, compare all summary forms, warning-producing content and actual toggle/body IDs, and verify dynamic references and visibility in single and duplicate-input bulk writes. Compare streamed HTML validity with the converter across buffer boundaries.
- [x] Test resource bounds, discarded and over-depth summaries, cancellation including cancellation during the final fragment and traversal, panic cleanup, and bounded test cleanup when a competing write stalls. Record remaining validation/old-tree and other parser limitations and leave BEN-7 open.

## Implementation Notes

During the existing bounded preparation, a collector follows the same block-conversion traversal and parses only summaries that traversal reaches. The request retains syntax and source bytes keyed by distinct summary text, shared across a prepared batch; it never stores converted nodes, warnings or reference results. The final converter uses its live resolver and warning collector for each use. Unprepared and over-threshold callers keep the previous summary-parser path.

Full `go test ./...`, affected-package race tests and `make lint build` passed. Tests cover real same-org writer progress while summary parsing is paused, current/foreign references, permission checks, duplicate-input bulk references, over-threshold fallback, legacy output/warnings/ID parity, unreachable and repeated summaries, cancellation and panic cleanup. Old-tree/inline validation reparses, other conversion work, and over-threshold batches can still hold the writer. Goldmark parsing is non-cancellable once running; no strict heap or wall-time bound is claimed, and BEN-7 remains open.

Iteration 1 replaces the full conversion with a lightweight reachability scanner and streaming HTML validity check. After the agent's session ended, the parent independently ran the combined `make test lint build` (all Go and 327 frontend tests passed) and `go test -race ./internal/doc ./internal/kb ./internal/issues -count=1` (passed). A three-iteration no-toggle benchmark on this Mac measured prose baseline/prepared at 2.94/2.72 ms and 2.49/2.46 MB allocated, and HTML baseline/prepared at 22.73/22.45 ms and 3.63/3.63 MB; these are fixture measurements, not guarantees.

Iteration 2 indexes marker pairs once per sibling list, stopping repeated rescans for unmatched mixed markers. Structural traversal and streaming HTML validation check cancellation; streaming checks it when reading buffers rather than on every rune. Focused tests cover 2,000 unmatched directives, 1,000 deterministic mixed-marker comparisons with the converter, nested/quote/callout/ordered/task-list reuse, base64 and UTF-8 buffer boundaries, and traversal/stream cancellation. A three-iteration no-toggle benchmark on this Mac measured prose baseline/prepared at 4.69/3.51 ms and 2.48/2.46 MB allocated, and HTML baseline/prepared at 23.13/22.65 ms and 3.62/3.63 MB; these are fixture measurements, not guarantees. Final combined `make test lint build` and `go test -race ./internal/doc ./internal/kb ./internal/issues -count=1` passed, including 327 frontend tests. BEN-7 remains open for other parsing paths.

Final review follow-up rejects encoded data after a padded base64 chunk, matching strict `DecodeString` across stream boundaries. Focused race tests cover the reproduced 1,024-byte boundary, mixed-marker reuse, near-limit nesting and a canceled real bulk write. The subsequent combined `make test lint build` passed, including all Go and 327 frontend tests.

## Spec Change Log

- Review iteration 1: replace summary discovery through a complete second document conversion with a reachability-preserving traversal that avoids unrelated inline conversion and decoding, test cancellation after the last fragment, avoid synchronous test deadlock, and strengthen nested/over-depth, warning and toggle/body ID coverage. In a three-iteration local benchmark, a 104 kB no-toggle prose fixture increased from 2.82 ms / 3.28 MB to 4.28 ms / 6.96 MB during preparation; a 1.2 MB HTML fixture increased from 4.83 MB to 7.24 MB allocated. Avoid that duplicate conversion cost. KEEP request-local summary syntax, live final-transaction reference resolution/warnings, existing byte and concurrency bounds, duplicate-source behavior, legacy fallback and all previously covered paths. Reviewed snapshot: `/private/tmp/nucleus-ben7-summary-review-3jvojnpu.diff`.
- Review iteration 2: avoid quadratic repeated sibling scans on unmatched mixed directive/detail markers, make discovery and streaming validation cancellation-aware, and verify quote/list reuse and streaming buffer boundaries. A locally accepted sequence of repeated unmatched directive opens and details closers took about 1.85 ms at 500 pairs, 6.70 ms at 1,000 and 21.41 ms at 2,000 for the scanner alone. KEEP the allocation-efficient structural traversal, converter-equivalent reachability, summary reuse, live reference resolution and warnings, existing limits, fallback, cancellation and previous tests. Reviewed snapshot: `/private/tmp/nucleus-ben7-summary-review2-gne6evrh.diff`.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: cancellation during last summary can return success | low: active Goldmark parsing cannot be interrupted and dispatcher will release on the next canceled transaction attempt, but a final context check is a direct correction. | patch |
| Blind: summary discovery converts all content again | medium: the collector calls full `blocks`, including unrelated inline processing and base64 decoding, even with no summaries; local measurements show a substantial preparation allocation and latency increase. | bad_spec |
| Blind: synchronous competing test write can hang | medium: if the writer is incorrectly held, the test cannot reach its timeout or cleanup. | patch |
| Blind: parity removes toggle/body IDs | medium: the test only asserts a heading ID, so ID regressions for toggles and nested bodies could escape. | patch |
| Blind: warning-producing summaries lack parity tests | medium: prepared summary conversion uses a live warning collector, which needs parity coverage for content that actually raises warnings. | patch |
| Blind: over-depth reachability not verified | medium: discovery claims to skip over-depth bodies, but the test does not check the boundary. | patch |
| Edge: toggle/body ID preservation not checked | medium: independently confirms the ID coverage gap. | patch |
| Verification: nested summary reuse not checked | medium: nested parity would still pass via final-transaction reparse; assert parse counts for outer and inner summaries. | patch |
| Blind iteration 2: HTML validation can scan a discarded descendant | low: the scan requires an uncommon nested malformed/valid directive arrangement and avoids allocation; eliminating it adds reachability complexity. | reject |
| Blind iteration 2: details search visits inline AST descendants | low: a delimiter-rich no-toggle measurement showed no material slowdown; optimizing the walk adds branches without demonstrated user impact. | reject |
| Blind iteration 2: quote, callout, and list summary reuse untested | medium: output parity can pass through an in-transaction fallback without proving syntax reuse in each container. | bad_spec |
| Blind iteration 2: streaming HTML test omits buffer-boundary cases | medium: a UTF-8 or base64 mismatch can miss a reachable summary or prepare a discarded one. | bad_spec |
| Edge iteration 2: unmatched mixed markers cause quadratic rescanning | medium: accepted inputs can contain many unclosed directives interleaved with details closers, and measured scanner time grows superlinearly. | bad_spec |
| Edge iteration 2: discovery ignores cancellation until a summary | medium: scanning a large tree or streaming HTML can retain a preparation slot after cancellation even though those loops are interruptible. | bad_spec |
| Verification iteration 2: blockquote and list summary reuse untested | medium: independent confirmation that container parity alone can hide an in-transaction reparse. | bad_spec |
| Blind iteration 3: marker index stores positions of all siblings | low: this adds a map only to documents with toggles; narrowing its representation adds complexity for an unmeasured, uncommon memory cost. | reject |
| Blind iteration 3: nested directives repeat descendant searches | low: nesting is capped and the concern is unmeasured; a reachability cache would add complexity. | reject |
| Blind iteration 3: mixed-marker comparison checks counts, not actual reusable fragments | medium: equally many wrong fragments can hide a final-transaction fallback parse. | patch |
| Blind iteration 3: many distinct summaries near the size limit lack a resource fixture | low: the shared byte/concurrency limits already apply, and the exact allocation is not claimed to have a strict cap. | reject |
| Blind iteration 3: accepted nesting boundary lacks public preparation test | medium: the over-depth scanner test bypasses the normal input gate; actual accepted nested syntax should also prove reuse. | patch |
| Blind iteration 3: canceling a real bulk write during summary parsing untested | medium: helper-only cancellation cannot prove the real batch rolls back and capacity is released. | patch |
| Blind iteration 3: worker cleanup waits without a separate bound | low: workers have cancellation and are joined before shared-hook restoration; a bounded escape would itself leave unsafe live workers. | reject |
| Blind iteration 3: streaming validity needs more differential boundary coverage | medium: actual padding and trailing-data discrepancies are possible and affect reachable-summary selection. | patch |
| Edge iteration 3: padded base64 followed by another chunk can be accepted by the streaming decoder | medium: reproduced input makes the collector skip a summary the converter later reparses under the writer. | patch |
| Verification iteration 3: mixed-marker coverage compares counts only | medium: independently confirms a missing summary and an extra one could cancel out in counts while fallback still occurs. | patch |

## Verification

- Full `go test ./...`, affected-package race tests and appropriate lint/build checks pass.
