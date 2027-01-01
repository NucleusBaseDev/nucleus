package issues_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// screen reads a page as the web app's List and Board do.
func (e *env) screen(projectID string, q issues.ListQuery, cursor string, limit int) issues.IssueList {
	e.t.Helper()
	l, ok, err := e.r.ScreenIssues(context.Background(), root, e.org, projectID, q, cursor, limit)
	if err != nil || !ok {
		e.t.Fatalf("issues: ok=%v err=%v", ok, err)
	}
	return l
}

func (e *env) described(projectID, markdown string) issues.Issue {
	e.t.Helper()
	return decodeIssue(e.t, e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": projectID, "title": "Paint", "markdown": markdown}))
}

func TestCriteriaCount(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	for name, c := range map[string]struct {
		markdown string
		want     issues.Criteria
	}{
		"no description":       {"", issues.Criteria{}},
		"no criteria":          {"## Goal\n\n- [x] Not one\n", issues.Criteria{}},
		"only its own section": {"- [x] Before\n\n## Acceptance criteria\n\n- [x] One\n- [ ] Two\n\n## Outcome\n\n- [x] After\n", issues.Criteria{Done: 1, Total: 2}},
		"any case, and nested": {"# acceptance  CRITERIA\n\n- [x] One\n  - [x] Under it\n\n### Later\n\n- [ ] Two\n", issues.Criteria{Done: 2, Total: 3}},
		"inside a callout":     {"## Goal\n\n> [!NOTE]\n> ## Acceptance criteria\n>\n> - [x] One\n> - [ ] Two\n\n- [x] Outside\n", issues.Criteria{Done: 1, Total: 2}},
		"plain bullets":        {"## Acceptance criteria\n\n- One\n- Two\n", issues.Criteria{}},
		"two such sections":    {"## Acceptance criteria\n\n- [x] One\n\n## Acceptance criteria\n\n- [ ] Two\n", issues.Criteria{}},
	} {
		t.Run(name, func(t *testing.T) {
			i := e.described(p.ID, c.markdown)
			if i.Criteria == nil || *i.Criteria != c.want {
				t.Errorf("written: %+v, want %+v", i.Criteria, c.want)
			}
			l := e.screen(p.ID, issues.ListQuery{}, "", 1)
			if got := l.Issues[0].Criteria; got == nil || *got != c.want {
				t.Errorf("listed: %+v, want %+v", got, c.want)
			}
			v := e.byKey(i.Key)
			if err := v.CountCriteria(t.Context()); err != nil || *v.Issue.Criteria != c.want {
				t.Errorf("read: %+v %v, want %+v", v.Issue.Criteria, err, c.want)
			}
		})
	}
}

// TestCriteriaFollowChanges: a count kept from an earlier read is used only
// for the description it was made of.
func TestCriteriaFollowChanges(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.described(p.ID, "## Acceptance criteria\n\n- [ ] One\n- [ ] Two\n")
	listed := func(want issues.Criteria) {
		t.Helper()
		if got := e.screen(p.ID, issues.ListQuery{}, "", 0).Issues[0].Criteria; got == nil || *got != want {
			t.Fatalf("criteria = %+v, want %+v", got, want)
		}
	}
	listed(issues.Criteria{Total: 2})
	e.must(issues.CmdCheckCriteria, map[string]any{"issueId": i.ID, "items": []map[string]any{{"n": 2}}, "checked": true})
	listed(issues.Criteria{Done: 1, Total: 2})
	// A change of another field says nothing about the criteria.
	if got := decodeIssue(t, e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Mow"})); got.Criteria != nil {
		t.Fatalf("a title change counted %+v", got.Criteria)
	}
	listed(issues.Criteria{Done: 1, Total: 2})
	if got := e.list(p.ID).Issues[0].Criteria; got != nil {
		t.Fatalf("Issues counted %+v", got)
	}
}

func TestDoneThisWeek(t *testing.T) {
	e := newEnv(t)
	p, other := e.project("Build", "BLD"), e.project("Other", "OTH")
	status := func(p issues.ProjectResult, category string) string {
		k := slices.IndexFunc(p.Statuses, func(s issues.Status) bool { return s.Category == category })
		return p.Statuses[k].ID
	}
	move := func(i issues.Issue, to string) {
		e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": to})
	}
	count := func(want int64) {
		t.Helper()
		if got := e.screen(p.ID, issues.ListQuery{}, "", 1).DoneThisWeek; got != want {
			t.Errorf("list: %d done this week, want %d", got, want)
		}
		if got := e.overview(p.ID, issues.OverviewQuery{}).DoneThisWeek; got != want {
			t.Errorf("overview: %d done this week, want %d", got, want)
		}
	}
	done := status(p, issues.CategoryDone)
	count(0)
	start := time.Now().UTC()
	assigned, unassigned, trashed := e.issue(p.ID, "Ana's"), e.issue(p.ID, "Nobody's"), e.issue(p.ID, "Trashed")
	e.issue(p.ID, "Open")
	e.orgExec(`UPDATE issue SET assignee_id = ? WHERE issue_id = ?`, e.user("ana", "org", e.org), assigned.ID)
	e.orgExec(`UPDATE issue SET assignee_id = ? WHERE issue_id = ?`, e.user("bo", "org", e.org), trashed.ID)
	for _, i := range []issues.Issue{assigned, unassigned, trashed} {
		move(i, done)
	}
	move(e.issue(other.ID, "Elsewhere"), status(other, issues.CategoryDone))
	count(3)
	e.must(history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": trashed.ID})
	count(2)
	move(assigned, status(p, issues.CategoryUnstarted))
	count(1)
	defer issues.SetClock(func() time.Time { return start.Add(issues.DoneWeek - time.Minute) })()
	count(1)
	defer issues.SetClock(func() time.Time { return start.Add(issues.DoneWeek + time.Hour) })()
	count(0)
}

// longDescription is a description of 5 to 10 KB as stored, with criteria.
func longDescription(n int) json.RawMessage {
	block := func(kind string, attrs map[string]any, content ...any) map[string]any {
		a := map[string]any{"id": id()}
		for k, v := range attrs {
			a[k] = v
		}
		return map[string]any{"type": kind, "attrs": a, "content": content}
	}
	text := func(s string) any { return map[string]any{"type": "text", "text": s} }
	words := strings.Repeat("the board shows what is moving and what is stuck ", 5)
	var content, items []any
	for s, name := range []string{"Problem", "Goal", "Steps to reproduce", "Out of scope"} {
		content = append(content, block("heading", map[string]any{"level": 2}, text(name)))
		for range 2 + (n+s)%3 {
			content = append(content, block("paragraph", nil, text(words)))
		}
	}
	for k := range 3 + n%5 {
		items = append(items, block("taskItem", map[string]any{"checked": k < n%4}, block("paragraph", nil, text(words[:120]))))
	}
	content = append(content, block("heading", map[string]any{"level": 2}, text(issues.DefaultCriteriaSection)), block("taskList", nil, items...))
	raw, _ := json.Marshal(map[string]any{"schemaVersion": 1, "content": content})
	return raw
}

// TestCriteriaLatencyGuard times a board's read with the criteria and without
// them, as it was before they were counted.
func TestCriteriaLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("measures time")
	}
	e := newEnv(t)
	p := e.bigProject(issues.DefaultPageSize)
	bytes := 0
	for k := range 50 {
		d := longDescription(k)
		bytes += len(d)
		e.orgExec(`UPDATE issue SET description = ? WHERE number % 50 = ?`, string(d), k)
	}
	q := issues.ListQuery{Group: issues.GroupStatus}
	timed := func(read func(string, issues.ListQuery, string, int) issues.IssueList) time.Duration {
		start := time.Now()
		read(p.ID, q, "", issues.DefaultPageSize)
		return time.Since(start)
	}
	var before, first, later []time.Duration
	for range 21 {
		before = append(before, timed(e.query))
		e.r = issues.NewReader(sqlite.NewIssuesStore(e.m))
		first = append(first, timed(e.screen))
		later = append(later, timed(e.screen))
	}
	for _, d := range [][]time.Duration{before, first, later} {
		slices.Sort(d)
	}
	t.Logf("%d issues of %d KB, median: without criteria %v, first read %v (guard +150 ms), later %v (guard +20 ms)",
		issues.DefaultPageSize, bytes/50/1024, before[10], first[10], later[10])
	if first[10]-before[10] > 150*time.Millisecond || later[10]-before[10] > 20*time.Millisecond {
		t.Errorf("counting criteria is over its guard")
	}
}
