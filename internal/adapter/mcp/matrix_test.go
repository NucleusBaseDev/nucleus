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

// The permission matrix (FR-13, NFR-10, AD-4, AD-26): every role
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
// Two more actors cover AD-26's edge cases: an Admin of another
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

const choiceList = ":::choose-one\n- [x] Red\n- [ ] Blue\n:::\n"

func (f *fixture) newChoicePage() string {
	id := f.newPage()
	f.root(kb.CmdUpdatePageContent, map[string]any{"orgId": f.org, "pageId": id, "markdown": choiceList, "baseContentRevision": f.pageRevision(id)})
	return id
}

func (f *fixture) newChoiceIssue() (id, key string) {
	id, key = f.newIssue()
	f.root(issues.CmdUpdateDescription, map[string]any{"orgId": f.org, "issueId": id, "markdown": choiceList, "baseContentRevision": f.issueRevision(key)})
	return id, key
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

func TestPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	actors := f.actors()
	run := matrixRun{t: t, f: f}
	run.cmds, run.reads, run.tools = matrixCases()
	run.checkComplete(actors[0])
	for _, off := range []bool{false, true} {
		run.off = off
		for _, a := range actors {
			run.runCommands(a)
			run.runReads(a)
			run.runTools(a)
		}
	}
}

// matrixRun runs the tables' operations as an actor; off is the round with
// the KB switched off, which has only the operations on the KB.
type matrixRun struct {
	t     *testing.T
	f     *fixture
	cmds  map[string]cmdCase
	reads map[string]readCase
	tools map[string]toolCase
	off   bool
}

// checkComplete: every operation must have an expectation.
func (r *matrixRun) checkComplete(a *actor) {
	r.t.Helper()
	for _, reg := range pipeline.Commands() {
		if _, ok := r.cmds[reg.Name]; !ok {
			r.t.Errorf("command %s has no matrix entry: add one to commandCases", reg.Name)
		}
	}
	for _, p := range httpadapter.ReadRoutes() {
		if _, ok := r.reads[p]; !ok {
			r.t.Errorf("read GET %s has no matrix entry: add one to readCases", p)
		}
	}
	listed, err := a.mcp.ListTools(context.Background(), nil)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if _, ok := r.tools[tool.Name]; !ok {
			r.t.Errorf("tool %s has no matrix entry: add one to toolCases", tool.Name)
		}
	}
}

// runs reports whether an operation on l is in this round.
func (r *matrixRun) runs(l level) bool { return !r.off || l == onKB || l == onPair }

func (r *matrixRun) named(what string) string {
	if r.off {
		return what + " (KB off)"
	}
	return what
}

func (r *matrixRun) runCommands(a *actor) {
	r.t.Helper()
	for _, name := range slices.Sorted(maps.Keys(r.cmds)) {
		c := r.cmds[name]
		reg, ok := pipeline.Lookup(name)
		if c.skip != "" || !ok || !r.runs(c.on) {
			continue
		}
		byRole := expect(a, c.on, reg.MinRole)
		want := byRole
		if c.expect != nil {
			want = c.expect(a)
		}
		if r.off {
			want = kbOff(want, byRole, c.offOK)
		}
		payload := c.p(r.f, a)
		r.f.withKB(r.off, func() {
			status, body := r.f.post(a, name, payload)
			got, msg := gotHTTP(status, body)
			r.f.check(r.t, r.named("POST "+name), a, want, got, msg)
		})
	}
}

func (r *matrixRun) runReads(a *actor) {
	r.t.Helper()
	for pattern, c := range r.reads {
		if !r.runs(c.on) {
			continue
		}
		path := c.path(r.f)
		need := c.min
		if need == access.RoleNone {
			need = access.RoleReadOnly
		}
		byRole := expect(a, c.on, need)
		want := byRole
		if strings.HasSuffix(pattern, "{versionId}") && want == allowed {
			want = notFound // a version that does not exist, once the item is readable
		}
		if r.off {
			want = kbOff(want, byRole, c.offOK)
		}
		get := r.f.get
		if c.stream {
			get = r.f.getStream
		}
		r.f.withKB(r.off, func() {
			status, body := get(a, path)
			got, msg := gotHTTP(status, body)
			r.f.check(r.t, r.named("GET "+pattern), a, want, got, msg)
		})
	}
}

func (r *matrixRun) runTools(a *actor) {
	r.t.Helper()
	for name, c := range r.tools {
		if !r.runs(c.on) {
			continue
		}
		minRole := access.RoleReadOnly
		if c.command != "" {
			reg, _ := pipeline.Lookup(c.command)
			minRole = reg.MinRole
		}
		byRole := expect(a, c.on, minRole)
		want := byRole
		if c.expect != nil {
			want = c.expect(a)
		}
		if r.off {
			want = kbOff(want, byRole, c.offOK)
		}
		args := c.args(r.f, a)
		r.f.withKB(r.off, func() {
			res, err := a.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
			if err != nil {
				r.t.Fatalf("%s as %s: %v", name, a.name, err)
			}
			got, msg := gotTool(res)
			r.f.check(r.t, r.named("tool "+name), a, want, got, msg)
		})
	}
}

func TestTodayHTTPAndMCPUseTokenOwnersZoneAndScope(t *testing.T) {
	f := newFixture(t)
	actors := f.actors()
	named := func(name string) *actor {
		i := slices.IndexFunc(actors, func(a *actor) bool { return a.name == name })
		if i < 0 {
			t.Fatalf("missing test actor %s", name)
		}
		return actors[i]
	}
	editor, stranger := named("project editor"), named("no role")
	if status, body := f.post(editor, settings.CmdSeedTimeZone, map[string]any{"timeZone": "Pacific/Kiritimati"}); status != 200 {
		t.Fatalf("seed: %d %s", status, body)
	}
	issueID := uuid.NewV7().String()
	if status, body := f.post(editor, issues.CmdCreateIssue, map[string]any{"orgId": f.org, "projectId": f.project, "issueId": issueID, "title": "Due", "today": true}); status != 200 {
		t.Fatalf("create: %d %s", status, body)
	}
	path := "/api/v1/o/" + f.org + "/today?workspaceId=" + f.ws
	httpList := f.todayOverHTTP(editor, path)
	res, err := editor.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: "issue_today", Arguments: map[string]any{"orgId": f.org, "workspaceId": f.ws}})
	if err != nil || res.IsError {
		t.Fatalf("MCP: %+v %v", res, err)
	}
	mcpList := structured[issues.TodayList](t, res)
	if httpList.UTCFallback || httpList.Today != mcpList.Today {
		t.Fatalf("HTTP=%+v MCP=%+v", httpList, mcpList)
	}
	for what, l := range map[string]issues.TodayList{"HTTP": httpList, "MCP": mcpList} {
		if l.TimeZone != "Pacific/Kiritimati" || len(l.Items) != 1 || l.Items[0].Issue.ID != issueID {
			t.Fatalf("%s=%+v", what, l)
		}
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
	if l := f.todayOverHTTP(editor, path); l.TimeZone != "Pacific/Kiritimati" {
		t.Fatalf("preference overwritten: %+v", l)
	}
}

func (f *fixture) todayOverHTTP(a *actor, path string) (l issues.TodayList) {
	f.t.Helper()
	status, body := f.get(a, path)
	if status != 200 {
		f.t.Fatalf("HTTP: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &l); err != nil {
		f.t.Fatal(err)
	}
	return l
}

// TestRevokeAppliesOnTheNextRequest: a revoked role stops the user's session
// and their agent on their next request (FR-10).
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
