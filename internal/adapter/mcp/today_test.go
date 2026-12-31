package mcp_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// An agent finds what waits for its user, group by group, each through its
// own cursor when the answer is too big for one page.
func TestMCPTodayGroups(t *testing.T) {
	s := newSpace(t)
	s.issue("First")
	var waits string
	for _, st := range s.ok("issue_list", args{"projectId": s.project}).list("statuses") {
		if st["waitsForPerson"] != false {
			t.Fatalf("a new project's status waits for a person: %+v", st)
		}
		if st.str("name") == "In progress" {
			waits = st.str("id")
		}
	}
	s.ok("project_status_set_waits", args{"projectId": s.project, "statusId": waits, "waitsForPerson": true})
	for _, st := range s.ok("issue_list", args{"projectId": s.project}).list("statuses") {
		if (st["waitsForPerson"] == true) != (st.str("id") == waits) {
			t.Fatalf("after the switch: %+v", st)
		}
	}
	const each = 30
	for _, kind := range []string{"waits", "claimed", "changed"} {
		items := make([]args, each)
		for k := range items {
			items[k] = args{"title": fmt.Sprintf("%s %02d %s", kind, k, strings.Repeat("t", 30))}
			if kind == "waits" {
				items[k]["status"] = "In progress"
			}
		}
		for _, i := range s.ok("issue_create_many", args{"projectId": s.project, "issues": items}).list("issues") {
			if kind == "claimed" {
				s.ok("issue_claim", args{"key": i.str("key")})
			}
		}
	}

	first := s.ok("issue_today", args{})
	for group, kind := range map[string]string{"needsYou": "waits", "agentsAtWork": "claimed", "changed": "changed"} {
		got := s.todayGroup(first, group, kind, each)
		slices.Sort(got)
		if got = slices.Compact(got); len(got) != each {
			t.Errorf("%s has %d of %d issues", group, len(got), each)
		}
	}
	if n := first.obj("needsYou")["count"]; n != float64(each) {
		t.Errorf("needsYou counts %v, want %d", n, each)
	}
	var visits int
	s.query(pipeline.OrgFile(s.org), `SELECT count(*) FROM today_visit`, &visits)
	if visits != 0 {
		t.Errorf("an agent's read counted as a visit")
	}
	s.dispatch(issues.CmdOpenToday, args{"orgId": s.org})
	s.query(pipeline.OrgFile(s.org), `SELECT count(*) FROM today_visit`, &visits)
	if visits != 1 {
		t.Errorf("opening Today left %d visits, want 1", visits)
	}
}

// todayGroup reads the group page after page, and returns the titles in it
// that start with prefix.
func (s *space) todayGroup(first result, group, prefix string, most int) (titles []string) {
	s.t.Helper()
	page := first.obj(group)
	for range most {
		for _, i := range page.list("items") {
			title := i.obj("issue").str("title")
			if group == "changed" {
				title = i.str("itemName")
			}
			if strings.HasPrefix(title, prefix) {
				titles = append(titles, title)
			}
		}
		cursor := page.str("nextCursor")
		if cursor == "" {
			break
		}
		page = s.ok("issue_today", args{"cursor": cursor}).obj(group)
	}
	return titles
}
