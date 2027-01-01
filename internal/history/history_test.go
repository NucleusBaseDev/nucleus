package history_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// root is the signed-in owner; agent is the same user through an access
// token from "Client" (no MCP adapter yet: story 10).
var (
	root  = func() access.Actor { a := access.RootActor(org.RootUserID); a.Name = "Vipin"; return a }()
	agent = func() access.Actor {
		a := access.AgentActor(org.RootUserID, "Vipin", "Client")
		a.Root = true
		return a
	}()
)

type env struct {
	t    *testing.T
	m    *sqlite.Manager
	d    *pipeline.Dispatcher
	r    *history.Reader
	kb   *kb.Reader
	is   *issues.Reader
	org  string
	ws   string
	home string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	e := &env{
		t: t, m: m,
		d:  pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil),
		r:  history.NewReader(sqlite.NewHistoryStore(m)),
		kb: kb.NewReader(sqlite.NewKBStore(m)),
		is: issues.NewReader(sqlite.NewIssuesStore(m)),
	}
	e.org, e.ws, e.home = e.newOrg("Acme")
	return e
}

func (e *env) newOrg(name string) (string, string, string) {
	e.t.Helper()
	orgID := id()
	raw, err := e.as(root, id(), org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": name})
	if err != nil {
		e.t.Fatal(err)
	}
	var res org.CreateOrgResult
	if err := json.Unmarshal(raw, &res); err != nil {
		e.t.Fatal(err)
	}
	return orgID, res.Workspaces[0].ID, res.Workspaces[0].HomeFolderID
}

func id() string { return uuid.NewV7().String() }

func (e *env) as(a access.Actor, cmdID, name string, payload map[string]any) (json.RawMessage, error) {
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

func (e *env) must(a access.Actor, name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	raw, err := e.as(a, id(), name, payload)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return raw
}

func docOf(text string) map[string]any {
	return map[string]any{
		"schemaVersion": 1,
		"content": []any{map[string]any{
			"type": "paragraph", "attrs": map[string]any{"id": "0190f000-0000-7000-8000-000000000001"},
			"content": []any{map[string]any{"type": "text", "text": text}},
		}},
	}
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

func (e *env) page(name string) string {
	e.t.Helper()
	p := id()
	e.must(root, kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": name, "content": docOf("v0")})
	return p
}

func (e *env) readPage(pageID string) kb.Page {
	e.t.Helper()
	p, ok, err := e.kb.Page(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page: ok=%v err=%v", ok, err)
	}
	return p
}

func (e *env) write(a access.Actor, pageID, text string) error {
	e.t.Helper()
	pg := e.readPage(pageID)
	_, err := e.as(a, id(), kb.CmdUpdatePageContent, map[string]any{
		"pageId": pageID, "baseContentRevision": pg.ContentRevision, "content": docOf(text),
	})
	return err
}

func (e *env) versions(kind, itemID string) []history.Version {
	e.t.Helper()
	l, ok, err := e.r.Versions(context.Background(), root, e.org, kind, itemID, "", 0)
	if err != nil || !ok {
		e.t.Fatalf("versions: ok=%v err=%v", ok, err)
	}
	return l.Versions
}

func (e *env) preview(kind, itemID, versionID string) history.Preview {
	e.t.Helper()
	p, ok, err := e.r.Version(context.Background(), root, e.org, kind, itemID, versionID)
	if err != nil || !ok {
		e.t.Fatalf("version: ok=%v err=%v", ok, err)
	}
	return p
}

func saved(t *testing.T, raw json.RawMessage) history.Saved {
	t.Helper()
	var s history.Saved
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func restored(t *testing.T, raw json.RawMessage) history.Restored {
	t.Helper()
	var r history.Restored
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func text(t *testing.T, tree json.RawMessage) string {
	t.Helper()
	var d struct {
		Content []struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"content"`
	}
	if err := json.Unmarshal(tree, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Content) == 0 || len(d.Content[0].Content) == 0 {
		return ""
	}
	return d.Content[0].Content[0].Text
}

func (e *env) save(kind, itemID string) history.Saved {
	e.t.Helper()
	return saved(e.t, e.must(root, history.CmdSaveVersion, map[string]any{"itemKind": kind, "itemId": itemID}))
}

// ---- ⌘S -------------------------------------------------------------------------

func TestSaveVersionAndUnchanged(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	if err := e.write(root, p, "edited"); err != nil {
		t.Fatal(err)
	}
	before := e.readPage(p)
	s := e.save(history.ItemPage, p)
	if s.Version.Number != 1 || s.Version.Kind != history.KindSave || s.Version.AuthorLabel != "Vipin" || s.Details != nil {
		t.Fatalf("save = %+v", s)
	}
	if after := e.readPage(p); after.Revision != before.Revision || after.ContentRevision != before.ContentRevision {
		t.Fatalf("save bumped the page: %+v -> %+v", before.PageMeta, after.PageMeta)
	}
	again := e.save(history.ItemPage, p)
	if again.Version.ID != s.Version.ID || again.Details["unchanged"] != true {
		t.Fatalf("unchanged save = %+v", again)
	}
	if n := len(e.versions(history.ItemPage, p)); n != 1 {
		t.Fatalf("versions = %d, want 1", n)
	}
	pv := e.preview(history.ItemPage, p, s.Version.ID)
	if text(t, pv.Tree) != "edited" || pv.Attributes[kb.AttrName] != "Spec" || pv.Attributes[kb.AttrFolderID] != e.home {
		t.Fatalf("preview = %+v", pv)
	}
}

func TestSaveVersionReplay(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	cmd := id()
	payload := func() map[string]any { return map[string]any{"itemKind": "page", "itemId": p} }
	a, err := e.as(root, cmd, history.CmdSaveVersion, payload())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.write(root, p, "later"); err != nil {
		t.Fatal(err)
	}
	b, err := e.as(root, cmd, history.CmdSaveVersion, payload())
	if err != nil {
		t.Fatal(err)
	}
	if saved(t, a).Version.ID != saved(t, b).Version.ID {
		t.Fatal("replay made another version")
	}
	if n := len(e.versions("page", p)); n != 1 {
		t.Fatalf("versions = %d, want 1", n)
	}
}

func TestAutosavesAndFieldsAreNotVersioned(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	for i := range 5 {
		if err := e.write(root, p, "typing "+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	e.must(root, kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed"})
	if n := len(e.versions("page", p)); n != 0 {
		t.Fatalf("versions = %d, want 0", n)
	}
}

// ---- agent writes -----------------------------------------------------------

func TestAgentWriteRecordsPreWriteThenAgent(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	if err := e.write(root, p, "mine"); err != nil {
		t.Fatal(err)
	}
	cmd := id()
	pg := e.readPage(p)
	if _, err := e.as(agent, cmd, kb.CmdUpdatePageContent, map[string]any{
		"pageId": p, "baseContentRevision": pg.ContentRevision, "content": docOf("agent's"),
	}); err != nil {
		t.Fatal(err)
	}
	vs := e.versions("page", p)
	if len(vs) != 2 {
		t.Fatalf("versions = %+v", vs)
	}
	agentV, pre := vs[0], vs[1]
	if pre.Number != 1 || pre.Kind != history.KindPreWrite || pre.AuthorLabel != "Vipin" {
		t.Fatalf("pre_write = %+v", pre)
	}
	if agentV.Number != 2 || agentV.Kind != history.KindAgent || agentV.AuthorLabel != "Vipin (Client)" {
		t.Fatalf("agent = %+v", agentV)
	}
	if text(t, e.preview("page", p, pre.ID).Tree) != "mine" || text(t, e.preview("page", p, agentV.ID).Tree) != "agent's" {
		t.Fatal("snapshots do not hold the before and after trees")
	}
	// A second agent write: the state already has a version (the agent's),
	// so only another agent version.
	if err := e.write(agent, p, "agent again"); err != nil {
		t.Fatal(err)
	}
	vs = e.versions("page", p)
	if len(vs) != 3 || vs[0].Kind != history.KindAgent {
		t.Fatalf("versions = %+v", vs)
	}
	// The agent write's inverse restores its pre_write version (AD-34).
	inv := e.inverse(cmd)
	if inv.Name != history.CmdRestoreVersion {
		t.Fatalf("inverse = %+v", inv)
	}
	var ip map[string]any
	_ = json.Unmarshal(inv.Payload, &ip)
	if ip["versionId"] != pre.ID {
		t.Fatalf("inverse payload = %v, want version %s", ip, pre.ID)
	}
}

// revision is the item's current revision: the base a restore names.
func (e *env) revision(kind, itemID string) int64 {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	vk, _ := pipeline.Versioned(kind)
	snap, ok, err := vk.Snapshot(ctx, tx, itemID)
	if err != nil || !ok {
		e.t.Fatalf("snapshot: ok=%v err=%v", ok, err)
	}
	return snap.Revision
}

func (e *env) inverse(cmdID string) pipeline.Inverse {
	e.t.Helper()
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(e.org))
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	r, ok, err := tx.LookupResult(context.Background(), cmdID)
	if err != nil || !ok {
		e.t.Fatalf("result: ok=%v err=%v", ok, err)
	}
	var inv pipeline.Inverse
	if len(r.Inverse) == 0 {
		return inv
	}
	if err := json.Unmarshal(r.Inverse, &inv); err != nil {
		e.t.Fatal(err)
	}
	return inv
}

func TestAgentFieldWriteAndCreateAreVersioned(t *testing.T) {
	e := newEnv(t)
	p := id()
	e.must(agent, kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "By agent"})
	vs := e.versions("page", p)
	if len(vs) != 1 || vs[0].Kind != history.KindAgent {
		t.Fatalf("create versions = %+v", vs)
	}
	e.must(agent, kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed by agent"})
	vs = e.versions("page", p)
	if len(vs) != 2 || vs[0].Kind != history.KindAgent || e.preview("page", p, vs[0].ID).Attributes["name"] != "Renamed by agent" {
		t.Fatalf("rename versions = %+v", vs)
	}
	// An agent write that changes nothing records nothing.
	e.must(agent, kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed by agent"})
	if n := len(e.versions("page", p)); n != 2 {
		t.Fatalf("versions = %d, want 2", n)
	}
}

// ---- KeepAsVersion ----------------------------------------------------------

func TestKeepAsVersionAfterStale(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	base := e.readPage(p).ContentRevision
	// Tab B saves; tab A's autosave on the old base is stale.
	if err := e.write(root, p, "tab B"); err != nil {
		t.Fatal(err)
	}
	_, err := e.as(root, id(), kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": base, "content": docOf("tab A")})
	code(t, err, pipeline.CodeStaleRevision)
	before := e.readPage(p)
	k := saved(t, e.must(root, history.CmdKeepAsVersion, map[string]any{
		"itemKind": "page", "itemId": p, "baseContentRevision": base, "content": docOf("tab A"),
	}))
	if k.Version.Kind != history.KindKeptUnsaved || k.Version.Number != 1 || k.Version.ContentRevision != base || k.LatestBy != "Vipin" {
		t.Fatalf("kept = %+v", k)
	}
	after := e.readPage(p)
	if after.Revision != before.Revision || after.ContentRevision != before.ContentRevision || text(t, after.Content) != "tab B" {
		t.Fatalf("KeepAsVersion changed the page: %+v", after.PageMeta)
	}
	// The kept tree is previewable and restorable.
	if text(t, e.preview("page", p, k.Version.ID).Tree) != "tab A" {
		t.Fatal("kept tree not in the version")
	}
	e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": k.Version.ID, "baseRevision": e.revision("page", p)})
	if text(t, e.readPage(p).Content) != "tab A" {
		t.Fatal("restore of the kept version did not bring the edits back")
	}
	// The restore version holds the current state: ⌘S finds it unchanged.
	if s := e.save("page", p); s.Details["unchanged"] != true || s.Version.Kind != history.KindRestore {
		t.Fatalf("save after kept+restore = %+v", s)
	}
	_, err = e.as(root, id(), history.CmdKeepAsVersion, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": 1, "content": map[string]any{"bogus": true}})
	code(t, err, pipeline.CodeValidation)
}

// ---- restore ------------------------------------------------------------------

func TestRestorePage(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	if err := e.write(root, p, "first"); err != nil {
		t.Fatal(err)
	}
	v1 := e.save("page", p).Version
	if err := e.write(root, p, "second"); err != nil {
		t.Fatal(err)
	}
	e.must(root, kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Spec renamed"})
	f := id()
	e.must(root, kb.CmdCreateFolder, map[string]any{"folderId": f, "parentId": e.home, "name": "Archive"})
	e.must(root, kb.CmdMovePage, map[string]any{"pageId": p, "folderId": f})
	before := e.readPage(p)

	cmd := id()
	raw, err := e.as(root, cmd, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": v1.ID, "baseRevision": e.revision("page", p)})
	if err != nil {
		t.Fatal(err)
	}
	r := restored(t, raw)
	got := e.readPage(p)
	if text(t, got.Content) != "first" || got.Name != "Spec" || got.FolderID != f {
		t.Fatalf("restored page = %+v %q", got.PageMeta, text(t, got.Content))
	}
	if len(r.Skipped) != 0 || r.Version.Kind != history.KindRestore {
		t.Fatalf("restore = %+v", r)
	}
	// One bump of each counter for the decomposed write.
	if got.Revision != before.Revision+1 || got.ContentRevision != before.ContentRevision+1 {
		t.Fatalf("counters %d/%d -> %d/%d", before.Revision, before.ContentRevision, got.Revision, got.ContentRevision)
	}
	vs := e.versions("page", p)
	// v1 save, v2 pre_write (the moved, renamed state), v3 restore.
	if len(vs) != 3 || vs[1].Kind != history.KindPreWrite || vs[0].Kind != history.KindRestore || vs[0].Number != 3 {
		t.Fatalf("versions = %+v", vs)
	}
	// Undo: restoring the version before the restore brings the content back.
	inv := e.inverse(cmd)
	var ip map[string]any
	_ = json.Unmarshal(inv.Payload, &ip)
	if inv.Name != history.CmdRestoreVersion || ip["versionId"] != vs[1].ID {
		t.Fatalf("inverse = %s %v", inv.Name, ip)
	}
	e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": vs[1].ID, "baseRevision": e.revision("page", p)})
	if got := e.readPage(p); text(t, got.Content) != "second" || got.Name != "Spec renamed" {
		t.Fatalf("undo = %+v", got.PageMeta)
	}
}

// A version from before the cap on HTML blocks still restores; a kept one
// can't bring in a larger block.
func TestOversizeHTMLBlockVersions(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	content := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "htmlBlock", "attrs": map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", doc.MaxHTMLBlockBytes+1)}}}}}
	tree, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.as(root, id(), history.CmdKeepAsVersion, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": 1, "content": content})
	_ = code(t, err, pipeline.CodeTooLarge)
	v := e.insertVersion("page", p, pipeline.Snapshot{Tree: tree, Attributes: map[string]any{"name": "Spec"}, CreatedBy: root.UserID})
	e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": v, "baseRevision": e.revision("page", p)})
	if got := e.readPage(p); len(got.Content) <= doc.MaxHTMLBlockBytes {
		t.Fatalf("restored %d bytes", len(got.Content))
	}
}

func TestRestorePageNameTakenIsSkipped(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	v1 := e.save("page", p).Version
	if err := e.write(root, p, "changed"); err != nil {
		t.Fatal(err)
	}
	e.must(root, kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Spec 2"})
	e.page("Spec") // another page takes the old name
	r := restored(t, e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": v1.ID, "baseRevision": e.revision("page", p)}))
	if len(r.Skipped) != 1 || r.Skipped[0].Field != "name" || r.Skipped[0].Code != pipeline.CodeConflict || r.Skipped[0].Reason != "name_taken" {
		t.Fatalf("skipped = %+v", r.Skipped)
	}
	got := e.readPage(p)
	if text(t, got.Content) != "v0" || got.Name != "Spec 2" {
		t.Fatalf("page = %+v", got.PageMeta)
	}
}

// Legacy snapshots remain readable, and their shortened restore names still
// go through the ordinary collision check without blocking content restore.
func TestRestoreLegacyPageNameCollisionKeepsNameAndHistory(t *testing.T) {
	e := newEnv(t)
	p := e.page("Current")
	original := strings.Repeat("界", 51)
	e.page(strings.Repeat("界", 50))
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	raw, err := json.Marshal(map[string]any{"tree": docOf("old content"), "attributes": map[string]any{"name": original}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
	if err != nil {
		t.Fatal(err)
	}
	v, err := tx.Port(history.PortHistory).(history.Port).Insert(ctx, history.Version{ID: id(), ItemKind: "page", ItemID: p, Kind: history.KindSave, AuthorID: org.RootUserID, AuthorLabel: "Vipin", CreatedAt: time.Now().UTC()}, buf.Bytes())
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	r := restored(t, e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": v.ID, "baseRevision": e.revision("page", p)}))
	if len(r.Skipped) != 1 || r.Skipped[0].Field != "name" || r.Skipped[0].Reason != "name_taken" {
		t.Fatalf("skipped = %+v", r.Skipped)
	}
	got := e.readPage(p)
	if got.Name != "Current" || text(t, got.Content) != "old content" {
		t.Fatalf("page = %+v", got)
	}
	if got := e.preview("page", p, v.ID).Attributes["name"]; got != original {
		t.Fatalf("legacy name changed: %v", got)
	}
}

func (e *env) project() issues.ProjectResult {
	e.t.Helper()
	raw := e.must(root, issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": "Build", "keyPrefix": "BLD"})
	var p issues.ProjectResult
	if err := json.Unmarshal(raw, &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) issue(projectID string) issues.IssueDetail {
	e.t.Helper()
	var i issues.Issue
	if err := json.Unmarshal(e.must(root, issues.CmdCreateIssue, map[string]any{
		"issueId": id(), "projectId": projectID, "title": "First", "description": docOf("desc v1"),
	}), &i); err != nil {
		e.t.Fatal(err)
	}
	return e.readIssue(i.Key)
}

func (e *env) readIssue(key string) issues.IssueDetail {
	e.t.Helper()
	v, ok, err := e.is.IssueByKey(context.Background(), root, e.org, key)
	if err != nil || !ok {
		e.t.Fatalf("issue: ok=%v err=%v", ok, err)
	}
	return v.Issue
}

func TestRestoreIssue(t *testing.T) {
	e := newEnv(t)
	pr := e.project()
	i := e.issue(pr.ID)
	v1 := e.save("issue", i.ID).Version
	e.must(root, issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Second"})
	e.must(root, issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": pr.Statuses[len(pr.Statuses)-1].ID})
	e.must(root, issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": e.readIssue(i.Key).ContentRevision, "content": docOf("desc v2")})
	r := restored(t, e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": v1.ID, "baseRevision": e.revision("issue", i.ID)}))
	got := e.readIssue(i.Key)
	if len(r.Skipped) != 0 || got.Title != "First" || got.StatusID != i.StatusID || text(t, got.Description) != "desc v1" {
		t.Fatalf("restored = %+v skipped=%+v", got.Issue, r.Skipped)
	}
}

func TestRestoreIssueDeletedStatusIsSkipped(t *testing.T) {
	e := newEnv(t)
	pr := e.project()
	i := e.issue(pr.ID)
	e.must(root, issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Second"})
	// A version whose status no longer exists in the project (status
	// management arrives later; the version is written directly).
	cur := e.readIssue(i.Key)
	vid := e.insertVersion("issue", i.ID, pipeline.Snapshot{
		Tree:       cur.Description,
		Attributes: map[string]any{issues.AttrTitle: "First", issues.AttrStatusID: id()},
	})
	r := restored(t, e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": vid, "baseRevision": e.revision("issue", i.ID)}))
	if len(r.Skipped) != 1 || r.Skipped[0].Field != "statusId" || r.Skipped[0].Code != pipeline.CodeValidation {
		t.Fatalf("skipped = %+v", r.Skipped)
	}
	if got := e.readIssue(i.Key); got.Title != "First" || got.StatusID != i.StatusID {
		t.Fatalf("issue = %+v", got.Issue)
	}
}

func (e *env) insertVersion(kind, itemID string, s pipeline.Snapshot) string {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.OrgFile(e.org))
	if err != nil {
		e.t.Fatal(err)
	}
	v, err := history.InsertForTest(ctx, tx, kind, itemID, s)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
	return v.ID
}

// ---- reads and isolation ------------------------------------------------------

func TestCrossOrgVersionIsNotFound(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	v := e.save("page", p).Version
	otherOrg, _, otherHome := e.newOrg("Other")
	q := id()
	e.must(root, kb.CmdCreatePage, map[string]any{"orgId": otherOrg, "pageId": q, "folderId": otherHome, "name": "Theirs"})

	if _, ok, err := e.r.Version(context.Background(), root, otherOrg, "page", p, v.ID); err != nil || ok {
		t.Fatalf("other org read: ok=%v err=%v", ok, err)
	}
	if _, ok, err := e.r.Version(context.Background(), root, otherOrg, "page", q, v.ID); err != nil || ok {
		t.Fatalf("other item read: ok=%v err=%v", ok, err)
	}
	_, err := e.as(root, id(), history.CmdRestoreVersion, map[string]any{"orgId": otherOrg, "itemKind": "page", "itemId": q, "versionId": v.ID})
	code(t, err, pipeline.CodeNotFound)
	_, err = e.as(root, id(), history.CmdSaveVersion, map[string]any{"orgId": otherOrg, "itemKind": "page", "itemId": p})
	code(t, err, pipeline.CodeNotFound)
	// No grant: not found.
	stranger := access.UserActor(id())
	if _, ok, _ := e.r.Versions(context.Background(), stranger, e.org, "page", p, "", 0); ok {
		t.Fatal("a stranger read the versions")
	}
	_, err = e.as(stranger, id(), history.CmdSaveVersion, map[string]any{"itemKind": "page", "itemId": p})
	code(t, err, pipeline.CodeNotFound)
}

func TestVersionListPaging(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	for i := range 5 {
		if err := e.write(root, p, "v"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
		e.save("page", p)
	}
	l, ok, err := e.r.Versions(context.Background(), root, e.org, "page", p, "", 2)
	if err != nil || !ok || len(l.Versions) != 2 || l.Versions[0].Number != 5 || l.NextCursor == "" {
		t.Fatalf("page 1 = %+v ok=%v err=%v", l, ok, err)
	}
	l2, _, _ := e.r.Versions(context.Background(), root, e.org, "page", p, l.NextCursor, 2)
	if len(l2.Versions) != 2 || l2.Versions[0].Number != 3 {
		t.Fatalf("page 2 = %+v", l2)
	}
}

// ---- pruning ------------------------------------------------------------------

func TestPruneKeepsNewestAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	for i := range 3 {
		if err := e.write(root, p, "v"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
		e.save("page", p)
	}
	q := e.page("Other")
	e.save("page", q)
	ctx := context.Background()
	future := time.Now().Add(time.Hour)
	n, err := e.m.PruneVersions(ctx, future)
	if err != nil || n != 2 {
		t.Fatalf("pruned %d, err %v; want 2", n, err)
	}
	if vs := e.versions("page", p); len(vs) != 1 || vs[0].Number != 3 {
		t.Fatalf("left = %+v", vs)
	}
	if vs := e.versions("page", q); len(vs) != 1 {
		t.Fatalf("other page left = %+v", vs)
	}
	if n, err := e.m.PruneVersions(ctx, future); err != nil || n != 0 {
		t.Fatalf("second run pruned %d, err %v", n, err)
	}
	// Numbers are never reused after pruning.
	if err := e.write(root, p, "later"); err != nil {
		t.Fatal(err)
	}
	if v := e.save("page", p).Version; v.Number != 4 {
		t.Fatalf("next number = %d, want 4", v.Number)
	}
	// Nothing recent is pruned.
	if n, _ := e.m.PruneVersions(ctx, time.Now().Add(-time.Hour)); n != 0 {
		t.Fatalf("pruned %d recent versions", n)
	}
}

func TestPruneKeepsNewestRealStateAndDropsVersionsOfGoneItems(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	base := e.readPage(p).ContentRevision
	e.save("page", p)
	if err := e.write(root, p, "newer"); err != nil {
		t.Fatal(err)
	}
	v2 := e.save("page", p).Version
	// The newest version is a kept tree, not a state the page had.
	kept := saved(t, e.must(root, history.CmdKeepAsVersion, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": base, "content": docOf("tab")})).Version
	// Versions of an item whose row is gone, however recent.
	e.insertVersion("page", id(), pipeline.Snapshot{Tree: json.RawMessage(`{"schemaVersion":1,"content":[]}`)})
	n, err := e.m.PruneVersions(context.Background(), time.Now().Add(time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("pruned %d, err %v; want 2 (v1 and the orphan)", n, err)
	}
	vs := e.versions("page", p)
	if len(vs) != 2 || vs[0].ID != kept.ID || vs[1].ID != v2.ID {
		t.Fatalf("left = %+v", vs)
	}
}

func TestPruneMeasuresRestoredVersionAgeFromRestoreTime(t *testing.T) {
	e := newEnv(t)
	p := e.page("Restored history")
	e.save("page", p)
	if err := e.write(root, p, "later"); err != nil {
		t.Fatal(err)
	}
	e.save("page", p)
	ctx := context.Background()
	set, err := sqlite.Backup(ctx, e.m.Dir(), t.TempDir(), "test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := sqlite.Restore(ctx, set.Path, dir); err != nil {
		t.Fatal(err)
	}
	restored, err := sqlite.Open(ctx, dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	_, restoredAt, err := restored.DataEpoch(ctx)
	if err != nil || restoredAt.IsZero() {
		t.Fatalf("restore time = %v, err %v", restoredAt, err)
	}
	if n, err := restored.PruneVersions(ctx, restoredAt); err != nil || n != 0 {
		t.Fatalf("at restore time pruned %d, err %v; want 0", n, err)
	}
	if n, err := restored.PruneVersions(ctx, restoredAt.Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("after restore time pruned %d, err %v; want 1", n, err)
	}
}

func TestRestoreGuards(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	v1 := e.save("page", p).Version
	restore := func(versionID string, base int64) (json.RawMessage, error) {
		return e.as(root, id(), history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": versionID, "baseRevision": base})
	}
	// Already at v1: nothing bumps, nothing is recorded.
	before := e.readPage(p)
	raw, err := restore(v1.ID, before.Revision)
	if err != nil {
		t.Fatal(err)
	}
	r := restored(t, raw)
	if r.Details["unchanged"] != true || r.Version.ID != v1.ID || e.readPage(p).Revision != before.Revision || len(e.versions("page", p)) != 1 {
		t.Fatalf("no-op restore = %+v", r)
	}
	// Chosen against an older revision: stale, nothing written.
	if err := e.write(root, p, "later"); err != nil {
		t.Fatal(err)
	}
	_, err = restore(v1.ID, before.Revision)
	if pe := code(t, err, pipeline.CodeStaleRevision); pe.Details["revision"] != e.readPage(p).Revision {
		t.Fatalf("details = %v", pe.Details)
	}
	if text(t, e.readPage(p).Content) != "later" {
		t.Fatal("stale restore wrote")
	}
	// A pruned (or unknown) version: not_found version_expired.
	_, err = restore(id(), e.readPage(p).Revision)
	if pe := code(t, err, pipeline.CodeNotFound); pe.Details["reason"] != "version_expired" {
		t.Fatalf("details = %v", pe.Details)
	}
	// KeepAsVersion at a base the page never reached.
	_, err = e.as(root, id(), history.CmdKeepAsVersion, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": e.readPage(p).ContentRevision + 1, "content": docOf("x")})
	code(t, err, pipeline.CodeValidation)
	// A malformed cursor is validation, not not-found.
	for _, c := range []string{"abc", "0", "-3"} {
		_, _, err := e.r.Versions(context.Background(), root, e.org, "page", p, c, 0)
		code(t, err, pipeline.CodeValidation)
	}
}

func TestRestoreRefusedFieldThenAcceptedFieldBumpsOnce(t *testing.T) {
	e := newEnv(t)
	pr := e.project()
	i := e.issue(pr.ID)
	cur := e.readIssue(i.Key)
	other := pr.Statuses[len(pr.Statuses)-1].ID
	// The title is refused (a control character), the status is put back.
	vid := e.insertVersion("issue", i.ID, pipeline.Snapshot{
		Tree:       cur.Description,
		Attributes: map[string]any{issues.AttrTitle: "invalid\x00title", issues.AttrStatusID: other},
	})
	r := restored(t, e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": vid, "baseRevision": cur.Revision}))
	got := e.readIssue(i.Key)
	if len(r.Skipped) != 1 || r.Skipped[0].Field != "title" || r.Skipped[0].Reason != "title_control" || got.Title != cur.Title || got.StatusID != other || got.Revision != cur.Revision+1 {
		t.Fatalf("restore = %+v, issue rev %d -> %d", r, cur.Revision, got.Revision)
	}
}

func TestAgentIssueWritesRecordPreWriteThenAgent(t *testing.T) {
	e := newEnv(t)
	pr := e.project()
	i := e.issue(pr.ID)
	for _, w := range []struct {
		name    string
		payload func() map[string]any
	}{
		{issues.CmdSetTitle, func() map[string]any { return map[string]any{"issueId": i.ID, "title": "By agent"} }},
		{issues.CmdUpdateDescription, func() map[string]any {
			return map[string]any{"issueId": i.ID, "baseContentRevision": e.readIssue(i.Key).ContentRevision, "content": docOf("agent text")}
		}},
	} {
		// A user write first, so the state has no version.
		e.must(root, issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "User " + w.name})
		cmd := id()
		if _, err := e.as(agent, cmd, w.name, w.payload()); err != nil {
			t.Fatal(err)
		}
		vs := e.versions("issue", i.ID)
		if vs[0].Kind != history.KindAgent || vs[0].AuthorLabel != "Vipin (Client)" || vs[1].Kind != history.KindPreWrite {
			t.Fatalf("%s versions = %+v", w.name, vs)
		}
		inv := e.inverse(cmd)
		var ip map[string]any
		_ = json.Unmarshal(inv.Payload, &ip)
		if inv.Name != history.CmdRestoreVersion || ip["versionId"] != vs[1].ID || ip["baseRevision"] != float64(e.readIssue(i.Key).Revision) {
			t.Fatalf("%s inverse = %s %v", w.name, inv.Name, ip)
		}
	}
}

func TestPreWriteIsAttributedToTheEarlierWriter(t *testing.T) {
	e := newEnv(t)
	// A second user with access (v0 grants are root-only: a root-access actor stands in).
	ana := access.Actor{UserID: id(), Kind: access.KindUser, Root: true, Name: "Ana"}
	p := e.page("Spec")
	if err := e.write(ana, p, "Ana's"); err != nil {
		t.Fatal(err)
	}
	if err := e.write(agent, p, "agent's"); err != nil {
		t.Fatal(err)
	}
	vs := e.versions("page", p)
	if vs[1].Kind != history.KindPreWrite || vs[1].AuthorLabel != "Ana" || vs[0].AuthorLabel != "Vipin (Client)" {
		t.Fatalf("versions = %+v", vs)
	}
}

func (e *env) instanceResults(name string) int {
	e.t.Helper()
	var n int
	if err := e.m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM command_results WHERE name = ?`, name).Scan(&n)
	}); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestPruneCommandResults(t *testing.T) {
	e := newEnv(t)
	e.page("Spec")
	ctx := context.Background()
	if e.instanceResults(org.CmdCreateOrg) == 0 {
		t.Fatal("no CreateOrg result in instance.db to prune")
	}
	n, err := e.m.PruneCommandResults(ctx, time.Now().Add(time.Hour))
	if err != nil || n == 0 {
		t.Fatalf("pruned %d, err %v", n, err)
	}
	if got := e.instanceResults(org.CmdCreateOrg); got != 0 {
		t.Fatalf("instance CreateOrg results left: %d", got)
	}
	if n, err := e.m.PruneCommandResults(ctx, time.Now().Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("second run pruned %d, err %v", n, err)
	}
}
