package issues_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// todayTest is a project "Build" with the status Waiting, which waits for a
// person, and a clock that the activity follows too.
type todayTest struct {
	*claims
	review string
}

func newToday(t *testing.T) *todayTest {
	t.Helper()
	e := &todayTest{claims: newClaims(t)}
	e.review = e.addStatus(e.project.ID, "Waiting", "started")
	e.act(root, issues.CmdSetStatusWaits, map[string]any{"projectId": e.project.ID, "statusId": e.review, "waitsForPerson": true})
	// newClaims made it at the real time.
	e.act(root, history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": e.issue.ID})
	return e
}

func (e *todayTest) addStatus(projectID, name, category string) string {
	e.t.Helper()
	sid := id()
	e.act(root, issues.CmdCreateStatus, map[string]any{"projectId": projectID, "statusId": sid, "name": name, "category": category})
	return sid
}

// act runs a command as an actor at the test's clock. The activity has a
// clock of its own, so its row is moved to the test's.
func (e *todayTest) act(a access.Actor, name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	cmdID := id()
	raw, err := e.dispatchAs(cmdID, name, payload, a)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	at := e.clock.UTC().Format("2006-01-02T15:04:05.000000000Z")
	e.orgExec(`UPDATE activity SET created_at = ?, updated_at = ? WHERE command_id = ?`, at, at, cmdID)
	return raw
}

func (e *todayTest) after(d time.Duration) { e.clock = e.clock.Add(d) }

func (e *todayTest) add(a access.Actor, projectID, title, status string) issues.Issue {
	e.t.Helper()
	p := map[string]any{"projectId": projectID, "issueId": id(), "title": title}
	if status != "" {
		p["status"] = status
	}
	return decodeIssue(e.t, e.act(a, issues.CmdCreateIssue, p))
}

func (e *todayTest) page(a access.Actor, name string) string {
	e.t.Helper()
	o, _, err := org.NewReader(sqlite.NewOrgStore(e.m)).Org(context.Background(), root, e.org)
	if err != nil {
		e.t.Fatal(err)
	}
	pid := id()
	e.act(a, kb.CmdCreatePage, map[string]any{"pageId": pid, "folderId": o.Workspaces[0].HomeFolderID, "name": name})
	return pid
}

func (e *env) historyOf(a access.Actor) issues.TodayHistory {
	v := history.NewReader(sqlite.NewHistoryStore(e.m)).As(a, e.org)
	return issues.TodayHistory{StatusSince: v.StatusSince,
		Changed: func(ctx context.Context, ws string, since time.Time) ([]issues.TodayChange, bool, error) {
			items, partial, err := v.ChangedItems(ctx, ws, since)
			var out []issues.TodayChange
			for _, it := range items {
				out = append(out, issues.TodayChange{ItemKind: it.Item.Kind, ItemID: it.Item.ID, ItemName: it.Name, Changes: it.Changes,
					Last: issues.TodayLastChange{At: it.Last.At, ActorKind: it.Last.ActorKind, Client: it.Last.Client, Command: it.Last.Command, Changes: it.Last.Changes}})
			}
			return out, partial, err
		}}
}

func (e *todayTest) read(a access.Actor, cursor string, limit int) issues.TodayList {
	e.t.Helper()
	l, ok, err := e.r.Today(context.Background(), a, e.org, e.ws, cursor, limit, e.historyOf(a))
	if err != nil || !ok {
		e.t.Fatalf("today: ok=%v err=%v", ok, err)
	}
	return l
}

func (e *todayTest) open(a access.Actor) issues.TodayOpened {
	e.t.Helper()
	var out issues.TodayOpened
	if err := json.Unmarshal(e.act(a, issues.CmdOpenToday, map[string]any{"workspaceId": e.ws}), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func titles(items []issues.TodayItem) string {
	var out []string
	for _, i := range items {
		out = append(out, i.Issue.Title)
	}
	return strings.Join(out, ", ")
}

func changed(l *issues.TodayChanges) string {
	var out []string
	for _, c := range l.Items {
		out = append(out, c.ItemName)
	}
	return strings.Join(out, ", ")
}

// groupsOf is the list as one line: due; needs you; agents at work; changed.
func groupsOf(t *testing.T, l issues.TodayList) string {
	t.Helper()
	if l.DueCount != len(l.Items) || l.NeedsYou.Count != len(l.NeedsYou.Items) || l.AgentsAtWork.Count != len(l.AgentsAtWork.Items) || l.Changed.Count != len(l.Changed.Items) {
		t.Fatalf("counts differ from the items: %+v", l)
	}
	return strings.Join([]string{titles(l.Items), titles(l.NeedsYou.Items), titles(l.AgentsAtWork.Items), changed(l.Changed)}, "; ")
}

func TestTodayPutsAnIssueInItsFirstGroup(t *testing.T) {
	e := newToday(t)
	ana := e.actorFor(e.user("ana", "org", e.org), access.KindUser, "")
	agent := agentNamed(machineA)
	build := func(title string, due, waits, claimed bool) {
		status := ""
		if waits {
			status = "Waiting"
		}
		i := e.add(agent, e.project.ID, title, status)
		if due {
			e.act(agent, issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": ana.UserID})
			e.act(agent, issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": "2027-01-01"})
		}
		if claimed {
			e.act(agent, issues.CmdClaimIssue, map[string]any{"issueId": i.ID})
		}
	}
	e.after(time.Hour)
	build("all", true, true, true)
	build("waits and claimed", false, true, true)
	build("claimed", false, false, true)
	build("changed", false, false, false)
	if got, want := groupsOf(t, e.read(ana, "", 50)), "all; waits and claimed; claimed; changed"; got != want {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	claim := e.read(ana, "", 50).AgentsAtWork.Items[0].Issue.Claim
	if claim == nil || claim.Holder != machineA || !claim.ClaimedAt.Equal(e.clock) {
		t.Fatalf("claim = %+v", claim)
	}
}

// A waiting issue is for its assignee or, without one, for those who can edit
// its project.
func TestNeedsYouRule(t *testing.T) {
	e := newToday(t)
	editor := e.actorFor(e.user("ana", "org", e.org), access.KindUser, "")
	assignee := e.actorFor(e.user("bo", "project", e.project.ID), access.KindUser, "")
	readerID := e.user("cy", "", "")
	e.must(org.CmdGrantRole, map[string]any{"userId": readerID, "resourceKind": "org", "resourceId": e.org, "role": "read_only"})
	reader := e.actorFor(readerID, access.KindUser, "")
	e.add(root, e.project.ID, "anyone", "Waiting")
	mine := e.add(root, e.project.ID, "bo's", "Waiting")
	e.act(root, issues.CmdSetAssignee, map[string]any{"issueId": mine.ID, "assigneeId": assignee.UserID})
	readers := e.add(root, e.project.ID, "cy's", "Waiting")
	e.act(root, issues.CmdSetAssignee, map[string]any{"issueId": readers.ID, "assigneeId": readerID})
	gone := e.add(root, e.project.ID, "trashed", "Waiting")
	e.act(root, history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": gone.ID})
	e.add(root, e.project.ID, "in another status", "")
	for name, c := range map[string]struct {
		actor access.Actor
		want  string
	}{
		"an editor":                    {editor, "anyone"},
		"the assignee":                 {assignee, "bo's, anyone"},
		"a reader who is the assignee": {reader, "cy's"},
		"an agent of the assignee":     {e.actorFor(assignee.UserID, access.KindAgent, "Claude Code"), "bo's, anyone"},
	} {
		t.Run(name, func(t *testing.T) {
			l := e.read(c.actor, "", 50)
			if got := titles(l.NeedsYou.Items); got != c.want || l.NeedsYou.Count != len(l.NeedsYou.Items) {
				t.Fatalf("needs you = %q (%d), want %q", got, l.NeedsYou.Count, c.want)
			}
		})
	}
}

// Needs you says when the issue came into its status, also when the status
// before it had the same category, and lists the newest first.
func TestNeedsYouSince(t *testing.T) {
	e := newToday(t)
	first := e.add(root, e.project.ID, "first", "In progress")
	e.after(time.Minute)
	e.add(root, e.project.ID, "made waiting", "Waiting")
	e.after(time.Minute)
	e.act(root, issues.CmdSetStatus, map[string]any{"issueId": first.ID, "status": "Waiting"})
	moved := e.clock
	e.after(time.Minute)
	e.act(root, issues.CmdSetTitle, map[string]any{"issueId": first.ID, "title": "renamed"})
	l := e.read(root, "", 50).NeedsYou
	if titles(l.Items) != "renamed, made waiting" || !l.Items[0].Since.Equal(moved) || !l.Items[1].Since.Equal(moved.Add(-time.Minute)) {
		t.Fatalf("needs you = %+v", l.Items)
	}
}

// A restored version can bring the status back. Its row is not a status
// change of its own, but the time counts.
func TestNeedsYouSinceARestore(t *testing.T) {
	e := newToday(t)
	i := e.add(root, e.project.ID, "restored", "Waiting")
	var saved history.Saved
	if err := json.Unmarshal(e.act(root, history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": i.ID}), &saved); err != nil {
		t.Fatal(err)
	}
	e.after(time.Minute)
	e.act(root, issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "In progress"})
	e.after(time.Minute)
	e.act(root, history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": saved.Version.ID,
		"baseRevision": e.byKey(i.Key).Issue.Revision})
	l := e.read(root, "", 50).NeedsYou
	if titles(l.Items) != "restored" || !l.Items[0].Since.Equal(e.clock) {
		t.Fatalf("needs you = %+v, want since %s", l.Items, e.clock)
	}
}

// A link between two workspaces touches an item of the other one, which only
// that one's Today lists.
func TestChangedLeavesOutAnotherWorkspacesItems(t *testing.T) {
	e := newToday(t)
	e.after(time.Minute)
	other, there := id(), id()
	e.act(root, org.CmdCreateWorkspace, map[string]any{"workspaceId": other, "name": "Elsewhere"})
	e.act(root, issues.CmdCreateProject, map[string]any{"workspaceId": other, "projectId": there, "name": "There", "keyPrefix": "THR"})
	far := e.add(agentNamed(machineA), there, "far", "")
	near := e.add(agentNamed(machineA), e.project.ID, "near", "")
	e.orgExec(`UPDATE activity SET affected = json_insert(affected, '$[#]', json_object('kind', 'issue', 'id', ?)) WHERE item_id = ?`, far.ID, near.ID)
	for name, tc := range map[string]struct{ workspace, want string }{"one": {e.ws, "near"}, "all": {"", "far, near"}} {
		t.Run(name, func(t *testing.T) {
			l, ok, err := e.r.Today(context.Background(), root, e.org, tc.workspace, "", 50, e.historyOf(root))
			if err != nil || !ok {
				t.Fatalf("today: ok=%v err=%v", ok, err)
			}
			got := strings.Split(changed(l.Changed), ", ")
			slices.Sort(got)
			if strings.Join(got, ", ") != tc.want || l.Changed.Count != len(got) {
				t.Fatalf("changed = %+v, want %s", l.Changed, tc.want)
			}
		})
	}
}

func TestTodayGroupsShowOnlyWhatTheUserCanRead(t *testing.T) {
	e := newToday(t)
	hidden := e.env.project("Hidden", "HID")
	waits := e.addStatus(hidden.ID, "Hold", "started")
	e.act(root, issues.CmdSetStatusWaits, map[string]any{"projectId": hidden.ID, "statusId": waits, "waitsForPerson": true})
	agent := agentNamed(machineA)
	for _, p := range []struct{ id, name, status string }{{e.project.ID, "open", "Waiting"}, {hidden.ID, "secret", "Hold"}} {
		e.add(agent, p.id, p.name+" waits", p.status)
		i := e.add(agent, p.id, p.name+" claimed", "")
		e.act(agent, issues.CmdClaimIssue, map[string]any{"issueId": i.ID})
		e.add(agent, p.id, p.name+" changed", "")
	}
	e.page(agent, "a page")
	member := e.actorFor(e.user("ana", "project", e.project.ID), access.KindUser, "")
	if got, want := groupsOf(t, e.read(member, "", 50)), "; open waits; open claimed; open changed"; got != want {
		t.Fatalf("member sees %q, want %q", got, want)
	}
	if n := e.read(root, "", 50).Changed.Count; n != 3 {
		t.Fatalf("root sees %d changes, want two issues and a page", n)
	}
	e.act(root, settings.CmdSet, map[string]any{"level": "workspace", "scopeId": e.ws, "key": settings.KeyKBEnabled, "value": false})
	if got := changed(e.read(root, "", 50).Changed); strings.Contains(got, "a page") {
		t.Fatalf("a page shows while the knowledge base is off: %s", got)
	}
	e.act(root, history.CmdTrashItem, map[string]any{"itemKind": "project", "itemId": hidden.ID})
	if got := groupsOf(t, e.read(root, "", 50)); strings.Contains(got, "secret") {
		t.Fatalf("a trashed project shows: %s", got)
	}
}

// The user's own changes are those they made in person: their agent's count
// as someone else's.
func TestChangedLeavesOutTheUsersOwnChanges(t *testing.T) {
	e := newToday(t)
	e.open(root)
	e.after(time.Hour)
	e.open(root)
	e.after(time.Minute)
	e.add(person(), e.project.ID, "my own", "")
	i := e.add(agentNamed(machineA), e.project.ID, "my agent's", "")
	e.after(time.Minute)
	e.act(agentNamed(machineA), issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": "high"})
	last := e.clock
	e.after(time.Minute)
	e.act(person(), issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "renamed by me"})
	ana := e.actorFor(e.user("ana", "org", e.org), access.KindUser, "")
	e.act(ana, issues.CmdCreateIssues, map[string]any{"projectId": e.project.ID, "issues": []map[string]any{{"title": "one"}, {"title": "two"}}})
	l := e.read(root, "", 50).Changed
	got := strings.Split(changed(l), ", ")
	slices.Sort(got)
	if strings.Join(got, ", ") != "one, renamed by me, two" || l.Count != 3 || l.Partial {
		t.Fatalf("changed = %+v", l)
	}
	c := l.Items[2]
	if c.Changes != 2 || c.Last.Command != issues.CmdSetPriority || c.Last.ActorKind != string(access.KindAgent) || !c.Last.At.Equal(last) ||
		c.Issue == nil || c.Issue.Issue.ID != i.ID || c.Workspace.ID != e.ws {
		t.Fatalf("change = %+v", c)
	}
	if anas := e.read(ana, "", 50).Changed; strings.Contains(changed(anas), "one") {
		t.Fatalf("ana sees her own: %s", changed(anas))
	}
}

func TestOpenTodayMovesTheBaselineAfterTimeAway(t *testing.T) {
	e := newToday(t)
	start := e.clock
	since := func() time.Time { return e.read(root, "", 50).Changed.Since }
	if got := since(); !got.Equal(start.Add(-issues.TodayFirstLook)) {
		t.Fatalf("before a visit: since %v", got)
	}
	e.after(2 * time.Hour)
	if got := since(); !got.Equal(e.clock.Add(-issues.TodayFirstLook)) {
		t.Fatalf("a read counted as a visit: since %v", got)
	}
	for _, step := range []struct {
		name string
		wait time.Duration
		want func(opened time.Time) time.Time
	}{
		{"first visit", 0, func(time.Time) time.Time { return e.clock.Add(-issues.TodayFirstLook) }},
		{"back at once", time.Minute, nil},
		{"back after exactly the limit", issues.TodayAway, nil},
		{"back after longer", issues.TodayAway + time.Nanosecond, func(opened time.Time) time.Time { return opened }},
		{"back at once again", time.Minute, nil},
	} {
		before, opened := since(), e.clock
		e.after(step.wait)
		want := before
		if step.want != nil {
			want = step.want(opened)
		}
		if got := e.open(root); !got.Since.Equal(want) || !got.OpenedAt.Equal(e.clock) {
			t.Fatalf("%s: %+v, want since %v", step.name, got, want)
		}
		if got := since(); !got.Equal(want) {
			t.Fatalf("%s: the read says since %v, want %v", step.name, got, want)
		}
	}
	ana := e.actorFor(e.user("ana", "org", e.org), access.KindUser, "")
	if got := e.read(ana, "", 50).Changed.Since; !got.Equal(e.clock.Add(-issues.TodayFirstLook)) {
		t.Fatalf("another user's visit counted: since %v", got)
	}
}

func TestOpenTodayRefusals(t *testing.T) {
	e := newToday(t)
	_, err := e.dispatchAs(id(), issues.CmdOpenToday, map[string]any{"workspaceId": e.ws}, agentNamed(machineA))
	_ = code(t, err, pipeline.CodeForbidden)
	stranger := e.actorFor(e.user("eve", "", ""), access.KindUser, "")
	for name, c := range map[string]struct {
		actor     access.Actor
		workspace string
	}{"a stranger": {stranger, e.ws}, "a stranger, everywhere": {stranger, ""}, "an unknown workspace": {root, id()}} {
		t.Run(name, func(t *testing.T) {
			_, err := e.dispatchAs(id(), issues.CmdOpenToday, map[string]any{"workspaceId": c.workspace}, c.actor)
			_ = code(t, err, pipeline.CodeNotFound)
		})
	}
	// Someone with a role on one project has a Today too.
	member := e.actorFor(e.user("ana", "project", e.project.ID), access.KindUser, "")
	e.act(member, issues.CmdOpenToday, map[string]any{})
	e.after(time.Hour)
	if got := e.open(member); !got.Since.Equal(e.clock.Add(-time.Hour)) {
		t.Fatalf("opening every workspace left no visit: %+v", got)
	}
}

// Each group has a cursor of its own, and a page after the first has that
// group alone.
func TestTodayPagesEachGroup(t *testing.T) {
	e := newToday(t)
	agent := agentNamed(machineA)
	for k := range 5 {
		e.after(time.Second)
		e.add(agent, e.project.ID, fmt.Sprint("waits ", k), "Waiting")
		i := e.add(agent, e.project.ID, fmt.Sprint("claimed ", k), "")
		e.act(agent, issues.CmdClaimIssue, map[string]any{"issueId": i.ID})
		e.add(agent, e.project.ID, fmt.Sprint("changed ", k), "")
	}
	first := e.read(root, "", 2)
	for name, g := range map[string]struct {
		first  string
		cursor string
		rest   func(issues.TodayList) (string, int, string, bool)
	}{
		"waits": {titles(first.NeedsYou.Items), first.NeedsYou.NextCursor, func(l issues.TodayList) (string, int, string, bool) {
			return titles(l.NeedsYou.Items), l.NeedsYou.Count, l.NeedsYou.NextCursor, l.AgentsAtWork == nil && l.Changed == nil
		}},
		"claimed": {titles(first.AgentsAtWork.Items), first.AgentsAtWork.NextCursor, func(l issues.TodayList) (string, int, string, bool) {
			return titles(l.AgentsAtWork.Items), l.AgentsAtWork.Count, l.AgentsAtWork.NextCursor, l.NeedsYou == nil && l.Changed == nil
		}},
		"changed": {changed(first.Changed), first.Changed.NextCursor, func(l issues.TodayList) (string, int, string, bool) {
			return changed(l.Changed), l.Changed.Count, l.Changed.NextCursor, l.NeedsYou == nil && l.AgentsAtWork == nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			all, cursor := g.first, g.cursor
			for cursor != "" {
				var page string
				var count int
				var alone bool
				page, count, cursor, alone = g.rest(e.read(root, cursor, 2))
				if count != 5 || !alone {
					t.Fatalf("count %d, alone %v", count, alone)
				}
				all += ", " + page
			}
			if want := strings.ReplaceAll("X 4, X 3, X 2, X 1, X 0", "X", name); all != want {
				t.Fatalf("pages = %q, want %q", all, want)
			}
		})
	}
	// A page cut to nothing goes on from the group's start.
	first.Changed.Cut(0)
	if got := changed(e.read(root, first.Changed.NextCursor, 2).Changed); got != "changed 4, changed 3" {
		t.Fatalf("from the start: %q", got)
	}
}

// The last line of Today names the latest issue the user finished today, of
// those it counts alone.
func TestTodayNamesTheLastIssueDone(t *testing.T) {
	e := newToday(t)
	uid := e.user("ana", "project", e.project.ID)
	ana := e.actorFor(uid, access.KindUser, "")
	hidden := e.env.project("Hidden", "HID")
	done := func(projectID, title, assignee string) issues.Issue {
		e.after(time.Minute)
		i := e.add(root, projectID, title, "")
		if assignee != "" {
			e.act(root, issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": assignee})
		}
		e.act(root, issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "Done"})
		return i
	}
	if l := e.read(ana, "", 50); l.DoneToday != 0 || l.LastDone != nil {
		t.Fatalf("with none done: %d, %+v", l.DoneToday, l.LastDone)
	}
	done(e.project.ID, "first", uid)
	second := done(e.project.ID, "second", uid)
	done(e.project.ID, "nobody's", "")
	trashed := done(e.project.ID, "trashed", uid)
	e.act(root, history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": trashed.ID})
	secret := done(hidden.ID, "secret", "")
	e.orgExec(`UPDATE issue SET assignee_id = ? WHERE issue_id = ?`, uid, secret.ID)
	l := e.read(ana, "", 50)
	if l.DoneToday != 2 || l.LastDone == nil || *l.LastDone != (issues.TodayDone{Key: second.Key, Title: "second"}) {
		t.Fatalf("done = %d, last %+v, want 2 and %s", l.DoneToday, l.LastDone, second.Key)
	}
	e.after(24 * time.Hour)
	if l := e.read(ana, "", 50); l.DoneToday != 0 || l.LastDone != nil {
		t.Fatalf("the next day: %d, %+v", l.DoneToday, l.LastDone)
	}
}

// Who put an issue in its status is its last change of status, or its
// creation, whatever else changed since; only for who can read it.
func TestIntoStatus(t *testing.T) {
	e := newToday(t)
	uid := e.user("ana", "project", e.project.ID)
	agent := e.actorFor(uid, access.KindAgent, "Claude Code")
	i := e.add(root, e.project.ID, "Paint", "")
	made := e.clock
	into := func(a access.Actor) *history.Change {
		t.Helper()
		c, err := history.NewReader(sqlite.NewHistoryStore(e.m)).As(a, e.org).IntoStatus(context.Background(), e.project.ID, i.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if c := into(root); c == nil || c.Command != issues.CmdCreateIssue || !c.At.Equal(made) {
		t.Fatalf("new: %+v", c)
	}
	e.after(time.Minute)
	e.act(agent, issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "Waiting"})
	moved := e.clock
	e.after(time.Minute)
	e.act(root, issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": "high"})
	if c := into(root); c == nil || c.Client != "Claude Code" || c.ActorKind != string(access.KindAgent) || !c.At.Equal(moved) {
		t.Fatalf("moved: %+v", c)
	}
	outsider := e.actorFor(e.user("bob", "project", e.env.project("Other", "OTH").ID), access.KindUser, "")
	if c := into(outsider); c != nil {
		t.Fatalf("for someone who can't read it: %+v", c)
	}
}
