package issues_test

import (
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// A replayed CreateIssues returns its first result and makes nothing; the
// issue ids come from the command id and the item index (AD-13).
func TestCreateIssuesReplay(t *testing.T) {
	e := newEnv(t)
	project := e.project("Build", "BLD").ID
	items := []map[string]any{{"title": "One"}, {"title": "Two", "markdown": "d"}}
	payload := map[string]any{"orgId": e.org, "projectId": project, "issues": items}
	command := id()
	run := func(commandID string, p map[string]any) (issues.IssuesCreated, error) {
		raw, err := e.dispatchAs(commandID, issues.CmdCreateIssues, p, root)
		var out issues.IssuesCreated
		if err == nil {
			err = json.Unmarshal(raw, &out)
		}
		return out, err
	}
	first, err := run(command, payload)
	if err != nil {
		t.Fatal(err)
	}
	again, err := run(command, payload)
	if err != nil || len(again.Issues) != 2 || again.Issues[0].ID != first.Issues[0].ID || again.Issues[1].Key != first.Issues[1].Key {
		t.Fatalf("replay = %+v %v", again, err)
	}
	if first.Issues[0].Key != "BLD-1" || first.Issues[1].Key != "BLD-2" || first.Issues[0].ID == first.Issues[1].ID ||
		first.Issues[1].ContentRevision != 1 || first.Issues[1].Revision != 1 {
		t.Errorf("first = %+v", first)
	}
	// Another command makes other issues, numbered on.
	other, err := run(id(), payload)
	if err != nil || other.Issues[0].Key != "BLD-3" || other.Issues[0].ID == first.Issues[0].ID {
		t.Fatalf("second command = %+v %v", other, err)
	}
	// A different payload under the first id is refused.
	items[0]["title"] = "Changed"
	if _, err := run(command, payload); pipeline.AsError(err).Code != pipeline.CodeValidation {
		t.Errorf("mismatch = %v", err)
	}
	// Items sharing a client id are refused.
	_, err = run(id(), map[string]any{"orgId": e.org, "projectId": project,
		"issues": []map[string]any{{"clientId": "a", "title": "x"}, {"clientId": "a", "title": "y"}}})
	if pe := pipeline.AsError(err); pe == nil || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != "client_id" {
		t.Errorf("duplicate client id = %v", err)
	}
}

// A status or type is named by id or name; a description is a tree or
// Markdown, not both.
func TestNamedStatusAndType(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := decodeIssue(t, e.must(issues.CmdCreateIssue, map[string]any{
		"issueId": id(), "projectId": p.ID, "title": "t", "status": "  in   PROGRESS ", "type": p.Types[2].ID,
	}))
	if i.StatusID != p.Statuses[2].ID || i.TypeID != p.Types[2].ID {
		t.Errorf("created = %+v", i)
	}
	got := decodeIssue(t, e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "done"}))
	if got.StatusID != p.Statuses[4].ID || got.DoneAt == nil {
		t.Errorf("done = %+v", got)
	}
	for what, c := range map[string]struct {
		cmd     string
		payload map[string]any
		reason  string
	}{
		"both statuses": {issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "done", "statusId": p.Statuses[0].ID}, "status"},
		"no status":     {issues.CmdSetStatus, map[string]any{"issueId": i.ID}, "status"},
		"both on create": {issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "t",
			"type": "Bug", "typeId": p.Types[0].ID}, "type"},
		"both descriptions": {issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "t",
			"markdown": "a", "description": map[string]any{"schemaVersion": 1, "content": []any{}}}, "content"},
		"neither on update": {issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 1}, "content"},
	} {
		_, err := e.dispatch(c.cmd, c.payload)
		if pe := pipeline.AsError(err); pe == nil || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != c.reason {
			t.Errorf("%s = %v", what, err)
		}
	}
}
