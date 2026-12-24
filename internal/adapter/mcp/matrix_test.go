package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	nethttp "net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	mcpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/mcp"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// The permission matrix (BEN-31, FR-13, NFR-10, AD-4, AD-26): every role
// granted at every level, and root and a user with no role, run every
// registered command, every HTTP read and every MCP tool. A command's
// expected outcome comes from its declared minimum role (pipeline.Commands)
// and the resource it acts on: allowed at or above the minimum; below it,
// `forbidden` on a target the actor can read and `not_found` on one they
// cannot, never naming what they cannot see. The web API runs as the user's
// session and MCP as the user's access token, so an agent never does more
// than its user. An operation with no entry in the tables below fails the
// test, so a new command, read or tool must declare what it expects.
//
// Two more actors cover AD-26's edge cases (BEN-48): an Admin of another
// organization only, and a workspace Read-only who is Editor on its KB. A
// second round runs every KB operation as every actor with the KB off.

// level is what an operation acts on, for the expectation model.
type level int

const (
	onOrg              level = iota // the organization itself
	onOrgVisible                    // the organization's name: visible through any role inside it
	onWorkspace                     // the workspace (its projects are created here)
	onWorkspaceVisible              // what any role in the workspace lists: its projects, its activity
	onKB                            // the workspace's knowledge base: folders and pages
	onProject                       // the project: its issues
	onPair                          // an issue and a page at once (links)
	onAccounts                      // user accounts: root and admins of anything
	onOrgCreation                   // creating an organization: root and permission holders
	onSelf                          // the actor's own settings, tokens and session
	onInstance                      // root-only instance work
)

// actor is one matrix row: a grant (or none, or root), with its session and
// token.
type actor struct {
	name     string
	root     bool
	grant    string // "org", "workspace", "project", "kb", "foreign" (another organization) or ""
	role     access.Role
	kbRole   access.Role // a second grant, on the KB
	userID   string
	username string
	password string
	http     *nethttp.Client
	csrf     string
	mcp      *sdk.ClientSession
}

// roleOn is the model: the actor's role on what an operation acts on.
func (a *actor) roleOn(l level) access.Role {
	if a.root {
		return access.RoleAdmin
	}
	covers := map[level][]string{
		onOrg:       {"org"},
		onWorkspace: {"org", "workspace"},
		onKB:        {"org", "workspace", "kb"},
		onProject:   {"org", "workspace", "project"},
	}
	switch l {
	case onOrgVisible, onWorkspaceVisible:
		if a.inside() {
			return access.RoleReadOnly
		}
		return access.RoleNone
	case onPair:
		return min(a.roleOn(onKB), a.roleOn(onProject))
	case onAccounts:
		if a.role == access.RoleAdmin {
			return access.RoleAdmin
		}
		return access.RoleReadOnly
	case onOrgCreation:
		return access.RoleReadOnly
	case onSelf:
		return access.RoleAdmin
	case onInstance:
		return access.RoleNone
	}
	role := access.RoleNone
	if slices.Contains(covers[l], a.grant) {
		role = a.role
	}
	if l == onKB {
		role = max(role, a.kbRole)
	}
	return role
}

// inside reports whether the actor holds any role in the fixture's
// organization.
func (a *actor) inside() bool { return a.grant != "" && a.grant != "foreign" }

// visible is the model of AD-4 visibility: a container is known to whoever
// holds a role on it or on anything inside it. A refusal there is
// `forbidden`; elsewhere `not_found`.
func (a *actor) visible(l level) bool {
	if a.roleOn(l) >= access.RoleReadOnly {
		return true
	}
	switch l {
	case onOrg, onWorkspace:
		return a.inside()
	}
	return false
}

// outcome is what the model expects.
type outcome string

const (
	allowed   outcome = "allowed"
	forbidden outcome = "forbidden"
	notFound  outcome = "not_found"
	refused   outcome = "forbidden or not_found"
)

func expect(a *actor, l level, minRole access.Role) outcome {
	switch minRole {
	case access.RoleNone:
		return allowed
	case access.RoleRoot:
		if a.root {
			return allowed
		}
	default:
		if a.roleOn(l) >= minRole {
			return allowed
		}
	}
	if l == onPair {
		// Refused on whichever side the actor lacks: forbidden where they
		// read it, not_found where they do not.
		if a.roleOn(onKB) == access.RoleNone && a.roleOn(onProject) == access.RoleNone {
			return notFound
		}
		return refused
	}
	if a.visible(l) {
		return forbidden
	}
	return notFound
}

// fixture is the organization the matrix runs in. Names are distinctive so
// a refusal that names them is caught.
type fixture struct {
	t                        *testing.T
	d                        *pipeline.Dispatcher
	kbr                      *kb.Reader
	isr                      *issues.Reader
	ts                       *httptest.Server
	org, ws, kbID, home      string
	folder, page, page2      string
	project, issue, issueKey string
	file                     string // uploaded into page
	themeAsset               string // uploaded at the workspace
	victim                   string // holds read-only on the project: for grants and resets
	n                        atomic.Int64
	hidden                   []string
}

const matrixPassword = "a matrix long password"

func (f *fixture) as(a access.Actor, name string, payload any) json.RawMessage {
	f.t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := context.Background()
	if name == org.CmdCreateUser {
		if ctx, err = org.PrepareNewPassword(ctx, matrixPassword); err != nil {
			f.t.Fatal(err)
		}
	}
	res, err := f.d.Dispatch(ctx, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: a})
	if err != nil {
		f.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (f *fixture) root(name string, payload any) json.RawMessage {
	return f.as(rootActor(), name, payload)
}

func (f *fixture) uniq(prefix string) string { return fmt.Sprintf("%s%d", prefix, f.n.Add(1)) }

// keyPrefix is a fresh project key: letters only.
func (f *fixture) keyPrefix() string {
	n := f.n.Add(1)
	s := ""
	for n > 0 {
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return "M" + s
}

func (f *fixture) newPage() string {
	id := uuid.NewV7().String()
	f.root(kb.CmdCreatePage, map[string]any{"orgId": f.org, "pageId": id, "folderId": f.home, "name": f.uniq("Scratch ")})
	return id
}

func (f *fixture) newFolder() string {
	id := uuid.NewV7().String()
	f.root(kb.CmdCreateFolder, map[string]any{"orgId": f.org, "folderId": id, "parentId": f.home, "name": f.uniq("Box ")})
	return id
}

func (f *fixture) newIssue() (id, key string) {
	id = uuid.NewV7().String()
	var res struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(f.root(issues.CmdCreateIssue, map[string]any{"orgId": f.org, "issueId": id, "projectId": f.project, "title": f.uniq("Scratch ")}), &res)
	return id, res.Key
}

func (f *fixture) pageRevision(id string) int64 {
	p, ok, err := f.kbr.Page(context.Background(), rootActor(), f.org, id)
	if err != nil || !ok {
		f.t.Fatalf("page %s: %v", id, err)
	}
	return p.ContentRevision
}

func (f *fixture) issueRevision(key string) int64 {
	i, ok, err := f.isr.IssueByKey(context.Background(), rootActor(), f.org, key)
	if err != nil || !ok {
		f.t.Fatalf("issue %s: %v", key, err)
	}
	return i.Issue.ContentRevision
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	log := slog.New(slog.DiscardHandler)
	st := sqlite.NewOrgStore(m)
	d := pipeline.New(m, pipeline.Hooks{
		Actors:  org.NewReader(st),
		Guards:  []pipeline.Guard{kb.NonAIGuard{}},
		Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
	}, log)
	if _, err := org.PrepareRoot(context.Background(), d, st, rootPassword, log); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(org.DiscardSetupToken)
	orgR := org.NewReader(st)
	kbr, isr := kb.NewReader(sqlite.NewKBStore(m)), issues.NewReader(sqlite.NewIssuesStore(m), settings.NewReader(sqlite.NewSettingsStore(m)))
	lr, hr := links.NewReader(sqlite.NewLinksStore(m)), history.NewReader(sqlite.NewHistoryStore(m))
	sr := search.NewReader(sqlite.NewSearchStore(m))
	fs := sqlite.NewFilesStore(m)
	settingsStore := sqlite.NewSettingsStore(m)
	cascade := settings.NewCascadeReader(settingsStore)
	up := files.NewUploader(fs, fs, cascade)
	h := httpadapter.New(httpadapter.Config{
		Logger: log, Dispatcher: d, Org: orgR, KB: kbr, Issues: isr, Links: lr, Search: sr, History: hr,
		Events:   sqlite.NewEventStore(m),
		Settings: settings.NewReader(settingsStore), Cascade: cascade, ThemeAssets: settings.NewThemeAssets(settingsStore, cascade),
		Files: files.NewReader(fs), Uploader: up,
		MCP: mcpadapter.New(mcpadapter.Config{
			Logger: log, Dispatcher: d, Org: orgR, KB: kbr, Issues: isr, Links: lr, Search: sr, History: hr, Version: "test",
			Settings: settings.NewCascadeReader(sqlite.NewSettingsStore(m)), Uploader: up,
			Origin: httpadapter.RequestOrigin,
		}),
	})
	f := &fixture{t: t, d: d, kbr: kbr, isr: isr, ts: httptest.NewServer(h)}
	t.Cleanup(f.ts.Close)

	f.org = uuid.NewV7().String()
	var o org.CreateOrgResult
	_ = json.Unmarshal(f.root(org.CmdCreateOrg, map[string]any{"orgId": f.org, "name": "Zephyrorg"}), &o)
	f.ws, f.kbID, f.home = o.Workspaces[0].ID, o.Workspaces[0].KBID, o.Workspaces[0].HomeFolderID
	f.themeAsset = uuid.NewV7().String()
	if err := settingsStore.SaveThemeAsset(t.Context(), settings.ThemeAsset{
		ID: f.themeAsset, Scope: settings.Scope{OrgID: f.org, WorkspaceID: f.ws}, ContentType: "image/webp", Bytes: []byte("image"),
	}); err != nil {
		t.Fatal(err)
	}
	f.folder = uuid.NewV7().String()
	f.root(kb.CmdCreateFolder, map[string]any{"orgId": f.org, "folderId": f.folder, "parentId": f.home, "name": "Okapifolder"})
	f.page = uuid.NewV7().String()
	f.root(kb.CmdCreatePage, map[string]any{"orgId": f.org, "pageId": f.page, "folderId": f.home, "name": "Quokkapage", "markdown": "## Notes\n\nText.\n"})
	f.page2 = f.newPage()
	info, err := up.Upload(context.Background(), d, rootActor(), f.org, files.Item{Kind: files.KindPage, ID: f.page}, "Pangolinfile.png", "image/png",
		-1, strings.NewReader("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	f.file = info.ID
	skills := uuid.NewV7().String()
	f.root(kb.CmdCreateFolder, map[string]any{"orgId": f.org, "folderId": skills, "parentId": f.home, "name": "Skills"})
	f.root(kb.CmdCreatePage, map[string]any{"orgId": f.org, "pageId": uuid.NewV7().String(), "folderId": skills, "name": "Deploy", "markdown": "Steps.\n"})
	f.project = uuid.NewV7().String()
	f.root(issues.CmdCreateProject, map[string]any{"orgId": f.org, "projectId": f.project, "workspaceId": f.ws, "name": "Ibexproject", "keyPrefix": "IBX"})
	f.issue = uuid.NewV7().String()
	f.root(issues.CmdCreateIssue, map[string]any{"orgId": f.org, "issueId": f.issue, "projectId": f.project, "title": "Narwhalissue",
		"markdown": "## Acceptance criteria\n\n- [ ] one\n"})
	f.issueKey = "IBX-1"
	f.victim = uuid.NewV7().String()
	f.root(org.CmdCreateUser, map[string]any{"userId": f.victim, "username": "victim"})
	f.root(org.CmdGrantRole, map[string]any{"orgId": f.org, "userId": f.victim, "resourceKind": "project", "resourceId": f.project, "role": "read_only"})
	f.hidden = []string{"Zephyrorg", "Okapifolder", "Quokkapage", "Ibexproject", "Narwhalissue", "IBX", "Pangolinfile"}
	return f
}

// actors makes root, a user with no role, one user per role per level, an
// Admin of another organization, and an Editor on the KB of a workspace they
// only read.
func (f *fixture) actors() []*actor {
	f.t.Helper()
	out := []*actor{{name: "root", root: true, userID: org.RootUserID, username: "root", password: rootPassword}, {name: "no role"}}
	for _, g := range []string{"org", "workspace", "project", "kb"} {
		for _, r := range []access.Role{access.RoleAdmin, access.RoleEditor, access.RoleReadOnly} {
			out = append(out, &actor{name: g + " " + r.String(), grant: g, role: r})
		}
	}
	out = append(out,
		&actor{name: "admin of another org", grant: "foreign", role: access.RoleAdmin},
		&actor{name: "workspace read_only, kb editor", grant: "workspace", role: access.RoleReadOnly, kbRole: access.RoleEditor})
	foreignOrg := f.trashedOrg(false)
	for i, a := range out {
		if !a.root {
			a.userID, a.username, a.password = uuid.NewV7().String(), fmt.Sprintf("m%d", i), matrixPassword
			f.root(org.CmdCreateUser, map[string]any{"userId": a.userID, "username": a.username})
		}
		if a.grant != "" {
			id := map[string]string{"org": f.org, "workspace": f.ws, "project": f.project, "kb": f.kbID}[a.grant]
			grant := map[string]any{"orgId": f.org, "userId": a.userID, "resourceKind": a.grant, "resourceId": id, "role": a.role.String()}
			if a.grant == "foreign" {
				grant["orgId"], grant["resourceKind"], grant["resourceId"] = foreignOrg, "org", foreignOrg
			}
			f.root(org.CmdGrantRole, grant)
		}
		if a.kbRole != access.RoleNone {
			f.root(org.CmdGrantRole, map[string]any{"orgId": f.org, "userId": a.userID, "resourceKind": "kb", "resourceId": f.kbID, "role": a.kbRole.String()})
		}
		f.signIn(a)
		raw, hash, hint, err := org.NewTokenSecret()
		if err != nil {
			f.t.Fatal(err)
		}
		user := access.UserActor(a.userID)
		if a.root {
			user = rootActor()
		}
		f.as(user, org.CmdCreateAccessToken, map[string]string{"tokenId": uuid.NewV7().String(), "name": "matrix", "tokenHash": hash, "prefixHint": hint})
		a.mcp = f.connect(raw)
	}
	return out
}

func (f *fixture) signIn(a *actor) {
	f.t.Helper()
	jar, _ := cookiejar.New(nil)
	a.http = &nethttp.Client{Jar: jar}
	status, body := f.post(a, org.CmdSignIn, map[string]string{"username": a.username, "password": a.password})
	if status != 200 {
		f.t.Fatalf("%s sign in = %d %s", a.name, status, body)
	}
	var out struct {
		Session struct {
			CSRF string `json:"csrfToken"`
		} `json:"session"`
	}
	_ = json.Unmarshal(body, &out)
	a.csrf = out.Session.CSRF
}

func (f *fixture) connect(token string) *sdk.ClientSession {
	f.t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "matrix", Version: "1.0"}, nil)
	cs, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:   f.ts.URL + "/mcp",
		HTTPClient: &nethttp.Client{Transport: withHeaders{nethttp.Header{"Authorization": {"Bearer " + token}}}},
		MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: v2026})
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func (f *fixture) post(a *actor, name string, payload any) (int, []byte) {
	f.t.Helper()
	b, _ := json.Marshal(map[string]any{"commandId": uuid.NewV7().String(), "payload": payload})
	req, _ := nethttp.NewRequest("POST", f.ts.URL+"/api/v1/cmd/"+name, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", a.csrf)
	return f.send(a, req)
}

func (f *fixture) get(a *actor, path string) (int, []byte) {
	f.t.Helper()
	req, _ := nethttp.NewRequest("GET", f.ts.URL+path, nil)
	return f.send(a, req)
}

// getStream checks the permission at connection time. The stream's
// delivery and revocation rules are covered by the HTTP live-event tests.
func (f *fixture) getStream(a *actor, path string) (int, []byte) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := nethttp.NewRequestWithContext(ctx, "GET", f.ts.URL+path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := a.http.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode == nethttp.StatusOK {
		return res.StatusCode, nil
	}
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, body
}

func (f *fixture) send(a *actor, req *nethttp.Request) (int, []byte) {
	f.t.Helper()
	res, err := a.http.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, body
}

// ---- the tables -------------------------------------------------------------

// payloadFn builds an operation's payload or arguments for one actor, fresh
// for each call where a call changes what the next would find.
type payloadFn func(f *fixture, a *actor) map[string]any

// cmdCase is a registered command through the web API.
type cmdCase struct {
	on level
	p  payloadFn
	// skip says why the web API never sends it; the reason is the test.
	skip string
	// expect overrides the model where the handler narrows the role (a
	// reset's scope).
	expect func(a *actor) outcome
	// offOK marks an operation on the KB that works while the KB is off: it
	// manages access or trash, or removes a link, and reads no content.
	offOK bool
}

// catalogEntry makes a fresh, unused status, type or label (as root) for a
// case that renames or deletes one.
func (f *fixture) catalogEntry(kind string) string {
	id := uuid.NewV7().String()
	p := map[string]any{"orgId": f.org, "projectId": f.project, kind + "Id": id, "name": f.uniq("E")}
	cmd := map[string]string{"status": issues.CmdCreateStatus, "type": issues.CmdCreateType, "label": issues.CmdCreateLabel}[kind]
	switch kind {
	case "status":
		p["category"] = "started"
	case "label":
		p["color"] = "jade"
	}
	f.as(rootActor(), cmd, p)
	return id
}

// catalogOrder is the project's current status or type ids, in order.
func (f *fixture) catalogOrder(kind string) []string {
	l, ok, err := f.isr.Issues(context.Background(), rootActor(), f.org, f.project, issues.ListQuery{}, "", 1)
	if err != nil || !ok {
		f.t.Fatalf("issues: %v %v", ok, err)
	}
	var ids []string
	if kind == "status" {
		for _, s := range l.Statuses {
			ids = append(ids, s.ID)
		}
	} else {
		for _, t := range l.Types {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// container makes a fresh project (in the fixture's workspace) or
// workspace as root, trashed when asked, for the container trash cases:
// the fixture's own must stay.
func (f *fixture) container(kind string, trashed bool) string {
	id := uuid.NewV7().String()
	if kind == "project" {
		f.root(issues.CmdCreateProject, map[string]any{"orgId": f.org, "projectId": id, "workspaceId": f.ws, "name": f.uniq("TP "), "keyPrefix": f.keyPrefix()})
	} else {
		f.root(org.CmdCreateWorkspace, map[string]any{"orgId": f.org, "workspaceId": id, "name": f.uniq("TW ")})
	}
	if trashed {
		f.root(history.CmdTrashItem, map[string]any{"orgId": f.org, "itemKind": kind, "itemId": id})
	}
	return id
}

// trashedOrg makes a fresh organization as root and moves it to the
// instance trash when asked.
func (f *fixture) trashedOrg(trashed bool) string {
	id := uuid.NewV7().String()
	f.root(org.CmdCreateOrg, map[string]any{"orgId": id, "name": f.uniq("TO ")})
	if trashed {
		f.root(org.CmdTrashOrg, map[string]any{"orgId": id})
	}
	return id
}

// comment adds a fresh comment by root on the fixture's issue.
func (f *fixture) comment() string {
	id := uuid.NewV7().String()
	f.root(issues.CmdAddComment, map[string]any{"orgId": f.org, "issueId": f.issue, "commentId": id, "markdown": "Root's note"})
	return id
}

// trashedComment adds a comment by root on the fixture's issue and trashes it.
func (f *fixture) trashedComment() string {
	id := f.comment()
	f.root(issues.CmdTrashComment, map[string]any{"orgId": f.org, "issueId": f.issue, "commentId": id})
	return id
}

// trashedPage trashes a fresh page as root, and is the payload that restores
// or purges it.
func (f *fixture) trashedPage() map[string]any {
	p := orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
	var t history.Trashed
	_ = json.Unmarshal(f.root(history.CmdTrashItem, p), &t)
	p["workspaceId"], p["trashUnitId"] = f.ws, t.TrashUnitID
	return p
}

// attribute deletes every custom attribute of the fixture's organization
// and workspace (the cap is 20), then defines a fresh text attribute on the
// workspace as root.
func (f *fixture) attribute() (id, name string) {
	for _, ws := range []string{"", f.ws} {
		l, _, err := f.isr.Attributes(context.Background(), rootActor(), f.org, ws)
		if err != nil {
			f.t.Fatal(err)
		}
		for _, d := range l.Attributes {
			p := map[string]any{"orgId": f.org, "attributeId": d.ID}
			if d.Level == issues.LevelWorkspace {
				p["workspaceId"] = d.ScopeID
			}
			f.root(issues.CmdDeleteAttribute, p)
		}
	}
	id, name = uuid.NewV7().String(), f.uniq("Attr ")
	f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": name, "type": "text"})
	return id, name
}

// adminOrOwner is the outcome of trashing what root created: an Admin may,
// an Editor who did not create it may not (AD-4). What an Editor's own items
// allow is in trash_test.go.
func adminOrOwner(l level) func(a *actor) outcome {
	return func(a *actor) outcome {
		if a.roleOn(l) >= access.RoleAdmin {
			return allowed
		}
		if o := expect(a, l, access.RoleEditor); o != allowed {
			return o
		}
		return forbidden
	}
}

// ownDeletion is the outcome for an agent restoring what root trashed: only
// root's may. Another user's agent is refused where the user sees the
// deletion (shown), and learns nothing where they don't.
func ownDeletion(shown func(a *actor) bool) func(a *actor) outcome {
	return func(a *actor) outcome {
		if a.root {
			return allowed
		}
		if shown(a) {
			return forbidden
		}
		return notFound
	}
}

// rootOnly is the outcome where only root may act (another org, the
// instance trash).
func rootOnly(a *actor) outcome {
	if a.root {
		return allowed
	}
	return refused
}

// trashedAt is the outcome on a trashed container answering to level: a
// role there decides; without one the container is not visible.
func trashedAt(l level) func(a *actor) outcome {
	return func(a *actor) outcome {
		switch r := a.roleOn(l); {
		case r == access.RoleAdmin:
			return allowed
		case r >= access.RoleReadOnly:
			return forbidden
		}
		return notFound
	}
}

func orgPayload(f *fixture, more map[string]any) map[string]any {
	more["orgId"] = f.org
	return more
}

// orderCases are issues.Reorder and its tool: a new issue goes next to the fixture's.
func orderCases() (cmdCase, toolCase) {
	cmd := cmdCase{on: onProject, p: func(f *fixture, _ *actor) map[string]any {
		id, _ := f.newIssue()
		return orgPayload(f, map[string]any{"issueId": id, "after": f.issue})
	}}
	tool := toolCase{on: onProject, command: issues.CmdReorder, args: func(f *fixture, _ *actor) map[string]any {
		_, key := f.newIssue()
		return orgPayload(f, map[string]any{"key": key, "after": f.issueKey})
	}}
	return cmd, tool
}

// trashCases are the trash tools for pages, folders and issues.
func trashCases() map[string]toolCase {
	return map[string]toolCase{
		"kb_trash_page": {on: onKB, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage()})
		}, expect: adminOrOwner(onKB)},
		"kb_trash_folder": {on: onKB, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder()})
		}, expect: adminOrOwner(onKB)},
		"trash_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"trash_restore": {on: onKB, command: history.CmdRestoreWorkspaceItem, offOK: true, args: func(f *fixture, _ *actor) map[string]any {
			p := f.trashedPage()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "trashUnitId": p["trashUnitId"]})
		}, expect: ownDeletion(func(a *actor) bool { return a.roleOn(onWorkspace) >= access.RoleAdmin })},
		"issue_trash": {on: onProject, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			_, key := f.newIssue()
			return orgPayload(f, map[string]any{"key": key})
		}, expect: adminOrOwner(onProject)},
	}
}

func commandCases() map[string]cmdCase {
	// Root trashed this page. Only a workspace admin can act on another
	// user's deletion, even when the caller administers the KB.
	workspaceTrash := cmdCase{on: onKB, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
		return f.trashedPage()
	}, expect: func(a *actor) outcome {
		if a.roleOn(onWorkspace) >= access.RoleAdmin {
			return allowed
		}
		if a.visible(onKB) {
			return forbidden
		}
		return notFound
	}}
	return map[string]cmdCase{
		history.CmdRestoreWorkspaceItem: workspaceTrash,
		history.CmdPurgeWorkspaceItem:   workspaceTrash,
		// Public and server-only commands: no role decides them.
		org.CmdSignIn:              {skip: "public: every actor signs in above"},
		org.CmdSetupRoot:           {skip: "public, once: the setup token is spent"},
		org.CmdRecordSignInLimited: {skip: "server-only (org.Internal)"},
		org.CmdRecordLocalUnlock:   {skip: "server-only (org.Internal)"},
		org.CmdInitRootPassword:    {skip: "server-only (org.Internal)"},
		org.CmdRecordRootAccess:    {skip: "server-only (org.Internal)"},
		kb.CmdSetAITag:             {skip: "agents only: covered by kb_set_ai_tag"},

		// The actor's own.
		org.CmdSignOut: {on: onSelf, skip: "ends the session the matrix uses: covered by TestSignOut"},
		org.CmdChangePassword: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			return map[string]any{"currentPassword": a.password, "password": a.password}
		}},
		org.CmdCreateAccessToken: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			return map[string]any{"tokenId": uuid.NewV7().String(), "name": f.uniq("t")}
		}},
		org.CmdRevokeAccessToken: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			id := uuid.NewV7().String()
			_, hash, hint, _ := org.NewTokenSecret()
			user := access.UserActor(a.userID)
			if a.root {
				user = rootActor()
			}
			f.as(user, org.CmdCreateAccessToken, map[string]string{"tokenId": id, "name": f.uniq("r"), "tokenHash": hash, "prefixHint": hint})
			return map[string]any{"tokenId": id}
		}},
		settings.CmdSetAppearance: {on: onSelf, p: func(*fixture, *actor) map[string]any { return map[string]any{"appearance": "dark"} }},
		settings.CmdSeedTimeZone:  {on: onSelf, p: func(*fixture, *actor) map[string]any { return map[string]any{"timeZone": "UTC"} }},
		settings.CmdSet: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyKBEnabled, "value": true}
		}},
		settings.CmdClear: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate}
		}},
		settings.CmdLock: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate, "locked": false}
		}},
		settings.CmdSetSingleKeyShortcuts: {on: onSelf, p: func(*fixture, *actor) map[string]any {
			return map[string]any{"enabled": true}
		}},

		// Accounts and the instance.
		org.CmdCreateUser: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": uuid.NewV7().String(), "username": f.uniq("new"), "password": matrixPassword}
		}},
		org.CmdResetPassword: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": f.victim, "password": matrixPassword}
		}, expect: func(a *actor) outcome {
			// The victim's one role is on the project: only those who
			// administer it may reset, and others learn nothing.
			switch {
			case a.roleOn(onProject) == access.RoleAdmin:
				return allowed
			case a.role == access.RoleAdmin:
				return notFound
			}
			return forbidden
		}},
		org.CmdSetOrgCreator: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": f.victim, "allowed": false}
		}, expect: func(a *actor) outcome {
			if a.root {
				return allowed
			}
			return forbidden
		}},
		org.CmdCreateOrg: {on: onOrgCreation, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": uuid.NewV7().String(), "name": f.uniq("Org ")}
		}},

		// The organization and its grants.
		org.CmdSetOrgMode: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"mode": "team"}) }},
		org.CmdRenameOrg: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"name": f.uniq("Organization ")})
		}},
		org.CmdRenameWorkspace: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "name": f.uniq("Workspace ")})
		}},
		org.CmdCreateWorkspace: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": uuid.NewV7().String(), "name": f.uniq("Space ")})
		}},
		org.CmdGrantRole: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"userId": f.victim, "resourceKind": "project", "resourceId": f.project, "role": "read_only"})
		}},
		org.CmdRevokeRole: {on: onKB, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"userId": f.victim, "resourceKind": "kb", "resourceId": f.kbID})
		}},
		issues.CmdCreateProject: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": uuid.NewV7().String(), "workspaceId": f.ws, "name": f.uniq("P "), "keyPrefix": f.keyPrefix()})
		}},

		// The knowledge base.
		kb.CmdCreateFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": uuid.NewV7().String(), "parentId": f.home, "name": f.uniq("F ")})
		}},
		kb.CmdRenameFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "name": f.uniq("Renamed ")})
		}},
		kb.CmdMoveFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "parentId": f.folder})
		}},
		kb.CmdSetFolderPurpose: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "purpose": "Notes"})
		}},
		// Made only by an upload: through the command route, an actor
		// allowed to add a file is refused for the missing upload.
		files.CmdCreateFile: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"fileId": uuid.NewV7().String(), "itemKind": "page", "itemId": f.page, "name": "x.png"})
		}, expect: func(a *actor) outcome {
			if w := expect(a, onKB, access.RoleEditor); w != allowed {
				return w
			}
			return "validation"
		}},
		kb.CmdCreatePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": uuid.NewV7().String(), "folderId": f.home, "name": f.uniq("Page ")})
		}},
		kb.CmdSetPageTemplate: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "isTemplate": true})
		}},
		kb.CmdRenamePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "name": f.uniq("Renamed ")})
		}},
		kb.CmdMovePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "folderId": f.folder})
		}},
		kb.CmdUpdatePageContent: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "baseContentRevision": f.pageRevision(p), "markdown": "Edited.\n"})
		}},
		kb.CmdUpdatePageSection: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.page, "baseContentRevision": f.pageRevision(f.page), "section": "Notes", "markdown": "## Notes\n\nText.\n"})
		}},
		kb.CmdLinkPage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "baseContentRevision": f.pageRevision(p), "targetPageId": f.page2})
		}},
		kb.CmdSetUserAITag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},
		kb.CmdSetNonAITag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},
		kb.CmdRemoveTag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},

		// Issues.
		issues.CmdCreateIssue: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": uuid.NewV7().String(), "projectId": f.project, "title": f.uniq("I ")})
		}},
		issues.CmdCreateIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "issues": []map[string]any{{"title": f.uniq("Bulk ")}}})
		}},
		// The project's catalog (BEN-24, BEN-38): Admin on the project.
		issues.CmdCreateStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": uuid.NewV7().String(), "name": f.uniq("S"), "category": "started"})
		}},
		issues.CmdRenameStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "name": f.uniq("S")})
		}},
		issues.CmdReorderStatuses: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusIds": f.catalogOrder("status")})
		}},
		issues.CmdDeleteStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status")})
		}},
		issues.CmdCreateType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": uuid.NewV7().String(), "name": f.uniq("T")})
		}},
		issues.CmdRenameType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type"), "name": f.uniq("T")})
		}},
		issues.CmdReorderTypes: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeIds": f.catalogOrder("type")})
		}},
		issues.CmdDeleteType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type")})
		}},
		issues.CmdCreateLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": uuid.NewV7().String(), "name": f.uniq("L"), "color": "sky"})
		}},
		issues.CmdRenameLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label"), "name": f.uniq("L")})
		}},
		issues.CmdDeleteLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label")})
		}},
		issues.CmdSetStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "status": "Todo"})
		}},
		issues.CmdSetType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "type": "Task"})
		}},
		issues.CmdSetPriority: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "priority": "high"})
		}},
		issues.CmdSetAssignee: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "assigneeId": f.victim})
		}},
		issues.CmdChangeLabels: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "add": []string{f.catalogEntry("label")}})
		}},
		issues.CmdSetDueDate: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "dueDate": "2026-12-31"})
		}},
		issues.CmdSetTitle: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "title": "Narwhalissue"})
		}},
		issues.CmdUpdateDescription: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, key := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": id, "baseContentRevision": f.issueRevision(key), "markdown": "Edited.\n"})
		}},
		issues.CmdUpdateDescriptionSection: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "baseContentRevision": f.issueRevision(f.issueKey), "section": "Acceptance criteria",
				"markdown": "## Acceptance criteria\n\n- [ ] one\n"})
		}},
		issues.CmdCheckCriteria: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "items": []map[string]any{{"text": "one"}}, "checked": false})
		}},

		// Comments and custom attributes (BEN-46).
		issues.CmdAddComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": uuid.NewV7().String(), "markdown": "A note"})
		}},
		issues.CmdTrashComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.comment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdRestoreComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.trashedComment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdPurgeComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.trashedComment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdSetAttribute: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			_, name := f.attribute()
			return orgPayload(f, map[string]any{"issueId": f.issue, "attribute": name, "value": "x"})
		}},
		issues.CmdDefineAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": uuid.NewV7().String(), "name": f.uniq("New "), "type": "number"})
		}},
		issues.CmdRenameAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "name": f.uniq("Renamed ")})
		}},
		issues.CmdSetAttributeOptions: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			id := uuid.NewV7().String()
			f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": f.uniq("Pick "),
				"type": "select", "options": []string{"A"}})
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "options": []string{"A", "B"}})
		}},
		issues.CmdDeleteAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id})
		}},

		// Links: Editor on the issue and on the page.
		issues.CmdSetParent: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": id, "parentId": f.issue})
		}},
		links.CmdLinkIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"fromIssueId": f.issue, "toIssueId": id, "type": "blocks", "linkId": uuid.NewV7().String()})
		}},
		links.CmdUnlinkIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": f.issue, "otherIssueId": id, "type": "relates"})
		}},
		links.CmdLinkIssuePage: {on: onPair, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "pageId": f.page2, "linkId": uuid.NewV7().String()})
		}},
		links.CmdUnlinkIssuePage: {on: onPair, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "pageId": f.page2})
		}},

		// Versions and trash.
		history.CmdSaveVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.page})
		}},
		history.CmdKeepAsVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": f.pageRevision(p),
				"content": map[string]any{"schemaVersion": 1, "content": []any{}}})
		}},
		history.CmdRestoreVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			var saved history.Saved
			_ = json.Unmarshal(f.root(history.CmdSaveVersion, map[string]any{"orgId": f.org, "itemKind": "page", "itemId": p}), &saved)
			pg, _, _ := f.kbr.Page(context.Background(), rootActor(), f.org, p)
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": p, "versionId": saved.Version.ID, "baseRevision": pg.Revision})
		}},
		history.CmdTrashItem: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}, expect: adminOrOwner(onKB)},

		// Container trash (BEN-39): a trashed project answers to its
		// workspace, a trashed workspace to its organization.
		history.CmdRestoreItem: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "project", "itemId": f.container("project", true)})
		}, expect: trashedAt(onWorkspace)},
		history.CmdPurgeItem: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "workspace", "itemId": f.container("workspace", true)})
		}, expect: trashedAt(onOrg)},
		// A fresh organization: only root holds a role on it.
		org.CmdTrashOrg: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(false)}
		}, expect: rootOnly},
		org.CmdRestoreOrg: {on: onInstance, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(true)}
		}},
		org.CmdPurgeOrg: {on: onInstance, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(true)}
		}},
	}
}

// readCase is a GET route of the web API.
type readCase struct {
	on   level
	path func(f *fixture) string
	// min is the role the read needs; Read-only when unset.
	min    access.Role
	stream bool
	offOK  bool // as cmdCase.offOK
}

func readCases() map[string]readCase {
	o := func(rest string) func(f *fixture) string {
		return func(f *fixture) string {
			r := strings.NewReplacer("{orgId}", f.org, "{wsId}", f.ws, "{pageId}", f.page, "{projectId}", f.project,
				"{key}", f.issueKey, "{issueId}", f.issue)
			return r.Replace(rest)
		}
	}
	return map[string]readCase{
		"/api/v1/session":                               {on: onSelf, path: o("/api/v1/session")},
		"/api/v1/orgs":                                  {on: onSelf, path: o("/api/v1/orgs")},
		"/api/v1/settings/appearance":                   {on: onSelf, path: o("/api/v1/settings/appearance")},
		"/api/v1/theme":                                 {on: onSelf, path: o("/api/v1/theme")},
		"/api/v1/theme-assets/{id}":                     {on: onWorkspaceVisible, path: func(f *fixture) string { return "/api/v1/theme-assets/" + f.themeAsset }},
		"/api/v1/settings/single-key-shortcuts":         {on: onSelf, path: o("/api/v1/settings/single-key-shortcuts")},
		"/api/v1/settings":                              {on: onWorkspace, path: o("/api/v1/settings?orgId={orgId}&workspaceId={wsId}")},
		"/api/v1/tokens":                                {on: onSelf, path: o("/api/v1/tokens")},
		"/api/v1/users":                                 {on: onAccounts, path: o("/api/v1/users"), min: access.RoleAdmin},
		"/api/v1/audit":                                 {on: onInstance, path: o("/api/v1/audit")},
		"/api/v1/orgs/{orgId}":                          {on: onOrgVisible, path: o("/api/v1/orgs/{orgId}")},
		"/api/v1/orgs/{orgId}/access":                   {on: onOrgVisible, path: o("/api/v1/orgs/{orgId}/access")},
		"/api/v1/orgs/{orgId}/members":                  {on: onKB, offOK: true, path: func(f *fixture) string { return "/api/v1/orgs/" + f.org + "/members?kind=kb&id=" + f.kbID }},
		"/api/v1/o/{orgId}/w/{wsId}/tree":               {on: onKB, path: o("/api/v1/o/{orgId}/w/{wsId}/tree")},
		"/api/v1/o/{orgId}/w/{wsId}/templates":          {on: onKB, path: o("/api/v1/o/{orgId}/w/{wsId}/templates")},
		"/api/v1/o/{orgId}/pages/{pageId}":              {on: onKB, path: o("/api/v1/o/{orgId}/pages/{pageId}")},
		"/api/v1/o/{orgId}/w/{wsId}/projects":           {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/projects")},
		"/api/v1/o/{orgId}/today":                       {on: onOrgVisible, path: o("/api/v1/o/{orgId}/today")},
		"/api/v1/o/{orgId}/projects/{projectId}/issues": {on: onProject, path: o("/api/v1/o/{orgId}/projects/{projectId}/issues")},
		"/api/v1/o/{orgId}/issue/{key}":                 {on: onProject, path: o("/api/v1/o/{orgId}/issue/{key}")},
		"/api/v1/o/{orgId}/pages/{pageId}/backlinks":    {on: onKB, path: o("/api/v1/o/{orgId}/pages/{pageId}/backlinks")},
		"/api/v1/o/{orgId}/issues/{issueId}/links":      {on: onProject, path: o("/api/v1/o/{orgId}/issues/{issueId}/links")},
		"/api/v1/o/{orgId}/issues/{issueId}/timeline":   {on: onProject, path: o("/api/v1/o/{orgId}/issues/{issueId}/timeline")},
		"/api/v1/o/{orgId}/attributes":                  {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/attributes?workspaceId={wsId}")},
		"/api/v1/o/{orgId}/events":                      {on: onOrgVisible, path: o("/api/v1/o/{orgId}/events"), stream: true},
		"/api/v1/o/{orgId}/titles":                      {on: onOrgVisible, path: o("/api/v1/o/{orgId}/titles")},
		// Lists only what the actor can read.
		"/api/v1/o/{orgId}/search":               {on: onOrgVisible, path: o("/api/v1/o/{orgId}/search?q=quokkapage")},
		"/api/v1/o/{orgId}/pages/{id}/versions":  {on: onKB, path: func(f *fixture) string { return "/api/v1/o/" + f.org + "/pages/" + f.page + "/versions" }},
		"/api/v1/o/{orgId}/issues/{id}/versions": {on: onProject, path: func(f *fixture) string { return "/api/v1/o/" + f.org + "/issues/" + f.issue + "/versions" }},
		"/api/v1/o/{orgId}/pages/{id}/versions/{versionId}": {on: onKB, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/pages/" + f.page + "/versions/" + uuid.NewV7().String()
		}},
		"/api/v1/o/{orgId}/issues/{id}/versions/{versionId}": {on: onProject, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/issues/" + f.issue + "/versions/" + uuid.NewV7().String()
		}},
		"/api/v1/o/{orgId}/w/{wsId}/activity": {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/activity")},
		"/api/v1/o/{orgId}/w/{wsId}/trash":    {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/trash")},
		// Each lists only what the actor administers.
		"/api/v1/o/{orgId}/trash": {on: onOrgVisible, path: o("/api/v1/o/{orgId}/trash")},
		"/api/v1/trash/orgs":      {on: onInstance, path: o("/api/v1/trash/orgs")},
		// Uploaded files, read through the page they belong to.
		"/api/v1/upload-limit": {on: onSelf, path: o("/api/v1/upload-limit")},
		"/api/v1/o/{orgId}/files/{fileId}": {on: onKB, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/files/" + f.file + "?page=" + f.page
		}},
		"/files/{orgId}/{fileId}": {on: onKB, path: func(f *fixture) string { return "/files/" + f.org + "/" + f.file + "?page=" + f.page }},
	}
}

// toolCase is an MCP tool: a read (Read-only on its level) or the command
// it runs, whose declared minimum role it inherits.
type toolCase struct {
	on      level
	command string // "" for a read
	args    payloadFn
	// expect overrides the model where the handler narrows the role.
	expect func(a *actor) outcome
	offOK  bool // as cmdCase.offOK
}

func toolCases() map[string]toolCase {
	k := func(f *fixture, more map[string]any) map[string]any {
		more["orgId"] = f.org
		return more
	}
	key := func(f *fixture) string { _, key := f.newIssue(); return key }
	return map[string]toolCase{
		"org_list":      {on: onSelf, args: func(*fixture, *actor) map[string]any { return map[string]any{} }},
		"search":        {on: onOrgVisible, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"query": "quokkapage"}) }},
		"activity_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"workspaceId": f.ws}) }},
		"skill_list":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"workspaceId": f.ws}) }},
		"skill_get": {on: onKB, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"workspaceId": f.ws, "name": "Deploy"})
		}},
		"kb_list_folder":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"folderId": f.home}) }},
		"kb_read_folder":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"folderId": f.home}) }},
		"kb_read_page":      {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"pageId": f.page}) }},
		"kb_list_templates": {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"workspaceId": f.ws}) }},
		"kb_read_section": {on: onKB, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.page, "section": "Notes"})
		}},
		"settings_read": {on: onWorkspace, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"workspaceId": f.ws}) }},
		"settings_set": {on: onWorkspace, command: settings.CmdSet, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyKBEnabled, "value": true})
		}},
		"settings_clear": {on: onWorkspace, command: settings.CmdClear, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate})
		}},
		"settings_lock": {on: onWorkspace, command: settings.CmdLock, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate, "locked": false})
		}},
		"issue_today": {on: onOrgVisible, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{}) }},
		"issue_list":  {on: onProject, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"projectId": f.project}) }},
		"issue_get":   {on: onProject, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"key": f.issueKey}) }},
		"issue_read_section": {on: onProject, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "section": "Acceptance criteria"})
		}},
		"issue_list_linked_pages": {on: onProject, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "direction": "outgoing"})
		}},

		"kb_create_folder": {on: onKB, command: kb.CmdCreateFolder, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"parentId": f.home, "name": f.uniq("F ")})
		}},
		"file_upload": {on: onKB, command: files.CmdCreateFile, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.page, "name": "m.png", "contentBase64": "iVBORw0KGgoAAAANSUhEUg=="})
		}},
		"kb_create_page": {on: onKB, command: kb.CmdCreatePage, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"folderId": f.home, "name": f.uniq("Page ")})
		}},
		"kb_update_page": {on: onKB, command: kb.CmdUpdatePageContent, args: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return k(f, map[string]any{"pageId": p, "markdown": "Edited.\n", "baseContentRevision": f.pageRevision(p)})
		}},
		"kb_update_section": {on: onKB, command: kb.CmdUpdatePageSection, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.page, "section": "Notes", "markdown": "## Notes\n\nText.\n", "baseContentRevision": f.pageRevision(f.page)})
		}},
		"kb_rename_folder": {on: onKB, command: kb.CmdRenameFolder, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"folderId": f.newFolder(), "name": f.uniq("Renamed ")})
		}},
		"kb_rename_page": {on: onKB, command: kb.CmdRenamePage, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.newPage(), "name": f.uniq("Renamed ")})
		}},
		"kb_move_folder": {on: onKB, command: kb.CmdMoveFolder, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"folderId": f.newFolder(), "parentId": f.folder})
		}},
		"kb_move_page": {on: onKB, command: kb.CmdMovePage, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.newPage(), "folderId": f.folder})
		}},
		"kb_set_folder_purpose": {on: onKB, command: kb.CmdSetFolderPurpose, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"folderId": f.newFolder(), "purpose": "Notes"})
		}},
		"kb_set_template": {on: onKB, command: kb.CmdSetPageTemplate, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.newPage(), "isTemplate": true})
		}},
		"kb_set_ai_tag": {on: onKB, command: kb.CmdSetAITag, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"pageId": f.newPage()})
		}},
		"kb_link_page": {on: onKB, command: kb.CmdLinkPage, args: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return k(f, map[string]any{"pageId": p, "targetPageId": f.page2, "baseContentRevision": f.pageRevision(p)})
		}},
		"issue_create": {on: onProject, command: issues.CmdCreateIssue, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"projectId": f.project, "title": f.uniq("I ")})
		}},
		"issue_create_many": {on: onProject, command: issues.CmdCreateIssues, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"projectId": f.project, "issues": []map[string]any{{"title": f.uniq("Bulk ")}}})
		}},
		"issue_set_title": {on: onProject, command: issues.CmdSetTitle, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "title": "Narwhalissue"})
		}},
		"project_status_create": {on: onProject, command: issues.CmdCreateStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("S"), "category": "started"})
		}},
		"project_status_rename": {on: onProject, command: issues.CmdRenameStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "name": f.uniq("S")})
		}},
		"project_status_reorder": {on: onProject, command: issues.CmdReorderStatuses, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusIds": f.catalogOrder("status")})
		}},
		"project_status_delete": {on: onProject, command: issues.CmdDeleteStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status")})
		}},
		"project_type_create": {on: onProject, command: issues.CmdCreateType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("T")})
		}},
		"project_type_rename": {on: onProject, command: issues.CmdRenameType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type"), "name": f.uniq("T")})
		}},
		"project_type_reorder": {on: onProject, command: issues.CmdReorderTypes, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeIds": f.catalogOrder("type")})
		}},
		"project_type_delete": {on: onProject, command: issues.CmdDeleteType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type")})
		}},
		"project_label_create": {on: onProject, command: issues.CmdCreateLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("L"), "color": "sky"})
		}},
		"project_label_rename": {on: onProject, command: issues.CmdRenameLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label"), "name": f.uniq("L")})
		}},
		"project_label_delete": {on: onProject, command: issues.CmdDeleteLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label")})
		}},
		"issue_set_status": {on: onProject, command: issues.CmdSetStatus, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "status": "Todo"})
		}},
		"issue_set_type": {on: onProject, command: issues.CmdSetType, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "type": "Task"})
		}},
		"issue_set_priority": {on: onProject, command: issues.CmdSetPriority, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "priority": "high"})
		}},
		"issue_set_assignee": {on: onProject, command: issues.CmdSetAssignee, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "assignee": "victim"})
		}},
		"issue_change_labels": {on: onProject, command: issues.CmdChangeLabels, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "add": []string{f.catalogEntry("label")}})
		}},
		"issue_set_due_date": {on: onProject, command: issues.CmdSetDueDate, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "dueDate": "2026-12-31"})
		}},
		"issue_update_description": {on: onProject, command: issues.CmdUpdateDescription, args: func(f *fixture, _ *actor) map[string]any {
			kk := key(f)
			return k(f, map[string]any{"key": kk, "description": "Edited.", "baseContentRevision": f.issueRevision(kk)})
		}},
		"issue_update_section": {on: onProject, command: issues.CmdUpdateDescriptionSection, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "section": "Acceptance criteria", "markdown": "## Acceptance criteria\n\n- [ ] one\n",
				"baseContentRevision": f.issueRevision(f.issueKey)})
		}},
		"issue_check_criterion": {on: onProject, command: issues.CmdCheckCriteria, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "items": []map[string]any{{"text": "one"}}, "checked": false})
		}},
		"issue_link_page": {on: onPair, command: links.CmdLinkIssuePage, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "pageId": f.page2})
		}},
		"issue_unlink_page": {on: onPair, offOK: true, command: links.CmdUnlinkIssuePage, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "pageId": f.page2})
		}},
		"issue_set_parent": {on: onProject, command: issues.CmdSetParent, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": key(f), "parent": f.issueKey})
		}},
		"issue_link": {on: onProject, command: links.CmdLinkIssues, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "type": "relates", "to": key(f)})
		}},
		"issue_unlink": {on: onProject, command: links.CmdUnlinkIssues, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "type": "blocks", "to": key(f)})
		}},
		"issue_timeline": {on: onProject, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"key": f.issueKey}) }},
		"issue_comment_add": {on: onProject, command: issues.CmdAddComment, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "markdown": "A note"})
		}},
		"issue_comment_trash": {on: onProject, command: issues.CmdTrashComment, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "commentId": f.comment()})
		}, expect: adminOrOwner(onProject)},
		"issue_comment_restore": {on: onProject, command: issues.CmdRestoreComment, args: func(f *fixture, _ *actor) map[string]any {
			return k(f, map[string]any{"key": f.issueKey, "commentId": f.trashedComment()})
		}, expect: ownDeletion(func(a *actor) bool { return a.roleOn(onProject) >= access.RoleReadOnly })},
		"issue_set_attribute": {on: onProject, command: issues.CmdSetAttribute, args: func(f *fixture, _ *actor) map[string]any {
			_, name := f.attribute()
			return k(f, map[string]any{"key": f.issueKey, "attribute": name, "value": "x"})
		}},
		"attribute_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return k(f, map[string]any{"workspaceId": f.ws}) }},
		"attribute_define": {on: onWorkspace, command: issues.CmdDefineAttribute, args: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			return k(f, map[string]any{"workspaceId": f.ws, "name": f.uniq("New "), "type": "date"})
		}},
		"attribute_rename": {on: onWorkspace, command: issues.CmdRenameAttribute, args: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return k(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "name": f.uniq("Renamed ")})
		}},
		"attribute_set_options": {on: onWorkspace, command: issues.CmdSetAttributeOptions, args: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			id := uuid.NewV7().String()
			f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": f.uniq("Pick "),
				"type": "select", "options": []string{"A"}})
			return k(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "options": []string{"A", "B"}})
		}},
		"attribute_delete": {on: onWorkspace, command: issues.CmdDeleteAttribute, args: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return k(f, map[string]any{"workspaceId": f.ws, "attributeId": id})
		}},
	}
}

// ---- the run ----------------------------------------------------------------

// got reads an outcome from an HTTP status and AD-18 error body.
func gotHTTP(status int, body []byte) (outcome, string) {
	if status == 200 {
		return allowed, ""
	}
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)
	return outcome(e.Code), e.Message
}

func gotTool(res *sdk.CallToolResult) (outcome, string) {
	if !res.IsError {
		return allowed, ""
	}
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &e)
	return outcome(e.Code), e.Message
}

// withKB runs call with the workspace's KB switched off when off is set.
func (f *fixture) withKB(off bool, call func()) {
	f.t.Helper()
	set := func(on bool) {
		f.root(settings.CmdSet, map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyKBEnabled, "value": on})
	}
	if off {
		set(false)
		defer set(true)
	}
	call()
}

// kbOff is the outcome of an operation on KB content while the KB is off:
// what the actor's role allows (byRole) is not_found, for root too (AD-4),
// unless the entry is offOK; what the role refuses stays refused.
func kbOff(want, byRole outcome, offOK bool) outcome {
	if (want == allowed || want == forbidden && byRole == allowed) && !offOK {
		return notFound
	}
	return want
}

func (f *fixture) check(t *testing.T, what string, a *actor, want, got outcome, msg string) {
	t.Helper()
	switch {
	case want == refused && (got == forbidden || got == notFound):
	case got != want:
		t.Errorf("%s as %s: got %s (%s), want %s", what, a.name, got, msg, want)
	}
	if got == notFound || got == forbidden {
		for _, name := range f.hidden {
			if a.roleOn(onKB) == access.RoleNone && a.roleOn(onProject) == access.RoleNone && strings.Contains(msg, name) {
				t.Errorf("%s as %s: the refusal names %q: %s", what, a.name, name, msg)
			}
		}
	}
}

func matrixCases() (map[string]cmdCase, map[string]readCase, map[string]toolCase) {
	cmds, tools := commandCases(), toolCases()
	cmds[issues.CmdReorder], tools["issue_reorder"] = orderCases()
	maps.Copy(tools, trashCases())
	return cmds, readCases(), tools
}

func TestPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	actors := f.actors()
	cmds, reads, tools := matrixCases()

	// Every operation must have an expectation.
	for _, r := range pipeline.Commands() {
		if _, ok := cmds[r.Name]; !ok {
			t.Errorf("command %s has no matrix entry: add one to commandCases", r.Name)
		}
	}
	for _, p := range httpadapter.ReadRoutes() {
		if _, ok := reads[p]; !ok {
			t.Errorf("read GET %s has no matrix entry: add one to readCases", p)
		}
	}
	listed, err := actors[0].mcp.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if _, ok := tools[tool.Name]; !ok {
			t.Errorf("tool %s has no matrix entry: add one to toolCases", tool.Name)
		}
	}

	names := func(m map[string]cmdCase) []string {
		out := make([]string, 0, len(m))
		for n := range m {
			out = append(out, n)
		}
		sort.Strings(out)
		return out
	}
	usesKB := func(l level) bool { return l == onKB || l == onPair }
	for _, off := range []bool{false, true} {
		round := ""
		if off {
			round = " (KB off)"
		}
		for _, a := range actors {
			for _, name := range names(cmds) {
				c := cmds[name]
				reg, ok := pipeline.Lookup(name)
				if c.skip != "" || !ok || off && !usesKB(c.on) {
					continue
				}
				want := expect(a, c.on, reg.MinRole)
				if c.expect != nil {
					want = c.expect(a)
				}
				if off {
					want = kbOff(want, expect(a, c.on, reg.MinRole), c.offOK)
				}
				payload := c.p(f, a)
				f.withKB(off, func() {
					status, body := f.post(a, name, payload)
					got, msg := gotHTTP(status, body)
					f.check(t, "POST "+name+round, a, want, got, msg)
				})
			}
			for pattern, r := range reads {
				if off && !usesKB(r.on) {
					continue
				}
				path := r.path(f)
				need := r.min
				if need == access.RoleNone {
					need = access.RoleReadOnly
				}
				want := expect(a, r.on, need)
				if strings.HasSuffix(pattern, "{versionId}") && want == allowed {
					want = notFound // a version that does not exist, once the item is readable
				}
				if off {
					want = kbOff(want, expect(a, r.on, need), r.offOK)
				}
				f.withKB(off, func() {
					var status int
					var body []byte
					if r.stream {
						status, body = f.getStream(a, path)
					} else {
						status, body = f.get(a, path)
					}
					got, msg := gotHTTP(status, body)
					f.check(t, "GET "+pattern+round, a, want, got, msg)
				})
			}
			for name, c := range tools {
				if off && !usesKB(c.on) {
					continue
				}
				minRole := access.RoleReadOnly
				if c.command != "" {
					reg, _ := pipeline.Lookup(c.command)
					minRole = reg.MinRole
				}
				want := expect(a, c.on, minRole)
				if c.expect != nil {
					want = c.expect(a)
				}
				if off {
					want = kbOff(want, expect(a, c.on, minRole), c.offOK)
				}
				args := c.args(f, a)
				f.withKB(off, func() {
					res, err := a.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
					if err != nil {
						t.Fatalf("%s as %s: %v", name, a.name, err)
					}
					got, msg := gotTool(res)
					f.check(t, "tool "+name+round, a, want, got, msg)
				})
			}
		}
	}
}

func TestTodayHTTPAndMCPUseTokenOwnersZoneAndScope(t *testing.T) {
	f := newFixture(t)
	var editor, stranger *actor
	for _, a := range f.actors() {
		if a.name == "project editor" {
			editor = a
		}
		if a.name == "no role" {
			stranger = a
		}
	}
	if editor == nil || stranger == nil {
		t.Fatal("missing test actors")
	}
	if status, body := f.post(editor, settings.CmdSeedTimeZone, map[string]any{"timeZone": "Pacific/Kiritimati"}); status != 200 {
		t.Fatalf("seed: %d %s", status, body)
	}
	issueID := uuid.NewV7().String()
	if status, body := f.post(editor, issues.CmdCreateIssue, map[string]any{"orgId": f.org, "projectId": f.project, "issueId": issueID, "title": "Due", "today": true}); status != 200 {
		t.Fatalf("create: %d %s", status, body)
	}
	path := "/api/v1/o/" + f.org + "/today?workspaceId=" + f.ws
	status, body := f.get(editor, path)
	if status != 200 {
		t.Fatalf("HTTP: %d %s", status, body)
	}
	var httpList issues.TodayList
	if err := json.Unmarshal(body, &httpList); err != nil {
		t.Fatal(err)
	}
	res, err := editor.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: "issue_today", Arguments: map[string]any{"orgId": f.org, "workspaceId": f.ws}})
	if err != nil || res.IsError {
		t.Fatalf("MCP: %+v %v", res, err)
	}
	mcpList := structured[issues.TodayList](t, res)
	if httpList.UTCFallback || httpList.TimeZone != "Pacific/Kiritimati" || httpList.Today != mcpList.Today || mcpList.TimeZone != httpList.TimeZone || len(httpList.Items) != 1 || len(mcpList.Items) != 1 || httpList.Items[0].Issue.ID != issueID || mcpList.Items[0].Issue.ID != issueID {
		t.Fatalf("HTTP=%+v MCP=%+v", httpList, mcpList)
	}
	if status, _ := f.get(stranger, path); status != 404 {
		t.Fatalf("inaccessible org: %d", status)
	}
	if status, _ := f.get(editor, "/api/v1/o/"+f.org+"/today?workspaceId="+uuid.NewV7().String()); status != 404 {
		t.Fatalf("inaccessible workspace: %d", status)
	}
	if status, _ := f.post(editor, settings.CmdSeedTimeZone, map[string]any{"timeZone": "America/New_York"}); status != 200 {
		t.Fatalf("repeat seed: %d", status)
	}
	_, body = f.get(editor, path)
	if err := json.Unmarshal(body, &httpList); err != nil || httpList.TimeZone != "Pacific/Kiritimati" {
		t.Fatalf("preference overwritten: %s %v", body, err)
	}
}

// TestRevokeAppliesOnTheNextRequest: a revoked role stops the user's session
// and their agent on their next request (FR-10, BEN-31).
func TestRevokeAppliesOnTheNextRequest(t *testing.T) {
	f := newFixture(t)
	a := &actor{name: "editor", grant: "workspace", role: access.RoleEditor, userID: uuid.NewV7().String(), username: "reeditor", password: matrixPassword}
	f.root(org.CmdCreateUser, map[string]any{"userId": a.userID, "username": a.username})
	f.root(org.CmdGrantRole, map[string]any{"orgId": f.org, "userId": a.userID, "resourceKind": "workspace", "resourceId": f.ws, "role": "editor"})
	f.signIn(a)
	raw, hash, hint, _ := org.NewTokenSecret()
	f.as(access.UserActor(a.userID), org.CmdCreateAccessToken, map[string]string{"tokenId": uuid.NewV7().String(), "name": "x", "tokenHash": hash, "prefixHint": hint})
	a.mcp = f.connect(raw)

	rename := func() (outcome, outcome) {
		h, _ := gotHTTP(f.post(a, kb.CmdRenamePage, map[string]any{"orgId": f.org, "pageId": f.page, "name": "Quokkapage"}))
		res, err := a.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: "kb_rename_page", Arguments: map[string]any{"orgId": f.org, "pageId": f.page, "name": "Quokkapage"}})
		if err != nil {
			t.Fatal(err)
		}
		m, _ := gotTool(res)
		return h, m
	}
	if h, m := rename(); h != allowed || m != allowed {
		t.Fatalf("before the revoke: %s, %s", h, m)
	}
	f.root(org.CmdRevokeRole, map[string]any{"orgId": f.org, "userId": a.userID, "resourceKind": "workspace", "resourceId": f.ws})
	if h, m := rename(); h != notFound || m != notFound {
		t.Fatalf("after the revoke: session %s, agent %s; want not_found for both", h, m)
	}
}
