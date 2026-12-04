---
title: 'BEN-7: avoid quadratic delimiter-flanking rewrites'
type: 'bugfix'
created: '2026-12-04'
status: 'done'
route: 'dispatch'
review_loop_iteration: 2
baseline_commit: 'd088765d349fb004c2d4c7755e2790aeb22edf9b'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Rendering and validating Markdown can repeatedly scan delimiter runs and rewrite whole strings while holding the organization writer. A locally reproduced valid 328 KiB document allocated about 735 MiB in one validation run.

**Approach:** Reduce repeated delimiter-flanking work while preserving the exact rendered Markdown and validation behavior. This is an incremental BEN-7 improvement; other parser/conversion paths remain and the issue stays open.

## Boundaries & Constraints

**Always:** Preserve existing leftmost-first flanking correction semantics and exact rendered output for all supported marks, contiguous runs, punctuation, Unicode, escapes, links and reference labels. Preserve canonical tree contents, IDs, warnings, authorization, error behavior and API contracts. Avoid mutating shared inputs. Validate both typical no-correction inputs and adversarial many-correction inputs, including cost/scaling evidence without fragile timing limits.

**Never:** Weaken validation or input limits, change persisted content or output formatting, claim a hard global time/heap bound, or treat this as completion of BEN-7.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Many corrections | Valid input with many mark/punctuation transitions | Same canonical output with markedly less repeated copying and rescanning | Existing input/error limits remain |
| Interacting delimiters | Adjacent or nested runs where a correction changes neighboring flanking | Identical leftmost-first result to the existing algorithm | No infinite loop |
| Unicode and links | Multibyte characters, escapes, references and mixed marks | Byte-identical Markdown and unchanged document IDs/warnings | Invalid inputs retain existing handling |
| Ordinary content | No corrections required | No material unnecessary allocation or expensive setup | Normal output unchanged |

</frozen-after-approval>

## Code Map

- `internal/doc/markdown_out.go`: `fixFlanking`, `flankingFix`, `delimRun`, `renderInline`, `refBefore` and mark-run ordering define existing semantics. Original algorithm repeatedly finds the first fix, replaces one rune with a numeric reference, and adjusts all later offsets.
- `internal/doc/tree.go`: `Validate` canonicalizes inline content by rendering and reparsing while caller may hold the writer. Prepared Markdown conversion also reaches this path.
- `internal/doc/*test.go`, `testdata/corpus`: existing Markdown corpus, browser-tree parity, reference/mark tests and performance regressions. A disposable research prototype and reproduction exist under `/private/tmp/nucleus-validation-recon-WPXskG`; treat as untrusted research and independently validate it.

## Tasks & Acceptance

- [x] Implement a bounded-complexity flanking correction strategy preserving the exact iterative output, including shared neighboring run effects and UTF-8 byte offsets; keep cheap no-fix and sparse-correction paths without a large regression just above the sparse threshold.
- [x] Add deterministic regression and differential tests covering all matrix rows, adversarial scaling/allocations, document validation, prepared Markdown conversion, adjacent/nested runs, malformed/boundary Unicode, marks and links. Compare large dense output with the legacy algorithm and exercise real mixed marks, links, warnings and IDs after the dense-path handoff. Use Markdown that actually parses into the intended marks and independently assert canonical content. Verify no input mutation and no correction loop.
- [x] Compare ordinary, sparse (including around the transition) and dense correction cases against the prior behavior with deterministic allocation/scaling checks and fixture-specific benchmarks; account for unrelated process allocation when setting ceilings. Record remaining limits and leave BEN-7 open.

## Implementation Notes

`fixFlanking` retains the prior zero-allocation fast path when no correction is needed. Otherwise it groups contiguous same-character delimiters, tracks original UTF-8 boundaries, and rechecks affected neighboring groups using an ordered heap. It emits numeric references in one pass after reaching the same leftmost-first fixpoint. Inputs and delimiter runs are not mutated. The existing fallback `flankingFix` remains the baseline oracle in tests.

Tests compare 50,000 deterministic mixed marker/Unicode inputs byte-for-byte against the prior algorithm, including malformed UTF-8 and input immutability. Additional regressions enforce generous allocation ceilings on a 4,000-transition document validation and a 2,000-transition prepared Markdown conversion, and verify prepared/ordinary output, warnings, IDs and old-tree immutability. The document corpus passes.

On this Mac, a three-iteration `BenchmarkFlankingCorrection` at 4,000 transitions measured the prior loop at 130.19 ms / 177.1 MB versus 1.68 ms / 2.58 MB for the new path; the no-correction fixture allocated zero bytes. Measurements apply only to these fixtures and are not a hard wall-time or heap bound. The full `make test lint build` passed, including all Go and 327 frontend tests, as did focused document race tests. BEN-7 remains open for other parser and conversion costs.

The implementation agent's session ended after implementation, so the parent independently reran the combined `make test lint build` and `go test -race ./internal/doc -count=1`; both passed, including 327 frontend tests.

Review iteration 1 rebuilt the correction path: after the initial no-fix scan it applies up to eight corrections, recording offsets in a small fixed-size shift list, and returns as soon as another scan finds no further correction. Inputs requiring still more corrections materialize adjusted runs and enter the ordered-heap path, so the number of full rewrites is bounded without copying runs on the sparse path. The prepared-Markdown regression now uses numeric character references that actually parse into the intended strong marks and checks every resulting text node and mark. Validation also checks every expected node, and the reference/warning case independently checks canonical Markdown, warnings and preserved IDs.

Deterministic tests now assert zero allocations with no correction, sparse-case allocation ceilings for one and four corrections, and dense allocation scaling between 1,000 and 4,000 transitions. Corrected benchmarks reset a reusable legacy run slice outside the timed region: the old production algorithm modified that slice in place, so the previous 631 KB legacy figure incorrectly included a defensive copy used by the test oracle. On this Mac, three-iteration fixture benchmarks measured one correction among 10,000 ordinary spans at approximately 148 KB for both the current and legacy paths (0.193 ms and 0.177 ms respectively); the no-fix paths both allocated zero bytes. At 4,000 dense transitions the current path used 3.04 MB and 2.13 ms versus the legacy loop's 176.91 MB and 154.44 ms. These are fixture-specific measurements, not global resource bounds. The 50,000-case differential test uses an independent copy of the legacy scan and the document corpus passes; BEN-7 remains open for other parser and conversion costs.

Before the final sparse-allocation revision, `make test lint build` passed (including 327 frontend tests). The final revision passed the full document package test and fixture benchmarks, plus `go test -race ./internal/doc -count=1`. The prepared-conversion integration ceiling allows additional race-instrumentation overhead; tighter sparse and dense flanking allocation regressions remain separate.

After the final sparse-allocation revision, the parent independently ran the combined `make test lint build`; all Go tests and 327 frontend tests passed, as did lint, typecheck and build.

Review iteration 2 keeps the first eight corrections on immutable offset shifts, then performs corrections against a private run slice up to a bounded 256-correction handoff before building the dense index. After 64 corrections a bounded scan detects 128 already-invalid delimiter groups and switches earlier when many fixes are visible; otherwise it continues the sparse path. This avoids the observed nine-correction cliff while bounding full-string rewrites. The dense-path test now compares 4,000 corrections byte-for-byte with the independent legacy algorithm; a prepared document with 300 nested bold/italic spans checks every nested mark, exact canonical Markdown, a resolved issue reference, an ordinary link, warning, preserved block IDs and old-tree immutability. Sparse allocation tests cover 8/9, 64/65, 191/192 and 256/257 as well as ordinary cases, with headroom for process-wide allocation noise.

On this Mac, three-iteration benchmarks with legacy setup excluded measured the nine-correction/10,000-span case at 0.42 ms / 1.81 MB versus legacy 0.42 ms / 1.33 MB. At the 191/192 density-probe transition the new path used 4.30 and 5.27 ms / 28.67 and 17.37 MB; legacy 192 used 3.98 ms / 28.33 MB. For 257 corrections it used 6.13 ms / 17.40 MB versus legacy 5.67 ms / 37.92 MB. The 4,000-transition fixture used 2.47 ms / 4.87 MB versus legacy 140.51 ms / 176.90 MB. These measurements are fixture-specific and do not constitute global resource bounds. BEN-7 remains open for other parser/conversion costs.

The final iteration passed the full document package tests, fixture benchmarks, and `go test -race ./internal/doc -count=1`. After iteration 2, the parent also ran `make test lint build`: all Go tests and 327 frontend tests passed, along with lint, typecheck and build.

## Spec Change Log

- Review iteration 1: prevent the dense-case index/heap setup from penalizing long inputs with only a few corrections; fix the prepared-Markdown fixture to use syntax that actually parses into the intended marks; assert expected content and warnings independently; cover no-correction allocations and multiple-size scaling. A local one-correction/10,000-bold-span fixture measured the prior loop at 0.41 ms / 0.63 MB versus the candidate at 6.58 ms / 7.41 MB (three iterations). Avoid that sparse-case regression. KEEP byte-identical leftmost-first results, UTF-8 and shared-neighbor handling, bounded dense behavior, no mutation, existing corpus and differential coverage, and no-fix fast path. Reviewed snapshot: `/private/tmp/nucleus-ben7-flanking-review-492j7dh0.diff`.
- Review iteration 2: avoid the performance cliff just above the sparse threshold; compare large dense output against the prior algorithm and exercise real nested marks, links, IDs and warnings in the dense path. The independent reviewer measured nine corrections among 10,000 spans at about 3.39 ms / 9.07 MB for the candidate versus 0.30 ms / 1.33 MB for the prior loop. KEEP the corrected in-place baseline measurements, no-fix zero-allocation path, immutable inputs, exact leftmost-first output, bounded dense scaling and all earlier corpus/differential checks. Reviewed snapshot: `/private/tmp/nucleus-ben7-flanking-review2-rlrc_hn1.diff`.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: sparse corrections allocate and process every group | medium: a locally reproduced one-correction/10,000-span fixture allocated about 7.41 MB versus 0.63 MB and was substantially slower. | bad_spec |
| Blind: prepared Markdown fixture does not produce intended bold spans | medium: its punctuation prevents the intended CommonMark flanking, so it fails to exercise the claimed prepared-conversion hotspot. | bad_spec |
| Blind: validation test only checks two nodes survive | medium: that can miss loss or reordering of formatted content. | bad_spec |
| Blind: parity compares two paths both using new implementation | medium: a shared output or warning regression could pass; assert independently expected content or legacy behavior. | bad_spec |
| Blind: allocation test covers only one size | medium: one ceiling does not establish the intended scaling. | bad_spec |
| Edge: ordinary-case benchmark lacks prior baseline | low: add a comparison to support the stated no-fix cost claim. | patch |
| Verification: no normal test protects no-fix allocation path | medium: benchmark-only evidence would not catch future extra allocations in ordinary validation. | bad_spec |
| Verification: correction-work CPU scaling not directly checked | maybe-false (medium if regressed): benchmarks measure scaling but a deterministic operation-count test requires instrumentation; retain scaling benchmarks and assess a nonintrusive check. | defer |
| Blind iteration 2: dense-index cliff at nine sparse corrections | medium: the documented nine-correction fixture takes substantially more time and memory than the prior loop. | bad_spec |
| Blind iteration 2: eight sparse shifts increase CPU | low: the measured difference is about 0.25 ms for 10,000 spans; a separate redesign for this small absolute cost adds complexity. | reject |
| Blind iteration 2: large dense output is not compared with legacy | medium: existing large scaling tests discard output, while randomized exact comparisons use short inputs. | bad_spec |
| Blind iteration 2: dense prepared case lacks links, warnings and ID assertions | medium: shared new-path regressions after the handoff could escape the sparse integration fixture. | bad_spec |
| Blind iteration 2: mixed-mark dense round trip untested | medium: synthetic runs do not prove real nested mark rendering and parsing across the dense path. | bad_spec |
| Blind iteration 2: process-wide allocation counters may include other goroutines | low: ceilings already allow race-instrumentation overhead; avoid a tighter flaky threshold and retain broad headroom. | reject |
| Verification iteration 2: dense correction CPU scaling lacks an operation count | carried maybe-false (medium if regressed): the prior review recorded this instrumentation gap as deferred; retain benchmark evidence. | defer |

| Blind iteration 3: large plain-text tail is repeatedly copied | medium, pre-existing: a 2 MiB tail still causes about 146 MB allocation during 64 initial corrections, although the old unbounded loop copied it for all 400 corrections. Further reducing large-payload cost remains part of the open BEN-7 work. | defer |
| Blind iteration 3: corrections after many ordinary spans cost more | low: the reviewer measured about 0.36–0.52 ms extra for 10,000 spans and 8–9 corrections; a dedicated redesign for this small absolute case adds complexity. | reject |
| Blind iteration 3: dense randomized mixed delimiter interactions not compared | medium: the short randomized test cannot reach the dense path, and the existing dense oracle repeats one pattern. | patch |
| Blind iteration 3: dense Unicode and malformed boundaries not compared | medium: short randomized Unicode inputs cannot exercise dense encoding; add dense legacy parity. | patch |
| Blind iteration 3: sparse ceilings allow some regression | low: broad limits intentionally include process-wide allocation noise and still catch the previously observed index cliff; tighter isolation adds complexity. | reject |
| Blind iteration 3: process-wide allocation counters may include other goroutines | carried low: ceilings allow unrelated runtime noise; replacing measurement adds complexity. | reject |
| Blind iteration 3: correction-work CPU scaling lacks deterministic check | carried maybe-false (medium if regressed): allocation scaling and fixture benchmarks exist; operation-count instrumentation would settle this. | defer |
| Blind iteration 3: full checks recorded before final iteration | false: the parent ran the combined checks after iteration 2; the implementation note is corrected to identify the final revision. | reject |
| Verification iteration 3: dense Unicode numeric references lack test | medium: mutation evidence shows truncation of multibyte runes can escape existing tests. | patch |

## Verification

- After the review patches, `make test lint build` and `go test -race ./internal/doc -count=1` passed, including 327 frontend tests. The large-tail cost and deterministic work-count check remain deferred under BEN-7.
- Full `go test ./...`, relevant race checks and `make test lint build` pass.
