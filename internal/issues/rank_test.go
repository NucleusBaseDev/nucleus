package issues_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

var byHand = issues.ListQuery{Sort: issues.SortManual}

// order is the project's order by hand, as titles.
func (e *env) order(projectID string) string {
	e.t.Helper()
	var titles []string
	cursor := ""
	for {
		l := e.query(projectID, byHand, cursor, 3)
		for _, i := range l.Issues {
			titles = append(titles, i.Title)
		}
		if cursor = l.NextCursor; cursor == "" {
			return strings.Join(titles, " ")
		}
	}
}

// titled makes issues so that the project's order reads as given.
func (e *env) titled(projectID string, titles ...string) map[string]issues.Issue {
	e.t.Helper()
	made := map[string]issues.Issue{}
	for k := len(titles) - 1; k >= 0; k-- {
		made[titles[k]] = e.issue(projectID, titles[k])
	}
	return made
}

func (e *env) reorder(i issues.Issue, after, before string) issues.IssueReordered {
	e.t.Helper()
	var out issues.IssueReordered
	raw := e.must(issues.CmdReorder, map[string]any{"issueId": i.ID, "after": after, "before": before})
	if err := json.Unmarshal(raw, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// Every create puts the issue on top: alone, as a sub-issue, or in a batch,
// where a later item goes above an earlier one.
func TestNewIssuesGoOnTop(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	a := e.issue(p.ID, "a")
	b := e.issue(p.ID, "b")
	e.reorder(b, a.ID, "")
	e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "sub", "parent": a.Key})
	e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{{"title": "one"}, {"title": "two"}}})
	if got := e.order(p.ID); got != "two one sub a b" {
		t.Fatalf("order = %s", got)
	}
}

func TestReorder(t *testing.T) {
	for _, c := range []struct{ name, move, after, before, want string }{
		{"below one", "a", "c", "", "b c a d e"},
		{"above one", "d", "", "b", "a d b c e"},
		{"to the top", "e", "", "a", "e a b c d"},
		{"to the bottom", "a", "e", "", "b c d e a"},
		// With hidden issues between the two, it stops at the nearer one.
		{"up between two", "e", "a", "d", "a b c e d"},
		{"down between two", "a", "b", "e", "b a c d e"},
		{"between two already", "c", "a", "e", "a b c d e"},
		{"next to it already", "b", "a", "", "a b c d e"},
		// Someone swapped the two meanwhile: below the first counts.
		{"between two that crossed", "e", "c", "b", "a b c e d"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := e.project("Build", "BLD")
			made := e.titled(p.ID, "a", "b", "c", "d", "e")
			// One neighbour by id, the other by key: both name an issue.
			got := e.reorder(made[c.move], made[c.after].ID, strings.ToLower(made[c.before].Key))
			if order := e.order(p.ID); order != c.want {
				t.Fatalf("order = %s, want %s", order, c.want)
			}
			wantRevision := made[c.move].Revision + 1
			if c.want == "a b c d e" {
				wantRevision--
			}
			if got.Revision != wantRevision || got.Respread || got.Rank != e.byKey(got.Key).Issue.Rank {
				t.Fatalf("result = %+v, want revision %d", got, wantRevision)
			}
		})
	}
}

func TestReorderRefusals(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := e.titled(p.ID, "a", "b")
	elsewhere := e.issue(e.project("Other", "OTH").ID, "x")
	for name, c := range map[string]struct {
		after  string
		code   pipeline.Code
		reason string
	}{
		"no neighbour":    {"", pipeline.CodeValidation, "place"},
		"itself":          {made["a"].Key, pipeline.CodeValidation, "place"},
		"another project": {elsewhere.ID, pipeline.CodeNotFound, "place"},
		"unknown":         {id(), pipeline.CodeNotFound, "place"},
		"unknown key":     {"BLD-99", pipeline.CodeNotFound, "place"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.dispatch(issues.CmdReorder, map[string]any{"issueId": made["a"].ID, "after": c.after})
			_ = reason(t, err, c.code, c.reason)
		})
	}
	// A neighbour that is gone leaves the other to say the place.
	e.reorder(made["b"], id(), made["a"].ID)
	if got := e.order(p.ID); got != "b a" {
		t.Fatalf("order = %s", got)
	}
	reader := editorOn(e.org, e.user("rita", "", ""), access.RoleReadOnly)
	_, err := e.dispatchAs(id(), issues.CmdReorder, map[string]any{"issueId": made["a"].ID, "before": made["b"].ID}, reader)
	_ = code(t, err, pipeline.CodeForbidden)
}

// Moves into one gap make ever longer ranks: the project's are spread before
// they get too long, and nothing else moves.
func TestReorderSpreadsLongRanks(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := e.titled(p.ID, "a", "b", "c", "d")
	other := e.project("Other", "OTH")
	untouched := e.issue(other.ID, "x")
	spread := 0
	for n := range 700 {
		// b and c take turns directly below a.
		title, want := "c", "a c b d"
		if n%2 == 1 {
			title, want = "b", "a b c d"
		}
		if e.reorder(made[title], made["a"].ID, "").Respread {
			spread++
			if got := e.order(p.ID); got != want {
				t.Fatalf("after spreading: %s, want %s", got, want)
			}
		}
	}
	if spread == 0 {
		t.Fatal("the ranks were never spread")
	}
	if got := e.order(p.ID); got != "a b c d" {
		t.Fatalf("order = %s", got)
	}
	if got := e.byKey(untouched.Key).Issue; got.Rank != untouched.Rank {
		t.Fatalf("the other project's rank = %s, was %s", got.Rank, untouched.Rank)
	}
	if got := e.byKey(made["d"].Key).Issue; got.Revision != made["d"].Revision {
		t.Fatalf("an issue that did not move has revision %d, was %d", got.Revision, made["d"].Revision)
	}
}

// Equal ranks stand newest first, and a move between them still fits.
func TestReorderBetweenEqualRanks(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := e.titled(p.ID, "a", "b", "c")
	e.orgExec(`UPDATE issue SET rank = ? WHERE issue_id IN (?, ?)`, made["a"].Rank, made["a"].ID, made["b"].ID)
	if got := e.order(p.ID); got != "a b c" {
		t.Fatalf("equal ranks = %s", got)
	}
	if !e.reorder(made["c"], made["a"].ID, made["b"].ID).Respread {
		t.Fatal("the ranks were not spread")
	}
	if got := e.order(p.ID); got != "a c b" {
		t.Fatalf("order = %s", got)
	}
}

// People moving issues at the same time all succeed, and every issue keeps a
// rank of its own.
func TestReorderAtOnce(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := e.titled(p.ID, "a", "b", "c", "d", "e", "f")
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for k := range 20 {
		title := []string{"c", "d", "e", "f"}[k%4]
		wg.Go(func() {
			payload := map[string]any{"orgId": e.org, "issueId": made[title].ID, "after": made["a"].ID, "before": made["b"].ID}
			_, err := e.dispatch(issues.CmdReorder, payload)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	ranks := map[string]bool{}
	for _, i := range e.query(p.ID, byHand, "", 0).Issues {
		ranks[i.Rank] = true
	}
	if len(ranks) != 6 {
		t.Fatalf("%d different ranks for 6 issues", len(ranks))
	}
}

// The order pages like any sort, and reversed.
func TestListManualDirection(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	made := e.titled(p.ID, "a", "b", "c")
	e.reorder(made["a"], made["b"].ID, "")
	keys, pages := e.all(p.ID, issues.ListQuery{Sort: issues.SortManual, Dir: "desc"}, 2)
	want := fmt.Sprint([]string{made["c"].Key, made["a"].Key, made["b"].Key})
	if fmt.Sprint(keys) != want || pages != 2 {
		t.Fatalf("reversed = %v in %d pages, want %s", keys, pages, want)
	}
}
