package issues_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// bigProject is a project of n issues with many equal values, sub-issues in
// and out of their parent's group, and assignees who left. Issue n has the
// parent n/5 when 5 divides it.
func (e *env) bigProject(n int) issues.ProjectResult {
	e.t.Helper()
	p := e.project("Build", "BLD")
	for from := 0; from < n; from += issues.MaxBatch {
		items := make([]map[string]any, min(issues.MaxBatch, n-from))
		for k := range items {
			items[k] = map[string]any{"title": fmt.Sprintf("Issue %d", (from+k)%40), "status": p.Statuses[(from+k)%7%len(p.Statuses)].ID,
				"priority": issues.Priorities[(from+k)%3%len(issues.Priorities)], "type": p.Types[(from+k)%4%len(p.Types)].ID}
		}
		e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": items})
	}
	ana, bo := e.user("ana", "org", e.org), e.user("bo", "workspace", e.ws)
	// Made in this order, so that their ids and their names sort differently.
	second, first := e.user("a_x", "", ""), e.user("A1", "", "")
	e.orgExec(`UPDATE issue SET assignee_id = CASE number % 6 WHEN 0 THEN ? WHEN 1 THEN ? WHEN 2 THEN ? WHEN 3 THEN ? END,
		due_date = CASE WHEN number % 4 = 0 THEN NULL ELSE printf('2026-12-%02d', number % 28 + 1) END,
		updated_at = printf('2026-12-%02dT00:00:00.000000000Z', number % 9 + 1)`, ana, bo, second, first)
	e.orgExec(`UPDATE issue SET parent_id = (SELECT p.issue_id FROM issue p WHERE p.number = issue.number / 5) WHERE number % 5 = 0`)
	for k, name := range []string{"Bug", "UI", "Docs"} {
		e.orgExec(`INSERT INTO issue_label (org_id, issue_id, label_id) SELECT org_id, issue_id, ? FROM issue WHERE number % ? = 0`, e.label(p.ID, name), k+2)
	}
	return p
}

func (e *env) overview(projectID string, q issues.OverviewQuery) issues.ListOverview {
	e.t.Helper()
	o, ok, err := e.r.Overview(context.Background(), root, e.org, projectID, q)
	if err != nil || !ok {
		e.t.Fatalf("overview %+v: ok=%v err=%v", q, ok, err)
	}
	return o
}

// everyIssue reads every page of the list, with the counts of its first page.
func (e *env) everyIssue(projectID string, q issues.ListQuery) (all []issues.Issue, groups []issues.GroupCount) {
	e.t.Helper()
	for cursor := ""; ; {
		l := e.query(projectID, q, cursor, issues.MaxPageSize)
		if cursor == "" {
			groups = l.Groups
		}
		all = append(all, l.Issues...)
		if cursor = l.NextCursor; cursor == "" {
			return all, groups
		}
	}
}

// onScreen works out the order of the screen from the whole list, another way
// than the server does: a nested issue sorts by the places of the issues above
// it in its group and then its own.
func onScreen(all []issues.Issue, groups []issues.GroupCount, group string, nested bool) []string {
	names := map[string]string{}
	for _, i := range all {
		names[i.AssigneeID] = i.AssigneeName
	}
	if group == issues.GroupAssignee {
		// Two members, then the two who left by name, then no assignee.
		left := []string{"A1", "a_x"}
		slices.SortFunc(groups[2:4], func(a, b issues.GroupCount) int {
			return slices.Index(left, names[a.Value]) - slices.Index(left, names[b.Value])
		})
	}
	if len(groups) == 0 {
		groups = []issues.GroupCount{{}}
	}
	var out []string
	for _, g := range groups {
		at := map[string]int{}
		var in []issues.Issue
		for _, i := range all {
			if inGroup(i, group, g.Value) {
				at[i.ID] = len(in)
				in = append(in, i)
			}
		}
		if nested {
			parent := map[string]string{}
			for _, i := range in {
				parent[i.ID] = i.ParentID
			}
			path := func(i issues.Issue) (p []int) {
				for id := i.ID; ; id = parent[id] {
					k, ok := at[id]
					if !ok {
						slices.Reverse(p)
						return p
					}
					p = append(p, k)
				}
			}
			slices.SortFunc(in, func(a, b issues.Issue) int { return slices.Compare(path(a), path(b)) })
		}
		for _, i := range in {
			if !slices.Contains(out, i.Key) {
				out = append(out, i.Key)
			}
		}
	}
	return out
}

func inGroup(i issues.Issue, group, value string) bool {
	switch group {
	case issues.GroupStatus:
		return i.StatusID == value
	case issues.GroupType:
		return i.TypeID == value
	case issues.GroupAssignee:
		return i.AssigneeID == value
	case issues.GroupPriority:
		return i.Priority == value
	case issues.GroupLabel:
		return slices.Contains(i.LabelIDs, value) || value == "" && len(i.LabelIDs) == 0
	}
	return true
}

// checkOverview compares the overview with the whole list: the counts, and
// the place of issues at the start, the end and in between.
func (e *env) checkOverview(projectID string, q issues.ListQuery, layout string) {
	e.t.Helper()
	all, groups := e.everyIssue(projectID, q)
	ids := map[string]string{}
	for _, i := range all {
		ids[i.Key] = i.ID
	}
	wantGroups := fmt.Sprint(groups)
	order := onScreen(all, groups, q.Group, layout == issues.LayoutList)
	n := len(order)
	if n < 10 {
		e.t.Fatalf("%+v: only %d issues", q, n)
	}
	key := func(i *issues.IssueSummary) string {
		if i == nil {
			return ""
		}
		return i.Key
	}
	for _, at := range []int{0, 1, n / 3, n / 2, n - 2, n - 1} {
		o := e.overview(projectID, issues.OverviewQuery{ListQuery: q, Layout: layout, IssueID: ids[order[at]]})
		around := append(append([]string{""}, order...), "")
		if o.Total != n || o.Position != at+1 || key(o.Previous) != around[at] || key(o.Next) != around[at+2] {
			e.t.Fatalf("%+v %s: %s is %d of %d between %q and %q, want %d of %d between %q and %q", q, layout, order[at],
				o.Position, o.Total, key(o.Previous), key(o.Next), at+1, n, around[at], around[at+2])
		}
		if fmt.Sprint(o.Groups) != wantGroups {
			e.t.Fatalf("%+v: groups %v, want %v", q, o.Groups, wantGroups)
		}
	}
}

func TestOverviewMatchesTheList(t *testing.T) {
	e := newEnv(t)
	p := e.bigProject(1200)
	filters := map[string]issues.ListQuery{
		"all":      {},
		"status":   {Statuses: []string{"Todo", "In progress"}},
		"type":     {Types: []string{"Task"}},
		"assignee": {Assignees: []string{"ana", "none"}},
		"priority": {Priorities: []string{"low", "none"}},
		"label":    {Labels: []string{"Bug", "none"}},
		"due":      {Due: []string{"overdue", "none"}, Today: "2026-12-15"},
		"text":     {Text: "issue 1"},
	}
	for name, f := range filters {
		t.Run("filter "+name, func(t *testing.T) {
			f.Group = issues.GroupStatus
			e := &env{t: t, m: e.m, d: e.d, r: e.r, org: e.org, ws: e.ws}
			e.checkOverview(p.ID, f, issues.LayoutList)
			e.checkOverview(p.ID, f, issues.LayoutBoard)
		})
	}
	for _, sort := range issues.SortFields {
		for _, dir := range []string{"asc", "desc"} {
			t.Run("sort "+sort+" "+dir, func(t *testing.T) {
				e := &env{t: t, m: e.m, d: e.d, r: e.r, org: e.org, ws: e.ws}
				e.checkOverview(p.ID, issues.ListQuery{Sort: sort, Dir: dir, Group: issues.GroupNone}, issues.LayoutList)
				e.checkOverview(p.ID, issues.ListQuery{Sort: sort, Dir: dir, Group: issues.GroupPriority}, issues.LayoutBoard)
			})
		}
	}
	for _, group := range issues.GroupFields {
		t.Run("group "+group, func(t *testing.T) {
			e := &env{t: t, m: e.m, d: e.d, r: e.r, org: e.org, ws: e.ws}
			e.checkOverview(p.ID, issues.ListQuery{Sort: "title", Group: group}, issues.LayoutList)
			e.checkOverview(p.ID, issues.ListQuery{Sort: "title", Group: group}, issues.LayoutBoard)
		})
	}
	if o := e.overview(p.ID, issues.OverviewQuery{}); o.Open != openIn(e, p.ID) || o.Total != 1200 || o.Position != 0 || o.Next != nil {
		t.Fatalf("counts only = %+v", o)
	}
}

// openIn counts the open issues from the whole list.
func openIn(e *env, projectID string) (n int64) {
	e.t.Helper()
	l := e.query(projectID, issues.ListQuery{}, "", 1)
	done := l.Statuses[slices.IndexFunc(l.Statuses, func(s issues.Status) bool { return s.Category == issues.CategoryDone })].ID
	all, _ := e.everyIssue(projectID, issues.ListQuery{})
	for _, i := range all {
		if i.StatusID != done {
			n++
		}
	}
	return n
}

// An issue the view leaves out has no place in it; the next one is where the
// view starts. The same goes for ids that aren't this project's.
func TestOverviewOutsideTheView(t *testing.T) {
	e := newEnv(t)
	p, other := e.project("Build", "BLD"), e.project("Other", "OTH")
	first, last := e.issue(p.ID, "One"), e.issue(p.ID, "Two")
	done := e.issue(p.ID, "Three")
	e.set(done, issues.CmdSetStatus, map[string]any{"status": "Done"})
	for name, issueID := range map[string]string{"left out": done.ID, "elsewhere": e.issue(other.ID, "x").ID, "unknown": id(), "no id": "x"} {
		t.Run(name, func(t *testing.T) {
			q := issues.OverviewQuery{ListQuery: issues.ListQuery{Statuses: []string{"Todo"}}, IssueID: issueID}
			if o := e.overview(p.ID, q); o.Position != 0 || o.Total != 2 || o.Previous != nil || o.Next == nil || o.Next.Key != last.Key {
				t.Fatalf("overview = %+v", o)
			}
		})
	}
	if _, err := e.trash(first.ID, ""); err != nil {
		t.Fatal(err)
	}
	if o := e.overview(p.ID, issues.OverviewQuery{IssueID: first.ID}); o.Position != 0 || o.Total != 2 || o.Open != 1 {
		t.Fatalf("in the trash = %+v", o)
	}
}

func TestOverviewRefusals(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	other, _ := e.newOrg("Other")
	ctx := context.Background()
	reader := access.UserActor(id())
	for name, read := range map[string]func() (issues.ListOverview, bool, error){
		"no role": func() (issues.ListOverview, bool, error) {
			return e.r.Overview(ctx, reader, e.org, p.ID, issues.OverviewQuery{})
		},
		"other org": func() (issues.ListOverview, bool, error) {
			return e.r.Overview(ctx, root, other, p.ID, issues.OverviewQuery{})
		},
		"no id": func() (issues.ListOverview, bool, error) {
			return e.r.Overview(ctx, root, e.org, "x", issues.OverviewQuery{})
		},
	} {
		if _, ok, err := read(); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", name, ok, err)
		}
	}
	for want, q := range map[string]issues.OverviewQuery{
		"layout": {Layout: "grid"},
		"status": {ListQuery: issues.ListQuery{Statuses: []string{"Nope"}}},
		"sort":   {ListQuery: issues.ListQuery{Sort: "size"}},
	} {
		_, _, err := e.r.Overview(ctx, root, e.org, p.ID, q)
		_ = reason(t, err, pipeline.CodeValidation, want)
	}
}

// NFR-6 coarse guard (AD-26): the overview of a 5,000-issue project stays
// well inside its 100 ms target. The guard is three times that, because CI
// runners are slow and shared.
func TestOverviewLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 5,000 issues")
	}
	e := newEnv(t)
	p := e.bigProject(5000)
	last := e.query(p.ID, issues.ListQuery{Sort: "number", Dir: "asc"}, "", 1).Issues[0].ID
	var took []time.Duration
	for range 5 {
		for _, group := range issues.GroupFields {
			for _, sort := range issues.SortFields {
				q := issues.OverviewQuery{ListQuery: issues.ListQuery{Sort: sort, Group: group}, IssueID: last}
				start := time.Now()
				e.overview(p.ID, q)
				took = append(took, time.Since(start))
			}
		}
	}
	slices.Sort(took)
	p50, p95 := took[len(took)/2], took[len(took)*95/100]
	t.Logf("overview of 5,000 issues: p50 %v, p95 %v, slowest %v (goal 100 ms, guard 300 ms)", p50, p95, took[len(took)-1])
	if p95 > 300*time.Millisecond {
		t.Fatalf("p95 %v over the 300 ms guard", p95)
	}
}
