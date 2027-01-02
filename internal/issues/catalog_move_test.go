package issues_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// issueEvents are the issue's activity rows, oldest first, without their
// ids and times.
func (c *claims) issueEvents(issueID string) []history.ItemEvent {
	c.t.Helper()
	claim := *c
	claim.issue.ID = issueID
	evs := claim.events()
	for i := range evs {
		evs[i].ID, evs[i].At, evs[i].UpdatedAt = "", time.Time{}, time.Time{}
	}
	return evs
}

// An issue moved because its status is deleted is as if someone had changed
// its status: the same times, claim, revision and history.
func TestDeletedStatusMovesLikeSetStatus(t *testing.T) {
	for _, tc := range []struct{ from, to string }{{"Review", "Done"}, {"Review", "In progress"}, {"Review", "Todo"}} {
		t.Run(tc.from+" to "+tc.to, func(t *testing.T) {
			c := newClaims(t)
			agent := agentNamed(machineA)
			twin := c.env.issue(c.project.ID, "Paint")
			moved := c.issue
			for _, i := range []issues.Issue{moved, twin} {
				c.issue = i
				c.mustAs(agent, issues.CmdSetStatus, map[string]any{"statusId": c.status(tc.from)})
				c.claim(agent, "branch-a")
			}
			c.clock = c.clock.Add(time.Hour)
			c.mustAs(person(), issues.CmdSetStatus, map[string]any{"statusId": c.status(tc.to)})
			_, err := c.dispatchAs(id(), issues.CmdDeleteStatus, map[string]any{"projectId": c.project.ID, "statusId": c.status(tc.from), "moveTo": c.status(tc.to)}, person())
			if err != nil {
				t.Fatal(err)
			}

			got, want := c.byKey(moved.Key).Issue, c.byKey(twin.Key).Issue
			if got.StatusID != c.status(tc.to) || got.Revision != want.Revision || !got.UpdatedAt.Equal(want.UpdatedAt) {
				t.Errorf("moved = %+v, want as %+v", got, want)
			}
			for what, pair := range map[string][2]any{
				"statusChangedAt": {got.StatusChangedAt, want.StatusChangedAt}, "doneAt": {got.DoneAt, want.DoneAt}, "claim": {got.Claim, want.Claim},
				"events": {c.issueEvents(moved.ID), c.issueEvents(twin.ID)},
			} {
				a, _ := json.Marshal(pair[0])
				b, _ := json.Marshal(pair[1])
				if string(a) != string(b) {
					t.Errorf("%s = %s, want %s", what, a, b)
				}
			}
			if slices.Contains(statusNames(c.list(c.project.ID)), tc.from) {
				t.Error("the status is still there")
			}
		})
	}
}

func TestDeletedStatusMovesTrashedIssues(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	review, todo := p.Statuses[3].ID, p.Statuses[1].ID
	live, trashed := e.issue(p.ID, "Live"), e.issue(p.ID, "Trashed")
	for _, i := range []issues.Issue{live, trashed} {
		e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": review})
	}
	var unit history.Trashed
	if err := json.Unmarshal(e.must(history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": trashed.ID}), &unit); err != nil {
		t.Fatal(err)
	}

	// Without a target, the refusal says what is in the way.
	_, err := e.dispatch(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": review})
	pe := reason(t, err, pipeline.CodeConflict, "in_use")
	if pe.Details["issues"] != 2 || pe.Details["trashed"] != 1 || !strings.Contains(pe.Message, "2 issues use this status (1 in the trash)") {
		t.Fatalf("refused %q %v", pe.Message, pe.Details)
	}

	e.must(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": review, "moveTo": todo})
	e.must(history.CmdRestoreWorkspaceItem, map[string]any{"workspaceId": e.ws, "itemKind": "issue", "itemId": trashed.ID, "trashUnitId": unit.TrashUnitID})
	for _, i := range []issues.Issue{live, trashed} {
		if got := e.byKey(i.Key).Issue.StatusID; got != todo {
			t.Errorf("%s is in %s, want Todo", i.Title, got)
		}
		if got := e.values(root, i.ID); !slices.Contains(got, "status: Review > Todo") {
			t.Errorf("%s tells %q", i.Title, got)
		}
	}
	// The project keeps its own entry, and no row names every issue.
	feed, _, err := history.NewReader(sqlite.NewHistoryStore(e.m)).Activity(t.Context(), root, e.org, e.ws, history.ActivityFilter{ItemKind: issues.KindProject}, "", 10)
	if err != nil || feed.Entries[0].Command != issues.CmdDeleteStatus || len(feed.Entries[0].Affected) != 1 {
		t.Fatalf("project's activity = %+v, %v", feed.Entries, err)
	}
}

func TestDeletedStatusTarget(t *testing.T) {
	e := newEnv(t)
	p, other := e.project("Build", "BLD"), e.project("Other", "OTH")
	review := p.Statuses[3].ID
	i := e.issue(p.ID, "Paint")
	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": review})
	for name, to := range map[string]string{"itself": review, "another project's": other.Statuses[1].ID, "unknown": id(), "a name": "Todo"} {
		t.Run(name, func(t *testing.T) {
			_, err := e.dispatch(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": review, "moveTo": to})
			pe := reason(t, err, pipeline.CodeValidation, "move_to")
			if valid, _ := pe.Details["valid"].([]map[string]any); len(valid) != 4 {
				t.Errorf("valid = %v", pe.Details["valid"])
			}
			if got := e.byKey(i.Key).Issue; got.StatusID != review {
				t.Errorf("refused, but moved to %s", got.StatusID)
			}
		})
	}
	// The last done status stays, whatever the target.
	_, err := e.dispatch(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": p.Statuses[4].ID, "moveTo": review})
	_ = reason(t, err, pipeline.CodeConflict, "last_done")
}

func TestDeletedTypeMovesIssues(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	task, bug := p.Types[0].ID, p.Types[1].ID
	a, b, other := e.issue(p.ID, "A"), e.issue(p.ID, "B"), e.issue(p.ID, "Feature")
	e.must(issues.CmdSetType, map[string]any{"issueId": other.ID, "typeId": p.Types[2].ID})
	e.must(issues.CmdDeleteType, map[string]any{"projectId": p.ID, "typeId": task, "moveTo": bug})
	for _, i := range []issues.Issue{a, b} {
		if got := e.byKey(i.Key).Issue; got.TypeID != bug || got.Revision != i.Revision+1 {
			t.Errorf("%s = %+v", i.Title, got)
		}
		if got := e.last(i.ID); got != "type: "+p.Types[0].Name+" > "+p.Types[1].Name {
			t.Errorf("%s tells %q", i.Title, got)
		}
	}
	if got := e.byKey(other.Key).Issue; got.TypeID != p.Types[2].ID {
		t.Errorf("another type's issue moved: %+v", got)
	}
}

// An agent's move keeps a version of each issue from before it, as its
// change of one issue does.
func TestAgentsDeletedStatusKeepsVersions(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	agent := access.AgentActor(root.UserID, "root", "Claude Code")
	agent.Root = true
	if _, err := e.dispatchAs(id(), issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": i.StatusID, "moveTo": p.Statuses[0].ID}, agent); err != nil {
		t.Fatal(err)
	}
	list, ok, err := history.NewReader(sqlite.NewHistoryStore(e.m)).Versions(t.Context(), root, e.org, "issue", i.ID, "", 10)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	kinds := map[string]int{}
	for _, v := range list.Versions {
		kinds[v.Kind]++
	}
	if want := map[string]int{history.KindPreWrite: 1, history.KindAgent: 1}; !maps.Equal(kinds, want) {
		t.Fatalf("versions = %v, want %v", kinds, want)
	}
}
