package mcp_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Matrix: bulk create.
func TestCreateMany(t *testing.T) {
	s := newSpace(t)
	checkRefusedBatches(t, s)

	// Three, in order, in one command, from the first number: nothing was used.
	three := []args{
		{"title": "One", "status": "in progress", "type": "bug", "description": "First."},
		{"title": "Two"},
		{"clientId": "z", "title": "Three", "status": "Done"},
	}
	made := s.ok("issue_create_many", args{"projectId": s.project, "issues": three}).list("issues")
	var keys []string
	for i, m := range made {
		keys = append(keys, m.str("key"))
		if m.num("index") != int64(i) || m.str("title") != three[i]["title"] {
			t.Errorf("item %d = %+v", i, m)
		}
	}
	if !slices.Equal(keys, []string{"BLD-1", "BLD-2", "BLD-3"}) || made[2].str("clientId") != "z" {
		t.Fatalf("made = %+v", made)
	}
	if n := s.count("command_results"); s.count("command_results WHERE name = 'issues.CreateIssues'") != 1 ||
		s.count("command_results WHERE name = 'issues.CreateIssue'") != 0 {
		t.Errorf("%d command results", n)
	}
	for _, m := range made {
		if v := s.versions(m.str("issueId")); !slices.Equal(v, []string{"agent Vipin (claude-code)"}) {
			t.Errorf("%s versions = %q", m.str("key"), v)
		}
	}
	one := s.ok("issue_get", args{"key": "BLD-1"})
	if one.str("status") != "In progress" || one.str("type") != "Bug" || one.str("description") != "First.\n" ||
		one.num("contentRevision") != 1 || one.num("revision") != 1 {
		t.Errorf("BLD-1 = %+v", one)
	}
	// A full batch.
	if got := s.ok("issue_create_many", args{"projectId": s.project, "issues": newIssues(100)}).list("issues"); len(got) != 100 ||
		got[99].str("key") != "BLD-103" {
		t.Errorf("100 = %d", len(got))
	}
}

// checkRefusedBatches: a batch with a bad item, or a bad size, creates nothing.
func checkRefusedBatches(t *testing.T, s *space) {
	t.Helper()
	bad := newIssues(100)
	bad[41]["status"] = "Doing"
	bad[77]["type"] = "Chore"
	e := s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": bad})
	items := result(e.Details).list("items")
	if len(items) != 2 || items[0].num("index") != 41 || items[0].str("clientId") != "c41" || items[0].str("code") != "validation" ||
		items[1].num("index") != 77 {
		t.Fatalf("details = %+v", e.Details)
	}
	var valid []string
	for _, v := range items[0].obj("details").list("valid") {
		valid = append(valid, v.str("name"))
	}
	if !slices.Equal(valid, []string{"Backlog", "Todo", "In progress", "Review", "Done"}) {
		t.Errorf("valid = %v", valid)
	}
	if got := items[1].obj("details").list("valid"); len(got) != 3 || got[0].str("name") != "Task" {
		t.Errorf("valid types = %+v", got)
	}
	if s.count("issue") != 0 || s.count("version") != 0 || s.count("command_results WHERE name LIKE 'issues.CreateIssue%'") != 0 {
		t.Fatal("a refused batch wrote something")
	}

	e = s.refused(pipeline.CodeTooLarge, "issue_create_many", args{"projectId": s.project, "issues": newIssues(101)})
	if e.Details["limit"] != float64(100) {
		t.Errorf("101 = %+v", e.Details)
	}
	s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": []args{}})
	s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "a", "nope": 1}}})
	s.refused(pipeline.CodeNotFound, "issue_create_many", args{"projectId": uuid.NewV7().String(), "issues": newIssues(1)})
}

// newIssues are n issues for issue_create_many, named by client ids.
func newIssues(n int) []args {
	out := make([]args, n)
	for i := range out {
		out[i] = args{"clientId": fmt.Sprint("c", i), "title": fmt.Sprint("Item ", i)}
	}
	return out
}

// A batch retried with its batchId returns the same keys and creates nothing.
func TestCreateManyRetry(t *testing.T) {
	s := newSpace(t)
	batch := uuid.NewV7().String()
	send := func(titles ...string) args {
		items := make([]args, len(titles))
		for i, title := range titles {
			items[i] = args{"title": title, "description": "About " + title}
		}
		return args{"projectId": s.project, "batchId": batch, "issues": items}
	}
	keys := func(r result) (out []string) {
		for _, i := range r.list("issues") {
			out = append(out, i.str("key")+" "+i.str("issueId"))
		}
		return out
	}
	first := keys(s.ok("issue_create_many", send("One", "Two")))
	again := keys(s.ok("issue_create_many", send("One", "Two")))
	if len(first) != 2 || !slices.Equal(first, again) {
		t.Fatalf("first %v, again %v", first, again)
	}
	if s.count("issue") != 2 || s.count("version") != 2 {
		t.Fatalf("%d issues, %d versions", s.count("issue"), s.count("version"))
	}
	// The id names that batch only.
	s.refused(pipeline.CodeValidation, "issue_create_many", send("Other"))
	batch = "not-a-uuid"
	s.refused(pipeline.CodeValidation, "issue_create_many", send("One"))
	// Without one, each call is a new batch.
	without := args{"projectId": s.project, "issues": []args{{"title": "One"}}}
	s.ok("issue_create_many", without)
	if got := s.ok("issue_create_many", without).list("issues"); got[0].str("key") != "BLD-4" {
		t.Errorf("without a batchId = %+v", got)
	}
}

// A repeated create with the same entity id makes nothing new (AD-13).
func TestReplayedCreatesMakeNothingNew(t *testing.T) {
	s := newSpace(t)
	folder, page, issue := uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String()
	var first []result
	for i := range 2 {
		got := []result{
			s.ok("kb_create_folder", args{"parentId": s.home, "name": "F", "folderId": folder}),
			s.ok("kb_create_page", args{"folderId": folder, "name": "P", "markdown": "x", "pageId": page}),
			s.ok("issue_create", args{"projectId": s.project, "title": "I", "description": "d", "issueId": issue}),
		}
		if i == 0 {
			first = got
			continue
		}
		for k := range got {
			a, _ := json.Marshal(first[k])
			b, _ := json.Marshal(got[k])
			if string(a) != string(b) {
				t.Errorf("replay %d = %s, first %s", k, b, a)
			}
		}
	}
	var folders, pages, issueRows int
	s.sql(`SELECT (SELECT count(*) FROM folder WHERE parent_id IS NOT NULL), (SELECT count(*) FROM page), (SELECT count(*) FROM issue)`,
		func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&folders, &pages, &issueRows) })
	if folders != 1 || pages != 1 || issueRows != 1 || len(s.versions(page)) != 1 || len(s.versions(issue)) != 1 {
		t.Errorf("%d folders, %d pages, %d issues", folders, pages, issueRows)
	}
	if got := s.issue("next"); got.str("key") != "BLD-2" {
		t.Errorf("next key = %s", got.str("key"))
	}
	// The id of another item is refused.
	s.refused(pipeline.CodeConflict, "kb_create_page", args{"folderId": s.home, "name": "Q", "pageId": page})
}

func TestIssueTools(t *testing.T) {
	s := newSpace(t)
	spec := s.page(s.folder(s.home, "Specs"), "Spec", "x")
	got := s.ok("issue_create", args{"projectId": s.project, "title": " Build it ", "description": "One.\n\nTwo."})
	if got.str("key") != "BLD-1" || got.str("title") != "Build it" || got.str("status") != "Todo" || got.str("type") != "Task" {
		t.Fatalf("create = %+v", got)
	}
	id := got.str("issueId")
	created := blocks(s.tree(issueQuery, id))

	if got := s.ok("issue_set_title", args{"key": "bld-1", "title": "Ship it"}); got.str("title") != "Ship it" || got.num("revision") != 2 {
		t.Errorf("title = %+v", got)
	}
	if got := s.ok("issue_set_status", args{"key": "BLD-1", "status": "REVIEW"}); got.str("status") != "Review" {
		t.Errorf("status = %+v", got)
	}
	checkStatusAndType(t, s)
	checkPriorities(t, s)

	checkDescription(t, s, id, created)

	checkPageLinks(t, s, spec)
	// Every change to the issue's state was the agent's, and versioned.
	for _, v := range s.versions(id) {
		if v != "agent Vipin (claude-code)" {
			t.Errorf("version %q", v)
		}
	}
	if n := len(s.versions(id)); n != 7 {
		t.Errorf("%d versions: create, title, two statuses, type, priority, description", n)
	}
	for _, name := range []string{"issue_get", "issue_set_title"} {
		s.refused(pipeline.CodeNotFound, name, args{"key": "BLD-99", "title": "t"}.only(name))
	}
	s.refused(pipeline.CodeNotFound, "issue_link_page", args{"key": "BLD-1", "pageId": uuid.NewV7().String()})
	s.refused(pipeline.CodeNotFound, "issue_list", args{"projectId": uuid.NewV7().String()})
}

// checkStatusAndType moves BLD-1 to Done and makes it a bug.
func checkStatusAndType(t *testing.T, s *space) {
	t.Helper()
	done := ""
	for _, st := range s.ok("issue_list", args{"projectId": s.project}).list("statuses") {
		if st.str("name") == "Done" {
			done = st.str("id")
		}
	}
	if got := s.ok("issue_set_status", args{"key": "BLD-1", "status": done}); got.str("status") != "Done" {
		t.Errorf("status by id = %+v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_set_status", args{"key": "BLD-1", "status": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 5 || v[4].str("id") != done {
		t.Errorf("valid = %+v", e.Details)
	}
	if got := s.ok("issue_set_type", args{"key": "BLD-1", "type": "bug"}); got.str("type") != "Bug" {
		t.Errorf("type = %+v", got)
	}
	e = s.refused(pipeline.CodeValidation, "issue_set_type", args{"key": "BLD-1", "type": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 3 {
		t.Errorf("valid types = %+v", e.Details)
	}
}

// checkPriorities sets a priority on BLD-1 and on new issues.
func checkPriorities(t *testing.T, s *space) {
	t.Helper()
	if got := s.ok("issue_get", args{"key": "BLD-1"}); got.str("priority") != "none" {
		t.Errorf("default priority = %+v", got)
	}
	if got := s.ok("issue_set_priority", args{"key": "BLD-1", "priority": "urgent"}); got.str("priority") != "urgent" {
		t.Errorf("priority = %+v", got)
	}
	if got := s.ok("issue_create", args{"projectId": s.project, "title": "Ranked", "priority": "low"}); got.str("priority") != "low" {
		t.Errorf("create priority = %+v", got)
	}
	many := s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Ranked too", "priority": "medium"}}})
	if got := s.ok("issue_get", args{"key": many.list("issues")[0].str("key")}); got.str("priority") != "medium" {
		t.Errorf("bulk priority = %+v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_create", args{"projectId": s.project, "title": "t", "type": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 3 {
		t.Errorf("valid types = %+v", e.Details)
	}
}

// checkDescription replaces the description of BLD-1, keeping the ids of the
// blocks it had before.
func checkDescription(t *testing.T, s *space, id string, before map[string]string) {
	t.Helper()
	updated := s.ok("issue_update_description", args{"key": "BLD-1", "description": "One.\n\nTwo, changed.\n", "baseContentRevision": 1})
	if updated.num("contentRevision") != 2 {
		t.Fatalf("description = %+v", updated)
	}
	after := blocks(s.tree(issueQuery, id))
	for blockID := range before {
		if _, ok := after[blockID]; !ok {
			t.Errorf("block %q lost its id", before[blockID])
		}
	}
	e := s.refused(pipeline.CodeStaleRevision, "issue_update_description", args{"key": "BLD-1", "description": "z", "baseContentRevision": 1})
	if e.Details["contentRevision"] != float64(2) || e.Details["markdown"] != "One.\n\nTwo, changed.\n" {
		t.Errorf("stale = %+v", e.Details)
	}
}

// checkPageLinks links BLD-1 to a page, reads it with a page that mentions it,
// and unlinks it.
func checkPageLinks(t *testing.T, s *space, spec string) {
	t.Helper()
	linked := s.ok("issue_link_page", args{"key": "BLD-1", "pageId": spec})
	if again := s.ok("issue_link_page", args{"key": "BLD-1", "pageId": spec}); again.str("linkId") != linked.str("linkId") {
		t.Errorf("link again = %+v", again)
	}
	mention := s.page(s.home, "Mentions", "About [BLD-1].")
	read := s.ok("issue_get", args{"key": "BLD-1"})
	out, in := read.obj("linkedPages").list("outgoing"), read.obj("linkedPages").list("incoming")
	if len(out) != 1 || out[0].str("pageId") != spec || out[0].str("name") != "Spec" || out[0].str("path") != "Acme / Specs" ||
		out[0]["explicit"] != true || len(in) != 1 || in[0].str("pageId") != mention {
		t.Errorf("linked pages = %+v", read.obj("linkedPages"))
	}
	if read.str("description") != "One.\n\nTwo, changed.\n" || read.num("contentRevision") != 2 || read.str("status") != "Done" {
		t.Errorf("get = %+v", read)
	}
	s.ok("issue_unlink_page", args{"key": "BLD-1", "pageId": spec})
	if got := s.ok("issue_unlink_page", args{"key": "BLD-1", "pageId": spec}); got["removed"] != false {
		t.Errorf("unlink again = %+v", got)
	}
}

// only drops the title for a tool that takes none.
func (a args) only(tool string) args {
	out := args{}
	for k, v := range a {
		if k != "title" || tool == "issue_set_title" {
			out[k] = v
		}
	}
	return out
}

// TestMCPIssueAttributes: assignee, labels and due date through
// the tools, with the members and labels issue_list offers.
func TestMCPIssueAttributes(t *testing.T) {
	s := newSpace(t)
	member := uuid.NewV7().String()
	s.exec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, 'arjun', 'arjun', 'x', '2026-11-28T00:00:00.000000000Z')`, member)
	s.dispatch(org.CmdGrantRole, args{"orgId": s.org, "userId": member, "resourceKind": "project", "resourceId": s.project, "role": "editor"})
	for _, name := range []string{"UI", "Bug"} {
		s.dispatch(issues.CmdCreateLabel, args{"orgId": s.org, "projectId": s.project, "labelId": uuid.NewV7().String(), "name": name, "color": "sky"})
	}
	key := s.issue("Paint").str("key")
	l := s.ok("issue_list", args{"projectId": s.project})
	if m, _ := l["members"].([]any); len(m) != 1 || m[0] != "arjun" {
		t.Errorf("members = %v", l["members"])
	}
	if lb := l.list("labels"); len(lb) != 2 || lb[0].str("name") != "Bug" {
		t.Errorf("labels = %v", lb)
	}

	if got := s.ok("issue_set_assignee", args{"key": key, "assignee": "Arjun"}); got.str("assignee") != "arjun" {
		t.Errorf("assignee = %+v", got)
	}
	// Root is never a member.
	e := s.refused(pipeline.CodeValidation, "issue_set_assignee", args{"key": key, "assignee": "Vipin"})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "assignee" || len(v) != 1 || v[0] != "arjun" {
		t.Errorf("refusal = %+v", e.Details)
	}

	if got := s.ok("issue_change_labels", args{"key": key, "add": []string{"ui", "Bug"}}); fmt.Sprint(got["labels"]) != "[Bug UI]" {
		t.Errorf("labels = %+v", got)
	}
	e = s.refused(pipeline.CodeValidation, "issue_change_labels", args{"key": key, "add": []string{"Docs"}})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "label" || len(v) != 2 {
		t.Errorf("label refusal = %+v", e.Details)
	}
	if got := s.ok("issue_change_labels", args{"key": key, "remove": []string{"UI", "Gone"}}); fmt.Sprint(got["labels"]) != "[Bug]" {
		t.Errorf("labels after remove = %+v", got)
	}

	checkDueDate(t, s, key)
	got := s.ok("issue_get", args{"key": key})
	if got.str("assignee") != "arjun" || fmt.Sprint(got["labels"]) != "[Bug]" || got.str("dueDate") != "2026-12-31" {
		t.Errorf("issue_get = %+v", got)
	}
	if got := s.ok("issue_set_assignee", args{"key": key, "assignee": ""}); got.str("assignee") != "" {
		t.Errorf("unassigned = %+v", got)
	}
	if got := s.ok("issue_set_due_date", args{"key": key, "dueDate": ""}); got.str("dueDate") != "" {
		t.Errorf("cleared = %+v", got)
	}
}

// checkDueDate sets an issue's due date and refuses what is not a date.
func checkDueDate(t *testing.T, s *space, key string) {
	t.Helper()
	if got := s.ok("issue_set_due_date", args{"key": key, "dueDate": "2026-12-31"}); got.str("dueDate") != "2026-12-31" {
		t.Errorf("due = %+v", got)
	}
	for _, bad := range []string{"2026-02-30", "31/12/2026", "2026-12-31T10:00:00Z"} {
		if e := s.refused(pipeline.CodeValidation, "issue_set_due_date", args{"key": key, "dueDate": bad}); e.Details["reason"] != "due_date" {
			t.Errorf("%s: %+v", bad, e.Details)
		}
	}
}

// TestMCPIssueListFilters: issue_list takes the list filters, sort and
// group (FR-47) by name, and its cursor keeps the order.
func TestMCPIssueListFilters(t *testing.T) {
	s := newSpace(t)
	s.dispatch(issues.CmdCreateLabel, args{"orgId": s.org, "projectId": s.project, "labelId": uuid.NewV7().String(), "name": "Bug", "color": "sky"})
	items := make([]args, 100)
	for k := range items {
		status := "Todo"
		if k%2 == 1 {
			status = "In progress"
		}
		items[k] = args{"title": fmt.Sprintf("login %03d", 99-k), "status": status}
	}
	s.ok("issue_create_many", args{"projectId": s.project, "issues": items})
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Paint", "status": "Done"}, {"title": "login extra", "status": "Done"}}})
	s.ok("issue_change_labels", args{"key": "BLD-2", "add": []string{"bug"}})

	checkFilteredPages(t, s)

	if got := s.ok("issue_list", args{"projectId": s.project, "label": []string{"Bug"}}).list("issues"); len(got) != 1 || got[0].str("key") != "BLD-2" {
		t.Errorf("label Bug = %v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "status": []string{"Nope"}})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "status" || len(v) != 5 {
		t.Errorf("unknown status = %+v", e.Details)
	}
	// Due filters count from the caller's own date.
	s.ok("issue_set_due_date", args{"key": "BLD-2", "dueDate": "2030-01-10"})
	for today, n := range map[string]int{"2030-01-10": 1, "2030-01-11": 0, "2030-01-04": 1, "2030-01-03": 0} {
		if got := s.ok("issue_list", args{"projectId": s.project, "due": []string{"today", "week"}, "today": today}).list("issues"); len(got) != n {
			t.Errorf("today %s: %d issues, want %d", today, len(got), n)
		}
	}
	s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "today": "10/01/2030"})
}

// checkFilteredPages reads every login issue not done, by title ascending,
// across pages, with the counts by status.
func checkFilteredPages(t *testing.T, s *space) {
	t.Helper()
	a := args{"projectId": s.project, "status": []string{"todo", "In progress"}, "text": "LOGIN", "sort": "title", "dir": "asc", "group": "status"}
	var titles []string
	pages := 0
	for {
		r := s.ok("issue_list", a)
		if pages == 0 {
			groups := r.list("groups")
			if len(groups) != 5 || groups[1].str("value") != "Todo" || groups[1].num("count") != 50 || groups[2].num("count") != 50 || groups[4].num("count") != 0 {
				t.Fatalf("groups = %v", groups)
			}
		}
		for _, x := range r.list("issues") {
			titles = append(titles, x.str("title"))
		}
		pages++
		if r.str("nextCursor") == "" || pages > 10 {
			break
		}
		a["cursor"] = r.str("nextCursor")
	}
	if len(titles) != 100 || pages < 2 || titles[0] != "login 000" || titles[99] != "login 099" || !slices.IsSorted(titles) {
		t.Fatalf("%d titles in %d pages: %v ... %v", len(titles), pages, titles[:2], titles[len(titles)-2:])
	}
	// The cursor belongs to its order.
	s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "cursor": a["cursor"]})
}

// An agent places an issue by key and reads the order back.
func TestIssueReorderTool(t *testing.T) {
	s := newSpace(t)
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "a"}, {"title": "b"}, {"title": "c"}}})
	order := func(want string) {
		t.Helper()
		var keys []string
		for _, i := range s.ok("issue_list", args{"projectId": s.project, "sort": "manual"}).list("issues") {
			keys = append(keys, i.str("key"))
		}
		if got := strings.Join(keys, " "); got != want {
			t.Fatalf("order = %s, want %s", got, want)
		}
	}
	order("BLD-3 BLD-2 BLD-1")
	s.ok("issue_reorder", args{"key": "BLD-3", "after": "BLD-1"})
	order("BLD-2 BLD-1 BLD-3")
	s.ok("issue_reorder", args{"key": "BLD-3", "after": "BLD-2", "before": "BLD-1"})
	order("BLD-2 BLD-3 BLD-1")
	if e := s.refused(pipeline.CodeValidation, "issue_reorder", args{"key": "BLD-3"}); e.Details["reason"] != "place" {
		t.Errorf("no place = %+v", e.Details)
	}
}
