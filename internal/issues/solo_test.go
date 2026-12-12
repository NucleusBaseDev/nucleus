package issues_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

func TestSoloCreationAssignsEligibleCreator(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	uid := e.user("member", "org", e.org)
	grant := []access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}
	user := access.UserActor(uid).WithGrants(grant, nil)
	agent := access.AgentActor(uid, "member", "agent").WithGrants(grant, nil)
	e.must(org.CmdSetOrgMode, map[string]any{"mode": "solo"})
	for _, actor := range []access.Actor{user, agent} {
		issueID, commandID := id(), id()
		payload := map[string]any{"issueId": issueID, "projectId": p.ID, "title": "Assigned"}
		raw, err := e.dispatchAs(commandID, issues.CmdCreateIssue, payload, actor)
		if err != nil {
			t.Fatal(err)
		}
		if got := decodeIssue(t, raw); got.AssigneeID != uid {
			t.Fatalf("single assignee = %q", got.AssigneeID)
		}
		raw, err = e.dispatchAs(commandID, issues.CmdCreateIssue, payload, actor)
		if err != nil || decodeIssue(t, raw).AssigneeID != uid {
			t.Fatalf("replay: %s, %v", raw, err)
		}
		raw, err = e.dispatchAs(id(), issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{{"title": "One"}, {"title": "Two"}}}, actor)
		if err != nil {
			t.Fatal(err)
		}
		var result issues.IssuesCreated
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		for _, got := range result.Issues {
			if got.AssigneeID != uid {
				t.Fatalf("bulk assignee = %q", got.AssigneeID)
			}
		}
	}
	if got := e.issue(p.ID, "Root"); got.AssigneeID != "" {
		t.Fatalf("root assigned: %q", got.AssigneeID)
	}
	e.must(org.CmdSetOrgMode, map[string]any{"mode": "team"})
	raw, err := e.dispatchAs(id(), issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Team"}, user)
	if err != nil || decodeIssue(t, raw).AssigneeID != "" {
		t.Fatalf("team: %s, %v", raw, err)
	}
}

func TestSoloAgentInitialHistoryAndReplay(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	uid := e.user("member", "org", e.org)
	agent := access.AgentActor(uid, "member", "agent").WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, nil)
	e.must(org.CmdSetOrgMode, map[string]any{"mode": "solo"})
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil)
	r := history.NewReader(sqlite.NewHistoryStore(e.m))
	check := func(issueID string) {
		vs, ok, err := r.Versions(context.Background(), root, e.org, history.ItemIssue, issueID, "", 0)
		if err != nil || !ok || len(vs.Versions) != 1 {
			t.Fatalf("versions: %+v %v %v", vs, ok, err)
		}
		v, ok, err := r.Version(context.Background(), root, e.org, history.ItemIssue, issueID, vs.Versions[0].ID)
		if err != nil || !ok || v.Attributes[issues.AttrAssigneeID] != uid {
			t.Fatalf("initial version: %+v %v %v", v, ok, err)
		}
	}
	issueID, cmdID := id(), id()
	args := map[string]any{"issueId": issueID, "projectId": p.ID, "title": "Single"}
	for range 2 {
		if _, err := e.dispatchAs(cmdID, issues.CmdCreateIssue, args, agent); err != nil {
			t.Fatal(err)
		}
	}
	check(issueID)
	batchID := id()
	batch := map[string]any{"projectId": p.ID, "issues": []map[string]any{{"title": "One"}, {"title": "Two"}}}
	first, err := e.dispatchAs(batchID, issues.CmdCreateIssues, batch, agent)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.dispatchAs(batchID, issues.CmdCreateIssues, batch, agent)
	if err != nil || string(first) != string(again) {
		t.Fatalf("batch replay: %s %s %v", first, again, err)
	}
	var result issues.IssuesCreated
	if err := json.Unmarshal(first, &result); err != nil {
		t.Fatal(err)
	}
	for _, item := range result.Issues {
		check(item.ID)
	}
}
