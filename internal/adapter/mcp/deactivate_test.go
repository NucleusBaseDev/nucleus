package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// member makes an account with a role on the organization and a token of theirs.
func (e *env) member(orgID, name string) (userID, token string) {
	e.t.Helper()
	userID = uuid.NewV7().String()
	e.exec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, ?, ?, 'x', '2026-11-28T00:00:00.000000000Z')`, userID, name, name)
	e.dispatch(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "org", "resourceId": orgID, "role": "editor"})
	token, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		e.t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"tokenId": uuid.NewV7().String(), "name": name, "tokenHash": hash, "prefixHint": hint})
	if _, err := e.d.Dispatch(context.Background(), pipeline.Envelope{
		CommandID: uuid.NewV7().String(), Name: org.CmdCreateAccessToken, Payload: payload, Actor: access.UserActor(userID),
	}); err != nil {
		e.t.Fatal(err)
	}
	return userID, token
}

// An agent connected when its user is deactivated can't make another call, and
// activating the user doesn't bring its token back. No tool deactivates anyone.
func TestDeactivatingStopsConnectedAgents(t *testing.T) {
	for _, rev := range revisions {
		t.Run(rev, func(t *testing.T) {
			e := newEnv(t)
			orgID, _ := e.createOrg("Acme")
			userID, token := e.member(orgID, "dana")
			cs := e.mustConnect(token, rev, "c")
			call(t, cs, nil)
			tools, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, tool := range tools.Tools {
				if strings.Contains(tool.Name, "user") || strings.Contains(tool.Name, "activate") {
					t.Errorf("tool %s manages accounts", tool.Name)
				}
			}
			for _, active := range []bool{false, true} {
				e.dispatch(org.CmdSetUserActive, map[string]any{"userId": userID, "active": active})
				if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_list"}); err == nil {
					t.Fatalf("active %v: the token still calls tools", active)
				}
				isBare401(t, fmt.Sprintf("active %v", active), e.callWith(token))
			}
		})
	}
}

// Agents aren't offered a deactivated person, can't assign to one, and still
// find and name what is theirs.
func TestAgentsSeeDeactivatedAssignees(t *testing.T) {
	e := newEnv(t)
	orgID, wsID := e.createOrg("Acme")
	projectID := e.createProject(orgID, wsID, "Build", "BLD")
	userID, _ := e.member(orgID, "dana")
	_, token := e.member(orgID, "ana")
	for _, title := range []string{"Paint", "Varnish"} {
		e.dispatch(issues.CmdCreateIssue, map[string]string{"orgId": orgID, "issueId": uuid.NewV7().String(), "projectId": projectID, "title": title})
	}
	cs := e.mustConnect(token, revisions[0], "c")
	use := func(tool string, args map[string]any) *sdk.CallToolResult {
		t.Helper()
		args["orgId"] = orgID
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		return res
	}
	if res := use("issue_set_assignee", map[string]any{"key": "BLD-1", "assignee": "dana"}); res.IsError {
		t.Fatalf("assign = %+v", res)
	}
	e.dispatch(org.CmdSetUserActive, map[string]any{"userId": userID, "active": false})

	type entry struct {
		Key, Assignee       string
		AssigneeDeactivated bool
	}
	type listing struct {
		Members []string
		Issues  []entry
		Groups  []struct {
			Value string
			Count int
		}
	}
	l := structured[listing](t, use("issue_list", map[string]any{"projectId": projectID, "assignee": []string{"dana"}, "group": "assignee"}))
	if fmt.Sprint(l.Members) != "[ana]" || fmt.Sprint(l.Issues) != "[{BLD-1 dana true}]" || !strings.Contains(fmt.Sprint(l.Groups), "{dana 1}") {
		t.Fatalf("list = %+v", l)
	}
	if got := structured[entry](t, use("issue_set_priority", map[string]any{"key": "BLD-1", "priority": "high"})); got != (entry{"BLD-1", "dana", true}) {
		t.Fatalf("another field = %+v", got)
	}
	if res := use("issue_set_assignee", map[string]any{"key": "BLD-2", "assignee": "dana"}); !res.IsError {
		t.Fatalf("assigned to a deactivated user: %+v", res)
	}
}
