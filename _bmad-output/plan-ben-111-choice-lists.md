---
title: 'BEN-111: store pick-one lists and finished choices'
type: feature
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '7fd09999379ecdd109a3f97011e1010448c9a4b1'
route: oneshot
route_source: pinned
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

**Problem:** Every checklist is a list of things to do. A page can't ask its reader to choose, and an agent can't tell whether the reader has finished choosing.

**Approach:** A task list gets an optional kind, choose one or choose any, written as a fence in Markdown. The server keeps a choose-one list at one tick at most. A page or issue holds one "done choosing" mark: who, when, and a digest that tells whether a choice changed since.

</intent-contract>

## Implementation Notes

- The baseline tree holds the uncommitted work of BEN-108, BEN-109 and BEN-110, as the owner's session expects. Nothing is committed here.
- Built in the session itself (oneshot): the harness allows a subagent only when the user asks for one, and the investigation was already done here.
- The kind is left out for things to do, so older trees and their Markdown keep their bytes.
- The rule of one tick is part of `doc.Validate`: every content write goes through it, so no writer needs its own check. There is no server-side merge; a stale write is refused, and a tick command works on the latest tree.
- `pipeline.ChoicesDone` is in pipeline because the store may not import `internal/shared`, and kb and issues may not import each other.
- `EXPERIENCE.md` and `DESIGN.md` were rewritten on main after this branch, so they are not edited here.

## Plan Change Log

## Review Triage Log

## Verification

**Commands:**
- `go test ./internal/... ./tools/apitypes/...` -- expected: pass
- `scripts/dev.sh go-lint` -- expected: no findings
- `npm run typecheck`, `npm run lint` and `npx vitest run src/editor src/data src/features/history` in `web` -- expected: pass
- `scripts/dev.sh e2e web/e2e/editing-layout.spec.ts` at the choose-one and read-mode tick tests -- expected: pass

## Auto Run Result

Status: built

- Summary: choice lists in the document model, Markdown and editor; the mark in both modules, the web API and MCP.
- Files: `internal/doc/choice.go`, `internal/pipeline/choices.go`, `internal/shared/choices.go`, `internal/{kb,issues}/choices.go`, `internal/store/sqlite/choices.go`, migration `0026_choices_done.sql`, `internal/adapter/mcp/choices.go`, `web/src/editor/schema/taskList.ts`, README, architecture and PRD.
- Review: none, no lenses launched.
- Not committed: the owner's session ships the batch.
