package issues_test

import (
	"context"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

func TestTodayFiltersAndPaginates(t *testing.T) {
	e := newEnv(t)
	p := e.project("Visible", "VIS")
	hidden := e.project("Hidden", "HID")
	uid := e.user("member", "project", p.ID)
	actor, err := org.NewReader(sqlite.NewOrgStore(e.m)).ActorFor(context.Background(), uid, access.KindUser, "")
	if err != nil {
		t.Fatal(err)
	}
	date := time.Now().UTC().Format(time.DateOnly)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	makeIssue := func(project, title, due, status string, assigned bool) issues.Issue {
		i := e.issue(project, title)
		if assigned {
			e.set(i, issues.CmdSetAssignee, map[string]any{"assigneeId": uid})
		}
		e.set(i, issues.CmdSetDueDate, map[string]any{"dueDate": due})
		if status != "" {
			e.set(i, issues.CmdSetStatus, map[string]any{"status": status})
		}
		return i
	}
	late := makeIssue(p.ID, "Late", yesterday, "", true)
	due := makeIssue(p.ID, "Due", date, "", true)
	makeIssue(p.ID, "Done", date, "Done", true)
	makeIssue(p.ID, "Future", tomorrow, "", true)
	makeIssue(p.ID, "Unassigned", date, "", false)
	trashed := makeIssue(p.ID, "Trashed", date, "", true)
	if _, err := e.trash(trashed.ID, ""); err != nil {
		t.Fatal(err)
	}
	// SQL creates the otherwise ineligible assignment to check that a hidden project stays hidden.
	h := makeIssue(hidden.ID, "Hidden", date, "", false)
	e.orgExec(`UPDATE issue SET assignee_id = ? WHERE issue_id = ?`, uid, h.ID)
	r := issues.NewReader(sqlite.NewIssuesStore(e.m), settings.NewReader(sqlite.NewSettingsStore(e.m)))
	first, ok, err := r.Today(context.Background(), actor, e.org, e.ws, "", 1)
	if err != nil || !ok || len(first.Items) != 1 || first.Items[0].Issue.ID != late.ID || first.NextCursor == "" || !first.UTCFallback || first.DoneToday != 1 {
		t.Fatalf("first: %+v %v %v", first, ok, err)
	}
	second, ok, err := r.Today(context.Background(), actor, e.org, e.ws, first.NextCursor, 1)
	if err != nil || !ok || len(second.Items) != 1 || second.Items[0].Issue.ID != due.ID || second.NextCursor != "" {
		t.Fatalf("second: %+v %v %v", second, ok, err)
	}
	if _, ok, err := r.Today(context.Background(), actor, e.org, id(), "", 1); err != nil || ok {
		t.Fatalf("missing scope: %v %v", ok, err)
	}
	if _, _, err := r.Today(context.Background(), actor, e.org, "", first.NextCursor, 1); err == nil {
		t.Fatal("cursor accepted in a different scope")
	}
	agent, err := org.NewReader(sqlite.NewOrgStore(e.m)).ActorFor(context.Background(), uid, access.KindAgent, "test")
	if err != nil {
		t.Fatal(err)
	}
	list, ok, err := r.Today(context.Background(), agent, e.org, "", "", 10)
	if err != nil || !ok || len(list.Items) != 2 {
		t.Fatalf("agent: %+v %v %v", list, ok, err)
	}
	if _, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: id(), Name: settings.CmdSeedTimeZone, Payload: []byte(`{"timeZone":"Asia/Kolkata"}`), Actor: actor}); err != nil {
		t.Fatal(err)
	}
	list, ok, err = r.Today(context.Background(), agent, e.org, "", "", 10)
	if err != nil || !ok || list.UTCFallback || list.TimeZone != "Asia/Kolkata" {
		t.Fatalf("agent zone: %+v %v %v", list, ok, err)
	}
}

func TestTodayCreateInTeam(t *testing.T) {
	e := newEnv(t)
	p := e.project("Visible", "VIS")
	uid := e.user("member", "org", e.org)
	actor := access.UserActor(uid).WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, nil)
	e.must(org.CmdSetOrgMode, map[string]any{"mode": "team"})
	raw, err := e.dispatchAs(id(), issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Today", "today": true}, actor)
	if err != nil {
		t.Fatal(err)
	}
	i := decodeIssue(t, raw)
	if i.AssigneeID != uid || i.DueDate != time.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("created: %+v", i)
	}
}
