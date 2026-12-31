package kb_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var root = access.RootActor(org.RootUserID)

type env struct {
	t    *testing.T
	m    *sqlite.Manager
	d    *pipeline.Dispatcher
	r    *kb.Reader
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
	e := &env{t: t, m: m, d: pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, nil), r: kb.NewReader(sqlite.NewKBStore(m))}
	e.org, e.ws, e.home = e.newOrg("Acme")
	return e
}

// newOrg creates an organization (its first workspace and Home) as root.
func (e *env) newOrg(name string) (orgID, wsID, homeID string) {
	e.t.Helper()
	orgID = id()
	raw, err := e.dispatch(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": name})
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

func (e *env) folder(parent, name string) string {
	e.t.Helper()
	f := id()
	e.must(kb.CmdCreateFolder, map[string]any{"folderId": f, "parentId": parent, "name": name})
	return f
}

func (e *env) page(folder, name string) string {
	e.t.Helper()
	p := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": folder, "name": name})
	return p
}

func (e *env) tree() kb.Tree {
	e.t.Helper()
	tr, ok, err := e.r.Tree(context.Background(), root, e.org, e.ws)
	if err != nil || !ok {
		e.t.Fatalf("tree: ok=%v err=%v", ok, err)
	}
	return tr
}

func (e *env) readPage(pageID string) kb.Page {
	e.t.Helper()
	p, ok, err := e.r.Page(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page: ok=%v err=%v", ok, err)
	}
	return p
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

func reason(t *testing.T, err error, c pipeline.Code, want string) {
	t.Helper()
	pe := code(t, err, c)
	if got, _ := pe.Details["reason"].(string); got != want {
		t.Fatalf("reason = %q (%s), want %q", got, pe.Message, want)
	}
}

// doc builds a one-paragraph tree with a fresh block id.
func doc(text string) map[string]any {
	return map[string]any{
		"schemaVersion": 1,
		"content": []any{map[string]any{
			"type": "paragraph", "attrs": map[string]any{"id": id()},
			"content": []any{map[string]any{"type": "text", "text": text}},
		}},
	}
}

func (e *env) folderRow(fid string) kb.Folder {
	e.t.Helper()
	for _, f := range e.tree().Folders {
		if f.ID == fid {
			return f
		}
	}
	e.t.Fatalf("folder %s not in tree", fid)
	return kb.Folder{}
}

func TestCreateFolderAndPageAppearInTree(t *testing.T) {
	e := newEnv(t)
	specs := e.folder(e.home, "  Specs  ")
	raw := e.must(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": specs, "name": "Live updates", "content": doc("hello")})
	var meta kb.PageMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Revision != 1 || meta.ContentRevision != 1 || meta.FolderID != specs || meta.WorkspaceID != e.ws {
		t.Fatalf("created page = %+v", meta)
	}

	tr := e.tree()
	if tr.HomeFolderID != e.home || len(tr.Folders) != 2 || len(tr.Pages) != 1 {
		t.Fatalf("tree = %+v", tr)
	}
	f := e.folderRow(specs)
	if f.Name != "Specs" || f.ParentID == nil || *f.ParentID != e.home || f.Revision != 1 || f.IsHome {
		t.Fatalf("folder = %+v", f)
	}
	if e.folderRow(e.home).ParentID != nil || !e.folderRow(e.home).IsHome {
		t.Fatal("Home has a parent")
	}
	p := e.readPage(meta.ID)
	if !strings.Contains(string(p.Content), `"text":"hello"`) || p.Revision != 1 || p.ContentRevision != 1 {
		t.Fatalf("page = %+v %s", p.PageMeta, p.Content)
	}

	// No content: an empty tree.
	empty := e.page(e.home, "Empty")
	if got := string(e.readPage(empty).Content); got != `{"content":[],"schemaVersion":1}` {
		t.Fatalf("empty page content = %s", got)
	}
}

func TestNamesAreValidated(t *testing.T) {
	e := newEnv(t)
	for name, want := range map[string]string{
		"   ":                       "name_empty",
		strings.Repeat("é", 51):     "name_long",
		"a/b":                       "name_slash",
		"tab\there":                 "name_control",
		"":                          "name_empty",
		strings.Repeat("x", 51):     "name_long",
		"line\nbreak":               "name_control",
		" ok/also not ok ":          "name_slash",
		strings.Repeat("ab", 25)[:]: "",
	} {
		_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": name})
		if want == "" {
			if err != nil {
				t.Errorf("name of 50 chars refused: %v", err)
			}
			continue
		}
		reason(t, err, pipeline.CodeValidation, want)
		_, err = e.dispatch(kb.CmdCreateFolder, map[string]any{"folderId": id(), "parentId": e.home, "name": name})
		reason(t, err, pipeline.CodeValidation, want)
	}
}

func TestNamesUniqueAmongSiblingsIgnoringCase(t *testing.T) {
	e := newEnv(t)
	specs := e.folder(e.home, "Specs")
	_, err := e.dispatch(kb.CmdCreateFolder, map[string]any{"folderId": id(), "parentId": e.home, "name": "SPECS"})
	reason(t, err, pipeline.CodeConflict, "name_taken")

	// A folder and a page may share a name; the same name in another folder is fine.
	e.page(e.home, "Specs")
	e.page(specs, "Specs")
	_, err = e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": "specs"})
	reason(t, err, pipeline.CodeConflict, "name_taken")

	// Rename to a sibling's name (any case) is refused and changes nothing.
	a := e.page(specs, "Alpha")
	_, err = e.dispatch(kb.CmdRenamePage, map[string]any{"pageId": a, "name": "sPeCs"})
	reason(t, err, pipeline.CodeConflict, "name_taken")
	if p := e.readPage(a); p.Name != "Alpha" || p.Revision != 1 {
		t.Fatalf("refused rename changed the page: %+v", p.PageMeta)
	}
	// Renaming a page to its own name in another case is allowed.
	e.must(kb.CmdRenamePage, map[string]any{"pageId": a, "name": "ALPHA"})
	if p := e.readPage(a); p.Name != "ALPHA" || p.Revision != 2 || p.ContentRevision != 1 {
		t.Fatalf("rename: %+v", p.PageMeta)
	}

	other := e.folder(e.home, "Other")
	_, err = e.dispatch(kb.CmdRenameFolder, map[string]any{"folderId": other, "name": "specs"})
	reason(t, err, pipeline.CodeConflict, "name_taken")

	// Moving into a folder holding the same name is refused.
	e.page(other, "Alpha")
	_, err = e.dispatch(kb.CmdMovePage, map[string]any{"pageId": a, "folderId": other})
	reason(t, err, pipeline.CodeConflict, "name_taken")
	inner := e.folder(other, "Specs")
	_, err = e.dispatch(kb.CmdMoveFolder, map[string]any{"folderId": inner, "parentId": e.home})
	reason(t, err, pipeline.CodeConflict, "name_taken")
}

func TestRenameAndMoveBumpRevisionOnly(t *testing.T) {
	e := newEnv(t)
	a := e.folder(e.home, "A")
	b := e.folder(e.home, "B")
	p := e.page(a, "Page")

	e.must(kb.CmdRenameFolder, map[string]any{"folderId": a, "name": "A2"})
	e.must(kb.CmdMoveFolder, map[string]any{"folderId": b, "parentId": a})
	if f := e.folderRow(a); f.Name != "A2" || f.Revision != 2 {
		t.Fatalf("renamed folder = %+v", f)
	}
	if f := e.folderRow(b); *f.ParentID != a || f.Revision != 2 {
		t.Fatalf("moved folder = %+v", f)
	}
	e.must(kb.CmdMovePage, map[string]any{"pageId": p, "folderId": b})
	e.must(kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed"})
	got := e.readPage(p)
	if got.FolderID != b || got.Name != "Renamed" || got.Revision != 3 || got.ContentRevision != 1 {
		t.Fatalf("page = %+v", got.PageMeta)
	}
	// A rename to the current name and a move to the current folder change nothing.
	e.must(kb.CmdRenamePage, map[string]any{"pageId": p, "name": " Renamed "})
	e.must(kb.CmdMovePage, map[string]any{"pageId": p, "folderId": b})
	if r := e.readPage(p).Revision; r != 3 {
		t.Fatalf("no-op writes bumped revision to %d", r)
	}
}

func TestMoveFolderRefusesHomeAndCycles(t *testing.T) {
	e := newEnv(t)
	a := e.folder(e.home, "A")
	child := e.folder(a, "Child")
	grandchild := e.folder(child, "Grandchild")
	before := e.tree()

	_, err := e.dispatch(kb.CmdMoveFolder, map[string]any{"folderId": e.home, "parentId": a})
	reason(t, err, pipeline.CodeConflict, "home")
	for _, target := range []string{a, child, grandchild} {
		_, err = e.dispatch(kb.CmdMoveFolder, map[string]any{"folderId": a, "parentId": target})
		reason(t, err, pipeline.CodeConflict, "cycle")
	}
	_, err = e.dispatch(kb.CmdRenameFolder, map[string]any{"folderId": e.home, "name": "Root"})
	reason(t, err, pipeline.CodeConflict, "home")

	after := e.tree()
	b1, _ := json.Marshal(before)
	b2, _ := json.Marshal(after)
	if string(b1) != string(b2) {
		t.Fatalf("refused moves changed the tree:\n%s\n%s", b1, b2)
	}

	// Moving a folder into a sibling's subtree is fine.
	b := e.folder(e.home, "B")
	e.must(kb.CmdMoveFolder, map[string]any{"folderId": b, "parentId": grandchild})
}

func TestUpdatePageContent(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Notes")

	raw := e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": doc("first")})
	var meta kb.PageMeta
	_ = json.Unmarshal(raw, &meta)
	if meta.Revision != 2 || meta.ContentRevision != 2 {
		t.Fatalf("after content write = %+v", meta)
	}
	if got := e.readPage(p); !strings.Contains(string(got.Content), "first") || got.ContentRevision != 2 {
		t.Fatalf("stored = %s", got.Content)
	}

	// Stale: the rejection carries the latest counter and content; nothing changes.
	_, err := e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": doc("second")})
	pe := code(t, err, pipeline.CodeStaleRevision)
	if rev, _ := pe.Details["contentRevision"].(int64); rev != 2 {
		t.Fatalf("details.contentRevision = %v", pe.Details["contentRevision"])
	}
	if c, _ := pe.Details["content"].(json.RawMessage); !strings.Contains(string(c), "first") {
		t.Fatalf("details.content = %v", pe.Details["content"])
	}
	if got := e.readPage(p); strings.Contains(string(got.Content), "second") || got.Revision != 2 {
		t.Fatal("stale write was stored")
	}

	// A field write between content writes is not a conflict (AD-12).
	e.must(kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed"})
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 2, "content": doc("third")})
	if got := e.readPage(p); got.Revision != 4 || got.ContentRevision != 3 || got.Name != "Renamed" {
		t.Fatalf("after rename + write = %+v", got.PageMeta)
	}

	// Invalid content: validation with the node path, nothing stored.
	bad := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "paragraph"}}}
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 3, "content": bad})
	pe = code(t, err, pipeline.CodeValidation)
	if path, _ := pe.Details["path"].(string); !strings.HasPrefix(path, "content[0]") {
		t.Fatalf("details.path = %v (%s)", pe.Details["path"], pe.Message)
	}
	_, err = e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": "Bad", "content": bad})
	_ = code(t, err, pipeline.CodeValidation)
	if got := e.readPage(p); got.ContentRevision != 3 || !strings.Contains(string(got.Content), "third") {
		t.Fatal("invalid write was stored")
	}
	if n := len(e.tree().Pages); n != 1 {
		t.Fatalf("invalid create stored a page: %d pages", n)
	}

	// Missing content and a missing page.
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 3})
	reason(t, err, pipeline.CodeValidation, "content")
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": id(), "baseContentRevision": 1, "content": doc("x")})
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestContentIsCanonicalized(t *testing.T) {
	e := newEnv(t)
	p := id()
	// Adjacent equal-mark text merges in the canonical form.
	tree := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "text", "text": "b"}},
	}}}
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "C", "content": tree})
	if got := string(e.readPage(p).Content); !strings.Contains(got, `"text":"ab"`) {
		t.Fatalf("content not canonical: %s", got)
	}
}

func TestReplayAndIdempotentCreates(t *testing.T) {
	e := newEnv(t)
	cmdID, pageID := id(), id()
	payload := map[string]any{"pageId": pageID, "folderId": e.home, "name": "Once"}
	first, err := e.dispatchAs(cmdID, kb.CmdCreatePage, payload, root)
	if err != nil {
		t.Fatal(err)
	}
	// Same command id: the stored result, no second create.
	again, err := e.dispatchAs(cmdID, kb.CmdCreatePage, payload, root)
	if err != nil || string(again) != string(first) {
		t.Fatalf("replay = %s, %v; want %s", again, err, first)
	}
	// Same command id, different payload: validation.
	_, err = e.dispatchAs(cmdID, kb.CmdCreatePage, map[string]any{"pageId": pageID, "folderId": e.home, "name": "Twice"}, root)
	_ = code(t, err, pipeline.CodeValidation)

	// A new command id for the same create returns that page unchanged.
	raw := e.must(kb.CmdCreatePage, map[string]any{"pageId": pageID, "folderId": e.home, "name": "Once"})
	var meta kb.PageMeta
	_ = json.Unmarshal(raw, &meta)
	if meta.ID != pageID || meta.Name != "Once" || meta.Revision != 1 {
		t.Fatalf("idempotent create = %+v", meta)
	}
	folderID := e.folder(e.home, "F")
	raw = e.must(kb.CmdCreateFolder, map[string]any{"folderId": folderID, "parentId": e.home, "name": "F"})
	var f kb.Folder
	_ = json.Unmarshal(raw, &f)
	if f.Name != "F" || f.Revision != 1 {
		t.Fatalf("idempotent folder create = %+v", f)
	}
	// The id with another name or place is not the same create.
	other := e.folder(e.home, "Other")
	for name, p := range map[string]map[string]any{
		"page name":     {"pageId": pageID, "folderId": e.home, "name": "Other name"},
		"page folder":   {"pageId": pageID, "folderId": other, "name": "Once"},
		"folder name":   {"folderId": folderID, "parentId": e.home, "name": "G"},
		"folder parent": {"folderId": folderID, "parentId": other, "name": "F"},
	} {
		cmd := kb.CmdCreatePage
		if _, ok := p["parentId"]; ok {
			cmd = kb.CmdCreateFolder
		}
		_, err := e.dispatch(cmd, p)
		if pe := code(t, err, pipeline.CodeConflict); pe.Details["reason"] != "id_taken" {
			t.Errorf("%s: %+v", name, pe)
		}
	}
	if n := len(e.tree().Pages); n != 1 {
		t.Fatalf("%d pages, want 1", n)
	}
	// An id that names the other kind is refused.
	_, err = e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": folderID, "folderId": e.home, "name": "Clash"})
	reason(t, err, pipeline.CodeConflict, "id_taken")
}

func TestCrossOrgIsolation(t *testing.T) {
	e := newEnv(t)
	secret := e.page(e.home, "Secret")
	org2, ws2, home2 := e.newOrg("Other")

	// Reads through the other org's id are not found.
	if _, ok, err := e.r.Page(context.Background(), root, org2, secret); ok || err != nil {
		t.Fatalf("page read through another org: ok=%v err=%v", ok, err)
	}
	if _, ok, _ := e.r.Tree(context.Background(), root, org2, e.ws); ok {
		t.Fatal("workspace tree read through another org")
	}
	if tr, ok, _ := e.r.Tree(context.Background(), root, org2, ws2); !ok || len(tr.Pages) != 0 || tr.HomeFolderID != home2 {
		t.Fatalf("other org's tree = %+v", tr)
	}
	// Writes through the other org cannot reach the page or the folder.
	for name, p := range map[string]map[string]any{
		kb.CmdRenamePage:        {"orgId": org2, "pageId": secret, "name": "x"},
		kb.CmdMovePage:          {"orgId": org2, "pageId": secret, "folderId": home2},
		kb.CmdUpdatePageContent: {"orgId": org2, "pageId": secret, "baseContentRevision": 1, "content": doc("x")},
		kb.CmdCreatePage:        {"orgId": org2, "pageId": id(), "folderId": e.home, "name": "x"},
		kb.CmdCreateFolder:      {"orgId": org2, "folderId": id(), "parentId": e.home, "name": "x"},
	} {
		_, err := e.dispatch(name, p)
		_ = code(t, err, pipeline.CodeNotFound)
	}
	// Moving across knowledge bases is not possible either.
	_, err := e.dispatch(kb.CmdMovePage, map[string]any{"pageId": secret, "folderId": home2})
	_ = code(t, err, pipeline.CodeNotFound)
	if e.readPage(secret).Name != "Secret" {
		t.Fatal("page changed")
	}
}

func TestNonRootWithoutGrantsSeesNothing(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Mine")
	user := access.UserActor(id())
	if _, ok, _ := e.r.Page(context.Background(), user, e.org, p); ok {
		t.Fatal("user without grants read the page")
	}
	if _, ok, _ := e.r.Tree(context.Background(), user, e.org, e.ws); ok {
		t.Fatal("user without grants read the tree")
	}
	_, err := e.dispatchAs(id(), kb.CmdRenamePage, map[string]any{"pageId": p, "name": "x"}, user)
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestRegisteredRoles(t *testing.T) {
	for _, name := range []string{
		kb.CmdCreateFolder, kb.CmdRenameFolder, kb.CmdMoveFolder,
		kb.CmdCreatePage, kb.CmdRenamePage, kb.CmdMovePage, kb.CmdUpdatePageContent, kb.CmdUpdatePageSection,
		kb.CmdSetFolderPurpose, kb.CmdSetPageTemplate, kb.CmdSetChoicesDone,
	} {
		r, ok := pipeline.Lookup(name)
		if !ok || r.MinRole != access.RoleEditor {
			t.Errorf("%s: registered=%v role=%v, want editor", name, ok, r.MinRole)
		}
	}
}

// addWorkspace adds a second workspace (with its KB and Home) to the org.
func (e *env) addWorkspace(enabled bool) (wsID, homeID string) {
	e.t.Helper()
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(e.org))
	if err != nil {
		e.t.Fatal(err)
	}
	w := org.Workspace{ID: id(), Name: "Second", KBEnabled: enabled, KBID: id(), HomeFolderID: id(), CreatedBy: org.RootUserID, CreatedAt: time.Now()}
	if err := tx.Port(org.PortOrgFile).(org.OrgFilePort).InsertWorkspace(context.Background(), w); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
	return w.ID, w.HomeFolderID
}

func TestDisabledKBIsNotFound(t *testing.T) {
	e := newEnv(t)
	ws, home := e.addWorkspace(false)
	if _, ok, _ := e.r.Tree(context.Background(), root, e.org, ws); ok {
		t.Fatal("tree of a disabled KB was read")
	}
	_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": home, "name": "x"})
	_ = code(t, err, pipeline.CodeNotFound)
	_, err = e.dispatch(kb.CmdCreateFolder, map[string]any{"folderId": id(), "parentId": home, "name": "x"})
	_ = code(t, err, pipeline.CodeNotFound)
	// Moving into it is refused the same way.
	p := e.page(e.home, "P")
	_, err = e.dispatch(kb.CmdMovePage, map[string]any{"pageId": p, "folderId": home})
	_ = code(t, err, pipeline.CodeNotFound)
}

func TestNoMovesAcrossWorkspaces(t *testing.T) {
	e := newEnv(t)
	_, home2 := e.addWorkspace(true)
	f := e.folder(e.home, "F")
	p := e.page(e.home, "P")
	_, err := e.dispatch(kb.CmdMoveFolder, map[string]any{"folderId": f, "parentId": home2})
	reason(t, err, pipeline.CodeValidation, "other_kb")
	_, err = e.dispatch(kb.CmdMovePage, map[string]any{"pageId": p, "folderId": home2})
	reason(t, err, pipeline.CodeValidation, "other_kb")
	if e.readPage(p).FolderID != e.home || *e.folderRow(f).ParentID != e.home {
		t.Fatal("refused moves changed something")
	}
}

func TestNamesFoldFullyAndIgnoreInvisibles(t *testing.T) {
	e := newEnv(t)
	e.page(e.home, "Straße")
	e.page(e.home, "Caf\u00e9")
	for _, name := range []string{"STRASSE", "Cafe\u0301", "\u200bstrasse\u200b"} {
		_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": name})
		reason(t, err, pipeline.CodeConflict, "name_taken")
	}
	_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": " \u200b\u2060 "})
	reason(t, err, pipeline.CodeValidation, "name_empty")
	if kb.FoldName("Straße") != kb.FoldName("STRASSE") {
		t.Fatal("full case folding")
	}
}

func TestContentWritesThatChangeNothing(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Same")
	// A non-canonical tree (two adjacent text nodes) canonicalizes to one.
	tree := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "text", "text": "b"}},
	}}}
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": tree})
	// The same tree again, at the current base: success, nothing bumped.
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 2, "content": tree})
	// And from an old base (a retry whose answer was lost): not stale.
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": tree})
	if got := e.readPage(p); got.Revision != 2 || got.ContentRevision != 2 {
		t.Fatalf("identical writes bumped: %+v", got.PageMeta)
	}

	// Over 2 MiB of canonical JSON is too_large.
	big := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", shared.MaxContentBytes)}},
	}}}
	_, err := e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 2, "content": big})
	_ = code(t, err, pipeline.CodeTooLarge)
}
