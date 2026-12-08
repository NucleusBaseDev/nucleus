---
title: 'BEN-23: edit one section of a page or issue, and link to sections, via MCP'
type: 'feature'
created: '2026-12-09'
status: 'done'
baseline_commit: '48e7e3f3cf2b50166944f37bbdf27867804ba7d7'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** MCP clients must resend a whole page or issue description to change one section or tick one checkbox, and can link to a section only by its internal block id. Agents spend most of their KB tokens on these resends.

**Approach:** Add section-level read/write MCP tools for pages and issues, a criterion-ticking tool, and section links by heading. Each write is a shared command in `kb` or `issues` running through the normal pipeline (revision check, history, access); section extent and splicing live only in `doc` (AD-31).

## Boundaries & Constraints

**Always:**
- Section extent and addressing exactly as AD-31 (`doc.ResolveSection`: block id, heading text, or path; ambiguous/missing → `validation` with candidates).
- Blocks outside the section keep their ids and bytes; ids inside follow AD-8 (existing `Replace` matching applied to the section's blocks only).
- Section writes are strict content writes (AD-10/12): `baseContentRevision` of the whole item. A stale write returns `stale_revision` whose details carry `contentRevision`, the resolved `section` and that section's latest `markdown` only (whole-item Markdown only if the section no longer resolves).
- Versioned in history like whole-document agent writes; `non_ai` pages refused as today; same warnings and size/complexity errors as whole writes.
- New Markdown covers the heading and everything under it. Empty Markdown deletes the section. Otherwise it must start with a heading (`validation` if not).

**Never:** no HTTP API, web app or schema/migration change; no change to how existing whole-document tools behave other than added warnings; no deferred link resolution.

**Owner decisions (2026-12-09):** stale → section-only details; missing page section → error unless `after` (section ref or `end`); missing issue section → inserted in standard order; add `issue_read_section`; `issue_check_criterion` takes several items, no revision, last write wins (an explicit AD-12 exception: a targeted toggle applied to the latest tree in the write transaction); unresolved links → warning; section links by heading from pages and issues, `#heading` for the same page.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Replace page section | `kb_update_section{section:"Rules", markdown:"## Rules\n- a", base}` | Section replaced; other blocks untouched; `contentRevision`+1; agent version | — |
| Rename / delete | markdown starts `## Policy` / is `""` | Heading renamed / section removed | — |
| Not a heading | markdown `"- a"` | — | `validation` (must start with a heading) |
| Missing page section | `section:"New"`, no `after` | — | `validation` with candidates |
| Insert page section | `section:"New"`, `after:"Rules"` or `end` | Inserted after that section's extent / at end | `after` unresolved → `validation` |
| Stale | base older than current | — | `stale_revision` {contentRevision, section, markdown(section)} |
| Missing issue section | `issue_update_section{section:"Outcome"}` | Inserted before the first standard section that follows it, else at end | — |
| Tick criteria | `items:[{n:2},{text:"Tests cover…"}], checked:true` | Those task items set; others untouched | Unknown item → `validation` listing items; no-op → no bump |
| Section link | `[x](nucleus://page/Ops/Runbook#Deploy)` | `sectionLink` to that heading's block id | Unresolved → plain link + warning `unresolved_link:<href>` |
| Same-page link | `[x](#Rules)` in a page | `sectionLink` to this page's heading | In an issue, or unresolved → plain link + warning |

</frozen-after-approval>

## Code Map

All paths are relative to the repo root.

- `internal/doc/sections.go` -- `walkSections` (has container slice and index), `ResolveSection`. Add `ReplaceSection(d, ref, md, r)` and `InsertSection(d, after, md, r)` returning (doc, warnings, error): splice into the section's container; reuse `replaceParsedWithWarnings`/`ConvertPreparedWithWarnings` on `&Doc{Content: blocks}`; `Validate` the result.
- `internal/doc/markdown_in.go:26` -- `Resolver`; add optional `SectionResolver{ ResolveSection(pageID, ref string) (blockID string, ok bool) }` checked by type assertion. `reference()` ~L909: accept non-UUID fragments via it; `#ref` (no scheme) → pending self link resolved after conversion against the final tree; `conv.warn` (dedups codes) for `unresolved_link:<href>`.
- `internal/doc/registry.go:151` -- `TypeTaskItem` (`checked` attr) for criterion ticking; add `doc.SetTaskItems(d, section, items, checked)` in a new `doc/tasks.go`.
- `internal/kb/commands.go:625-700` -- `UpdatePageContent`/`updatePageContent`: pattern for new `UpdatePageSection` (fields PageID, BaseContentRevision, Section, After, Markdown). `CheckContent` ~L705-740: add a `sectionWrite` interface for section-only stale details.
- `internal/kb/markdown.go` -- `fromMarkdown` (error mapping, `refs` resolver at L50-60), `toMarkdown`; `LinkPage` handler ~L255-278 already resolves a section of another page (reuse for `refs.ResolveSection`, with read access).
- `internal/kb/prepare.go` -- add `NeedsPreparation`/`Prepare` for the new command as `CreatePage` does (no snapshot variant).
- `internal/kb/reader.go:322` -- `Reader.Section` (pattern for `issue_read_section`).
- `internal/issues/commands.go:815-935` -- `UpdateDescription` and `revisions.CheckContent`: same additions (`UpdateDescriptionSection`, `CheckCriteria` without `ContentWrite`). `issues/markdown.go`, `issues/prepare.go`, `issues/reader.go:194` (`IssueMarkdown`) likewise.
- `internal/adapter/mcp/kb.go:290-335`, `internal/adapter/mcp/issues.go:467-550` -- register `kb_update_section`, `issue_read_section`, `issue_update_section`, `issue_check_criterion`; extend `markdownHelp` with section links. Do not touch the `title` params (BEN-22 changes them in parallel).
- `README.md:135-150` -- MCP tool table.
- Architecture spine AD-12 and AD-31 -- note the criterion exception and section links by heading.

## Tasks & Acceptance

**Execution:**
- [x] `internal/doc/sections.go`, `internal/doc/tasks.go` -- ReplaceSection, InsertSection, SetTaskItems -- tree logic only in `doc` (AD-31)
- [x] `internal/doc/markdown_in.go` -- section-link fragments by heading, `#ref` self links, `unresolved_link` warnings
- [x] `internal/doc/*_test.go` -- matrix cases at tree level: ids outside kept, nested containers, delete, insert, rename, ambiguous, links
- [x] `internal/kb/{commands,markdown,prepare,reader}.go` -- `UpdatePageSection` command + `refs.ResolveSection` + section stale details
- [x] `internal/issues/{commands,markdown,prepare,reader}.go` -- `UpdateDescriptionSection` (standard-order insert), `CheckCriteria`, `Reader` section read
- [x] `internal/kb/*_test.go`, `internal/issues/*_test.go` -- revisions, stale details, history version, non_ai refusal, permissions, no-op
- [x] `internal/adapter/mcp/{kb,issues}.go` + tests -- four tools, help text
- [x] `README.md`, architecture spine -- tool table; AD-12 exception, AD-31 section links

**Acceptance Criteria:**
- Given a page with sections A, B, C, when B is replaced, then A and C are byte-identical in the stored tree and the result passes `doc.Validate`.
- Given an issue with ticked and unticked criteria, when `issue_check_criterion` sets an already-set item, then nothing is written and no revision is bumped.
- Given a `non_ai` page, when `kb_update_section` is called, then it is refused exactly as `kb_update_page` is.

## Implementation Notes

## Spec Change Log

## Review Triage Log

| # | Finding | Verdict | Evidence | Route |
|---|---|---|---|---|
| VG1 | Section-link read/trash/KB checks untested | medium | Pre-verified gap: no test reaches `SectionPageContent` with an unreadable or trashed target | patch |
| VG2 | Tick creating a version untested | medium | Pre-verified: `TestCheckCriterion` compares versions only across the no-op | patch |
| VG3 | Issue stale fallback (section gone) untested | low | Pre-verified; direct test addition | patch |
| VG4 | "Expected behavior" alias untested | low | Pre-verified; one-line test | patch |
| VG5 | Unresolved `#` link loses label formatting, spurious title warning | low | Real (`link` warns before `resolvePending` falls back) but needs a formatted, titled, unresolved same-page link; fix adds deferred-warning state | reject |
| VG6 | UUID section link not scoped to the writer's workspace | false | Plain page links by UUID are not scoped either (pre-existing `resolve`); section links add a read check, so they are stricter | reject |
| BH1 | Personal paths in the spec | medium | Real (AGENTS.md); fix edits this spec, so outside triage; cleaned before commit | reject |
| BH2 | Spec "Never" clause vs `#heading` in whole writes | low | Owner decision 2 covers same-page links; fix edits the spec | reject |
| BH3/EC6 | GitHub slug anchors don't resolve | low | Owner chose heading text/path; slugs warn `unresolved_link`, so the agent sees it | reject |
| BH4 | Untouched unresolved links warn on every write | low | Real noise; owner chose warnings (6a); suppressing needs a diff against the old tree | reject |
| BH5 | Warning doesn't separate ambiguous from missing | low | Real; new code and plumbing for a rare case | reject |
| BH6 | One query and parse per section link | low | Real; pages rarely hold many heading links to one target | reject |
| BH7 | Helpers duplicated across kb and issues | low | Same pattern as the existing duplicated `fromMarkdown` (module boundaries); no divergence that changes behaviour today | reject |
| BH8 | Stale check wired two ways; dead `readsMarkdown` | low | Cosmetic | reject |
| BH9 | Inserted section's heading may differ from `section` | low | Needs an agent to send mismatched name and Markdown; fix adds a guard | reject |
| BH10 | `after` silently ignored when the section exists | medium | Verified: `updatePageSection` replaces when the section resolves, overwriting content the agent meant to keep | patch |
| BH11 | `splice` mutates `d` before validating | false | Every caller discards `d` on error; nothing observes the half-edited tree | reject |
| BH12 | `TaskError` details omit the failing refs | low | Items list is returned; rare multi-ref failures | reject |
| BH13 | `issue_check_criterion` result doesn't say what changed | low | Revision in the result shows whether it bumped | reject |
| BH14 | Schema allows `{}` items | false | Handler refuses with `validation` | reject |
| BH15 | No idempotent hint on the new tools | low | Cosmetic client hint | reject |
| BH16/EC3 | Standard-order insert may land in a nested container | low | Needs a standard heading nested in a quote or list in an issue; fix adds parent filtering | reject |
| BH17 | Missing MCP tests (ambiguous, after-exists, access) | low | after-exists and access covered by BH10/VG1 patches; ambiguity is covered at `doc` level | reject |
| BH18 | Spec/README gaps | low | Spec edits are out of triage; README lists the tools and `markdownHelp` explains links | reject |
| EC1 | Attachment from elsewhere on the page dropped from a section write | low | Real; needs an agent to move an attachment directive between sections; whole-page writes still keep it | reject |
| EC2 | Unresolved block-id or path ref appends a new issue section | medium | Verified: any `SectionError` that isn't ambiguous falls through to `InsertSection` | patch |
| EC4 | `after: End` in other case refused | low | Direct one-line correction | patch |
| EC7 | Unbounded `unresolved_link` warnings | low | Warnings deduplicate per href; content size already bounded | reject |
| EC8 | Deleting a section leaves same-page links to it without a warning | low | Real; rare; needs a whole-tree link walk | reject |
| EC9 | kb/issues package tests overstated | low | Scenarios are covered end to end in `adapter/mcp`; the permission gap is VG1 | reject |

## Design Notes

Numbers in `issue_check_criterion` count task items within `section` (default `Acceptance criteria`; whole description if absent) in document order, 1-based; text matches the item's plain text after whitespace collapse, case-insensitive. Standard issue order: Problem, Goal, Steps to reproduce, Expected behaviour, Acceptance criteria, Out of scope, Agent notes, Outcome.

## Verification

**Commands:**
- `go test ./internal/doc/... ./internal/kb/... ./internal/issues/... ./internal/adapter/mcp/...` -- expected: pass
- `scripts/dev.sh check` -- expected: all gates PASS
