package issues_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// ticks is an issue whose description has one of three criteria ticked.
type ticks struct {
	*env
	i issues.Issue
}

const criteriaText = "## Goal\n\nPaint it.\n\n- [ ] Not one\n\n## Acceptance criteria\n\n- [x] One\n- [ ] Two\n- [ ] Three\n"

func newTicks(t *testing.T) *ticks {
	t.Helper()
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	return &ticks{e, e.described(p.ID, criteriaText)}
}

// save writes the description with old replaced by new in its stored JSON, as
// a browser tab's autosave does.
func (e *ticks) save(tab, old, next string) {
	e.t.Helper()
	now := e.byKey(e.i.Key).Issue
	tree := strings.Replace(string(now.Description), old, next, 1)
	if tree == string(now.Description) {
		e.t.Fatalf("no %q in %s", old, tree)
	}
	b, err := json.Marshal(map[string]any{"orgId": e.org, "issueId": e.i.ID, "baseContentRevision": now.ContentRevision, "content": json.RawMessage(tree)})
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: id(), Name: issues.CmdUpdateDescription, TabID: tab, Payload: b, Actor: root}); err != nil {
		e.t.Fatal(err)
	}
}

// tick sets criterion n, from 1, in a tab.
func (e *ticks) tick(tab string, n int, checked bool) {
	e.t.Helper()
	tree := string(e.byKey(e.i.Key).Issue.Description)
	item := tree[strings.Index(tree, `"Acceptance criteria"`):]
	for range n {
		item = item[strings.Index(item, `"checked"`)+1:]
	}
	// From the state to the next id, which makes it the only one.
	item = `"` + item[:strings.Index(item, `"id":"`)+6+36]
	was, is := `"checked":false`, `"checked":true`
	if !checked {
		was, is = is, was
	}
	e.save(tab, item, strings.Replace(item, was, is, 1))
}

// told is what the entries after the creation say: "criteria,description criteria: 1 > 2".
func (e *ticks) told() string {
	e.t.Helper()
	e.values(root, e.i.ID) // The feed tells the same values.
	var out []string
	for _, x := range e.timeline(root, e.i.ID, "", 200).Entries[1:] {
		out = append(out, strings.TrimSpace(strings.Join(x.ChangedFields, ",")+" "+told(x.Changes)))
	}
	return strings.Join(out, " | ")
}

func (e *ticks) check(want string) {
	e.t.Helper()
	if got := e.told(); got != want {
		e.t.Fatalf("told %q, want %q", got, want)
	}
}

func TestTickedCriteriaAreTold(t *testing.T) {
	section := func(md string) map[string]any {
		return map[string]any{"section": "Acceptance criteria", "markdown": "## Acceptance criteria\n\n" + md}
	}
	whole := func(old, next string) map[string]any {
		return map[string]any{"markdown": strings.Replace(criteriaText, old, next, 1)}
	}
	items := func(checked bool, n ...int) map[string]any {
		var refs []map[string]any
		for _, k := range n {
			refs = append(refs, map[string]any{"n": k})
		}
		return map[string]any{"items": refs, "checked": checked}
	}
	goal := items(true, 1)
	goal["section"] = "Goal"
	for name, c := range map[string]struct {
		command string
		payload map[string]any
		want    string
	}{
		"check two":             {issues.CmdCheckCriteria, items(true, 2, 3), "criteria criteria: 1 > 3"},
		"untick the only one":   {issues.CmdCheckCriteria, items(false, 1), "criteria criteria: 1 > 0"},
		"check in another part": {issues.CmdCheckCriteria, goal, "description"},
		"whole, a tick":         {issues.CmdUpdateDescription, whole("[ ] Two", "[x] Two"), "criteria criteria: 1 > 2"},
		"whole, tick and text":  {issues.CmdUpdateDescription, whole("it.\n\n- [ ] Not one\n\n## Acceptance criteria\n\n- [x] One\n- [ ]", "all.\n\n- [ ] Not one\n\n## Acceptance criteria\n\n- [x] One\n- [x]"), "description,criteria criteria: 1 > 2"},
		"whole, text":           {issues.CmdUpdateDescription, whole("Paint it", "Paint all"), "description"},
		"whole, a ticked more":  {issues.CmdUpdateDescription, whole("- [ ] Three\n", "- [ ] Three\n- [x] Four\n"), "description"},
		"section, ticks":        {issues.CmdUpdateDescriptionSection, section("- [x] One\n- [x] Two\n- [x] Three\n"), "criteria criteria: 1 > 3"},
		"section, tick, text":   {issues.CmdUpdateDescriptionSection, section("- [x] One\n- [x] Two rooms\n- [ ] Three\n"), "description,criteria criteria: 1 > 2"},
		"section, one less":     {issues.CmdUpdateDescriptionSection, section("- [ ] Two\n- [ ] Three\n"), "description"},
		"section, a tick moved": {issues.CmdUpdateDescriptionSection, section("- [ ] One\n- [x] Two\n- [ ] Three\n"), "description"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTicks(t)
			c.payload["issueId"] = e.i.ID
			if c.command != issues.CmdCheckCriteria {
				c.payload["baseContentRevision"] = e.byKey(e.i.Key).Issue.ContentRevision
			}
			e.must(c.command, c.payload)
			e.check(c.want)
		})
	}
}

func TestTicksOfTwoCommands(t *testing.T) {
	e := newTicks(t)
	for _, checked := range []bool{true, false} {
		e.must(issues.CmdCheckCriteria, map[string]any{"issueId": e.i.ID, "items": []map[string]any{{"n": 2}}, "checked": checked})
	}
	e.check("criteria criteria: 1 > 2 | criteria criteria: 2 > 1")
}

// The saves of one tab are one entry, which tells the ticks of them all.
func TestTicksJoinABurst(t *testing.T) {
	e := newTicks(t)
	e.save("tab", "Paint it", "Paint all")
	e.check("description")
	e.tick("tab", 2, true)
	e.check("description,criteria criteria: 1 > 2")
	e.tick("tab", 3, true)
	e.check("description,criteria criteria: 1 > 3")
	e.tick("tab", 3, false)
	e.tick("tab", 2, false)
	e.check("description")

	// Another tab has its own entry, and ticks alone are only that.
	e.tick("other", 2, true)
	e.tick("other", 3, true)
	e.check("description | criteria criteria: 1 > 3")
	e.save("other", "Paint all", "Paint it")
	e.check("description | criteria,description criteria: 1 > 3")
}

func TestTicksTakenBackInABurst(t *testing.T) {
	e := newTicks(t)
	e.tick("tab", 2, true)
	e.tick("tab", 2, false)
	e.check("description")
}

// A tick by someone else between two saves is theirs alone: the tab goes on in a new entry.
func TestTicksOfOthersInABurst(t *testing.T) {
	e := newTicks(t)
	e.save("tab", "Paint it", "Paint all")
	e.tick("tab", 1, false)
	e.must(issues.CmdCheckCriteria, map[string]any{"issueId": e.i.ID, "items": []map[string]any{{"n": 1}, {"n": 2}}, "checked": true})
	e.tick("tab", 3, true)
	e.check("description,criteria criteria: 1 > 0 | criteria criteria: 0 > 2 | criteria criteria: 2 > 3")
}

// A burst keeps its place in the list, and says when its last save was.
func TestTimelineTellsTheLastSave(t *testing.T) {
	e := newTicks(t)
	e.tick("tab", 2, true)
	first := e.timeline(root, e.i.ID, "", 200).Entries[1]
	e.tick("tab", 3, true)
	last := e.timeline(root, e.i.ID, "", 200).Entries[1]
	if first.UpdatedAt != nil || last.ID != first.ID || !last.At.Equal(first.At) || last.UpdatedAt == nil || !last.UpdatedAt.After(last.At) {
		t.Fatalf("first = %+v, last = %+v", first, last)
	}
}

func TestTicksAfterTheBurst(t *testing.T) {
	e := newTicks(t)
	e.tick("tab", 2, true)
	// The issue was made before its first tick, and both are in the past.
	for tab, ago := range map[string]time.Duration{"": 2 * time.Hour, "tab": history.CoalesceWindow + time.Minute} {
		past := time.Now().Add(-ago).UTC().Format("2006-01-02T15:04:05.000000000Z")
		e.orgExec(`UPDATE activity SET created_at = ?, updated_at = ? WHERE tab_id = ?`, past, past, tab)
	}
	e.tick("tab", 3, true)
	e.check("criteria criteria: 1 > 2 | criteria criteria: 2 > 3")
}

// A row written before ticks were recorded has no values to add to.
func TestTicksJoinAnOldRow(t *testing.T) {
	e := newTicks(t)
	e.tick("tab", 2, true)
	e.orgExec(`UPDATE activity SET changes = NULL, changed_fields = '["description"]' WHERE tab_id = 'tab'`)
	e.check("description")
	e.tick("tab", 3, true)
	e.check("description,criteria criteria: 2 > 3")
}

// Today tells the ticks of an item's last change, and no other value.
func TestTodayTellsTicks(t *testing.T) {
	e := newToday(t)
	ana := e.actorFor(e.user("ana", "org", e.org), "user", "")
	e.after(time.Hour)
	i := decodeIssue(t, e.act(root, issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": e.project.ID, "title": "Paint", "markdown": criteriaText}))
	last := func() string {
		t.Helper()
		l := e.read(ana, "", 50)
		if len(l.Changed.Items) != 1 {
			t.Fatalf("changed = %+v", l.Changed.Items)
		}
		return told(l.Changed.Items[0].Last.Changes)
	}
	e.after(time.Minute)
	e.act(root, issues.CmdCheckCriteria, map[string]any{"issueId": i.ID, "items": []map[string]any{{"n": 2}, {"n": 3}}, "checked": true})
	if got := last(); got != "criteria: 1 > 3" {
		t.Errorf("after the ticks: %q", got)
	}
	e.after(time.Minute)
	e.act(root, issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Sand"})
	if got := last(); got != "" {
		t.Errorf("after a new title: %q", got)
	}
}
