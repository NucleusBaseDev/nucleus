---
title: 'BEN-108: an issue''s claim as a real field'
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
context: [AGENTS.md, .agents/skills/nucleus-go/SKILL.md, .agents/skills/nucleus-db/SKILL.md, .agents/skills/nucleus-test/SKILL.md]
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** "Claimed by" is a workspace text attribute. Nucleus can't tell how old a claim is, or stop a second agent from taking an issue that another one works on.

**Approach:** Store a claim per issue (holder, place, time, the holder's last write), set and cleared by two commands and two MCP tools. Each agent names itself with a `Nucleus-Agent` header, because both computers share a token.

## Boundaries & Constraints

**Always:** The claim is decided in the write transaction. The identifier is a self-reported label and gives no rights. Quiet means that the holder hasn't written to the issue for 12 hours, exactly 12 included. Old texts are converted without changing or deleting anything.

**Never:** Edit `0001_0022_v1.sql`. Bump the issue's revision or updated time only to track the holder's activity. Show claims on Today or board cards. Delete the old attribute.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| 1 | Claim | Free, open issue | Holder, place, time, `quiet: false` | None |
| 2 | Renew | Same holder, same or unnamed place | Claim time kept, activity refreshed | None |
| 3 | Second claim | Held by another identifier, or the same one elsewhere | Nothing changes | `conflict`, reason `claimed`, with the claim |
| 4 | Agent takeover | `takeOver`, holder silent for 12 h | New holder | Under 12 h: as 3 |
| 5 | Person takeover or release | Any claim they may edit | New holder, or none | None |
| 6 | Release by an agent | Its own identifier, any place | No claim | Another's: as 3 |
| 7 | Done status | Any path, a restore included | No claim | A claim on a done issue: `conflict`, reason `done` |
| 8 | Holder writes | Same user and identifier, or none given | Activity moves, no extra revision | None |
| 9 | Old text | Odd or empty text, no attribute | Whole text as the identifier, or no claim | Never fails |

</intent-contract>

## Code Map

- `internal/access/access.go`, `internal/shared/label.go` -- `Actor.Agent`, `CleanAgent`
- `internal/pipeline/dispatch.go`, `written.go` -- keep the identifier on a refreshed actor; the step told of each write to an item
- `internal/issues/claim.go` -- the claim, its rules, commands and port
- `internal/issues/status.go` -- the only place that changes an issue's status
- `internal/store/sqlite/claims.go`, `claims_migration.go`, `migrations/org/0023_issue_claim.sql` -- storage and conversion
- `internal/store/sqlite/trash.go`, `workspace_trash.go` -- permanent deletes
- `internal/adapter/mcp/issue_claim.go`, `auth.go`, `tools.go`, `issue_list.go` -- tools, header, filter
- `web/src/data/comments.ts`, `activity.ts` -- activity wording

## Tasks & Acceptance

**Execution:**
- [x] `internal/access`, `internal/pipeline` -- carry the identifier; add the written step
- [x] `internal/store/sqlite` -- table, conversion, reads, writes, purges
- [x] `internal/issues` -- commands, rules, filter, tests with a fixed clock
- [x] `internal/adapter/mcp`, `internal/adapter/http` -- tools, header, filter, types, matrix
- [x] `web/src` -- wording, generated types
- [x] `README.md`, architecture, PRD -- tools, header, schema

**Acceptance Criteria:**
- WHEN an MCP client reads an issue or a list, the system shall return the claim with holder, place, time and quiet.
- WHEN two agents share a token, the system shall tell them apart by their identifiers.
- WHEN two claims arrive at once, the system shall give the issue to one and refuse the other.
- WHEN `issue_list` is given `claimed`, the system shall list only claimed, or only unclaimed, issues.

## Implementation Notes

- The builder wrote the code itself instead of handing the plan to another subagent: it had already read the code, and is itself the subagent for this issue.

- `mcp` and `store` may not import `access` (the module dependency diagram), so the cleaning of the identifier is in `internal/shared/label.go`, and `issues` passes it on to the store.

## Plan Change Log

## Review Triage Log

## Design Notes

- The last write is tracked by a pipeline step told of the command's target and every item it affects. `Affects` alone misses a file upload and a write that changed nothing.
- Only a place that is named on both sides and differs makes the same identifier another holder.

## Verification

**Commands:**
- `go test ./internal/access/... ./internal/pipeline/... ./internal/issues/... ./internal/history/... ./internal/store/sqlite/... ./internal/adapter/... ./internal/archtest/...` -- expected: all pass
- `scripts/dev.sh go-lint` and `scripts/dev.sh api-types --check` -- expected: clean

## Auto Run Result

Status: built

An issue's claim is stored, decided in the write transaction, read by the API and MCP, and made from the old texts by migration 0023. Review was off (`none`): `nucleus-reviewer` reviews the batch. Nothing is committed. Go tests for `./internal/...`, the unit tests of `web/src/data`, the web type check and both linters pass. No browser spec was run, because no screen changed.
