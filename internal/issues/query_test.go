package issues_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// orgExec runs raw SQL on the org file (bulk set-up only).
func (e *env) orgExec(query string, args ...any) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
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

// query reads one page of the filtered list.
func (e *env) query(projectID string, q issues.ListQuery, cursor string, limit int) issues.IssueList {
	e.t.Helper()
	l, ok, err := e.r.Issues(context.Background(), root, e.org, projectID, q, cursor, limit)
	if err != nil || !ok {
		e.t.Fatalf("issues %+v: ok=%v err=%v", q, ok, err)
	}
	return l
}

// all reads every page of the filtered list, limit issues a page.
func (e *env) all(projectID string, q issues.ListQuery, limit int) (keys []string, pages int) {
	e.t.Helper()
	cursor := ""
	for {
		l := e.query(projectID, q, cursor, limit)
		pages++
		for _, i := range l.Issues {
			keys = append(keys, i.Key)
		}
		if cursor = l.NextCursor; cursor == "" {
			return keys, pages
		}
		if pages > 100 {
			e.t.Fatal("too many pages")
		}
	}
}

// set runs a field command on the issue.
func (e *env) set(i issues.Issue, cmd string, payload map[string]any) {
	e.t.Helper()
	payload["issueId"] = i.ID
	e.must(cmd, payload)
}

func TestListCombinedFilters(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	e.label(p.ID, "Bug")
	e.label(p.ID, "UI")
	e.label(p.ID, "Docs")
	mk := func(title, status string, labels ...string) issues.Issue {
		i := e.issue(p.ID, title)
		e.set(i, issues.CmdSetStatus, map[string]any{"status": status})
		e.set(i, issues.CmdChangeLabels, map[string]any{"add": labels})
		return i
	}
	mk("Fix login page", "Todo", "Bug")                // BLD-1
	mk("Login 50% faster", "In progress", "Bug", "UI") // BLD-2
	mk("login_flow", "Done", "Bug")                    // BLD-3: status
	mk("Paint", "Todo", "Bug")                         // BLD-4: text
	mk("Login docs", "Todo", "Docs")                   // BLD-5: label
	mk("LOGIN retry", "Todo", "bug")                   // BLD-6
	q := issues.ListQuery{Statuses: []string{"Todo", "in progress"}, Labels: []string{"Bug"}, Text: "login"}
	keys, pages := e.all(p.ID, q, 2)
	if fmt.Sprint(keys) != "[BLD-6 BLD-2 BLD-1]" || pages != 2 {
		t.Fatalf("keys = %v in %d pages", keys, pages)
	}
	// % and _ in the text match themselves.
	for text, want := range map[string]string{"50%": "[BLD-2]", "n_f": "[BLD-3]", "%": "[BLD-2]", "_": "[BLD-3]"} {
		if keys, _ := e.all(p.ID, issues.ListQuery{Text: text}, 10); fmt.Sprint(keys) != want {
			t.Fatalf("text %q = %v, want %s", text, keys, want)
		}
	}
	// Label none: issues without a label (none here), or with Docs.
	if keys, _ := e.all(p.ID, issues.ListQuery{Labels: []string{"none", "Docs"}}, 10); fmt.Sprint(keys) != "[BLD-5]" {
		t.Fatalf("label none|Docs = %v", keys)
	}
}

func TestListSortPages(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	ana := e.user("ana", "org", e.org)
	bo := e.user("bo", "workspace", e.ws)
	dues := []string{"2026-12-20", "", "2026-12-01", "2026-12-20", "", "2026-11-30", "2026-12-20"}
	titles := []string{"beta", "Alpha", "gamma", "alpha", "Delta", "beta", "epsilon"}
	prios := []string{"high", "none", "urgent", "low", "high", "medium", "none"}
	statuses := []string{"Done", "Todo", "Backlog", "In progress", "Todo", "Review", "Todo"}
	types := []string{"Bug", "Task", "Feature", "Task", "Bug", "Task", "Feature"}
	people := []string{ana, "", bo, ana, "", bo, ana}
	for k := range dues {
		i := e.issue(p.ID, titles[k])
		e.set(i, issues.CmdSetDueDate, map[string]any{"dueDate": dues[k]})
		e.set(i, issues.CmdSetPriority, map[string]any{"priority": prios[k]})
		e.set(i, issues.CmdSetStatus, map[string]any{"status": statuses[k]})
		e.set(i, issues.CmdSetType, map[string]any{"type": types[k]})
		e.set(i, issues.CmdSetAssignee, map[string]any{"assigneeId": people[k]})
	}
	// Due ascending: dates in order, ties newest first, no date last.
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "due", Dir: "asc"}, 3); fmt.Sprint(keys) != "[BLD-6 BLD-3 BLD-7 BLD-4 BLD-1 BLD-5 BLD-2]" {
		t.Fatalf("due asc = %v", keys)
	}
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "due", Dir: "desc"}, 3); fmt.Sprint(keys) != "[BLD-7 BLD-4 BLD-1 BLD-3 BLD-6 BLD-5 BLD-2]" {
		t.Fatalf("due desc = %v", keys)
	}
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "title"}, 2); fmt.Sprint(keys) != "[BLD-4 BLD-2 BLD-6 BLD-1 BLD-5 BLD-7 BLD-3]" {
		t.Fatalf("title = %v", keys)
	}
	// Priority's own direction: urgent first, no priority last.
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "priority"}, 2); fmt.Sprint(keys) != "[BLD-3 BLD-5 BLD-1 BLD-6 BLD-4 BLD-7 BLD-2]" {
		t.Fatalf("priority = %v", keys)
	}
	// Status in list order (category, then rank); assignee by username, no one last.
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "status"}, 2); fmt.Sprint(keys) != "[BLD-3 BLD-7 BLD-5 BLD-2 BLD-4 BLD-6 BLD-1]" {
		t.Fatalf("status = %v", keys)
	}
	if keys, _ := e.all(p.ID, issues.ListQuery{Sort: "assignee"}, 2); fmt.Sprint(keys) != "[BLD-7 BLD-4 BLD-1 BLD-6 BLD-3 BLD-5 BLD-2]" {
		t.Fatalf("assignee = %v", keys)
	}
	// Every order pages without repeating or skipping an issue.
	for _, sort := range issues.SortFields {
		for _, dir := range []string{"", "asc", "desc"} {
			q := issues.ListQuery{Sort: sort, Dir: dir}
			whole, _ := e.all(p.ID, q, 100)
			paged, pages := e.all(p.ID, q, 2)
			if len(whole) != 7 || fmt.Sprint(paged) != fmt.Sprint(whole) || pages != 4 {
				t.Fatalf("%s %s: whole %v, paged %v in %d", sort, dir, whole, paged, pages)
			}
		}
	}
	// A cursor continues only the order it came from.
	l := e.query(p.ID, issues.ListQuery{Sort: "title"}, "", 2)
	_, _, err := e.r.Issues(context.Background(), root, e.org, p.ID, issues.ListQuery{}, l.NextCursor, 2)
	_ = reason(t, err, pipeline.CodeValidation, "cursor")
}

func TestListGroupCounts(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	ana := e.user("ana", "org", e.org)
	bo := e.user("bo", "workspace", e.ws)
	cy := e.user("cy", "project", p.ID)
	bug, ui := e.label(p.ID, "Bug"), e.label(p.ID, "UI")
	docs := e.label(p.ID, "Docs")
	for k, who := range []string{ana, ana, "", bo, "", ana} {
		i := e.issue(p.ID, fmt.Sprint("Issue ", k))
		e.set(i, issues.CmdSetAssignee, map[string]any{"assigneeId": who})
		if k != 3 {
			e.set(i, issues.CmdChangeLabels, map[string]any{"add": []string{"Bug"}})
		}
		if k == 1 {
			e.set(i, issues.CmdChangeLabels, map[string]any{"add": []string{"UI"}})
		}
	}
	// Counts cover the whole filtered list, not the page; Unassigned last.
	l := e.query(p.ID, issues.ListQuery{Labels: []string{"Bug"}, Group: "assignee"}, "", 1)
	want := fmt.Sprintf("[{%s 3} {%s 0} {%s 0} { 2}]", ana, bo, cy)
	if got := fmt.Sprint(l.Groups); got != want || len(l.Issues) != 1 {
		t.Fatalf("groups = %s, want %s", got, want)
	}
	// An issue with two labels counts in each; no label is "".
	l = e.query(p.ID, issues.ListQuery{Group: "label"}, "", 0)
	byID := map[string]string{bug: "Bug", ui: "UI", docs: "Docs", "": "none"}
	var got []string
	for _, g := range l.Groups {
		got = append(got, fmt.Sprintf("%s=%d", byID[g.Value], g.Count))
	}
	if strings.Join(got, " ") != "Bug=5 Docs=0 UI=1 none=1" {
		t.Fatalf("label groups = %v", got)
	}
	// Status groups in list order; none asks for nothing.
	l = e.query(p.ID, issues.ListQuery{Group: "status"}, "", 0)
	if len(l.Groups) != 5 || l.Groups[1].Value != p.Statuses[1].ID || l.Groups[1].Count != 6 {
		t.Fatalf("status groups = %v", l.Groups)
	}
	if l := e.query(p.ID, issues.ListQuery{Group: "none"}, "", 0); l.Groups != nil {
		t.Fatalf("group none = %v", l.Groups)
	}
	if l := e.query(p.ID, issues.ListQuery{Group: "priority"}, "", 0); fmt.Sprint(l.Groups) != "[{urgent 0} {high 0} {medium 0} {low 0} {none 6}]" {
		t.Fatalf("priority groups = %v", l.Groups)
	}
	// Assignee filter by username, with none for unassigned.
	if keys, _ := e.all(p.ID, issues.ListQuery{Assignees: []string{"BO", "none"}}, 10); fmt.Sprint(keys) != "[BLD-5 BLD-4 BLD-3]" {
		t.Fatalf("assignee bo|none = %v", keys)
	}
}

func TestListDueFilters(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	for k, due := range []string{"2026-12-09", "2026-12-09", "2026-12-10", "2026-12-16", "2026-12-17", ""} {
		i := e.issue(p.ID, fmt.Sprint("Issue ", k))
		e.set(i, issues.CmdSetDueDate, map[string]any{"dueDate": due})
		if k == 1 {
			e.set(i, issues.CmdSetStatus, map[string]any{"status": "Done"})
		}
	}
	for due, want := range map[string]string{
		"overdue": "[BLD-1]", "today": "[BLD-3]", "week": "[BLD-4 BLD-3]", "none": "[BLD-6]",
		"any": "[BLD-5 BLD-4 BLD-3 BLD-2 BLD-1]", "overdue,today": "[BLD-3 BLD-1]",
	} {
		q := issues.ListQuery{Due: strings.Split(due, ","), Today: "2026-12-10"}
		if keys, _ := e.all(p.ID, q, 10); fmt.Sprint(keys) != want {
			t.Fatalf("due %s = %v, want %s", due, keys, want)
		}
	}
}

func TestListRefusesUnknownValues(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	e.label(p.ID, "Bug")
	for want, q := range map[string]issues.ListQuery{
		"status":   {Statuses: []string{"Todo", "Nope"}},
		"type":     {Types: []string{"Nope"}},
		"assignee": {Assignees: []string{"zed"}},
		"priority": {Priorities: []string{"soon"}},
		"label":    {Labels: []string{"Nope"}},
		"due":      {Due: []string{"later"}},
		"sort":     {Sort: "colour"},
		"dir":      {Sort: "title", Dir: "up"},
		"group":    {Group: "colour"},
		"today":    {Due: []string{"today"}, Today: "2026-02-30"},
		"text":     {Text: strings.Repeat("x", issues.MaxFilterText+1)},
	} {
		_, _, err := e.r.Issues(context.Background(), root, e.org, p.ID, q, "", 0)
		pe := reason(t, err, pipeline.CodeValidation, want)
		if want == "status" {
			if valid, _ := pe.Details["valid"].([]map[string]any); len(valid) != 5 || valid[1]["name"] != "Todo" {
				t.Fatalf("status valid = %v", pe.Details["valid"])
			}
		}
		if want == "sort" && !slices.Equal(pe.Details["valid"].([]string), issues.SortFields) {
			t.Fatalf("sort valid = %v", pe.Details["valid"])
		}
	}
}

// BenchmarkListFilter1000 measures the filtered list of a 1000-issue project
// (NFR-6: under 100 ms; a slower result goes to the latency exceptions
// register).
func BenchmarkListFilter1000(b *testing.B) {
	e := newEnv(b)
	p := e.project("Build", "BLD")
	ana := e.user("ana", "org", e.org)
	bo := e.user("bo", "workspace", e.ws)
	bug, ui := e.label(p.ID, "Bug"), e.label(p.ID, "UI")
	for batch := range 10 {
		items := make([]map[string]any, issues.MaxBatch)
		for k := range items {
			n := batch*issues.MaxBatch + k
			items[k] = map[string]any{"title": fmt.Sprintf("Issue %d about login", n),
				"status": p.Statuses[n%len(p.Statuses)].ID, "priority": issues.Priorities[n%len(issues.Priorities)]}
		}
		e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": items})
	}
	e.orgExec(`UPDATE issue SET assignee_id = CASE number % 3 WHEN 0 THEN ? WHEN 1 THEN ? END,
		due_date = CASE WHEN number % 4 = 0 THEN NULL ELSE printf('2026-12-%02d', number % 28 + 1) END`, ana, bo)
	e.orgExec(`INSERT INTO issue_label (org_id, issue_id, label_id) SELECT org_id, issue_id, ? FROM issue WHERE number % 2 = 0`, bug)
	e.orgExec(`INSERT INTO issue_label (org_id, issue_id, label_id) SELECT org_id, issue_id, ? FROM issue WHERE number % 5 = 0`, ui)
	cases := map[string]issues.ListQuery{
		"default":  {Group: "status"},
		"filtered": {Statuses: []string{"Todo", "In progress"}, Labels: []string{"Bug"}, Text: "login", Group: "assignee"},
		"due-sort": {Sort: "due", Due: []string{"any"}, Group: "label"},
		"assignee": {Sort: "assignee", Assignees: []string{"ana", "none"}, Group: "priority"},
	}
	for name, q := range cases {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, ok, err := e.r.Issues(context.Background(), root, e.org, p.ID, q, "", 0); err != nil || !ok {
					b.Fatal(ok, err)
				}
			}
		})
	}
}

// A page continues after the key its last issue had when the page was read:
// changing that issue's sorted field between pages neither skips nor
// repeats the others.
func TestListCursorKeepsItsKey(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := map[string]issues.Issue{}
	for _, title := range []string{"apple", "banana", "cherry", "damson"} {
		made[title] = e.issue(p.ID, title)
	}
	keys := func(l issues.IssueList) (out []string) {
		for _, i := range l.Issues {
			out = append(out, i.Title)
		}
		return out
	}
	q := issues.ListQuery{Sort: "title"}
	first := e.query(p.ID, q, "", 2)
	if fmt.Sprint(keys(first)) != "[apple banana]" {
		t.Fatalf("first page = %v", keys(first))
	}
	// The page's last issue moves to the end, then to the front.
	e.set(made["banana"], issues.CmdSetTitle, map[string]any{"title": "zucchini"})
	rest := e.query(p.ID, q, first.NextCursor, 10)
	if fmt.Sprint(keys(rest)) != "[cherry damson zucchini]" {
		t.Fatalf("after a move to the end = %v", keys(rest))
	}
	e.set(made["banana"], issues.CmdSetTitle, map[string]any{"title": "aardvark"})
	rest = e.query(p.ID, q, first.NextCursor, 10)
	if fmt.Sprint(keys(rest)) != "[cherry damson]" {
		t.Fatalf("after a move to the front = %v", keys(rest))
	}
	// Numeric keys too: priority.
	e.set(made["apple"], issues.CmdSetPriority, map[string]any{"priority": "urgent"})
	e.set(made["cherry"], issues.CmdSetPriority, map[string]any{"priority": "high"})
	pq := issues.ListQuery{Sort: "priority"}
	page := e.query(p.ID, pq, "", 1)
	e.set(made["apple"], issues.CmdSetPriority, map[string]any{"priority": "low"})
	rest = e.query(p.ID, pq, page.NextCursor, 10)
	if fmt.Sprint(keys(page), keys(rest)) != "[apple] [cherry apple damson aardvark]" {
		t.Fatalf("priority pages = %v %v", keys(page), keys(rest))
	}
}
