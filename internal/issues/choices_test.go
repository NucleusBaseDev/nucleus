package issues_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

const colors = ":::choose-one\n- [ ] Red\n- [ ] Blue\n- [ ] Green\n:::\n"

// newChoices is a claims project whose issue asks for a color.
func newChoices(t *testing.T) *claims {
	t.Helper()
	c := newClaims(t)
	c.describe(colors)
	return c
}

func (c *claims) describe(markdown string) {
	c.t.Helper()
	c.mustAs(person(), issues.CmdUpdateDescription, map[string]any{"markdown": markdown,
		"baseContentRevision": c.byKey(c.issue.Key).Issue.ContentRevision})
}

func (c *claims) description() string {
	c.t.Helper()
	md, err := shared.ToMarkdown(c.byKey(c.issue.Key).Issue.Description)
	if err != nil {
		c.t.Fatal(err)
	}
	return md
}

func (c *claims) choose(a access.Actor, item string, checked bool) {
	c.t.Helper()
	c.mustAs(a, issues.CmdCheckCriteria, map[string]any{"items": []any{map[string]any{"text": item}}, "checked": checked})
}

func (c *claims) rows(table string) (n int) {
	c.t.Helper()
	if err := c.m.Read(c.t.Context(), pipeline.OrgFile(c.org), func(q sqlite.Querier) error {
		return q.QueryRowContext(c.t.Context(), `SELECT count(*) FROM `+table+` WHERE item_id = ?`, c.issue.ID).Scan(&n)
	}); err != nil {
		c.t.Fatal(err)
	}
	return n
}

func (c *claims) done() *pipeline.ChoicesDone {
	c.t.Helper()
	return c.byKey(c.issue.Key).Issue.ChoicesDone
}

func TestChoicesDone(t *testing.T) {
	c := newChoices(t)
	if c.done() != nil {
		t.Fatalf("mark before anyone made one: %+v", c.done())
	}
	c.choose(person(), "Red", true)
	before := c.byKey(c.issue.Key).Issue

	raw, err := c.as(agentNamed(machineA), issues.CmdSetChoicesDone, map[string]any{"done": true})
	if err != nil {
		t.Fatal(err)
	}
	var res issues.IssueChoices
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	m := c.done()
	if m == nil || m.By != machineA || m.User != "root" || m.Kind != "agent" || m.Client != "Claude Code" || m.Agent != machineA ||
		!m.Current || !m.At.Equal(claimStart) || res.ChoicesDone == nil || res.ChoicesDone.By != machineA || !res.ChoicesDone.Current {
		t.Fatalf("mark = %+v, result %+v", m, res.ChoicesDone)
	}
	after := c.byKey(c.issue.Key).Issue
	if after.ContentRevision != before.ContentRevision || after.Revision != before.Revision+1 || res.Revision != after.Revision {
		t.Fatalf("revisions %d/%d, then %d/%d, result %d", before.Revision, before.ContentRevision, after.Revision, after.ContentRevision, res.Revision)
	}
}

// The mark is out of date exactly while the choices differ from what was
// marked, and a new mark takes its place.
func TestChoicesDoneIsCurrent(t *testing.T) {
	c := newChoices(t)
	c.choose(person(), "Red", true)
	c.mustAs(agentNamed(machineA), issues.CmdSetChoicesDone, map[string]any{"done": true})

	c.choose(person(), "Blue", true)
	if m := c.done(); m == nil || m.Current || m.By != machineA {
		t.Fatalf("mark after another choice = %+v", m)
	}
	c.choose(person(), "Red", true)
	if m := c.done(); !m.Current {
		t.Fatal("the marked choice is back, but the mark is out of date")
	}
	c.describe("# Color\n\n" + strings.Replace(colors, "[ ] Red", "[x] **Red**", 1))
	if m := c.done(); !m.Current {
		t.Fatal("text around the list made the mark out of date")
	}

	c.clock = c.clock.Add(time.Hour)
	c.choose(person(), "Green", true)
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	if m := c.done(); m.By != "root" || m.Kind != "user" || m.Agent != "" || !m.Current || !m.At.Equal(c.clock) {
		t.Fatalf("second mark = %+v", m)
	}
	c.mustAs(agentNamed(machineB), issues.CmdSetChoicesDone, map[string]any{"done": false})
	if m := c.done(); m != nil {
		t.Fatalf("mark after it was taken away = %+v", m)
	}
}

// Someone else may have changed the choices since the issue was read.
func TestChoicesNotSeen(t *testing.T) {
	c := newChoices(t)
	seen := c.byKey(c.issue.Key).Issue.ContentRevision
	c.choose(person(), "Blue", true)
	_, err := c.as(person(), issues.CmdSetChoicesDone, map[string]any{"done": true, "seenRevision": seen})
	_ = reason(t, err, pipeline.CodeConflict, "choices_changed")
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true, "seenRevision": seen + 1})
	if m := c.done(); m == nil || !m.Current {
		t.Fatalf("mark = %+v", m)
	}
}

// Marking tells who and is no version; clearing nothing is no entry.
func TestChoicesDoneIsActivity(t *testing.T) {
	c := newChoices(t)
	c.mustAs(agentNamed(machineA), issues.CmdSetChoicesDone, map[string]any{"done": true})
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": false})
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": false})
	var got []string
	for _, e := range c.timeline(person(), c.issue.ID, "", 100).Entries {
		if e.Command != issues.CmdSetChoicesDone {
			continue
		}
		if !slices.Equal(e.ChangedFields, []string{"choicesDone"}) || len(e.Changes) != 1 || e.Changes[0].Field != "choicesDone" {
			t.Fatalf("entry = %+v", e)
		}
		text := func(v *pipeline.FieldValue) string {
			if v == nil {
				return "nobody"
			}
			return v.Text
		}
		got = append(got, text(e.Changes[0].From)+" to "+text(e.Changes[0].To))
	}
	if want := []string{"nobody to " + machineA, machineA + " to root", "root to nobody"}; !slices.Equal(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
	if n := c.rows("version"); n != 0 {
		t.Errorf("marking made %d versions", n)
	}
}

func TestChoicesDoneRefusals(t *testing.T) {
	c := newClaims(t)
	_, err := c.as(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	_ = reason(t, err, pipeline.CodeValidation, "no_choice_list")
	c.describe("- [ ] a thing to do\n")
	_, err = c.as(agentNamed(machineA), issues.CmdSetChoicesDone, map[string]any{"done": true})
	_ = reason(t, err, pipeline.CodeValidation, "no_choice_list")
	c.describe(colors)
	reader := access.UserActor(id()).WithGrants([]access.Grant{{OrgID: c.org, Kind: "org", ID: c.org, Role: access.RoleReadOnly}}, nil)
	_, err = c.as(reader, issues.CmdSetChoicesDone, map[string]any{"done": true})
	_ = code(t, err, pipeline.CodeForbidden)

	// Without its list the mark stays, out of date, and can be taken away.
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	c.describe("Decided.\n")
	if m := c.done(); m == nil || m.Current {
		t.Fatalf("mark without a list = %+v", m)
	}
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": false})
	if c.done() != nil {
		t.Fatal("the mark is still there")
	}
}

// Whichever of two choices comes last wins, and the list holds that one alone.
func TestTwoChoicesAtOnceLeaveOne(t *testing.T) {
	c := newChoices(t)
	for range 10 {
		errs := make(chan error, 2)
		for _, item := range []string{"Red", "Blue"} {
			go func() {
				_, err := c.dispatchAs(id(), issues.CmdCheckCriteria, map[string]any{"orgId": c.org, "issueId": c.issue.ID,
					"items": []any{map[string]any{"text": item}}, "checked": true}, person())
				errs <- err
			}()
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		if md := c.description(); strings.Count(md, "[x]") != 1 {
			t.Fatalf("description:\n%s", md)
		}
	}
}

func TestTwoTickedChoicesAreRefused(t *testing.T) {
	c := newChoices(t)
	const both = ":::choose-one\n- [x] Red\n- [x] Blue\n:::\n"
	rev := c.byKey(c.issue.Key).Issue.ContentRevision
	for name, try := range map[string]struct {
		cmd     string
		payload map[string]any
	}{
		"whole":   {issues.CmdUpdateDescription, map[string]any{"markdown": both, "baseContentRevision": rev}},
		"tree":    {issues.CmdUpdateDescription, map[string]any{"content": choiceTree("Red", "Blue"), "baseContentRevision": rev}},
		"section": {issues.CmdUpdateDescriptionSection, map[string]any{"section": "Goal", "markdown": "## Goal\n\n" + both, "baseContentRevision": rev}},
		"comment": {issues.CmdAddComment, map[string]any{"commentId": id(), "markdown": both}},
		"new":     {issues.CmdCreateIssue, map[string]any{"projectId": c.project.ID, "title": "T", "markdown": both}},
	} {
		t.Run(name, func(t *testing.T) {
			if try.cmd == issues.CmdCreateIssue {
				try.payload["issueId"] = id()
				_, err := c.dispatchAs(id(), try.cmd, try.payload, person())
				refusedForTwo(t, err)
				return
			}
			_, err := c.as(person(), try.cmd, try.payload)
			refusedForTwo(t, err)
		})
	}
	_, err := c.as(person(), issues.CmdCheckCriteria, map[string]any{"items": []any{map[string]any{"n": 1}, map[string]any{"n": 2}}, "checked": true})
	_ = reason(t, err, pipeline.CodeValidation, "choose_one")
	if md := c.description(); md != colors {
		t.Errorf("description:\n%s", md)
	}
}

func refusedForTwo(t *testing.T, err error) {
	t.Helper()
	if pe := code(t, err, pipeline.CodeValidation); !strings.Contains(pe.Message, `"Red" and "Blue" are both ticked`) {
		t.Errorf("message = %q", pe.Message)
	}
}

// choiceTree is a choose-one list as the web app sends it, with every item
// ticked.
func choiceTree(texts ...string) map[string]any {
	var items []any
	for _, text := range texts {
		items = append(items, map[string]any{"type": "taskItem", "attrs": map[string]any{"id": id(), "checked": true},
			"content": []any{map[string]any{"type": "paragraph", "attrs": map[string]any{"id": id()},
				"content": []any{map[string]any{"type": "text", "text": text}}}}})
	}
	return map[string]any{"schemaVersion": 1, "content": []any{
		map[string]any{"type": "taskList", "attrs": map[string]any{"id": id(), "choice": "one"}, "content": items}}}
}

// A restored version says nothing about the mark: what it holds decides.
func TestRestoreAndChoicesDone(t *testing.T) {
	c := newChoices(t)
	c.choose(person(), "Red", true)
	raw, err := c.dispatchAs(id(), history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": c.issue.ID}, person())
	if err != nil {
		t.Fatal(err)
	}
	var saved history.Saved
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	c.choose(person(), "Blue", true)
	if c.done().Current {
		t.Fatal("the mark is current after another choice")
	}
	if _, err := c.dispatchAs(id(), history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": c.issue.ID,
		"versionId": saved.Version.ID, "baseRevision": c.byKey(c.issue.Key).Issue.Revision}, person()); err != nil {
		t.Fatal(err)
	}
	if m := c.done(); m == nil || !m.Current {
		t.Fatalf("mark after the marked choice was restored = %+v", m)
	}
}

func TestPurgeTakesTheMarkAlong(t *testing.T) {
	c := newChoices(t)
	c.mustAs(person(), issues.CmdSetChoicesDone, map[string]any{"done": true})
	item := map[string]any{"itemKind": "issue", "itemId": c.issue.ID}
	raw, err := c.dispatchAs(id(), history.CmdTrashItem, item, person())
	if err != nil {
		t.Fatal(err)
	}
	var gone history.Trashed
	if err := json.Unmarshal(raw, &gone); err != nil {
		t.Fatal(err)
	}
	if n := c.rows("choices_done"); n != 1 {
		t.Fatalf("%d marks in the trash, want 1", n)
	}
	item["workspaceId"], item["trashUnitId"] = c.ws, gone.TrashUnitID
	if _, err := c.dispatchAs(id(), history.CmdPurgeWorkspaceItem, item, person()); err != nil {
		t.Fatal(err)
	}
	if n := c.rows("choices_done"); n != 0 {
		t.Errorf("%d marks after the purge", n)
	}
}
