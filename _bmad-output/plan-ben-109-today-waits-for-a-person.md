---
title: 'BEN-109: give Today what waits for a person'
type: feature
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '7fd09999379ecdd109a3f97011e1010448c9a4b1'
route: full
route_source: auto
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: [AGENTS.md, .agents/skills/nucleus-go/SKILL.md, .agents/skills/nucleus-db/SKILL.md, .agents/skills/nucleus-test/SKILL.md, .agents/skills/nucleus-web/SKILL.md]
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** Today lists only issues assigned to the user and due by now. No issue has a due date or an assignee, so it always says "All clear", while agents work and issues wait for the owner.

**Approach:** A **Waits for a person** switch per status, and three more groups in the Today read: Needs you, Agents at work, and Changed since you last looked. The server keeps each user's visits per workspace; an explicit command records one.

## Boundaries & Constraints

**Always:** Access is applied before counting. An issue is in one group: due, then Needs you, then Agents at work, then Changed. The switch starts off everywhere and needs the right to rename a status. The existing fields and cursors of the read keep their meaning.

**Never:** Edit `0001_0022_v1.sql` or 0023. Turn the switch on, or match status names. Move a visit on a read, or for an agent. Change how the Today screen looks (FEN-319). Let `issues` import `history`.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| 1 | Switch | Admin turns it on, off, on again | Status reads say so; the project's revision moves only on a change | Editor: `forbidden`; done status: `validation`, reason `done` |
| 2 | Waiting, assigned | Status waits | Only its assignee sees it under Needs you | None |
| 3 | Waiting, unassigned | Status waits | Everyone who can edit the project; not a reader | None |
| 4 | Claimed | Open issue | Under Agents at work with the claim, for everyone who can read it | None |
| 5 | First read, no visit | No row | Changes of the last 24 hours; nothing written | None |
| 6 | Open again | Up to and including 30 minutes since the last opening | Baseline stays, opening time moves | None |
| 7 | Open again | More than 30 minutes | Baseline is the previous opening | None |
| 8 | Own change | Actor kind `user`, same user | Not under Changed; the same user's agent is | None |
| 9 | Trashed item, KB off, unreadable item | Changed since | In no list and no count | None |
| 10 | Cursor of a group | `nextCursor` of any group | That group goes on; the others are null | Another scope's: `validation`, reason `cursor` |

</intent-contract>

## Code Map

- `internal/issues/today.go` -- the read; cursor of the due list
- `internal/issues/catalog.go`, `internal/store/sqlite/catalog.go` -- statuses and their commands
- `internal/history/`, `internal/store/sqlite/activity.go` -- activity; owns "what changed"
- `internal/adapter/http/issues.go`, `internal/adapter/mcp/issue_list.go`, `comments.go` -- adapters bind history to issues, as for the timeline
- `internal/store/sqlite/trash.go` -- permanent delete of a workspace
- `web/src/features/today`, `web/src/data/today.ts` -- the screen and its query

## Tasks & Acceptance

**Execution:**
- [x] `internal/store/sqlite/migrations/org/0024_today.sql` -- the switch, the visits, indexes
- [x] `internal/issues`, `internal/history`, `internal/store/sqlite` -- commands, groups, queries, tests with a fixed clock
- [x] `internal/adapter/mcp`, `internal/adapter/http` -- tool, read, types, matrix
- [x] `web/src` -- record the visit when the screen opens
- [x] latency guard on 50,000 issues and 10,000 pages
- [x] `README.md`, architecture, PRD

**Acceptance Criteria:**
- WHEN a client reads Today, the system shall return the four groups with counts, limited to what the user may read.
- WHEN the Today screen refetches, the system shall not move the visit.
- WHEN an agent calls `issue_today`, the system shall return the same groups and leave the visit alone.
- WHEN Today is read in a big organization, the system shall answer within 100 ms at p95, or the register says so.

## Implementation Notes

- The builder wrote the code itself instead of handing the plan to another subagent: it had already read the code, and is itself the subagent for this issue.
- At most the newest 2,000 changes per workspace are read, not 5,000: it halves the read's cost, and nobody looks through more.

## Plan Change Log

## Review Triage Log

## Design Notes

- One light query finds the due, waiting and claimed issues; Go sorts them into groups and counts them; full rows are read only for the page.
- `affected` names every item a command changed, so the issues of one bulk create each count as changed.

## Verification

**Commands:**
- `go test ./internal/... ./cmd/...` -- expected: all pass
- `scripts/dev.sh go-lint` and `scripts/dev.sh api-types --check` -- expected: clean
- `cd web && npx vitest run --project unit src/data src/App.test.tsx src/features/today && npx tsc -b` -- expected: pass
- `scripts/dev.sh e2e web/e2e/today.spec.ts` -- expected: pass

## Auto Run Result

Status: built

The switch, the visits and the four groups are stored, decided and read by the API and MCP; the Today screen looks as before and records a visit when it opens. Review was off (`none`): `nucleus-reviewer` reviews the batch. Nothing is committed. Today of 50,000 issues and 10,000 pages took p50 32 ms and p95 49 ms on a loaded development machine, so it needs no line in the latency register; the reference host was not measured.
