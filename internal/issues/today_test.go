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

// today reads a page of the actor's Today list, which must be found.
func (e *env) today(r *issues.Reader, a access.Actor, workspaceID, cursor string, limit int) issues.TodayList {
	e.t.Helper()
	l, ok, err := r.Today(context.Background(), a, e.org, workspaceID, cursor, limit, issues.TodayHistory{})
	if err != nil || !ok {
		e.t.Fatalf("today: ok=%v err=%v", ok, err)
	}
	return l
}

// actorFor is the account as a sign-in or a token resolves it.
func (e *env) actorFor(userID string, kind access.ActorKind, client string) access.Actor {
	e.t.Helper()
	a, err := org.NewReader(sqlite.NewOrgStore(e.m)).ActorFor(context.Background(), userID, kind, client)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

func (e *env) readerWithSettings() *issues.Reader {
	return issues.NewReader(sqlite.NewIssuesStore(e.m), settings.NewReader(sqlite.NewSettingsStore(e.m)))
}

func TestTodayFiltersAndPaginates(t *testing.T) {
	e := newEnv(t)
	p := e.project("Visible", "VIS")
	hidden := e.project("Hidden", "HID")
	uid := e.user("member", "project", p.ID)
	actor := e.actorFor(uid, access.KindUser, "")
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
	r := e.readerWithSettings()
	first := e.today(r, actor, e.ws, "", 1)
	if len(first.Items) != 1 || first.Items[0].Issue.ID != late.ID || first.NextCursor == "" || !first.UTCFallback || first.DoneToday != 1 {
		t.Fatalf("first: %+v", first)
	}
	second := e.today(r, actor, e.ws, first.NextCursor, 1)
	if len(second.Items) != 1 || second.Items[0].Issue.ID != due.ID || second.NextCursor != "" {
		t.Fatalf("second: %+v", second)
	}
	if _, ok, err := r.Today(context.Background(), actor, e.org, id(), "", 1, issues.TodayHistory{}); err != nil || ok {
		t.Fatalf("missing scope: %v %v", ok, err)
	}
	if _, _, err := r.Today(context.Background(), actor, e.org, "", first.NextCursor, 1, issues.TodayHistory{}); err == nil {
		t.Fatal("cursor accepted in a different scope")
	}
	// An agent sees what its user sees.
	if list := e.today(r, e.actorFor(uid, access.KindAgent, "test"), "", "", 10); len(list.Items) != 2 {
		t.Fatalf("agent: %+v", list)
	}
}

func TestTodayUsesTheUsersTimeZone(t *testing.T) {
	e := newEnv(t)
	uid := e.user("member", "org", e.org)
	if _, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: id(), Name: settings.CmdSeedTimeZone, Payload: []byte(`{"timeZone":"Asia/Kolkata"}`), Actor: e.actorFor(uid, access.KindUser, "")}); err != nil {
		t.Fatal(err)
	}
	list := e.today(e.readerWithSettings(), e.actorFor(uid, access.KindAgent, "test"), "", "", 10)
	if list.UTCFallback || list.TimeZone != "Asia/Kolkata" {
		t.Fatalf("agent zone: %+v", list)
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

// Three issues with one due date: the list goes on after the id of the last.
func TestTodayPagesWithinOneDay(t *testing.T) {
	e, ana, _ := todayEnv(t)
	first := e.today(e.r, ana, "", "", 2)
	if len(first.Items) != 2 || first.Items[0].Issue.ID >= first.Items[1].Issue.ID {
		t.Fatalf("first: %+v", first)
	}
	if first.CursorAfter(1) != first.NextCursor || first.CursorAfter(-1) != "" || first.CursorAfter(2) != "" {
		t.Fatalf("cursor after 1 = %q, next %q", first.CursorAfter(1), first.NextCursor)
	}
	rest := e.today(e.r, ana, "", first.NextCursor, 2)
	if len(rest.Items) != 1 || rest.Items[0].Issue.ID <= first.Items[1].Issue.ID {
		t.Fatalf("rest: %+v", rest)
	}
}

// todayEnv has three issues due today and assigned to the first of two
// editors.
func todayEnv(t *testing.T) (e *env, ana, bo access.Actor) {
	t.Helper()
	e = newEnv(t)
	p := e.project("Visible", "VIS")
	uid := e.user("ana", "org", e.org)
	for _, title := range []string{"One", "Two", "Three"} {
		e.issue(p.ID, title)
	}
	e.orgExec(`UPDATE issue SET assignee_id = ?, due_date = ?`, uid, time.Now().UTC().Format(time.DateOnly))
	return e, editorOn(e.org, uid, access.RoleEditor), editorOn(e.org, e.user("bo", "org", e.org), access.RoleEditor)
}

// Today checks who asks, then the cursor, then the workspace: a client that
// gets several wrong hears about the first.
func TestTodayRefusals(t *testing.T) {
	e, ana, bo := todayEnv(t)
	next := e.today(e.r, ana, "", "", 2).NextCursor
	for name, c := range map[string]struct {
		actor           access.Actor
		org, ws, cursor string
		badCursor       bool
	}{
		"anonymous":                       {access.Actor{}, e.org, "", "bad!", false},
		"no role in the org":              {access.UserActor(ana.UserID), e.org, "", "bad!", false},
		"malformed org":                   {ana, "x", "", "bad!", false},
		"another org":                     {ana, id(), "", "bad!", false},
		"unknown workspace":               {ana, e.org, id(), "", false},
		"not base64":                      {ana, e.org, "", "bad!", true},
		"not JSON":                        {ana, e.org, "", "YWJj", true},
		"another user's":                  {bo, e.org, "", next, true},
		"another scope's":                 {ana, e.org, e.ws, next, true},
		"bad one on an unknown workspace": {ana, e.org, id(), "bad!", true},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := e.r.Today(context.Background(), c.actor, c.org, c.ws, c.cursor, 2, issues.TodayHistory{})
			if c.badCursor {
				_ = reason(t, err, pipeline.CodeValidation, "cursor")
			} else if ok || err != nil {
				t.Fatalf("%v %v, want not found", ok, err)
			}
		})
	}
}

// The due issues of a project are read page by page, and those of every
// project the actor can see are sorted together.
func TestTodayReadsEveryPage(t *testing.T) {
	e := newEnv(t)
	big, small, closed := e.project("Big", "BIG"), e.project("Small", "SML"), e.project("Closed", "CLO")
	uid := e.user("ana", "org", e.org)
	for range issues.MaxPageSize/issues.MaxBatch + 1 {
		items := make([]map[string]any, issues.MaxBatch)
		for k := range items {
			items[k] = map[string]any{"title": "Due"}
		}
		e.must(issues.CmdCreateIssues, map[string]any{"projectId": big.ID, "issues": items})
	}
	earliest := e.issue(small.ID, "Earliest")
	e.issue(closed.ID, "Only done statuses")
	e.orgExec(`UPDATE issue SET assignee_id = ?, due_date = '2026-01-02'`, uid)
	e.orgExec(`UPDATE issue SET due_date = '2026-01-01' WHERE issue_id = ?`, earliest.ID)
	e.orgExec(`UPDATE status SET category = 'done' WHERE project_id = ?`, closed.ID)
	seen := map[string]bool{}
	for cursor := ""; ; {
		l, ok, err := e.r.Today(context.Background(), editorOn(e.org, uid, access.RoleEditor), e.org, e.ws, cursor, 250, issues.TodayHistory{})
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		if len(seen) == 0 && l.Items[0].Issue.ID != earliest.ID {
			t.Fatalf("first = %+v", l.Items[0].Issue)
		}
		for _, item := range l.Items {
			if seen[item.Issue.ID] || item.Project.ID == closed.ID {
				t.Fatalf("%s is listed twice, or has no open status", item.Issue.Key)
			}
			seen[item.Issue.ID] = true
		}
		if cursor = l.NextCursor; cursor == "" {
			break
		}
	}
	if want := issues.MaxPageSize + issues.MaxBatch + 1; len(seen) != want {
		t.Fatalf("%d issues, want %d", len(seen), want)
	}
}
