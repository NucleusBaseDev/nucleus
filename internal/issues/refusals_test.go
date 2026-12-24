package issues_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The tests in this file give a command everything wrong at once and put one
// thing right at a time, so they pin which refusal a client gets first.

// step is the refusal expected now, and what to change in the payload to get
// past it. A nil value is sent as null, which reads as left out.
type step struct {
	code    pipeline.Code
	reason  string
	message string
	fix     map[string]any
}

// refusals runs the steps and returns the result of the payload that is right
// at last.
func (e *env) refusals(t *testing.T, cmd string, payload map[string]any, steps []step) json.RawMessage {
	t.Helper()
	for k, s := range steps {
		_, err := e.dispatch(cmd, payload)
		pe := pipeline.AsError(err)
		if pe == nil {
			t.Fatalf("step %d: accepted, want %q", k, s.message)
		}
		got, _ := pe.Details["reason"].(string)
		if pe.Code != s.code || got != s.reason || pe.Message != s.message {
			t.Fatalf("step %d: %s, %q, %q; want %s, %q, %q", k, pe.Code, got, pe.Message, s.code, s.reason, s.message)
		}
		maps.Copy(payload, s.fix)
	}
	return e.must(cmd, payload)
}

// bigHTML is a tree whose one HTML block is over the size limit.
func bigHTML() map[string]any {
	d := docOf("x")
	d["content"] = []any{map[string]any{"type": "htmlBlock",
		"attrs":   map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": strings.Repeat("a", 600<<10)}}}}
	return d
}

var badTree = map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "nope"}}}

func TestCreateIssueRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	other := e.issue(e.project("Other", "OTH").ID, "Theirs")
	raw := e.refusals(t, issues.CmdCreateIssue, map[string]any{
		"issueId": "x", "projectId": "x", "title": " ", "statusId": "gone", "status": "Nope", "typeId": "gone", "type": "Nope",
		"priority": "soon", "description": badTree, "markdown": "a", "parent": "BLD-99", "today": true,
	}, []step{
		{"validation", "issueId", "issueId must be a lowercase UUIDv7", map[string]any{"issueId": other.ID}},
		{"validation", "projectId", "projectId must be a lowercase UUIDv7", map[string]any{"projectId": id()}},
		{"validation", "title_empty", "title is empty", map[string]any{"title": " Paint "}},
		{"validation", "status", "give status or statusId, not both", map[string]any{"statusId": nil}},
		{"validation", "type", "give type or typeId, not both", map[string]any{"typeId": nil}},
		{"validation", "priority", `priority "soon" is not one of none, low, medium, high, urgent`, map[string]any{"priority": "HIGH"}},
		{"validation", "content", "give a description tree or markdown, not both", map[string]any{"markdown": nil}},
		{"validation", "content", `content: unknown type "nope"`, map[string]any{"description": bigHTML()}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"issueId": id()}},
		{"not_found", "", "project not found", map[string]any{"projectId": p.ID}},
		{"validation", "status", `status "Nope" is not a status of this project`, map[string]any{"status": nil, "statusId": "gone"}},
		{"validation", "status", `statusId "gone" is not a status of this project`, map[string]any{"statusId": p.Statuses[4].ID}},
		{"validation", "type", `type "Nope" is not a type of this project`, map[string]any{"type": nil, "typeId": "gone"}},
		{"validation", "type", `typeId "gone" is not a type of this project`, map[string]any{"typeId": p.Types[1].ID}},
		{"not_found", "parent", "parent issue BLD-99 not found", map[string]any{"parent": other.Key}},
		{"validation", "parent_project", "the parent must be an issue of the same project", map[string]any{"parent": " "}},
		{"validation", "assignee", "creator is not a project member", map[string]any{"today": false}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"description": docOf("Blue")}},
	})
	got := decodeIssue(t, raw)
	// No refused create took a number, and one created as done is dated.
	if got.Key != "BLD-1" || got.Title != "Paint" || got.StatusID != p.Statuses[4].ID || got.TypeID != p.Types[1].ID ||
		got.Priority != issues.PriorityHigh || got.DoneAt == nil || !got.DoneAt.Equal(got.CreatedAt) || got.ParentID != "" {
		t.Fatalf("created = %+v", got)
	}
}

// A create repeated by another command answers with the issue as it is: only
// the ids and the title are checked again.
func TestCreateIssueAgainSkipsTheOtherChecks(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	again := map[string]any{"issueId": i.ID, "projectId": p.ID, "title": "Other", "priority": "soon", "status": "Nope", "statusId": "gone"}
	if got := decodeIssue(t, e.must(issues.CmdCreateIssue, again)); got.Title != "Paint" || got.Revision != i.Revision {
		t.Fatalf("again = %+v", got)
	}
	again["title"] = ""
	_, err := e.dispatch(issues.CmdCreateIssue, again)
	_ = reason(t, err, pipeline.CodeValidation, "title_empty")
}

func TestCreateProjectRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	good := id()
	raw := e.refusals(t, issues.CmdCreateProject, map[string]any{"projectId": "x", "workspaceId": "x", "name": " ", "keyPrefix": "b"}, []step{
		{"validation", "projectId", "projectId must be a lowercase UUIDv7", map[string]any{"projectId": p.ID}},
		{"validation", "workspaceId", "workspaceId must be a lowercase UUIDv7", map[string]any{"workspaceId": id()}},
		{"validation", "name_empty", "name is empty", map[string]any{"name": " Bridge "}},
		{"validation", "prefix_invalid", "keyPrefix must be 2–10 characters of A–Z and 0–9, starting with a letter", map[string]any{"keyPrefix": "BLD"}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"projectId": good}},
		{"not_found", "", "workspace not found", map[string]any{"workspaceId": e.ws}},
		{"conflict", "prefix_taken", "the key prefix BLD is already used in this organization", map[string]any{"keyPrefix": "BRG"}},
	})
	var got issues.ProjectResult
	if err := json.Unmarshal(raw, &got); err != nil || got.ID != good || got.Name != "Bridge" || got.KeyPrefix != "BRG" {
		t.Fatalf("created = %+v, %v", got.Project, err)
	}
}

func TestCreateIssuesRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	long := strings.Repeat("c", issues.MaxClientIDLen+1)
	item := func(client, title string) map[string]any { return map[string]any{"clientId": client, "title": title} }
	payload := map[string]any{"projectId": "x", "issues": []any{}}
	e.refusals(t, issues.CmdCreateIssues, payload, []step{
		{"validation", "projectId", "projectId must be a lowercase UUIDv7", map[string]any{"projectId": id()}},
		{"validation", "issues_empty", "give at least one issue", map[string]any{"issues": make([]map[string]any, issues.MaxBatch+1)}},
		{"too_large", "batch", "101 issues are over the limit of 100", map[string]any{"issues": []any{item("a", ""), item("a", ""), item(long, "")}}},
		{"validation", "client_id", "items 0 and 1 have the same clientId", map[string]any{"issues": []any{item("a", ""), item("", ""), item(long, "")}}},
		{"validation", "client_id", "clientId of item 2 is over 200 characters", map[string]any{"issues": []any{item("a", ""), item("", "Fine"), item("c", "")}}},
		{"not_found", "", "project not found", map[string]any{"projectId": p.ID}},
		{"validation", "items", "2 of 3 issues were refused, so none was created", map[string]any{"issues": []any{item("a", "One"), item("", "Two")}}},
	})
	// Every refused item is named, with its client id when it has one.
	_, err := e.dispatch(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []any{
		item("a", ""), item("", "Fine"), map[string]any{"title": "T", "priority": "soon"}, item("d", "T"),
	}})
	b, _ := json.Marshal(reason(t, err, pipeline.CodeValidation, "items").Details["items"])
	want := `[{"clientId":"a","code":"validation","details":{"reason":"title_empty"},"index":0,"message":"title is empty"},` +
		`{"code":"validation","details":{"reason":"priority","valid":["none","low","medium","high","urgent"]},"index":2,` +
		`"message":"priority \"soon\" is not one of none, low, medium, high, urgent"}]`
	if string(b) != want {
		t.Fatalf("items = %s", b)
	}
}

func TestChangeLabelsRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	bug, ui := e.label(p.ID, "Bug"), e.label(p.ID, "UI")
	i := e.issue(p.ID, "Paint")
	e.must(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "add": []string{bug}})
	raw := e.refusals(t, issues.CmdChangeLabels, map[string]any{"issueId": "x"}, []step{
		{"validation", "issueId", "issueId must be a lowercase UUIDv7", map[string]any{"issueId": id()}},
		{"validation", "labels", "give labels to add or remove", map[string]any{"add": make([]string, issues.MaxLabelChange+1)}},
		{"validation", "labels", "add or remove at most 100 labels at once", map[string]any{"add": []string{"Bug", "Nope"}, "remove": []string{"bug", "Bug", "Nope"}}},
		{"not_found", "", "issue not found", map[string]any{"issueId": i.ID}},
		{"validation", "labels", `label "Bug" is both added and removed`, map[string]any{"add": []string{"Nope", "Bug"}}},
		{"validation", "label", `label "Nope" is not one of this project's`, map[string]any{"add": []string{"UI", ui}}},
	})
	if got := decodeIssue(t, raw); len(got.LabelIDs) != 1 || got.LabelIDs[0] != ui {
		t.Fatalf("labels = %v", got.LabelIDs)
	}
	// A label not on the issue counts as already removed, so adding it stands.
	raw = e.must(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "add": []string{"Bug"}, "remove": []string{"Bug"}})
	if got := decodeIssue(t, raw); len(got.LabelIDs) != 2 {
		t.Fatalf("labels = %v", got.LabelIDs)
	}
}

func TestAddCommentRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i, j := e.issue(p.ID, "Paint"), e.issue(p.ID, "Sand")
	old, err := e.comment(root, j.ID, "Earlier")
	if err != nil {
		t.Fatal(err)
	}
	good := id()
	raw := e.refusals(t, issues.CmdAddComment, map[string]any{"issueId": "x", "commentId": "x", "content": badTree, "markdown": "a"}, []step{
		{"validation", "issueId", "issueId must be a lowercase UUIDv7", map[string]any{"issueId": id()}},
		{"validation", "commentId", "commentId must be a lowercase UUIDv7", map[string]any{"commentId": old.ID}},
		{"validation", "comment", "give content or markdown, not both", map[string]any{"content": nil, "markdown": nil}},
		{"validation", "comment", "content or markdown is required", map[string]any{"content": badTree}},
		{"not_found", "", "issue not found", map[string]any{"issueId": i.ID}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"commentId": good}},
		{"validation", "content", `content: unknown type "nope"`, map[string]any{"content": bigHTML()}},
		{"too_large", "", "comment is over 262144 bytes", map[string]any{"content": map[string]any{"schemaVersion": 1, "content": []any{}}}},
		{"validation", "comment", "the comment is empty", map[string]any{"content": docOf("Blue")}},
	})
	var got issues.CommentAdded
	if err := json.Unmarshal(raw, &got); err != nil || got.ID != good || got.ActorKind != "user" || got.IssueRevision != i.Revision+1 {
		t.Fatalf("added = %+v, %v", got, err)
	}
	// The same comment again is the earlier one, even once it is in the trash.
	e.must(issues.CmdTrashComment, map[string]any{"issueId": i.ID, "commentId": good})
	raw = e.must(issues.CmdAddComment, map[string]any{"issueId": i.ID, "commentId": good, "content": badTree})
	if err := json.Unmarshal(raw, &got); err != nil || !strings.Contains(string(got.Body), "Blue") {
		t.Fatalf("again = %s, %v", got.Body, err)
	}
}

func TestAttributeValueRefusals(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	e.mustDefine("", "Notes", issues.AttrTypeText)
	e.mustDefine("", "Points", issues.AttrTypeNumber)
	e.mustDefine("", "Size", issues.AttrTypeSelect, "S", "M")
	e.mustDefine("", "Ship", issues.AttrTypeDate)
	e.mustDefine("", "Owner", issues.AttrTypeUser)
	e.user("arjun", "project", p.ID)
	for _, c := range []struct {
		attr    string
		value   any
		message string
		valid   string
	}{
		{"Notes", 5, "Notes takes text", "null"},
		{"Notes", strings.Repeat("é", 501), "Notes takes at most 500 characters", "null"},
		{"Notes", "a\u0007b", "Notes contains a control character", "null"},
		{"Points", "many", "Points takes a number", "null"},
		{"Points", "1e999", "Points takes a number", "null"},
		{"Points", []int{1}, "Points takes a number", "null"},
		{"Size", 1, "Size takes one of its options", `["S","M"]`},
		{"Size", "XL", "Size takes one of its options", `["S","M"]`},
		{"Ship", 20261231, "Ship takes a date YYYY-MM-DD", "null"},
		{"Ship", "2026-02-30", "Ship takes a date YYYY-MM-DD", "null"},
		{"Owner", 1, "Owner takes a member of the project", "null"},
		{"Owner", "nobody", `"nobody" is not a member of this project`, `["arjun"]`},
	} {
		_, err := e.setAttr(i.ID, c.attr, c.value)
		pe := reason(t, err, pipeline.CodeValidation, "attribute_value")
		valid, _ := json.Marshal(pe.Details["valid"])
		if pe.Message != c.message || pe.Details["attribute"] != c.attr || pe.Details["type"] == nil || string(valid) != c.valid {
			t.Errorf("%s = %v: %q, details %+v", c.attr, c.value, pe.Message, pe.Details)
		}
	}
	// The same value again, or clearing what is not set, writes nothing.
	set, err := e.setAttr(i.ID, "Notes", "a\nb")
	if err != nil || set.Custom["Notes"] != "a\nb" {
		t.Fatalf("set = %+v, %v", set.Custom, err)
	}
	for attr, value := range map[string]any{"Notes": " a\nb ", "Size": "", "Points": nil} {
		if again, err := e.setAttr(i.ID, attr, value); err != nil || again.Revision != set.Revision {
			t.Fatalf("%s again: revision %d, %v; want %d", attr, again.Revision, err, set.Revision)
		}
	}
}

func TestListRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	bug := e.label(p.ID, "Bug")
	ana := e.user("ana", "org", e.org)
	i := e.issue(p.ID, "Paint")
	e.set(i, issues.CmdChangeLabels, map[string]any{"add": []string{bug}})
	e.set(i, issues.CmdSetAssignee, map[string]any{"assigneeId": ana})
	project, cursor := id(), "zzz"
	q := issues.ListQuery{Sort: "colour", Dir: "up", Group: "colour", Statuses: []string{"Nope"}, Types: []string{"Nope"},
		Assignees: []string{"zed"}, Priorities: []string{"soon"}, Labels: []string{"Nope"}, Due: []string{"later"},
		Today: "tomorrow", Text: strings.Repeat("x", issues.MaxFilterText+1)}
	for _, s := range []struct {
		reason, message string
		fix             func()
	}{
		{"sort", `sort "colour" is not one of number, title, status, type, priority, assignee, due, created, updated, manual`, func() { q.Sort = "title" }},
		{"dir", `dir "up" is not asc or desc`, func() { q.Dir = "asc" }},
		{"cursor", "cursor is not one this list returned", func() { cursor = ""; project = p.ID }},
		{"group", `group "colour" is not one of status, type, assignee, priority, label, none`, func() { q.Group = "Type" }},
		{"status", `status "Nope" is not a status of this project`, func() { q.Statuses = []string{" ", "todo", "todo"} }},
		{"type", `type "Nope" is not a type of this project`, func() { q.Types = []string{"task"} }},
		{"assignee", `"zed" is not a member of this project`, func() { q.Assignees = []string{"NONE", "ANA"} }},
		{"priority", `priority "soon" is not one of none, low, medium, high, urgent`, func() { q.Priorities = []string{"None"} }},
		{"label", `label "Nope" is not one of this project's`, func() { q.Labels = []string{"none", "bug"} }},
		{"due", `due "later" is not one of overdue, today, week, none, any`, func() { q.Due = []string{"NONE"} }},
		{"today", `today "tomorrow" is not a calendar date YYYY-MM-DD`, func() { q.Today = "2026-12-01" }},
		{"text", "text is longer than 200 characters", func() { q.Text = " pain " }},
	} {
		_, _, err := e.r.Issues(context.Background(), root, e.org, project, q, cursor, 0)
		if pe := reason(t, err, pipeline.CodeValidation, s.reason); pe.Message != s.message {
			t.Errorf("%s: %q, want %q", s.reason, pe.Message, s.message)
		}
		s.fix()
	}
	if l := e.query(p.ID, q, "", 0); len(l.Issues) != 1 || l.Issues[0].ID != i.ID || len(l.Groups) != 3 || l.Groups[0].Count != 1 {
		t.Fatalf("list = %+v, groups %+v", l.Issues, l.Groups)
	}
	// An unreadable project is not found before its filters are looked at.
	q.Group = "colour"
	if _, ok, err := e.r.Issues(context.Background(), access.UserActor(id()), e.org, p.ID, q, "", 0); ok || err != nil {
		t.Fatalf("unreadable: %v %v", ok, err)
	}
}
