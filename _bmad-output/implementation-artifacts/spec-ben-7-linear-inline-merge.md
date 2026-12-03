---
title: 'BEN-7: avoid quadratic inline text copying'
type: 'bugfix'
created: '2026-12-03'
status: 'done'
route: 'oneshot'
baseline_commit: 'c428cf72d71e756080fe239c045ada0743ad4cab'
---

<frozen-after-approval reason="owner requested autonomous work on remaining issues">

## Intent

**Problem:** Preparing inline content repeatedly concatenates adjacent strings. Valid documents with alternating plain text and marked whitespace can trigger quadratic copying during validation while the organization writer is held, consuming hundreds of MiB for input near 1 MiB.

**Approach:** Merge equal-mark text in linear work while preserving whitespace, marks, canonical Markdown and document semantics. Add a meaningful regression and scaling benchmark. Other parser and conversion costs remain and BEN-7 stays open.

</frozen-after-approval>

## Implementation Notes

`prepareInline` now accumulates each equal-mark text run in a `strings.Builder`, flushing on a changed mark or non-text node. Regression tests cover 16,000 alternating unmarked characters and bold-marked spaces, mark boundaries, hard breaks and input immutability. On this Mac, a one-shot validation measurement for 16,000 pairs (1,280,145 bytes of JSON) went from approximately 561 MB allocated to 17.9 MB; timings went from 63 ms to 17 ms. These are fixture-specific measurements, not a general wall-time guarantee. Focused tests, corpus tests and a scaling benchmark pass.

After review, the regression checks the fixture's total allocations against a generous ceiling, tests multiple distinct runs, and excludes fixture setup from the benchmark. The document tests, targeted race checks and combined `make test lint build` passed, including 327 frontend tests. An additional temporary differential test passed for 30,000 deterministic mixed inline inputs.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Correctness-only test would not catch quadratic copying | medium: the original implementation yields the same output; add a generously bounded allocation check to the pathological fixture. | patch |
| Benchmark includes fixture construction | low: the measurement includes work unrelated to validation; pause the timer while constructing each fresh input. | patch |
| Multiple merged runs are not verified | medium: separate runs need to flush without changing earlier contents, marks, breaks or inputs. | patch |
