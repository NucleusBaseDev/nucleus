package org_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// world is one organization with a workspace (its KB holds a page), a
// project with an issue, and a second workspace, built by root.
type world struct {
	*env
	root               access.Actor
	org, ws, kbID      string
	home, page         string
	project, issue     string
	issueKey           string
	ws2, kb2, project2 string
	is                 *issues.Reader
	kbr                *kb.Reader
}

func newWorld(t *testing.T) *world {
	t.Helper()
	e := newEnv(t)
	w := &world{env: e, root: rootSignedIn(e)}
	w.is = issues.NewReader(sqlite.NewIssuesStore(e.m))
	w.kbr = kb.NewReader(sqlite.NewKBStore(e.m))
	w.org = uuid.NewV7().String()
	var res org.CreateOrgResult
	w.decode(w.must(w.root, org.CmdCreateOrg, map[string]any{"orgId": w.org, "name": "Acme"}), &res)
	w.ws, w.kbID, w.home = res.Workspaces[0].ID, res.Workspaces[0].KBID, res.Workspaces[0].HomeFolderID
	w.page = uuid.NewV7().String()
	w.must(w.root, kb.CmdCreatePage, map[string]any{"orgId": w.org, "pageId": w.page, "folderId": w.home, "name": "Spec"})
	w.project = w.newProject(w.ws, "BLD")
	w.issue = uuid.NewV7().String()
	w.must(w.root, issues.CmdCreateIssue, map[string]any{"orgId": w.org, "issueId": w.issue, "projectId": w.project, "title": "First"})
	w.issueKey = "BLD-1"

	// A second workspace with its own KB and project.
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(w.org))
	if err != nil {
		t.Fatal(err)
	}
	ws2 := org.Workspace{ID: uuid.NewV7().String(), Name: "Other", KBEnabled: true, KBID: uuid.NewV7().String(),
		HomeFolderID: uuid.NewV7().String(), CreatedBy: org.RootUserID, CreatedAt: time.Now()}
	if err := tx.Port(org.PortOrgFile).(org.OrgFilePort).InsertWorkspace(context.Background(), ws2); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	w.ws2, w.kb2 = ws2.ID, ws2.KBID
	w.project2 = w.newProject(w.ws2, "OPS")
	return w
}

func (w *world) newProject(ws, prefix string) string {
	w.t.Helper()
	id := uuid.NewV7().String()
	w.must(w.root, issues.CmdCreateProject, map[string]any{"orgId": w.org, "projectId": id, "workspaceId": ws, "name": prefix, "keyPrefix": prefix})
	return id
}

func (w *world) decode(b json.RawMessage, v any) {
	w.t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) must(a access.Actor, name string, payload any) json.RawMessage {
	w.t.Helper()
	b, err := w.dispatch(name, payload, a)
	if err != nil {
		w.t.Fatalf("%s: %v", name, err)
	}
	return b
}

// user creates an account through org.CreateUser and returns its id.
func (w *world) user(name string) string {
	w.t.Helper()
	id := uuid.NewV7().String()
	w.must(w.root, org.CmdCreateUser, map[string]string{"userId": id, "username": name, "password": "a long enough password"})
	return id
}

// actor rebuilds the user's actor from instance.db, as every request does.
func (w *world) actor(id string) access.Actor {
	w.t.Helper()
	a, err := w.r.ActorFor(context.Background(), id, access.KindUser, "")
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *world) grant(by access.Actor, userID, kind, id, role string) error {
	w.t.Helper()
	_, err := w.dispatch(org.CmdGrantRole, map[string]string{
		"orgId": w.org, "userId": userID, "resourceKind": kind, "resourceId": id, "role": role}, by)
	return err
}

func (w *world) mustGrant(userID, kind, id, role string) {
	w.t.Helper()
	if err := w.grant(w.root, userID, kind, id, role); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) revoke(by access.Actor, userID, kind, id string) error {
	w.t.Helper()
	_, err := w.dispatch(org.CmdRevokeRole, map[string]string{
		"orgId": w.org, "userId": userID, "resourceKind": kind, "resourceId": id}, by)
	return err
}

func wantCode(t *testing.T, what string, err error, want pipeline.Code) {
	t.Helper()
	got, _ := codeOf(err)
	if want == "" && err != nil {
		t.Fatalf("%s: %v, want success", what, err)
	}
	if want != "" && got != want {
		t.Fatalf("%s: err = %v, want %s", what, err, want)
	}
}

func (w *world) canReadPage(a access.Actor) bool {
	_, ok, err := w.kbr.Page(context.Background(), a, w.org, w.page)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

func (w *world) canReadIssue(a access.Actor) bool {
	_, ok, err := w.is.IssueByKey(context.Background(), a, w.org, w.issueKey)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

func (w *world) contentRevision() int64 {
	p, _, err := w.kbr.Page(context.Background(), w.root, w.org, w.page)
	if err != nil {
		w.t.Fatal(err)
	}
	return p.ContentRevision
}

var prefixes int

// nextPrefix is a fresh project key prefix: NA, NB, … NZ, NAA, …
func nextPrefix() string {
	prefixes++
	p, n := "", prefixes
	for n > 0 {
		p = string(rune('A'+(n-1)%26)) + p
		n = (n - 1) / 26
	}
	return "N" + p
}

func emptyDoc() map[string]any { return map[string]any{"schemaVersion": 1, "content": []any{}} }

// writes tries the content and field writes of an Editor, and the Admin
// action of creating a project, returning their errors.
func (w *world) writes(a access.Actor) (page, title, project error) {
	_, page = w.dispatch(kb.CmdUpdatePageContent, map[string]any{
		"orgId": w.org, "pageId": w.page, "baseContentRevision": w.contentRevision(), "content": emptyDoc()}, a)
	_, title = w.dispatch(issues.CmdSetTitle, map[string]any{"orgId": w.org, "issueId": w.issue, "title": "Edited"}, a)
	_, project = w.dispatch(issues.CmdCreateProject, map[string]any{
		"orgId": w.org, "projectId": uuid.NewV7().String(), "workspaceId": w.ws, "name": "New", "keyPrefix": nextPrefix()}, a)
	return
}

func TestCreateUser(t *testing.T) {
	w := newWorld(t)
	id := uuid.NewV7().String()
	payload := map[string]string{"userId": id, "username": "Arjun", "password": "a long enough password"}
	w.must(w.root, org.CmdCreateUser, payload)
	if n := w.audits(org.AuditUserCreated); n != 1 {
		t.Fatalf("audits = %d", n)
	}
	// The same user id again returns the account (AD-13); another id with
	// the same name (ignoring case) is taken.
	w.must(w.root, org.CmdCreateUser, payload)
	_, err := w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "arjun", "password": "a long enough password"}, w.root)
	if c, r := codeOf(err); c != pipeline.CodeConflict || r != "username_taken" {
		t.Fatalf("taken: %v", err)
	}
	_, err = w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "bad name", "password": "a long enough password"}, w.root)
	wantCode(t, "bad name", err, pipeline.CodeValidation)
	_, err = w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "short", "password": "short"}, w.root)
	wantCode(t, "short password", err, pipeline.CodeValidation)

	// A new account has no roles: it sees no organization (FR-8).
	a := w.actor(id)
	if orgs, err := w.r.Orgs(context.Background(), a); err != nil || len(orgs) != 0 {
		t.Fatalf("orgs = %v, %v", orgs, err)
	}
	// It cannot create users; an agent never can.
	_, err = w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "x", "password": "a long enough password"}, a)
	wantCode(t, "no-role create user", err, pipeline.CodeForbidden)
	agentRoot := access.AgentActor(org.RootUserID, "root", "Client")
	agentRoot.Root = true
	_, err = w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "y", "password": "a long enough password"}, agentRoot)
	wantCode(t, "agent create user", err, pipeline.CodeForbidden)

	// An admin of a workspace creates users (FR-8).
	w.mustGrant(id, "workspace", w.ws, "admin")
	w.must(w.actor(id), org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "made-by-admin", "password": "a long enough password"})
}

func TestRoleMatrix(t *testing.T) {
	w := newWorld(t)
	type want struct {
		page, issue          bool
		pageW, titleW, projW pipeline.Code
	}
	const ok = pipeline.Code("")
	for _, tc := range []struct {
		kind, role string
		id         func(*world) string
		want       want
	}{
		{"org", "read_only", func(w *world) string { return w.org }, want{true, true, pipeline.CodeForbidden, pipeline.CodeForbidden, pipeline.CodeForbidden}},
		{"org", "editor", func(w *world) string { return w.org }, want{true, true, ok, ok, pipeline.CodeForbidden}},
		{"org", "admin", func(w *world) string { return w.org }, want{true, true, ok, ok, ok}},
		{"workspace", "read_only", func(w *world) string { return w.ws }, want{true, true, pipeline.CodeForbidden, pipeline.CodeForbidden, pipeline.CodeForbidden}},
		{"workspace", "editor", func(w *world) string { return w.ws }, want{true, true, ok, ok, pipeline.CodeForbidden}},
		{"workspace", "admin", func(w *world) string { return w.ws }, want{true, true, ok, ok, ok}},
		// A project grant reaches its issues only; the workspace is visible.
		{"project", "editor", func(w *world) string { return w.project }, want{false, true, pipeline.CodeNotFound, ok, pipeline.CodeForbidden}},
		{"project", "read_only", func(w *world) string { return w.project }, want{false, true, pipeline.CodeNotFound, pipeline.CodeForbidden, pipeline.CodeForbidden}},
		// A KB grant reaches its pages only (FR-10: a KB on its own).
		{"kb", "editor", func(w *world) string { return w.kbID }, want{true, false, ok, pipeline.CodeNotFound, pipeline.CodeForbidden}},
		{"kb", "admin", func(w *world) string { return w.kbID }, want{true, false, ok, pipeline.CodeNotFound, pipeline.CodeForbidden}},
		// A grant elsewhere gives nothing here.
		{"workspace", "admin", func(w *world) string { return w.ws2 }, want{false, false, pipeline.CodeNotFound, pipeline.CodeNotFound, pipeline.CodeNotFound}},
	} {
		name := tc.kind + "/" + tc.role
		u := w.user("u" + uuid.NewV7().String()[24:])
		w.mustGrant(u, tc.kind, tc.id(w), tc.role)
		a := w.actor(u)
		if got := w.canReadPage(a); got != tc.want.page {
			t.Errorf("%s: read page = %v", name, got)
		}
		if got := w.canReadIssue(a); got != tc.want.issue {
			t.Errorf("%s: read issue = %v", name, got)
		}
		pe, te, pre := w.writes(a)
		for _, c := range []struct {
			what string
			err  error
			want pipeline.Code
		}{{"page write", pe, tc.want.pageW}, {"title", te, tc.want.titleW}, {"create project", pre, tc.want.projW}} {
			got, _ := codeOf(c.err)
			if got != c.want {
				t.Errorf("%s: %s = %v, want %q", name, c.what, c.err, c.want)
			}
		}
		// The same answers through an agent token of that user (FR-13).
		agent, err := w.r.ActorFor(context.Background(), u, access.KindAgent, "Client")
		if err != nil {
			t.Fatal(err)
		}
		if w.canReadPage(agent) != tc.want.page || w.canReadIssue(agent) != tc.want.issue {
			t.Errorf("%s: agent reads differ", name)
		}
	}
}

// Every member learns whether root can open the organization, whatever their
// role.
func TestOrgTellsMembersOfRootAccess(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	members := map[string]string{}
	for _, m := range []struct{ name, kind, id, role string }{
		{"orgadmin", "org", w.org, "admin"},
		{"orgeditor", "org", w.org, "editor"},
		{"orgreader", "org", w.org, "read_only"},
		{"wsreader", "workspace", w.ws, "read_only"},
		{"projectreader", "project", w.project, "read_only"},
		{"kbreader", "kb", w.kbID, "read_only"},
	} {
		members[m.name] = w.user(m.name)
		w.mustGrant(members[m.name], m.kind, m.id, m.role)
	}
	for _, on := range []bool{true, false, true} {
		w.must(w.root, settings.CmdSet, map[string]any{"level": "instance", "key": settings.KeyRootAccess, "value": on})
		for name, id := range members {
			d, ok, err := w.r.Org(ctx, w.actor(id), w.org)
			if err != nil || !ok || d.RootAccess != on {
				t.Errorf("%s, root_access %v: org = %+v %v %v", name, on, d, ok, err)
			}
		}
	}
}

func TestVisibilityOfContainers(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	u := w.user("projectonly")
	w.mustGrant(u, "project", w.project, "editor")
	a := w.actor(u)
	orgs, err := w.r.Orgs(ctx, a)
	if err != nil || len(orgs) != 1 || orgs[0].ID != w.org {
		t.Fatalf("orgs = %v, %v", orgs, err)
	}
	d, ok, err := w.r.Org(ctx, a, w.org)
	if err != nil || !ok || len(d.Workspaces) != 1 || d.Workspaces[0].ID != w.ws {
		t.Fatalf("org = %+v %v %v", d, ok, err)
	}
	// The workspace's KB is not theirs; its project list holds only theirs.
	if _, ok, _ := w.kbr.Tree(ctx, a, w.org, w.ws); ok {
		t.Fatal("project editor read the KB tree")
	}
	other := w.newProject(w.ws, "HID")
	l, ok, err := w.is.Projects(ctx, a, w.org, w.ws, "", 0)
	if err != nil || !ok || len(l.Projects) != 1 || l.Projects[0].ID != w.project {
		t.Fatalf("projects = %+v %v %v (hidden %s)", l, ok, err, other)
	}
	acc, ok, err := w.r.Access(ctx, a, w.org)
	if err != nil || !ok || acc.Role != "none" || len(acc.Grants) != 1 || acc.Grants[0].Role != "editor" {
		t.Fatalf("access = %+v %v %v", acc, ok, err)
	}
	// Nothing in the second workspace, and no org-level answers.
	if _, ok, _ := w.r.Access(ctx, w.actor(w.user("nobody")), w.org); ok {
		t.Fatal("no-role user saw the org")
	}
}

func TestGrantCeilingAndScope(t *testing.T) {
	w := newWorld(t)
	admin, editor, target := w.user("wsadmin"), w.user("editor"), w.user("target")
	w.mustGrant(admin, "workspace", w.ws, "admin")
	w.mustGrant(editor, "workspace", w.ws, "editor")
	wa, ed := w.actor(admin), w.actor(editor)

	// Above their scope: the organization is visible to them, so forbidden.
	wantCode(t, "ws admin grants org admin", w.grant(wa, target, "org", w.org, "admin"), pipeline.CodeForbidden)
	// Outside their scope, in a workspace they cannot see.
	wantCode(t, "ws admin grants in other ws", w.grant(wa, target, "workspace", w.ws2, "read_only"), pipeline.CodeNotFound)
	// Within their scope, any role up to their own.
	wantCode(t, "ws admin grants project editor", w.grant(wa, target, "project", w.project, "editor"), "")
	wantCode(t, "ws admin grants ws admin", w.grant(wa, target, "workspace", w.ws, "admin"), "")
	// Editors grant nothing.
	wantCode(t, "editor grants", w.grant(ed, target, "kb", w.kbID, "read_only"), pipeline.CodeForbidden)
	wantCode(t, "editor revokes", w.revoke(ed, target, "project", w.project), pipeline.CodeForbidden)
	// Root is never a member; unknown roles and resources are refused.
	wantCode(t, "grant root", w.grant(w.root, org.RootUserID, "workspace", w.ws, "admin"), pipeline.CodeNotFound)
	wantCode(t, "bad role", w.grant(w.root, target, "workspace", w.ws, "owner"), pipeline.CodeValidation)
	wantCode(t, "missing ws", w.grant(w.root, target, "workspace", uuid.NewV7().String(), "admin"), pipeline.CodeNotFound)
	wantCode(t, "bad kind", w.grant(w.root, target, "folder", w.home, "admin"), pipeline.CodeValidation)
	if n := w.audits(org.AuditRoleGranted); n != 4 {
		t.Fatalf("granted audits = %d", n)
	}
	// Revoking: the workspace admin removes the project grant.
	wantCode(t, "ws admin revokes", w.revoke(wa, target, "project", w.project), "")
	if n := w.audits(org.AuditRoleRevoked); n != 1 {
		t.Fatalf("revoked audits = %d", n)
	}
}

func TestRevokedEditorIsRefusedOnNextRequestAndReplay(t *testing.T) {
	w := newWorld(t)
	u := w.user("editor")
	w.mustGrant(u, "workspace", w.ws, "editor")
	tk, err := w.createToken(w.actor(u), "", "agent")
	if err != nil {
		t.Fatal(err)
	}
	cmd := uuid.NewV7().String()
	payload := map[string]any{"orgId": w.org, "issueId": w.issue, "title": "By editor"}
	if _, err := w.dispatchID(cmd, issues.CmdSetTitle, payload, w.actor(u)); err != nil {
		t.Fatal(err)
	}
	// The replay is fine while the grant holds.
	if _, err := w.dispatchID(cmd, issues.CmdSetTitle, payload, w.actor(u)); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "revoke", w.revoke(w.root, u, "workspace", w.ws), "")

	// The next request rebuilds the actor: the replay is refused and returns
	// no stored result, and reads are gone.
	res, err := w.dispatchID(cmd, issues.CmdSetTitle, payload, w.actor(u))
	if res != nil {
		t.Fatalf("replay returned %s", res)
	}
	wantCode(t, "replay after revoke", err, pipeline.CodeNotFound)
	if w.canReadIssue(w.actor(u)) || w.canReadPage(w.actor(u)) {
		t.Fatal("revoked user still reads")
	}
	// Their agent, through the same token, is refused too.
	ti, ok, err := w.r.Token(context.Background(), tk.raw)
	if err != nil || !ok {
		t.Fatalf("token: %v %v", ok, err)
	}
	agent := ti.Actor("Client", "")
	_, err = w.dispatch(issues.CmdSetTitle, payload, agent)
	wantCode(t, "agent after revoke", err, pipeline.CodeNotFound)

	// Downgraded to read-only: the replay is forbidden, not run.
	w.mustGrant(u, "workspace", w.ws, "read_only")
	_, err = w.dispatchID(cmd, issues.CmdSetTitle, payload, w.actor(u))
	wantCode(t, "replay as read-only", err, pipeline.CodeForbidden)
	ti, _, _ = w.r.Token(context.Background(), tk.raw)
	if !w.canReadIssue(ti.Actor("Client", "")) {
		t.Fatal("agent does not inherit the read-only grant")
	}
}

func TestMoveAuthorizesTheDestination(t *testing.T) {
	w := newWorld(t)
	u := w.user("kbeditor")
	w.mustGrant(u, "kb", w.kbID, "editor")
	a := w.actor(u)
	folder := uuid.NewV7().String()
	w.must(a, kb.CmdCreateFolder, map[string]any{"orgId": w.org, "folderId": folder, "parentId": w.home, "name": "Docs"})
	w.must(a, kb.CmdMovePage, map[string]any{"orgId": w.org, "pageId": w.page, "folderId": folder})
	// An existing folder in a KB they cannot see is not found: without the
	// destination check the handler would answer validation (other_kb).
	move := func(dest string) error {
		_, err := w.dispatch(kb.CmdMovePage, map[string]any{"orgId": w.org, "pageId": w.page, "folderId": dest}, w.actor(u))
		return err
	}
	ws2Home := w.homeOf(w.ws2)
	wantCode(t, "move into a hidden KB", move(ws2Home), pipeline.CodeNotFound)
	// Read-only there: they see it, so forbidden.
	w.mustGrant(u, "kb", w.kb2, "read_only")
	wantCode(t, "move into a read-only KB", move(ws2Home), pipeline.CodeForbidden)
	_, err := w.dispatch(kb.CmdMoveFolder, map[string]any{"orgId": w.org, "folderId": folder, "parentId": ws2Home}, w.actor(u))
	wantCode(t, "move folder into a read-only KB", err, pipeline.CodeForbidden)
	// A malformed destination is a validation error, not not_found.
	wantCode(t, "malformed destination", move("not-a-folder"), pipeline.CodeValidation)
	_, err = w.dispatch(kb.CmdMoveFolder, map[string]any{"orgId": w.org, "folderId": folder, "parentId": "x"}, w.actor(u))
	wantCode(t, "malformed folder destination", err, pipeline.CodeValidation)
}

// homeOf is a workspace's Home folder id, as root reads it.
func (w *world) homeOf(ws string) string {
	w.t.Helper()
	d, ok, err := w.r.Org(context.Background(), w.root, w.org)
	if err != nil || !ok {
		w.t.Fatalf("org: %v %v", ok, err)
	}
	for _, x := range d.Workspaces {
		if x.ID == ws {
			return x.HomeFolderID
		}
	}
	w.t.Fatalf("no workspace %s", ws)
	return ""
}

// execOrg runs SQL on the organization's file, for states no command makes
// yet (a trashed project or workspace).
func (w *world) execOrg(query string, args ...any) {
	w.t.Helper()
	ctx := context.Background()
	tx, err := w.m.Begin(ctx, pipeline.OrgFile(w.org))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Port(testSQL).(sqlite.Querier).ExecContext(ctx, query, args...); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		w.t.Fatal(err)
	}
}

func TestLinkNeedsEditorOnBothEnds(t *testing.T) {
	w := newWorld(t)
	u := w.user("projeditor")
	w.mustGrant(u, "project", w.project, "editor")
	link := func() error {
		_, err := w.dispatch(links.CmdLinkIssuePage, map[string]any{
			"orgId": w.org, "linkId": uuid.NewV7().String(), "issueId": w.issue, "pageId": w.page}, w.actor(u))
		return err
	}
	// The page lies in a KB they cannot see.
	wantCode(t, "link to a hidden page", link(), pipeline.CodeNotFound)
	w.mustGrant(u, "kb", w.kbID, "read_only")
	wantCode(t, "link to a read-only page", link(), pipeline.CodeForbidden)
	w.mustGrant(u, "kb", w.kbID, "editor")
	wantCode(t, "link as editor of both", link(), "")
	_, err := w.dispatch(links.CmdUnlinkIssuePage, map[string]any{"orgId": w.org, "issueId": w.issue, "pageId": w.page}, w.actor(u))
	wantCode(t, "unlink as editor of both", err, "")
	w.mustGrant(u, "kb", w.kbID, "read_only")
	_, err = w.dispatch(links.CmdUnlinkIssuePage, map[string]any{"orgId": w.org, "issueId": w.issue, "pageId": w.page}, w.actor(u))
	wantCode(t, "unlink with a read-only page", err, pipeline.CodeForbidden)
}

func TestGrantsOnTrashedResourcesCountForNothing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	u := w.user("staleadmin")
	w.mustGrant(u, "project", w.project2, "admin")
	if !access.ManagesAccounts(w.actor(u)) {
		t.Fatal("a live project admin does not manage accounts")
	}
	w.execOrg(`UPDATE project SET trash_unit_id = 'unit' WHERE project_id = ?`, w.project2)
	a := w.actor(u)
	if access.ManagesAccounts(a) {
		t.Fatal("an admin grant on a trashed project manages accounts")
	}
	if access.Visible(a, access.Target{Kind: "org", ID: w.org, OrgID: w.org}) {
		t.Fatal("a grant on a trashed project reveals the organization")
	}
	if orgs, err := w.r.Orgs(ctx, a); err != nil || len(orgs) != 0 {
		t.Fatalf("orgs = %v %v", orgs, err)
	}
	if _, err := w.r.Users(ctx, a); err == nil {
		t.Fatal("a stale admin listed users")
	}
	_, err := w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "stale-made", "password": "a long enough password"}, a)
	wantCode(t, "stale admin creates a user", err, pipeline.CodeForbidden)

	// A trashed workspace takes its grants with it too.
	v := w.user("wsviewer")
	w.mustGrant(v, "workspace", w.ws2, "read_only")
	w.execOrg(`UPDATE workspace SET trash_unit_id = 'unit' WHERE workspace_id = ?`, w.ws2)
	if access.Visible(w.actor(v), access.Target{Kind: "org", ID: w.org, OrgID: w.org}) {
		t.Fatal("a grant on a trashed workspace reveals the organization")
	}
	if acc, ok, _ := w.r.Access(ctx, w.actor(v), w.org); ok {
		t.Fatalf("access = %+v", acc)
	}
}

func TestGrantRefusesADeactivatedUser(t *testing.T) {
	w := newWorld(t)
	u := w.user("gone")
	w.exec(`UPDATE users SET deactivated_at = '2026-11-28T00:00:00.000000000Z' WHERE user_id = ?`, u)
	wantCode(t, "grant to a deactivated user", w.grant(w.root, u, "workspace", w.ws, "editor"), pipeline.CodeNotFound)
}

func TestUsersListIsScopedForAdmins(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	orgAdmin, wsAdmin, member := w.user("orgadmin"), w.user("wsadmin"), w.user("member")
	w.user("stranger") // an account with no grant, made by root
	w.mustGrant(orgAdmin, "org", w.org, "admin")
	w.mustGrant(wsAdmin, "workspace", w.ws2, "admin")
	w.mustGrant(member, "project", w.project, "read_only")

	// A second organization whose member no admin here may see.
	other := uuid.NewV7().String()
	w.must(w.root, org.CmdCreateOrg, map[string]any{"orgId": other, "name": "Elsewhere"})
	outsider := w.user("outsider")
	if _, err := w.dispatch(org.CmdGrantRole, map[string]string{
		"orgId": other, "userId": outsider, "resourceKind": "org", "resourceId": other, "role": "editor"}, w.root); err != nil {
		t.Fatal(err)
	}

	names := func(a access.Actor) map[string]bool {
		t.Helper()
		us, err := w.r.Users(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, u := range us {
			if u.Root && !a.Root {
				t.Fatal("root listed to a non-root admin")
			}
			out[u.Username] = true
		}
		return out
	}
	all := names(w.root)
	for _, n := range []string{"root", "orgadmin", "wsadmin", "member", "stranger", "outsider"} {
		if !all[n] {
			t.Errorf("root does not see %s", n)
		}
	}
	// Only an account with no role anywhere reads "No access yet".
	us, err := w.r.Users(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range us {
		if want := u.Username == "stranger"; u.NoAccess != want {
			t.Errorf("%s noAccess = %v, want %v", u.Username, u.NoAccess, want)
		}
	}
	// The org admin sees everyone holding a grant in their organization,
	// never the stranger (no grant) or the other organization's member.
	got := names(w.actor(orgAdmin))
	for n, want := range map[string]bool{"orgadmin": true, "wsadmin": true, "member": true, "stranger": false, "outsider": false, "root": false} {
		if got[n] != want {
			t.Errorf("org admin sees %s = %v, want %v", n, got[n], want)
		}
	}
	// A workspace admin sees grants in what they administer, and the
	// accounts they create.
	w.must(w.actor(wsAdmin), org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "made-by-ws", "password": "a long enough password"})
	got = names(w.actor(wsAdmin))
	for n, want := range map[string]bool{"wsadmin": true, "made-by-ws": true, "member": false, "orgadmin": false, "stranger": false, "outsider": false} {
		if got[n] != want {
			t.Errorf("ws admin sees %s = %v, want %v", n, got[n], want)
		}
	}
	if names(w.actor(orgAdmin))["made-by-ws"] {
		t.Error("org admin sees an account with no grant that someone else made")
	}
}

func TestMembersAndUsersHideRoot(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	admin, viewer := w.user("admin"), w.user("viewer")
	w.mustGrant(admin, "org", w.org, "admin")
	w.mustGrant(viewer, "project", w.project, "read_only")

	m, ok, err := w.r.Members(ctx, w.root, w.org, "project", w.project)
	if err != nil || !ok || len(m) != 2 {
		t.Fatalf("members = %+v %v %v", m, ok, err)
	}
	if m[0].Username != "viewer" || m[0].Inherited || m[1].Username != "admin" || !m[1].Inherited {
		t.Fatalf("members = %+v", m)
	}
	// A reader of the project sees its members; someone with no role, not.
	if _, ok, _ := w.r.Members(ctx, w.actor(viewer), w.org, "project", w.project); !ok {
		t.Fatal("viewer cannot list members")
	}
	if _, ok, _ := w.r.Members(ctx, w.actor(viewer), w.org, "workspace", w.ws); ok {
		t.Fatal("viewer listed the workspace's members")
	}

	us, err := w.r.Users(ctx, w.root)
	if err != nil || len(us) != 3 || !us[0].Root || !us[0].You {
		t.Fatalf("root's users = %+v %v", us, err)
	}
	// The org admin sees the two grantees: themselves and the viewer.
	us, err = w.r.Users(ctx, w.actor(admin))
	if err != nil || len(us) != 2 {
		t.Fatalf("admin's users = %+v %v", us, err)
	}
	for _, u := range us {
		if u.Root {
			t.Fatal("root listed to an admin")
		}
	}
	if _, err := w.r.Users(ctx, w.actor(viewer)); err == nil {
		t.Fatal("a read-only user listed users")
	}
}

func TestRegisteredGrantRoles(t *testing.T) {
	for name, want := range map[string]access.Role{
		org.CmdCreateUser: access.RoleAdmin, org.CmdGrantRole: access.RoleAdmin, org.CmdRevokeRole: access.RoleAdmin,
		issues.CmdCreateProject: access.RoleAdmin, issues.CmdSetTitle: access.RoleEditor, kb.CmdUpdatePageContent: access.RoleEditor,
		kb.CmdRemoveTag: access.RoleAdmin,
	} {
		r, ok := pipeline.Lookup(name)
		if !ok || r.MinRole != want {
			t.Errorf("%s: %v %v, want %v", name, ok, r.MinRole, want)
		}
	}
}

func TestLinkTitlesFollowGrants(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	lr := links.NewReader(sqlite.NewLinksStore(w.m))
	other := uuid.NewV7().String()
	w.must(w.root, issues.CmdCreateIssue, map[string]any{"orgId": w.org, "issueId": other, "projectId": w.project2, "title": "Elsewhere"})
	u := w.user("titles")
	w.mustGrant(u, "project", w.project, "read_only")
	ti, ok, err := lr.Titles(ctx, w.actor(u), w.org)
	if err != nil || !ok {
		t.Fatalf("titles: %v %v", ok, err)
	}
	if len(ti.Pages) != 0 {
		t.Fatalf("a project grantee sees pages: %+v", ti.Pages)
	}
	if len(ti.Issues) != 1 || ti.Issues[0].ID != w.issue {
		t.Fatalf("issues = %+v", ti.Issues)
	}
	// A page in the second workspace's Home, which no grant of theirs reaches.
	w.must(w.root, kb.CmdCreatePage, map[string]any{"orgId": w.org, "pageId": uuid.NewV7().String(), "folderId": w.homeOf(w.ws2), "name": "Other"})
	// A KB grant adds that workspace's pages, never the other project's
	// issues or the other workspace's pages.
	w.mustGrant(u, "kb", w.kbID, "read_only")
	ti, _, _ = lr.Titles(ctx, w.actor(u), w.org)
	if len(ti.Pages) != 1 || ti.Pages[0].ID != w.page || len(ti.Issues) != 1 {
		t.Fatalf("titles = %+v", ti)
	}
	// No role in the organization: not found.
	if _, ok, _ := lr.Titles(ctx, w.actor(w.user("none")), w.org); ok {
		t.Fatal("a user with no role read the titles")
	}
}

func TestMembersOfATrashedProjectAreNotFound(t *testing.T) {
	w := newWorld(t)
	u := w.user("member")
	w.mustGrant(u, "project", w.project2, "editor")
	if _, ok, err := w.r.Members(context.Background(), w.root, w.org, "project", w.project2); err != nil || !ok {
		t.Fatalf("live project members: %v %v", ok, err)
	}
	w.execOrg(`UPDATE project SET trash_unit_id = 'unit' WHERE project_id = ?`, w.project2)
	if m, ok, err := w.r.Members(context.Background(), w.root, w.org, "project", w.project2); err != nil || ok {
		t.Fatalf("trashed project members = %+v %v %v", m, ok, err)
	}
}

func TestProjectsFilterBeforePaginating(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	hidden := map[string]bool{w.project2: true}
	for range 5 {
		hidden[w.newProject(w.ws2, nextPrefix())] = true
	}
	first := w.newProject(w.ws2, nextPrefix())
	for range 5 {
		hidden[w.newProject(w.ws2, nextPrefix())] = true
	}
	second := w.newProject(w.ws2, nextPrefix())
	u := w.user("oneproject")
	w.mustGrant(u, "project", first, "read_only")
	for _, limit := range []int{1, 2} {
		l, ok, err := w.is.Projects(ctx, w.actor(u), w.org, w.ws2, "", limit)
		if err != nil || !ok || len(l.Projects) != 1 || l.Projects[0].ID != first || hidden[l.NextCursor] {
			t.Fatalf("limit %d: %+v %v %v", limit, l, ok, err)
		}
	}
	// Two visible projects with hidden ones between: page by page, the
	// cursor names only what was shown.
	w.mustGrant(u, "project", second, "read_only")
	a := w.actor(u)
	l, ok, err := w.is.Projects(ctx, a, w.org, w.ws2, "", 1)
	if err != nil || !ok || len(l.Projects) != 1 || l.Projects[0].ID != first || l.NextCursor != first {
		t.Fatalf("page 1: %+v %v %v", l, ok, err)
	}
	l, ok, err = w.is.Projects(ctx, a, w.org, w.ws2, l.NextCursor, 1)
	if err != nil || !ok || len(l.Projects) != 1 || l.Projects[0].ID != second || l.NextCursor != "" {
		t.Fatalf("page 2: %+v %v %v", l, ok, err)
	}
}

func TestKBReadersFollowKBAndProjectGrants(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	kbOnly, projOnly := w.user("kbonly"), w.user("projonly")
	w.mustGrant(kbOnly, "kb", w.kbID, "read_only")
	w.mustGrant(projOnly, "project", w.project, "editor")
	if _, ok, err := w.kbr.Tree(ctx, w.actor(kbOnly), w.org, w.ws); err != nil || !ok {
		t.Fatalf("KB grantee tree: %v %v", ok, err)
	}
	if h, ok, err := w.kbr.HomeFolder(ctx, w.actor(kbOnly), w.org, w.ws); err != nil || !ok || h != w.home {
		t.Fatalf("KB grantee home: %q %v %v", h, ok, err)
	}
	if _, ok, _ := w.kbr.Tree(ctx, w.actor(projOnly), w.org, w.ws); ok {
		t.Fatal("project grantee read the tree")
	}
	if _, ok, _ := w.kbr.HomeFolder(ctx, w.actor(projOnly), w.org, w.ws); ok {
		t.Fatal("project grantee read Home")
	}
}

// failingOnce is an Ancestry whose first issue lookup fails.
type failingOnce struct {
	org.Ancestry
	failed bool
}

func (f *failingOnce) Containers(orgID, kind, id string) ([]org.ResourceRef, bool, error) {
	if kind == "issue" && !f.failed {
		f.failed = true
		return nil, false, errors.New("lookup failed")
	}
	return f.Ancestry.Containers(orgID, kind, id)
}

func TestLinkTitlesDoNotRememberAFailedLookup(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	second := uuid.NewV7().String()
	w.must(w.root, issues.CmdCreateIssue, map[string]any{"orgId": w.org, "issueId": second, "projectId": w.project, "title": "Second"})
	u := w.user("flaky")
	w.mustGrant(u, "project", w.project, "read_only")
	grants := w.actor(u).Grants()
	a := access.UserActor(u).WithGrants(grants, &failingOnce{Ancestry: sqlite.NewOrgStore(w.m).Ancestry()})
	ti, ok, err := links.NewReader(sqlite.NewLinksStore(w.m)).Titles(ctx, a, w.org)
	if err != nil || !ok {
		t.Fatalf("titles: %v %v", ok, err)
	}
	// The first issue's lookup failed and hid it; the project's answer was
	// not remembered, so the other issue is read.
	if len(ti.Issues) != 1 {
		t.Fatalf("issues = %+v", ti.Issues)
	}
	if r, sure := access.ReadDecided(a, access.Target{Kind: "issue", ID: w.issue, OrgID: w.org}); !r || !sure {
		t.Fatalf("after the failure: readable=%v sure=%v", r, sure)
	}
}
