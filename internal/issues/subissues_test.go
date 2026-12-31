package issues_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Sub-issues (FR-42).

func (e *env) setParent(issueID, parent string) (json.RawMessage, error) {
	return e.dispatch(issues.CmdSetParent, map[string]any{"issueId": issueID, "parent": parent})
}

func (e *env) trash(issueID, subIssues string) (history.Trashed, error) {
	payload := map[string]any{"itemKind": "issue", "itemId": issueID}
	if subIssues != "" {
		payload["subIssues"] = subIssues
	}
	raw, err := e.dispatch(history.CmdTrashItem, payload)
	var t history.Trashed
	if err == nil {
		err = json.Unmarshal(raw, &t)
	}
	return t, err
}

func TestSetParentListsSubIssues(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	parent := e.issue(p.ID, "Epic")
	a := e.issue(p.ID, "First")
	b := e.issue(p.ID, "Second")

	got := decodeIssue(t, must(t)(e.setParent(a.ID, parent.Key)))
	if got.ParentID != parent.ID || got.Revision != a.Revision+1 {
		t.Fatalf("set = %+v", got)
	}
	// By id, and a repeat changes nothing.
	e.must(issues.CmdSetParent, map[string]any{"issueId": b.ID, "parentId": parent.ID})
	if again := decodeIssue(t, must(t)(e.setParent(b.ID, parent.ID))); again.Revision != b.Revision+1 {
		t.Fatalf("repeat bumped: %+v", again)
	}
	e.must(issues.CmdSetStatus, map[string]any{"issueId": b.ID, "status": "In Progress"})

	v := e.byKey(parent.Key)
	if len(v.SubIssues) != 2 || v.SubIssues[0].Key != a.Key || v.SubIssues[1].Key != b.Key || v.Parent != nil {
		t.Fatalf("parent view = %+v / %+v", v.SubIssues, v.Parent)
	}
	if v.SubIssues[1].StatusID == v.SubIssues[0].StatusID || v.SubIssues[0].Title != "First" {
		t.Fatalf("summaries = %+v", v.SubIssues)
	}
	if c := e.byKey(a.Key); c.Parent == nil || c.Parent.Key != parent.Key || c.Issue.ParentID != parent.ID {
		t.Fatalf("child view = %+v", c.Parent)
	}

	// Clearing.
	if got := decodeIssue(t, must(t)(e.setParent(a.ID, ""))); got.ParentID != "" {
		t.Fatalf("cleared = %+v", got)
	}
	if v := e.byKey(parent.Key); len(v.SubIssues) != 1 {
		t.Fatalf("after clear = %+v", v.SubIssues)
	}
}

func must(t *testing.T) func(json.RawMessage, error) json.RawMessage {
	return func(raw json.RawMessage, err error) json.RawMessage {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
}

func TestSetParentRefusals(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	other := e.project("Other", "OTH")
	a := e.issue(p.ID, "A")
	b := e.issue(p.ID, "B")
	c := e.issue(p.ID, "C")
	x := e.issue(other.ID, "X")

	_, err := e.setParent(a.ID, a.Key)
	_ = reason(t, err, pipeline.CodeValidation, "cycle")
	must(t)(e.setParent(b.ID, a.Key))
	_, err = e.setParent(a.ID, b.Key)
	_ = reason(t, err, pipeline.CodeValidation, "cycle")
	// Any depth: a → b → c, so c cannot be a's parent.
	must(t)(e.setParent(c.ID, b.Key))
	_, err = e.setParent(a.ID, c.Key)
	_ = reason(t, err, pipeline.CodeValidation, "cycle")
	_, err = e.setParent(a.ID, x.Key)
	_ = reason(t, err, pipeline.CodeValidation, "parent_project")
	_, err = e.setParent(a.ID, "BLD-99")
	_ = code(t, err, pipeline.CodeNotFound)
	_, err = e.dispatch(issues.CmdSetParent, map[string]any{"issueId": a.ID, "parent": b.Key, "parentId": b.ID})
	_ = reason(t, err, pipeline.CodeValidation, "parent")
	if r, ok := pipeline.Lookup(issues.CmdSetParent); !ok || r.MinRole != access.RoleEditor {
		t.Fatalf("role = %+v", r)
	}
}

func TestCreateWithParent(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	other := e.project("Other", "OTH")
	parent := e.issue(p.ID, "Epic")
	x := e.issue(other.ID, "X")

	one := decodeIssue(t, e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Child", "parent": parent.Key}))
	if one.ParentID != parent.ID {
		t.Fatalf("created = %+v", one)
	}
	_, err := e.dispatch(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Bad", "parent": x.Key})
	_ = reason(t, err, pipeline.CodeValidation, "parent_project")

	raw := e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{
		{"title": "Two", "parent": parent.Key}, {"title": "Three", "parent": parent.ID}, {"title": "Loose"},
	}})
	var res issues.IssuesCreated
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if res.Issues[0].ParentID != parent.ID || res.Issues[1].ParentID != parent.ID || res.Issues[2].ParentID != "" {
		t.Fatalf("batch = %+v", res.Issues)
	}
	v := e.byKey(parent.Key)
	if len(v.SubIssues) != 3 || v.SubIssues[0].ID != one.ID {
		t.Fatalf("sub-issues = %+v", v.SubIssues)
	}
	_, err = e.dispatch(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{{"title": "Bad", "parent": x.Key}}})
	_ = reason(t, err, pipeline.CodeValidation, "items")
}

func TestTrashWithSubIssues(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	b := e.issue(p.ID, "Parent")
	a := e.issue(p.ID, "Child")
	g := e.issue(p.ID, "Grandchild")
	must(t)(e.setParent(a.ID, b.Key))
	must(t)(e.setParent(g.ID, a.Key))

	_, err := e.trash(b.ID, "")
	_ = reason(t, err, pipeline.CodeValidation, "sub_issues")

	// trash: the parent and every descendant in one unit.
	res, err := e.trash(b.ID, "trash")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || res.Items[0].ID != b.ID || res.Items[1].ID != a.ID || res.Items[2].ID != g.ID || len(res.Detached) != 0 {
		t.Fatalf("trashed = %+v", res)
	}
	if l := e.list(p.ID); len(l.Issues) != 0 {
		t.Fatalf("left = %+v", l.Issues)
	}

	// detach: the sub-issue stays, without a parent; the parent goes alone.
	d := e.issue(p.ID, "Other parent")
	c := e.issue(p.ID, "Kept")
	must(t)(e.setParent(c.ID, d.Key))
	before := e.byKey(c.Key).Issue.Revision
	res, err = e.trash(d.ID, "detach")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || len(res.Detached) != 1 || res.Detached[0].ID != c.ID {
		t.Fatalf("detached = %+v", res)
	}
	if v := e.byKey(c.Key); v.Issue.ParentID != "" || v.Parent != nil || v.Issue.Revision != before+1 {
		t.Fatalf("kept = %+v", v.Issue)
	}

	// An issue without sub-issues needs no choice.
	if _, err := e.trash(c.ID, ""); err != nil {
		t.Fatal(err)
	}
}

// TestTrashSubIssuesCreatedBy checks the AD-28 rule for a non-Admin trash on
// the stamp itself. The tools and the web API are tested in their adapters.
func TestTrashSubIssuesCreatedBy(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	editorID := e.user("ed", "org", e.org)
	editor := access.UserActor(editorID).WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, nil)
	create := func(title, parent string) issues.Issue {
		raw, err := e.dispatchAs(id(), issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": title, "parent": parent}, editor)
		if err != nil {
			t.Fatal(err)
		}
		return decodeIssue(t, raw)
	}
	own := create("Mine", "")
	create("Mine too", own.Key)
	stamp, ok := pipeline.TrashableKind(issues.KindIssue)
	if !ok {
		t.Fatal("issue is not trashable")
	}
	try := func(root string, a access.Actor) (pipeline.Trashed, error) {
		ctx := context.Background()
		tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return stamp.Stamp(ctx, tx, pipeline.TrashRequest{ID: root, UnitID: id(), Actor: a, SubIssues: "trash"})
	}
	if res, err := try(own.ID, editor); err != nil || len(res.Items) != 2 {
		t.Fatalf("own set = %+v, %v", res, err)
	}
	// Someone else's sub-issue under the editor's issue.
	e.issueUnder(p.ID, "Theirs", own.Key)
	_, err := try(own.ID, editor)
	_ = reason(t, err, pipeline.CodeForbidden, "sub_issues")
	// An Admin may.
	if res, err := try(own.ID, root); err != nil || len(res.Items) != 3 {
		t.Fatalf("admin = %+v, %v", res, err)
	}
	// The set includes the issue itself: the editor's sub-issue under someone else's issue.
	theirs := e.issue(p.ID, "Their epic")
	create("Mine under theirs", theirs.Key)
	_, err = try(theirs.ID, editor)
	_ = reason(t, err, pipeline.CodeForbidden, "created_by")
}

// TestTrashDetachKeepsHistory checks that a "detach" trash records each
// detached sub-issue like issues.SetParent would: a version of its state
// before, and a parent activity entry under the trash's command.
func TestTrashDetachKeepsHistory(t *testing.T) {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}}, nil)
	p := e.project("Build", "BLD")
	parent := e.issue(p.ID, "Parent")
	child := e.issue(p.ID, "Child")
	must(t)(e.setParent(child.ID, parent.Key))
	if _, err := e.trash(parent.ID, "detach"); err != nil {
		t.Fatal(err)
	}
	hr := history.NewReader(sqlite.NewHistoryStore(e.m))
	ctx := context.Background()
	vs, ok, err := hr.Versions(ctx, root, e.org, issues.KindIssue, child.ID, "", 50)
	if err != nil || !ok || len(vs.Versions) == 0 {
		t.Fatalf("versions = %+v, %v, %v", vs, ok, err)
	}
	pv, ok, err := hr.Version(ctx, root, e.org, issues.KindIssue, child.ID, vs.Versions[0].ID)
	if err != nil || !ok || pv.Attributes["parentId"] != parent.ID {
		t.Fatalf("version before = %+v, %v, %v", pv, ok, err)
	}
	list, ok, err := hr.Activity(ctx, root, e.org, e.ws, history.ActivityFilter{ProjectID: p.ID}, "", 50)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	var trashCmd, parentCmd string
	for _, en := range list.Entries {
		if en.Command != history.CmdTrashItem {
			continue
		}
		switch en.ItemID {
		case parent.ID:
			trashCmd = en.CommandID
		case child.ID:
			parentCmd = en.CommandID
			if en.Action != history.ActionUpdate || len(en.ChangedFields) != 1 || en.ChangedFields[0] != "parent" || en.VersionID == "" {
				t.Fatalf("child entry = %+v", en)
			}
		}
	}
	if trashCmd == "" || parentCmd != trashCmd {
		t.Fatalf("entries = %+v", list.Entries)
	}
}

func (e *env) issueUnder(projectID, title, parent string) issues.Issue {
	e.t.Helper()
	return decodeIssue(e.t, e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": projectID, "title": title, "parent": parent}))
}

func TestParentVersioned(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	parent := e.issue(p.ID, "Epic")
	i := e.issue(p.ID, "Child")
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
	if err != nil {
		t.Fatal(err)
	}
	vk, _ := pipeline.Versioned(issues.KindIssue)
	before, _, err := vk.Snapshot(ctx, tx, i.ID)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if before.Attributes[issues.AttrParentID] != "" {
		t.Fatalf("snapshot = %+v", before.Attributes)
	}
	after := before
	after.Attributes = map[string]any{issues.AttrParentID: parent.ID}
	subs := vk.RestoreCommands(e.org, i.ID, before, after)
	if len(subs) != 1 || subs[0].Name != issues.CmdSetParent || subs[0].Field != issues.AttrParentID {
		t.Fatalf("restore = %+v", subs)
	}
	// Old versions keep no parent: nothing to restore.
	if subs := vk.RestoreCommands(e.org, i.ID, after, pipeline.Snapshot{Attributes: map[string]any{}}); len(subs) != 0 {
		t.Fatalf("old = %+v", subs)
	}
}

func TestListNamesParentsOffThePage(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	parent := e.issue(p.ID, "Epic")
	a := e.issue(p.ID, "First")
	b := e.issue(p.ID, "Second")
	for _, i := range []issues.Issue{a, b} {
		_ = must(t)(e.setParent(i.ID, parent.Key))
	}
	parents := func(l issues.IssueList) (keys []string) {
		for _, s := range l.Parents {
			keys = append(keys, s.Key)
		}
		return keys
	}
	// Two sub-issues of one parent on a page name it once.
	first := e.query(p.ID, issues.ListQuery{}, "", 2)
	if got := parents(first); len(first.Issues) != 2 || !slices.Equal(got, []string{parent.Key}) {
		t.Fatalf("parents = %v of %d issues", got, len(first.Issues))
	}
	// A parent the filter leaves out is named too.
	if got := parents(e.query(p.ID, issues.ListQuery{Text: "First"}, "", 0)); !slices.Equal(got, []string{parent.Key}) {
		t.Fatalf("filtered parents = %v", got)
	}
	// One on the page needs no summary.
	if got := parents(e.query(p.ID, issues.ListQuery{}, "", 0)); got != nil {
		t.Fatalf("whole list's parents = %v", got)
	}
}

func TestTrashedIssueNamesItsUnit(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	unit, err := e.trash(i.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = e.r.IssueByKey(context.Background(), root, e.org, i.Key)
	pe := code(t, err, pipeline.CodeTrashed)
	if pe.Details["workspaceId"] != p.WorkspaceID || pe.Details["trashUnitId"] != unit.TrashUnitID {
		t.Fatalf("details = %v, want unit %s", pe.Details, unit.TrashUnitID)
	}
	// Someone without access learns nothing about it.
	if _, ok, err := e.r.IssueByKey(context.Background(), access.UserActor(id()), e.org, i.Key); ok || err != nil {
		t.Fatalf("no access = %v %v", ok, err)
	}
}
