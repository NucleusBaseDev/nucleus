package issues_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// testSQL is a port that hands a test the raw transaction.
const testSQL = "issues_test.sql"

func init() {
	sqlite.RegisterPort(testSQL, func(q sqlite.Querier, _ pipeline.FileRef, _ *sqlite.Manager) any { return q })
}

func (e *env) instanceExec(query string, args ...any) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Port(testSQL).(sqlite.Querier).ExecContext(ctx, query, args...); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

// user makes an account holding role on a resource ("" kind: no role).
func (e *env) user(name, kind, resourceID string) string {
	e.t.Helper()
	uid := id()
	e.instanceExec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, ?, lower(?), 'x', '2026-11-28T00:00:00.000000000Z')`, uid, name, name)
	if kind != "" {
		e.must(org.CmdGrantRole, map[string]any{"userId": uid, "resourceKind": kind, "resourceId": resourceID, "role": "editor"})
	}
	return uid
}

func (e *env) label(projectID, name string) string {
	e.t.Helper()
	lid := id()
	e.must(issues.CmdCreateLabel, map[string]any{"projectId": projectID, "labelId": lid, "name": name, "color": "sky"})
	return lid
}

// A deactivated assignee keeps their issues: named and marked, found by the
// filter, never offered, and in no other change's way.
func TestDeactivatedAssignee(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	ana, dana := e.user("ana", "project", p.ID), e.user("dana", "project", p.ID)
	i, free := e.issue(p.ID, "Paint"), e.issue(p.ID, "Varnish")
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": dana})
	e.instanceExec(`UPDATE users SET deactivated_at = '2026-12-01T00:00:00.000000000Z' WHERE user_id = ?`, dana)

	l, ok, err := e.r.Issues(context.Background(), root, e.org, p.ID, issues.ListQuery{Assignees: []string{"Dana"}}, "", 0)
	if err != nil || !ok || len(l.Issues) != 1 || l.Issues[0].AssigneeName != "dana" || !l.Issues[0].AssigneeDeactivated {
		t.Fatalf("filtered = %+v %v", l.Issues, err)
	}
	if len(l.Members) != 1 || l.Members[0].UserID != ana || len(l.DeactivatedMembers) != 1 || l.DeactivatedMembers[0].UserID != dana {
		t.Fatalf("members = %+v, deactivated %+v", l.Members, l.DeactivatedMembers)
	}
	_, err = e.dispatch(issues.CmdSetAssignee, map[string]any{"issueId": free.ID, "assignee": "dana"})
	pe := reason(t, err, pipeline.CodeValidation, "assignee")
	if v, _ := pe.Details["valid"].([]string); len(v) != 1 || v[0] != "ana" {
		t.Fatalf("offered = %+v", pe.Details)
	}
	// The same assignee again, and another field.
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": dana})
	e.must(issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": "high"})
	if v := e.byKey(i.Key); v.Issue.AssigneeID != dana || !v.Issue.AssigneeDeactivated || v.Issue.Priority != "high" {
		t.Fatalf("view = %+v", v.Issue)
	}
	// Without a role either, the mark stays.
	e.instanceExec(`DELETE FROM grants WHERE user_id = ?`, dana)
	if v := e.byKey(i.Key); v.Issue.AssigneeName != "dana" || !v.Issue.AssigneeDeactivated || len(v.DeactivatedMembers) != 0 {
		t.Fatalf("without a role = %+v", v.Issue)
	}
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": ana})
	if v := e.byKey(i.Key); v.Issue.AssigneeDeactivated {
		t.Fatal("the new assignee is marked")
	}
}

func TestSetAssignee(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	other := e.project("Other", "OTH")
	orgWide := e.user("Ana", "org", e.org)
	inWS := e.user("bo", "workspace", e.ws)
	inProject := e.user("cy", "project", p.ID)
	elsewhere := e.user("dee", "project", other.ID)
	gone := e.user("eve", "project", p.ID)
	e.instanceExec(`UPDATE users SET deactivated_at = '2026-12-01T00:00:00.000000000Z' WHERE user_id = ?`, gone)
	e.user("fay", "", "")

	l := e.list(p.ID)
	if got := fmt.Sprint(l.Members); got != fmt.Sprintf("[{%s Ana} {%s bo} {%s cy}]", orgWide, inWS, inProject) {
		t.Fatalf("members = %s", got)
	}
	i := e.issue(p.ID, "Paint")
	got := decodeIssue(t, e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assignee": "BO"}))
	if got.AssigneeID != inWS || got.Revision != i.Revision+1 {
		t.Fatalf("assigned = %+v", got)
	}
	if v := e.byKey(i.Key); v.Issue.AssigneeName != "bo" || len(v.Members) != 3 {
		t.Fatalf("view = %+v", v)
	}
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": inProject})
	for _, ref := range []map[string]any{{"assignee": "dee"}, {"assignee": "eve"}, {"assignee": "fay"}, {"assigneeId": org.RootUserID}, {"assigneeId": elsewhere}} {
		ref["issueId"] = i.ID
		_, err := e.dispatch(issues.CmdSetAssignee, ref)
		pe := reason(t, err, pipeline.CodeValidation, "assignee")
		if v, _ := pe.Details["valid"].([]string); len(v) != 3 || v[0] != "Ana" {
			t.Fatalf("%v: valid = %+v", ref, pe.Details)
		}
	}
	// A member who left still shows by name.
	e.instanceExec(`DELETE FROM grants WHERE user_id = ?`, inProject)
	if l := e.list(p.ID); l.Issues[0].AssigneeName != "cy" || len(l.Members) != 2 {
		t.Fatalf("after leaving = %+v", l.Issues[0])
	}
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assignee": ""})
	if v := e.byKey(i.Key); v.Issue.AssigneeID != "" || v.Issue.AssigneeName != "" {
		t.Fatalf("cleared = %+v", v.Issue)
	}
}

func TestChangeLabels(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	bug, ui := e.label(p.ID, "Bug"), e.label(p.ID, "UI")
	other := e.label(e.project("Other", "OTH").ID, "Docs")
	i := e.issue(p.ID, "Paint")
	if i.LabelIDs == nil || len(i.LabelIDs) != 0 {
		t.Fatalf("new issue labels = %#v", i.LabelIDs)
	}
	got := decodeIssue(t, e.must(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "add": []string{"ui", bug}}))
	if fmt.Sprint(got.LabelIDs) != fmt.Sprint([]string{bug, ui}) {
		t.Fatalf("labels = %v", got.LabelIDs)
	}
	// One write replaces one label with another.
	got = decodeIssue(t, e.must(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "remove": []string{"UI"}, "add": []string{}}))
	if fmt.Sprint(got.LabelIDs) != fmt.Sprint([]string{bug}) {
		t.Fatalf("after remove = %v", got.LabelIDs)
	}
	// Removing a label the issue does not carry changes nothing.
	same := decodeIssue(t, e.must(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "remove": []string{"UI", "Nope"}}))
	if same.Revision != got.Revision {
		t.Fatalf("no-op bumped the revision: %d → %d", got.Revision, same.Revision)
	}
	for _, add := range []string{"Nope", other} {
		_, err := e.dispatch(issues.CmdChangeLabels, map[string]any{"issueId": i.ID, "add": []string{add}})
		pe := reason(t, err, pipeline.CodeValidation, "label")
		if v, _ := pe.Details["valid"].([]string); fmt.Sprint(v) != "[Bug UI]" {
			t.Fatalf("valid = %+v", pe.Details)
		}
	}
	_, err := e.dispatch(issues.CmdChangeLabels, map[string]any{"issueId": i.ID})
	_ = reason(t, err, pipeline.CodeValidation, "labels")

	// Deleting a project label takes it off every issue (FR-45).
	j := e.issue(p.ID, "Sand")
	e.must(issues.CmdChangeLabels, map[string]any{"issueId": j.ID, "add": []string{"Bug", "UI"}})
	e.must(issues.CmdDeleteLabel, map[string]any{"projectId": p.ID, "labelId": bug})
	for _, x := range e.list(p.ID).Issues {
		for _, l := range x.LabelIDs {
			if l == bug {
				t.Fatalf("%s still carries the deleted label", x.Key)
			}
		}
	}
	if v := e.byKey(j.Key); fmt.Sprint(v.Issue.LabelIDs) != fmt.Sprint([]string{ui}) || len(v.Labels) != 1 {
		t.Fatalf("after delete = %+v", v.Issue.LabelIDs)
	}
}

func TestSetDueDate(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	got := decodeIssue(t, e.must(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": "2028-02-29"}))
	if got.DueDate != "2028-02-29" {
		t.Fatalf("due = %+v", got)
	}
	for _, bad := range []string{"2026-02-30", "2027-02-29", "31/12/2026", "2026-12-31T00:00:00Z", "2026-1-5", "tomorrow"} {
		_, err := e.dispatch(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": bad})
		_ = reason(t, err, pipeline.CodeValidation, "due_date")
	}
	e.must(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": ""})
	if v := e.byKey(i.Key); v.Issue.DueDate != "" {
		t.Fatalf("cleared = %+v", v.Issue)
	}
}

func TestAttributeCommandsAreFieldCommands(t *testing.T) {
	for _, name := range []string{issues.CmdSetAssignee, issues.CmdChangeLabels, issues.CmdSetDueDate} {
		r, ok := pipeline.Lookup(name)
		if !ok || r.MinRole != access.RoleEditor {
			t.Errorf("%s = %+v", name, r)
		}
	}
}
