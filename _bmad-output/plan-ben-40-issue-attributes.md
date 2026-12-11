---
title: 'Issue assignee, labels and due date (tasks 20–23)'
type: feature
ticket: 'BEN-40'
created: '2026-12-11'
status: built
baseline_revision: '5c0de262cedec86a2a01953b8db70d4639262bb9'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Traces:** FR-41; Nucleus issues BEN-40, FEN-60, BEN-41, FEN-61, BEN-42, FEN-62, FEN-63

**Problem:** Issues have no assignee, no labels on them and no due date, so Today (task 31), filters (task 27) and the board cannot work, and the sidebar shows a placeholder "Unassigned".

**Approach:** Three new issue field commands (assignee, labels, due date), stored on the issue in the org file, versioned and in activity like priority. Project members come from instance grants (org, the project's workspace, the project; root and deactivated users excluded). The web sidebar and list show and edit them with filterable pickers opened by click or by A, L and D.

## Boundaries & Constraints

**Always:**
- Field commands follow AD-12: last write wins, never `stale_revision`, Editor role, bump revision, versioned (AD-11) and in activity (`changedFields` `assignee`, `labels`, `dueDate`).
- An assignee who is not a project member, a label outside the project's set, and a due date not `YYYY-MM-DD` (real calendar date) are refused as `validation` with `details.reason` and `details.valid` where a list exists.
- Due dates are calendar dates: stored and sent as `YYYY-MM-DD`, shown with `Intl.DateTimeFormat` in UTC so they never shift with the time zone.
- Deleting a project label removes it from every issue (FR-45).
- The `issues` module never imports `org`; members are read through its own port and store.
- UI keeps the `DESIGN.md` tokens; pickers are keyboard operable; sidebar order Assignee, Status, Type, Priority, Labels, Due date (EXPERIENCE Attribute sidebar). Single keys never fire while typing (existing `useShortcuts`).

**Never:**
- Sub-issues, links, board, filters, comments, custom attributes (commits 2–4).
- Assignee, labels or due date in `issue_create` / bulk create (not in the ACs).
- The personal single-key shortcut switch (task 37); FEN-63 only respects it once it exists.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| BEN-40 | Assign a member | `issues.SetAssignee {assignee: "vipin"}` or `{assigneeId}` | issue `assigneeId` set; `issue_get` shows `assignee: "vipin"` | — |
| BEN-40 | Non-member / root | username without a grant on the org, workspace or project | refused | `validation`, reason `assignee`, `valid` = member usernames |
| BEN-40 | Clear | `{assignee: ""}` and no id | assignee cleared | — |
| BEN-41 | Add and remove | `issues.ChangeLabels {add: ["Bug"], remove: ["UI"]}` (names or ids) | labels updated in one write; unknown in remove ignored only if not on the issue | unknown label: `validation`, reason `label`, `valid` = project label names |
| BEN-41 | Label deleted | project label deleted | gone from every issue | — |
| BEN-42 | Set / clear | `issues.SetDueDate {dueDate: "2026-12-31"}` / `""` | stored date / cleared | `2026-02-30`, `31/12/2026`, times: `validation`, reason `due_date` |
| FEN-62 | Overdue | due before the user's local today, status not in a done category | marked overdue in list and sidebar | — |

</frozen-after-approval>

## Code Map

- `internal/store/sqlite/migrations/org/0015_issue_fields.sql` -- new: `issue.assignee_id TEXT`, `issue.due_date TEXT` (CHECK length 10), table `issue_label (org_id, issue_id, label_id, PRIMARY KEY(issue_id,label_id))` + index on label_id.
- `internal/issues/issues.go` -- `Issue` gains `AssigneeID`, `AssigneeName` (reads only), `LabelIDs []string`, `DueDate`; `Member{UserID, Username}`; Port gains `ProjectMembers`, `SetAssignee`, `SetLabels(id, add, remove)`, `SetDueDate`; Store gains `ProjectMembers`, `Usernames`. Command consts.
- `internal/issues/commands.go` -- register + handlers `setAssignee`, `changeLabels`, `setDueDate`, modelled on `setType`/`setPriority` (lines ~700–810). Reuse `sameName`, `invalid`, `liveIssue`, `c.changed`.
- `internal/issues/catalog.go` -- label delete: also clear `issue_label` rows (via store `DeleteCatalog`).
- `internal/issues/versions.go` -- snapshot `assigneeId`, `labelIds`, `dueDate`; restore emits SetAssignee / ChangeLabels (diff) / SetDueDate; old snapshots without keys untouched.
- `internal/issues/reader.go` -- `IssueList` and `IssueView` gain `Members []Member` and `Labels` (view); fill `AssigneeName` from members/usernames.
- `internal/store/sqlite/issues.go` -- `issueCols` adds `assignee_id`, `due_date`, label ids subquery (`group_concat` ordered by label name); setters; `ProjectMembers` via `m.Read(InstanceFile)` on `grants JOIN users` filtered to org grant, workspace grant on the project's workspace, project grant; port factory keeps `*Manager`.
- `internal/store/sqlite/catalog.go` -- label delete removes `issue_label` rows.
- `internal/history/activity.go` -- `changedFields` for the three commands.
- `internal/adapter/mcp/issues.go` -- issue JSON adds `assignee` (username), `labels` (names), `dueDate`; tools `issue_set_assignee`, `issue_change_labels` (add/remove arrays), `issue_set_due_date`; `project_members` list (or members in `issue_list`).
- `internal/adapter/mcp/matrix_test.go`, `tools_test.go` -- new tools in the role matrix and tool list.
- `web/src/data/client.ts` -- `IssueJSON` fields, `MemberJSON`, list/view `members`.
- `web/src/data/issues.ts` -- `IssueField` adds `assignee | labels | dueDate`; `setAssignee`, `changeLabels`, `setDueDate` via the existing `field()` registry; error copy for the new reasons; project row keeps `members`.
- `web/src/data/activity.ts` -- FIELD_WORDS for `assignee`, `dueDate`.
- `web/src/features/issues/FilterPicker.tsx` -- new: popover combobox (input + listbox), single or multi select, type to filter, ↑↓ Enter Esc.
- `web/src/features/issues/DuePicker.tsx` -- new: popover with `<input type="date">`, Clear; `web/src/ui/dates.ts` formatting + overdue.
- `web/src/features/issues/IssueScreen.tsx` -- `Picker` adds `assignee | labels | due`; shortcuts `a`, `l`, `d`; Attributes renders Assignee first, Labels and Due date after Priority; chips on phone; hint `A S T P L D`.
- `web/src/features/issues/ProjectScreen.tsx` -- list row shows assignee initial, label dots/chips, due date (overdue mark); A, L, P on a focused row open that row's picker.
- `web/src/features/issues/issues.css` -- styles with DESIGN tokens.
- `web/e2e/attributes.spec.ts` -- new e2e; `tools/dev/shots` unaffected.
- Docs: `EXPERIENCE.md` (keys A/L/D, E12 resolved), PRD FR-41 "Built" note, README MCP tool list.

## Tasks & Acceptance

**Execution:**
- [x] migration 0015 + store columns, setters, members, usernames, label delete cleanup
- [x] issues module: types, port, commands, versions, reader; unit tests for the matrix rows
- [x] activity field names; MCP tools and JSON; matrix/tool tests
- [x] web data layer: types, commands, optimistic fields, error copy, activity words
- [x] FilterPicker, DuePicker, date utils (+ unit tests)
- [x] IssueScreen sidebar and chips, shortcuts A/L/D; ProjectScreen row display and row pickers A/L/P
- [x] e2e spec for assign / labels / due date / keys / overdue / refusal; docs

**Acceptance Criteria:**
- WHEN an editor picks an assignee, labels or a due date in the sidebar, the list and the issue view shall show it at once and keep it after reload.
- WHEN a focused list row or the open issue receives A, L or P (D on the issue), the matching picker shall open; WHILE focus is in a text field or the editor, they shall not.
- WHEN a read-only user opens an issue, the attributes shall show without pickers.

## Design Notes

- Labels use one command with `add`/`remove` lists so a board move (commit 3, "replace A with B") is one write and concurrent adds from two clients don't erase each other.
- Members ride with the issue list and view responses (no extra request); the reader resolves `assigneeName` for assignees who are no longer members through `Usernames`, so a removed member still shows by name.
- List row pickers reuse the sidebar pickers anchored to the row; P on a row reuses `PickerMenu` for priority.

## Verification

**Commands:**
- `go test ./internal/issues/... ./internal/store/... ./internal/adapter/... ./internal/archtest/...` -- pass
- `cd web && npx vitest run src/data src/features/issues src/ui` -- pass
- `scripts/dev.sh e2e web/e2e/attributes.spec.ts` -- pass
- `scripts/dev.sh check` -- every gate passes

## Review Triage Log

Pass 1 (quick): medium 2, low 4 (1 patched, 2 rejected), false 1.

| Finding | Verdict | Route | Evidence |
|---|---|---|---|
| Version compare omits assignee/labels/due | medium | patch | `current.attributes` in IssueScreen lacks the keys; PageDiff shows shared keys only |
| Issue atoms differ from DESIGN.md | medium | patch | DESIGN §Issue atoms: 6px dot, dashed unassigned, mono due in `<time>`, no `title` tooltips |
| No-op picker choice queues a write | low | patch | FilterPicker `pick` calls setAssignee/setPriority unconditionally; one-line guard |
| One deleted label fails whole label restore | low | reject | needs a label deleted after the version; fix adds branching to restore |
| Same assignee by username of a former member refused | low | reject | rare; id form works; fix needs a username lookup |
| Phone chip test hides chips | false | reject | "fits" assertion needs a fitting row; six chips cannot fit at phone width |
