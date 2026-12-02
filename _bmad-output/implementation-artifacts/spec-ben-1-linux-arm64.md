---
title: 'BEN-1: check Linux ARM64 architecture boundaries'
type: 'bugfix'
created: '2026-12-03'
status: 'done'
route: 'oneshot'
baseline_commit: '94790448a2ea595390b584fbff490d0dcdb1705d'
---

<frozen-after-approval reason="previously approved remaining-issues intent">

## Intent

**Problem:** The architecture checker omits linux/arm64 even though the architecture spine lists it as a supported build target.

**Approach:** Check every listed supported target and prove a forbidden import in a linux/arm64-only file is detected while remaining excluded on the other targets.

</frozen-after-approval>

## Implementation Notes

The checker now runs the three build targets listed by the architecture spine. Target feature and explicit build tags come from the Go toolchain for each target rather than from the host's `build.Default`. Separate platform-specific fixtures verify forbidden SQL imports are caught only for their matching target; additional fixtures verify that another architecture's feature tags do not leak into a scan. The focused architecture suite passes.

## Review Triage Log

- Target scans inherit host CPU feature tags: medium; confirmed `build.Default.ToolTags` included `arm64.v8.0` on the ARM64 host. Fixed by obtaining target `context.ToolTags` and `context.BuildTags` from `go list`.
- Shared supported-target list lets a missing positive fixture go unnoticed: medium; the fixture previously iterated only that same list. Fixed by checking each independently specified target is present before testing its matching and excluded configurations.
