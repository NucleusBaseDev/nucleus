---
title: 'Sort numbers in folder and page names as numbers'
type: bugfix
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '686462000fc5752885fa291231bb53fe052d2962'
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

**Problem:** Folders and pages are listed character by character, so "10 Release" comes before "2 Plan" (BEN-103).

**Approach:** One order for folder and page names, used by the server's queries (a SQLite collation, in the ORDER BY and in the cursor), its sorted lists and the web app. Numbers compare by value, case and accents are ignored at first, and ties end in the id. Both sides are tested against one file of examples. No schema change: the collation stays out of tables and indexes.

</intent-contract>

## Implementation Notes

- Oneshot: one comparison function on each side and a collation name in a few queries; the rest is tests.
- The worktree held the finished work of BEN-76 and BEN-104, as the brief says; nothing is committed here.
- `name_fold` ignores case only, not accents. The new order ignores accents first and uses them to break ties, as the web app did before.
- Names are read letter by letter in the collation: normalizing whole names made the tree of 10,000 accented names take 310 ms instead of 79 ms.
- Templates and skills sort folder by folder, no longer by the path as one string, so they match the tree.

## Plan Change Log

## Review Triage Log

## Verification

**Commands:**
- `go test ./internal/kb ./internal/store/sqlite ./internal/adapter/mcp ./internal/backup ./internal/archtest` -- expected: pass
- `cd web && npx vitest run --project unit src/data src/features` -- expected: pass

## Auto Run Result

Status: built

Folders, pages, templates and skills are listed with numbers by value on the server and in the web app, from one shared file of examples. Review: none, no lenses launched. The Go packages concerned, all web unit tests, and the templates and knowledge base browser specs passed. Residual risk: a page of a list now reads every name of its folder (about 15 ms for 10,000 pages in one folder on an Apple M4); measure on the reference host if such folders appear.
