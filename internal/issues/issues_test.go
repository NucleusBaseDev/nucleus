package issues_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var root = access.RootActor(org.RootUserID)

type env struct {
	t   testing.TB
	m   *sqlite.Manager
	d   *pipeline.Dispatcher
	r   *issues.Reader
	org string
	ws  string
}

func newEnv(t testing.TB) *env {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	e := &env{t: t, m: m, d: pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, nil), r: issues.NewReader(sqlite.NewIssuesStore(m))}
	e.org, e.ws = e.newOrg("Acme")
	return e
}

func (e *env) newOrg(name string) (orgID, wsID string) {
	e.t.Helper()
	orgID = id()
	raw, err := e.dispatchAs(id(), org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": name}, root)
	if err != nil {
		e.t.Fatal(err)
	}
	var res org.CreateOrgResult
	if err := json.Unmarshal(raw, &res); err != nil {
		e.t.Fatal(err)
	}
	return orgID, res.Workspaces[0].ID
}

func id() string { return uuid.NewV7().String() }

func (e *env) dispatch(name string, payload map[string]any) (json.RawMessage, error) {
	return e.dispatchAs(id(), name, payload, root)
}

func (e *env) dispatchAs(cmdID, name string, payload map[string]any, a access.Actor) (json.RawMessage, error) {
	e.t.Helper()
	if _, ok := payload["orgId"]; !ok && name != org.CmdCreateOrg {
		payload["orgId"] = e.org
	}
	b, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: cmdID, Name: name, Payload: b, Actor: a})
}

func (e *env) must(name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	raw, err := e.dispatch(name, payload)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return raw
}

func (e *env) project(name, prefix string) issues.ProjectResult {
	e.t.Helper()
	raw := e.must(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": name, "keyPrefix": prefix})
	var p issues.ProjectResult
	if err := json.Unmarshal(raw, &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func decodeIssue(t testing.TB, raw json.RawMessage) issues.Issue {
	t.Helper()
	var i issues.Issue
	if err := json.Unmarshal(raw, &i); err != nil {
		t.Fatal(err)
	}
	return i
}

func (e *env) issue(projectID, title string) issues.Issue {
	e.t.Helper()
	return decodeIssue(e.t, e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": projectID, "title": title}))
}

func (e *env) byKey(key string) issues.IssueView {
	e.t.Helper()
	v, ok, err := e.r.IssueByKey(context.Background(), root, e.org, key)
	if err != nil || !ok {
		e.t.Fatalf("issue %s: ok=%v err=%v", key, ok, err)
	}
	return v
}

func (e *env) list(projectID string) issues.IssueList {
	e.t.Helper()
	l, ok, err := e.r.Issues(context.Background(), root, e.org, projectID, issues.ListQuery{}, "", 0)
	if err != nil || !ok {
		e.t.Fatalf("issues: ok=%v err=%v", ok, err)
	}
	return l
}

func code(t *testing.T, err error, want pipeline.Code) *pipeline.Error {
	t.Helper()
	var pe *pipeline.Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want %s", err, want)
	}
	if pe.Code != want {
		t.Fatalf("code = %s (%s), want %s", pe.Code, pe.Message, want)
	}
	return pe
}

func reason(t *testing.T, err error, c pipeline.Code, want string) *pipeline.Error {
	t.Helper()
	pe := code(t, err, c)
	if got, _ := pe.Details["reason"].(string); got != want {
		t.Fatalf("reason = %q (%s), want %q", got, pe.Message, want)
	}
	return pe
}

func docOf(text string) map[string]any {
	return map[string]any{
		"schemaVersion": 1,
		"content": []any{map[string]any{
			"type": "paragraph", "attrs": map[string]any{"id": id()},
			"content": []any{map[string]any{"type": "text", "text": text}},
		}},
	}
}

// ---- projects ---------------------------------------------------------------

func TestCreateProjectDefaults(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	if p.KeyPrefix != "BLD" || p.Name != "Build" || p.WorkspaceID != e.ws || p.Revision != 1 {
		t.Fatalf("project = %+v", p.Project)
	}
	var names, cats []string
	for _, s := range p.Statuses {
		names = append(names, s.Name)
		cats = append(cats, s.Category)
	}
	if strings.Join(names, ",") != "Backlog,Todo,In progress,Review,Done" ||
		strings.Join(cats, ",") != "backlog,unstarted,started,started,done" {
		t.Fatalf("statuses = %v %v", names, cats)
	}
	var types []string
	for _, ty := range p.Types {
		types = append(types, ty.Name)
	}
	if strings.Join(types, ",") != "Task,Bug,Feature" {
		t.Fatalf("types = %v", types)
	}
	for _, s := range p.Statuses {
		if u, err := uuid.Parse(s.ID); err != nil || u[6]>>4 != 7 {
			t.Fatalf("status id %q is not a UUIDv7", s.ID)
		}
	}

	l, ok, err := e.r.Projects(context.Background(), root, e.org, e.ws, "", 0)
	if err != nil || !ok || len(l.Projects) != 1 || l.Projects[0].KeyPrefix != "BLD" {
		t.Fatalf("projects = %+v ok=%v err=%v", l, ok, err)
	}
}

func TestCreateProjectReplayMakesTheSameIDs(t *testing.T) {
	e := newEnv(t)
	pid := id()
	payload := func() map[string]any {
		return map[string]any{"projectId": pid, "workspaceId": e.ws, "name": "Build", "keyPrefix": "BLD"}
	}
	cmdID := id()
	a, err := e.dispatchAs(cmdID, issues.CmdCreateProject, payload(), root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.dispatchAs(cmdID, issues.CmdCreateProject, payload(), root)
	if err != nil || string(a) != string(b) {
		t.Fatalf("command replay = %s, %v", b, err)
	}
	// The same project id under a new command id: the same project and ids.
	c, err := e.dispatch(issues.CmdCreateProject, payload())
	if err != nil {
		t.Fatal(err)
	}
	var pa, pc issues.ProjectResult
	_ = json.Unmarshal(a, &pa)
	_ = json.Unmarshal(c, &pc)
	for i := range pa.Statuses {
		if pa.Statuses[i].ID != pc.Statuses[i].ID {
			t.Fatalf("status ids differ: %v vs %v", pa.Statuses[i], pc.Statuses[i])
		}
	}
	// The id with another name: refused too.
	renamed := payload()
	renamed["name"] = "Rebuild"
	_, err = e.dispatch(issues.CmdCreateProject, renamed)
	_ = reason(t, err, pipeline.CodeConflict, "id_taken")
	// The id with another prefix: refused, the prefix never changes.
	other := payload()
	other["keyPrefix"] = "BLX"
	_, err = e.dispatch(issues.CmdCreateProject, other)
	_ = reason(t, err, pipeline.CodeConflict, "id_taken")
	if got := e.byKeyPrefix(pid); got != "BLD" {
		t.Fatalf("prefix = %s", got)
	}
}

func (e *env) byKeyPrefix(projectID string) string {
	l := e.list(projectID)
	return l.Project.KeyPrefix
}

func TestPrefixRules(t *testing.T) {
	e := newEnv(t)
	for _, bad := range []string{"", "B", "bld", "Bld", "1BL", "B-LD", "ABCDEFGHIJK", "BLD ", "BLÐ"} {
		_, err := e.dispatch(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": "X", "keyPrefix": bad})
		_ = reason(t, err, pipeline.CodeValidation, "prefix_invalid")
	}
	for _, good := range []string{"AB", "B2", "ABCDEFGHIJ", "X9Y8"} {
		e.project("P "+good, good)
	}
	e.project("Build", "BLD")
	_, err := e.dispatch(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": "Again", "keyPrefix": "BLD"})
	_ = reason(t, err, pipeline.CodeConflict, "prefix_taken")

	// Another org may use the same prefix.
	other, ws := e.newOrg("Other")
	if _, err := e.dispatch(issues.CmdCreateProject, map[string]any{"orgId": other, "projectId": id(), "workspaceId": ws, "name": "Build", "keyPrefix": "BLD"}); err != nil {
		t.Fatalf("same prefix in another org: %v", err)
	}
	// Names: trimmed, not empty.
	_, err = e.dispatch(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": "  ", "keyPrefix": "EMP"})
	_ = reason(t, err, pipeline.CodeValidation, "name_empty")
	// An unknown workspace.
	_, err = e.dispatch(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": id(), "name": "X", "keyPrefix": "UNK"})
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestKeyParsing(t *testing.T) {
	for in, want := range map[string]string{"BLD-1": "BLD 1", "bld-12": "BLD 12", " Bld-3 ": "BLD 3"} {
		p, n, ok := issues.ParseKey(in)
		if !ok || fmt.Sprintf("%s %d", p, n) != want {
			t.Errorf("ParseKey(%q) = %s %d %v", in, p, n, ok)
		}
	}
	for _, bad := range []string{"BLD", "BLD-", "BLD-0", "BLD-01", "BLD-x", "1B-2", "-3", "BLD-1-2"} {
		if _, _, ok := issues.ParseKey(bad); ok {
			t.Errorf("ParseKey(%q) ok", bad)
		}
	}
}

// ---- creating issues --------------------------------------------------------

func TestQuickAddDefaults(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "  Fix login  ")
	if i.Key != "BLD-1" || i.Number != 1 || i.Title != "Fix login" || i.Priority != "none" {
		t.Fatalf("issue = %+v", i)
	}
	if i.StatusID != p.Statuses[1].ID || i.TypeID != p.Types[0].ID {
		t.Fatalf("defaults: status %s type %s", i.StatusID, i.TypeID)
	}
	if i.Revision != 1 || i.ContentRevision != 1 {
		t.Fatalf("counters = %d %d", i.Revision, i.ContentRevision)
	}
	// An explicit status and type.
	j := decodeIssue(t, e.must(issues.CmdCreateIssue, map[string]any{
		"issueId": id(), "projectId": p.ID, "title": "Bug", "statusId": p.Statuses[0].ID, "typeId": p.Types[1].ID,
	}))
	if j.Key != "BLD-2" || j.StatusID != p.Statuses[0].ID || j.TypeID != p.Types[1].ID {
		t.Fatalf("explicit = %+v", j)
	}
}

func TestTitleRules(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	for title, want := range map[string]string{"": "title_empty", " \t ": "title_empty", strings.Repeat("x", 51): "title_long", "a\x00b": "title_control"} {
		_, err := e.dispatch(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": title})
		_ = reason(t, err, pipeline.CodeValidation, want)
	}
	e.issue(p.ID, strings.Repeat("é", 50))
	// Refused creates took no number.
	if i := e.issue(p.ID, "next"); i.Key != "BLD-2" {
		t.Fatalf("key after refusals = %s", i.Key)
	}
}

func TestReplayCreateKeepsTheKey(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	cmdID, issueID := id(), id()
	payload := func() map[string]any {
		return map[string]any{"issueId": issueID, "projectId": p.ID, "title": "Fix login"}
	}
	a, err := e.dispatchAs(cmdID, issues.CmdCreateIssue, payload(), root)
	if err != nil {
		t.Fatal(err)
	}
	// Same command id after a lost response.
	b, err := e.dispatchAs(cmdID, issues.CmdCreateIssue, payload(), root)
	if err != nil || string(a) != string(b) {
		t.Fatalf("replay = %s, %v", b, err)
	}
	// Same issue id under a new command id.
	c := decodeIssue(t, e.must(issues.CmdCreateIssue, payload()))
	if c.Key != "BLD-1" || c.ID != issueID {
		t.Fatalf("issue-id replay = %+v", c)
	}
	// The counter did not move on: the next issue is BLD-2.
	if n := e.issue(p.ID, "second"); n.Key != "BLD-2" {
		t.Fatalf("next key = %s", n.Key)
	}
	if l := e.list(p.ID); len(l.Issues) != 2 {
		t.Fatalf("issues = %d, want exactly 2", len(l.Issues))
	}
	// The same command id with another payload: validation, nothing created.
	other := payload()
	other["title"] = "different"
	_, err = e.dispatchAs(cmdID, issues.CmdCreateIssue, other, root)
	_ = code(t, err, pipeline.CodeValidation)
	// The issue id in another project: refused.
	q := e.project("Other", "OTH")
	_, err = e.dispatch(issues.CmdCreateIssue, map[string]any{"issueId": issueID, "projectId": q.ID, "title": "x"})
	_ = reason(t, err, pipeline.CodeConflict, "id_taken")
	if n := e.issue(q.ID, "first"); n.Key != "OTH-1" {
		t.Fatalf("other project key = %s", n.Key)
	}
}

func TestConcurrentCreatesNeverShareANumber(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	const n = 24
	var wg sync.WaitGroup
	keys := make(chan string, 2*n)
	for k := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmdID, issueID := id(), id()
			payload := map[string]any{"orgId": e.org, "issueId": issueID, "projectId": p.ID, "title": fmt.Sprintf("issue %d", k)}
			for range 2 { // every create is also replayed
				b, _ := json.Marshal(payload)
				raw, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: cmdID, Name: issues.CmdCreateIssue, Payload: b, Actor: root})
				if err != nil {
					t.Error(err)
					return
				}
				var i issues.Issue
				_ = json.Unmarshal(raw, &i)
				keys <- i.Key
			}
		}()
	}
	wg.Wait()
	close(keys)
	seen := map[string]int{}
	for k := range keys {
		seen[k]++
	}
	if len(seen) != n {
		t.Fatalf("%d distinct keys, want %d: %v", len(seen), n, seen)
	}
	for k, c := range seen {
		if c != 2 {
			t.Fatalf("key %s returned %d times", k, c)
		}
	}
	l := e.list(p.ID)
	var nums []int
	for _, i := range l.Issues {
		nums = append(nums, int(i.Number))
	}
	sort.Ints(nums)
	for k, v := range nums {
		if v != k+1 {
			t.Fatalf("numbers = %v", nums)
		}
	}
	if next := e.issue(p.ID, "after"); next.Number != n+1 {
		t.Fatalf("next number = %d", next.Number)
	}
}

// ---- field commands ---------------------------------------------------------

func TestSetStatus(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	done := p.Statuses[4]
	got := decodeIssue(t, e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": done.ID}))
	if got.StatusID != done.ID || got.Revision != 2 || got.ContentRevision != 1 || got.DoneAt == nil || got.StatusChangedAt == nil {
		t.Fatalf("done = %+v", got)
	}
	// Same status: nothing changes, nothing bumps.
	again := decodeIssue(t, e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": done.ID}))
	if again.Revision != 2 {
		t.Fatalf("no-op bumped: %d", again.Revision)
	}
	back := decodeIssue(t, e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": p.Statuses[2].ID}))
	if back.DoneAt != nil || back.Revision != 3 {
		t.Fatalf("reopened = %+v", back)
	}
	// Within one category the change time stays.
	review := decodeIssue(t, e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": p.Statuses[3].ID}))
	if !review.StatusChangedAt.Equal(*back.StatusChangedAt) {
		t.Fatalf("status_changed_at moved within a category")
	}

	// Unknown status, and another project's status: validation with the valid values.
	q := e.project("Other", "OTH")
	for _, bad := range []string{id(), q.Statuses[0].ID, "nope"} {
		_, err := e.dispatch(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": bad})
		pe := reason(t, err, pipeline.CodeValidation, "status")
		valid, _ := pe.Details["valid"].([]map[string]any)
		if len(valid) != 5 || valid[1]["name"] != "Todo" || valid[1]["category"] != "unstarted" || valid[1]["id"] != p.Statuses[1].ID {
			t.Fatalf("valid = %v", pe.Details["valid"])
		}
	}
	_, err := e.dispatch(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "x", "statusId": q.Statuses[0].ID})
	_ = reason(t, err, pipeline.CodeValidation, "status")
	_, err = e.dispatch(issues.CmdSetStatus, map[string]any{"issueId": id(), "statusId": done.ID})
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestSetType(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	if i.TypeID != p.Types[0].ID {
		t.Fatalf("default type = %s", i.TypeID)
	}
	got := decodeIssue(t, e.must(issues.CmdSetType, map[string]any{"issueId": i.ID, "typeId": p.Types[1].ID}))
	if got.TypeID != p.Types[1].ID || got.Revision != 2 || got.ContentRevision != 1 {
		t.Fatalf("by id = %+v", got)
	}
	// By name, ignoring case; the same type again bumps nothing.
	got = decodeIssue(t, e.must(issues.CmdSetType, map[string]any{"issueId": i.ID, "type": " " + strings.ToUpper(p.Types[2].Name)}))
	if got.TypeID != p.Types[2].ID || got.Revision != 3 {
		t.Fatalf("by name = %+v", got)
	}
	if again := decodeIssue(t, e.must(issues.CmdSetType, map[string]any{"issueId": i.ID, "typeId": p.Types[2].ID})); again.Revision != 3 {
		t.Fatalf("no-op bumped: %d", again.Revision)
	}
	// Another project's type, an unknown one, both fields or neither: validation listing the valid types.
	q := e.project("Other", "OTH")
	for _, bad := range []map[string]any{{"typeId": q.Types[0].ID}, {"typeId": id()}, {"type": "Nope"}} {
		bad["issueId"] = i.ID
		_, err := e.dispatch(issues.CmdSetType, bad)
		pe := reason(t, err, pipeline.CodeValidation, "type")
		if valid, _ := pe.Details["valid"].([]map[string]any); len(valid) != 3 {
			t.Fatalf("valid = %v", pe.Details["valid"])
		}
	}
	for _, bad := range []map[string]any{{"typeId": p.Types[0].ID, "type": "Bug"}, {}} {
		bad["issueId"] = i.ID
		_, err := e.dispatch(issues.CmdSetType, bad)
		_ = reason(t, err, pipeline.CodeValidation, "type")
	}
	_, err := e.dispatch(issues.CmdSetType, map[string]any{"issueId": id(), "typeId": p.Types[0].ID})
	_ = code(t, err, pipeline.CodeNotFound)
	if v := e.byKey("BLD-1"); v.Issue.TypeID != p.Types[2].ID {
		t.Fatalf("stored type = %s", v.Issue.TypeID)
	}
}

func TestPriority(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	if i.Priority != issues.PriorityNone {
		t.Fatalf("default priority = %q", i.Priority)
	}
	got := decodeIssue(t, e.must(issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": " High "}))
	if got.Priority != issues.PriorityHigh || got.Revision != 2 || got.ContentRevision != 1 {
		t.Fatalf("set = %+v", got)
	}
	if again := decodeIssue(t, e.must(issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": "high"})); again.Revision != 2 {
		t.Fatalf("no-op bumped: %d", again.Revision)
	}
	for _, bad := range []string{"", "p1", "highest"} {
		_, err := e.dispatch(issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": bad})
		pe := reason(t, err, pipeline.CodeValidation, "priority")
		if valid, _ := pe.Details["valid"].([]string); len(valid) != 5 || valid[4] != issues.PriorityUrgent {
			t.Fatalf("valid = %v", pe.Details["valid"])
		}
	}
	// Create and bulk create take a priority; an unknown one is refused.
	c := decodeIssue(t, e.must(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Urgent", "priority": "urgent"}))
	if c.Priority != issues.PriorityUrgent {
		t.Fatalf("create = %+v", c)
	}
	_, err := e.dispatch(issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "x", "priority": "soon"})
	_ = reason(t, err, pipeline.CodeValidation, "priority")
	raw := e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{
		{"title": "Low one", "priority": "low"}, {"title": "Plain"}}})
	var res issues.IssuesCreated
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if res.Issues[0].Priority != issues.PriorityLow || res.Issues[1].Priority != issues.PriorityNone {
		t.Fatalf("bulk = %+v", res.Issues)
	}
	_, err = e.dispatch(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{{"title": "Bad", "priority": "soon"}}})
	_ = code(t, err, pipeline.CodeValidation)
	if l := e.list(p.ID); l.Issues[len(l.Issues)-1].Priority != issues.PriorityHigh {
		t.Fatalf("listed = %+v", l.Issues)
	}
}

func TestFieldCommandRoles(t *testing.T) {
	for _, name := range []string{issues.CmdSetStatus, issues.CmdSetType, issues.CmdSetPriority, issues.CmdSetTitle,
		issues.CmdUpdateDescriptionSection, issues.CmdCheckCriteria} {
		if r, ok := pipeline.Lookup(name); !ok || r.MinRole != access.RoleEditor {
			t.Errorf("%s = %+v", name, r)
		}
	}
}

func TestSetTitleLastWriteWins(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "First"})
	got := decodeIssue(t, e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": " Second "}))
	if got.Title != "Second" || got.Revision != 3 || got.ContentRevision != 1 {
		t.Fatalf("title = %+v", got)
	}
	_, err := e.dispatch(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": ""})
	_ = reason(t, err, pipeline.CodeValidation, "title_empty")
	if v := e.byKey("BLD-1"); v.Issue.Title != "Second" {
		t.Fatalf("stored title = %q", v.Issue.Title)
	}
}

// ---- description --------------------------------------------------------------

func TestDescriptionContentRules(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	d1 := docOf("first")
	got := decodeIssue(t, e.must(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 1, "content": d1}))
	if got.ContentRevision != 2 || got.Revision != 2 {
		t.Fatalf("after write = %+v", got)
	}
	// The same tree again: no bump.
	same := decodeIssue(t, e.must(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 2, "content": d1}))
	if same.ContentRevision != 2 || same.Revision != 2 {
		t.Fatalf("no-op bumped: %+v", same)
	}
	// A retry of the landed tree on the old base is not stale.
	if _, err := e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 1, "content": d1}); err != nil {
		t.Fatalf("own retry: %v", err)
	}
	// Another tab on the old base: stale, with the latest.
	_, err := e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 1, "content": docOf("second tab")})
	pe := code(t, err, pipeline.CodeStaleRevision)
	if pe.Details["contentRevision"] != int64(2) || !strings.Contains(string(pe.Details["content"].(json.RawMessage)), "first") {
		t.Fatalf("stale details = %v", pe.Details)
	}
	// A tree over the size cap.
	_, err = e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 2, "content": docOf(strings.Repeat("x", shared.MaxContentBytes))})
	_ = code(t, err, pipeline.CodeTooLarge)
	// Invalid trees and a missing one.
	_, err = e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 2, "content": map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "nope"}}}})
	_ = reason(t, err, pipeline.CodeValidation, "content")
	_, err = e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 2})
	_ = reason(t, err, pipeline.CodeValidation, "content")
	v := e.byKey("bld-1")
	if v.Issue.ContentRevision != 2 || !strings.Contains(string(v.Issue.Description), "first") {
		t.Fatalf("stored = %+v", v.Issue)
	}
	// A field write racing a description autosave: both accepted.
	e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Raced"})
	if _, err := e.dispatch(issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 2, "content": docOf("after race")}); err != nil {
		t.Fatalf("description after a title change: %v", err)
	}
}

// ---- reads --------------------------------------------------------------------

func TestReadsByKeyAndList(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	for k := range 5 {
		e.issue(p.ID, fmt.Sprintf("issue %d", k+1))
	}
	v := e.byKey("bld-3")
	if v.Issue.Key != "BLD-3" || v.Project.ID != p.ID || len(v.Statuses) != 5 || len(v.Types) != 3 || v.Issue.Description == nil {
		t.Fatalf("view = %+v", v)
	}
	for _, k := range []string{"BLD-9", "BLD", "ZZZ-1", "bld-0"} {
		if _, ok, err := e.r.IssueByKey(context.Background(), root, e.org, k); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", k, ok, err)
		}
	}
	// Newest first, cursor-paginated.
	var keys []string
	cursor := ""
	for {
		l, ok, err := e.r.Issues(context.Background(), root, e.org, p.ID, issues.ListQuery{}, cursor, 2)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		for _, i := range l.Issues {
			keys = append(keys, i.Key)
		}
		if l.NextCursor == "" {
			break
		}
		cursor = l.NextCursor
	}
	if strings.Join(keys, ",") != "BLD-5,BLD-4,BLD-3,BLD-2,BLD-1" {
		t.Fatalf("keys = %v", keys)
	}
	// Open count leaves done issues out.
	e.must(issues.CmdSetStatus, map[string]any{"issueId": e.byKey("BLD-1").Issue.ID, "statusId": p.Statuses[4].ID})
	l, _, _ := e.r.Projects(context.Background(), root, e.org, e.ws, "", 0)
	if l.Projects[0].OpenCount != 4 {
		t.Fatalf("open = %d", l.Projects[0].OpenCount)
	}
}

func TestCrossOrgIsolation(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Fix login")
	other, otherWS := e.newOrg("Other")
	ctx := context.Background()

	// Another org's issue id or project id, through that org's file.
	for name, payload := range map[string]map[string]any{
		issues.CmdCreateIssue:       {"orgId": other, "issueId": id(), "projectId": p.ID, "title": "x"},
		issues.CmdSetStatus:         {"orgId": other, "issueId": i.ID, "statusId": p.Statuses[0].ID},
		issues.CmdSetTitle:          {"orgId": other, "issueId": i.ID, "title": "x"},
		issues.CmdUpdateDescription: {"orgId": other, "issueId": i.ID, "baseContentRevision": 1, "content": docOf("x")},
		issues.CmdCreateProject:     {"projectId": id(), "workspaceId": otherWS, "name": "X", "keyPrefix": "XX"},
	} {
		_, err := e.dispatch(name, payload)
		_ = code(t, err, pipeline.CodeNotFound)
	}
	if _, ok, _ := e.r.IssueByKey(ctx, root, other, "BLD-1"); ok {
		t.Fatal("key read across orgs")
	}
	if _, ok, _ := e.r.Issues(ctx, root, other, p.ID, issues.ListQuery{}, "", 0); ok {
		t.Fatal("issue list across orgs")
	}
	if _, ok, _ := e.r.Projects(ctx, root, e.org, otherWS, "", 0); ok {
		t.Fatal("project list of another org's workspace")
	}
	// A user without a role sees nothing and changes nothing.
	nobody := access.UserActor(id())
	if _, ok, _ := e.r.IssueByKey(ctx, nobody, e.org, "BLD-1"); ok {
		t.Fatal("read without a role")
	}
	_, err := e.dispatchAs(id(), issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "x"}, nobody)
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestProjectListPaging(t *testing.T) {
	e := newEnv(t)
	var want []string
	for _, k := range []string{"PA", "PB", "PC"} {
		want = append(want, e.project("Project "+k, k).ID)
	}
	var got []string
	cursor := ""
	for range 5 {
		l, ok, err := e.r.Projects(context.Background(), root, e.org, e.ws, cursor, 2)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		for _, p := range l.Projects {
			got = append(got, p.ID)
		}
		if l.NextCursor == "" {
			break
		}
		cursor = l.NextCursor
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("pages = %v, want %v", got, want)
	}
	// A malformed cursor is `validation`.
	_, _, err := e.r.Projects(context.Background(), root, e.org, e.ws, "nope", 2)
	_ = code(t, err, pipeline.CodeValidation)
	_, _, err = e.r.Issues(context.Background(), root, e.org, want[0], issues.ListQuery{}, "x", 2)
	_ = code(t, err, pipeline.CodeValidation)
}
