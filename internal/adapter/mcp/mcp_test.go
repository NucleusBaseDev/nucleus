package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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
	"github.com/NucleusBaseDev/nucleus/internal/sideeffect"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// /mcp end to end: the real store and Dispatcher, the HTTP adapter's mount,
// the side-effect sink, driven by the SDK's client and by raw HTTP.

const (
	rootPassword = "correct horse battery"
	v2025        = "2025-11-25"
	v2026        = "2026-07-28"
)

var revisions = []string{v2025, v2026}

const testSQL = "mcp_test.sql"

func init() {
	sqlite.RegisterPort(testSQL, func(q sqlite.Querier, _ pipeline.FileRef, _ *sqlite.Manager) any { return q })
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// countingWriter records the token writes the sink makes.
type countingWriter struct {
	*sqlite.Manager
	mu     sync.Mutex
	writes []map[string]time.Time
}

func (w *countingWriter) TouchTokens(ctx context.Context, used map[string]time.Time) error {
	w.mu.Lock()
	w.writes = append(w.writes, used)
	w.mu.Unlock()
	return w.Manager.TouchTokens(ctx, used)
}

type env struct {
	t     *testing.T
	dir   string
	m     *sqlite.Manager
	d     *pipeline.Dispatcher
	org   *org.Reader
	logs  *syncBuf
	w     *countingWriter
	sink  *sideeffect.Sink
	h     nethttp.Handler
	ts    *httptest.Server
	setup string

	mu    sync.Mutex
	clock time.Time
}

func (e *env) now() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.clock
}

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	e.clock = e.clock.Add(d)
	e.mu.Unlock()
}

type options struct {
	password string
	noIssues bool
	// trustedProxies turns on the HTTP adapter's trusted-proxy mode.
	trustedProxies string
}

func newEnv(t *testing.T) *env { return newEnvWith(t, options{password: rootPassword}) }

func newEnvWith(t *testing.T, o options) *env {
	t.Helper()
	dir := t.TempDir()
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	logs := &syncBuf{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	d := pipeline.New(m, pipeline.Hooks{
		Guards:  []pipeline.Guard{kb.NonAIGuard{}},
		Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
	}, log)
	st := sqlite.NewOrgStore(m)
	setup, err := org.PrepareRoot(context.Background(), d, st, o.password, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(org.DiscardSetupToken)
	w := &countingWriter{Manager: m}
	e := &env{t: t, dir: dir, m: m, d: d, org: org.NewReader(st), logs: logs, w: w,
		sink: sideeffect.New(w, log), clock: time.Now().UTC(), setup: setup}
	iss := issues.NewReader(sqlite.NewIssuesStore(m), settings.NewReader(sqlite.NewSettingsStore(m)))
	if o.noIssues {
		iss = nil
	}
	tp, err := httpadapter.ParseTrustedProxies(o.trustedProxies)
	if err != nil {
		t.Fatal(err)
	}
	e.h = httpadapter.New(httpadapter.Config{
		Logger: log, Dispatcher: d, Org: e.org, Seen: e.sink,
		MCP: mcpadapter.New(mcpadapter.Config{
			Logger: log, Dispatcher: d, Org: e.org, KB: kb.NewReader(sqlite.NewKBStore(m)), Issues: iss,
			Links: links.NewReader(sqlite.NewLinksStore(m)), Search: search.NewReader(sqlite.NewSearchStore(m)), History: history.NewReader(sqlite.NewHistoryStore(m)), Used: e.sink, Version: "test", Now: e.now,
			Settings: settings.NewCascadeReader(sqlite.NewSettingsStore(m)),
			Uploader: files.NewUploader(sqlite.NewFilesStore(m), sqlite.NewFilesStore(m), settings.NewCascadeReader(sqlite.NewSettingsStore(m))),
			Origin:   httpadapter.RequestOrigin,
		}),
		TrustedProxies: tp,
	})
	e.ts = httptest.NewServer(e.h)
	t.Cleanup(e.ts.Close)
	return e
}

func rootActor() access.Actor {
	a := access.RootActor(org.RootUserID)
	a.Name = "root"
	return a
}

func (e *env) dispatch(name string, payload any) json.RawMessage {
	e.t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := e.d.Dispatch(context.Background(), pipeline.Envelope{
		CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: rootActor(),
	})
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (e *env) createOrg(name string) (orgID, wsID string) {
	e.t.Helper()
	var r org.CreateOrgResult
	if err := json.Unmarshal(e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": uuid.NewV7().String(), "name": name}), &r); err != nil {
		e.t.Fatal(err)
	}
	return r.OrgID, r.Workspaces[0].ID
}

func (e *env) createProject(orgID, wsID, name, prefix string) string {
	e.t.Helper()
	id := uuid.NewV7().String()
	e.dispatch(issues.CmdCreateProject, map[string]string{
		"orgId": orgID, "projectId": id, "workspaceId": wsID, "name": name, "keyPrefix": prefix,
	})
	return id
}

func (e *env) token(name string) (id, raw string) {
	e.t.Helper()
	raw, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		e.t.Fatal(err)
	}
	id = uuid.NewV7().String()
	e.dispatch(org.CmdCreateAccessToken, map[string]string{"tokenId": id, "name": name, "tokenHash": hash, "prefixHint": hint})
	return id, raw
}

func (e *env) revoke(id string) {
	e.t.Helper()
	e.dispatch(org.CmdRevokeAccessToken, map[string]string{"tokenId": id})
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Port(testSQL).(sqlite.Querier).ExecContext(ctx, query, args...); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) query(file pipeline.FileRef, query string, dest ...any) {
	e.t.Helper()
	if err := e.m.Read(context.Background(), file, func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), query).Scan(dest...)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// ---- the SDK client ---------------------------------------------------------

type withHeaders struct{ header nethttp.Header }

func (w withHeaders) RoundTrip(r *nethttp.Request) (*nethttp.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range w.header {
		r.Header[k] = v
	}
	return nethttp.DefaultTransport.RoundTrip(r)
}

func (e *env) connect(token, revision, client string) (*sdk.ClientSession, error) {
	c := sdk.NewClient(&sdk.Implementation{Name: client, Version: "1.0"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	e.t.Cleanup(cancel)
	cs, err := c.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint:   e.ts.URL + "/mcp",
		HTTPClient: &nethttp.Client{Transport: withHeaders{nethttp.Header{"Authorization": {"Bearer " + token}}}},
		MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: revision})
	if err == nil {
		e.t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, err
}

func (e *env) mustConnect(token, revision, client string) *sdk.ClientSession {
	e.t.Helper()
	cs, err := e.connect(token, revision, client)
	if err != nil {
		e.t.Fatalf("connect %s: %v", revision, err)
	}
	if got := cs.InitializeResult().ProtocolVersion; got != revision {
		e.t.Fatalf("protocol = %s, want %s", got, revision)
	}
	return cs
}

type orgs struct {
	Orgs []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Workspaces []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			KBEnabled bool   `json:"kbEnabled"`
			Projects  []struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				KeyPrefix string `json:"keyPrefix"`
			} `json:"projects"`
		} `json:"workspaces"`
	} `json:"orgs"`
	NextCursor string `json:"nextCursor"`
}

func call(t *testing.T, cs *sdk.ClientSession, args any) *sdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_list", Arguments: args})
	if err != nil {
		t.Fatalf("org_list: %v", err)
	}
	return res
}

func structured[T any](t *testing.T, res *sdk.CallToolResult) T {
	t.Helper()
	var out T
	b, err := json.Marshal(res.StructuredContent)
	if err != nil || json.Unmarshal(b, &out) != nil {
		t.Fatalf("structured content %s: %v", b, err)
	}
	return out
}

// ---- raw HTTP ---------------------------------------------------------------

type reply struct {
	status int
	header nethttp.Header
	body   string
}

func do(t *testing.T, c *nethttp.Client, method, url, host string, header map[string][]string, body string) reply {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := nethttp.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	for k, v := range header {
		for _, s := range v {
			req.Header.Add(k, s)
		}
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return reply{res.StatusCode, res.Header, string(b)}
}

// legacyCall is a 2025-11-25 tools/call; modernCall a 2026-07-28 one, whose
// `_meta` carries the client info given (none when "").
const legacyCall = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{}}}`

func modernCall(clientInfo string) string {
	meta := `"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}`
	if clientInfo != "" {
		meta += `,"io.modelcontextprotocol/clientInfo":` + clientInfo
	}
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{},"_meta":{` + meta + `}}}`
}

func mcpHeaders(revision string, extra ...string) map[string][]string {
	h := map[string][]string{
		"Content-Type":         {"application/json"},
		"Accept":               {"application/json, text/event-stream"},
		"Mcp-Protocol-Version": {revision},
	}
	if revision == v2026 {
		h["Mcp-Method"], h["Mcp-Name"] = []string{"tools/call"}, []string{"org_list"}
	}
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = append(h[extra[i]], extra[i+1])
	}
	return h
}

func (e *env) post(path string, header map[string][]string, body string) reply {
	e.t.Helper()
	return do(e.t, e.ts.Client(), "POST", e.ts.URL+path, "", header, body)
}

func (e *env) callWith(token string) reply {
	e.t.Helper()
	return e.post("/mcp", mcpHeaders(v2025, "Authorization", "Bearer "+token), legacyCall)
}

// ---- log lines --------------------------------------------------------------

type toolLine struct {
	Msg        string `json:"msg"`
	RequestID  string `json:"request_id"`
	Tool       string `json:"tool"`
	ActorID    string `json:"actor_id"`
	ActorLabel string `json:"actor_label"`
	Outcome    string `json:"outcome"`
	Error      string `json:"error"`
}

func (e *env) toolLines() []toolLine {
	var out []toolLine
	for _, l := range strings.Split(e.logs.String(), "\n") {
		var line toolLine
		if json.Unmarshal([]byte(l), &line) == nil && line.Msg == "mcp tool" {
			out = append(out, line)
		}
	}
	return out
}

// ---- tests ------------------------------------------------------------------

func TestConnectListToolsAndOrgList(t *testing.T) {
	e := newEnv(t)
	orgID, wsID := e.createOrg("Vipin's space")
	p1 := e.createProject(orgID, wsID, "Build", "BLD")
	p2 := e.createProject(orgID, wsID, "Life", "LIFE")
	other, _ := e.createOrg("Second")
	_, raw := e.token("Claude Code")

	for _, rev := range revisions {
		t.Run(rev, func(t *testing.T) {
			cs := e.mustConnect(raw, rev, "claude-code")
			init := cs.InitializeResult()
			caps := init.Capabilities
			if init.ServerInfo.Name != "nucleus" || init.ServerInfo.Version != "test" || caps.Tools == nil || caps.Tools.ListChanged ||
				caps.Prompts != nil || caps.Resources != nil || caps.Logging != nil {
				t.Fatalf("server %+v, capabilities %+v (tools %+v)", init.ServerInfo, caps, caps.Tools)
			}
			tools, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			checkTools(t, tools.Tools)
			res := call(t, cs, map[string]any{})
			if res.IsError {
				t.Fatalf("org_list = %+v", res.StructuredContent)
			}
			got := structured[orgs](t, res)
			if len(got.Orgs) != 2 || got.Orgs[0].ID != orgID || got.Orgs[0].Name != "Vipin's space" || got.Orgs[1].ID != other || got.NextCursor != "" {
				t.Fatalf("orgs = %+v", got)
			}
			ws := got.Orgs[0].Workspaces
			if len(ws) != 1 || ws[0].ID != wsID || ws[0].Name != "Vipin's space" || !ws[0].KBEnabled || len(ws[0].Projects) != 2 ||
				ws[0].Projects[0].ID != p1 || ws[0].Projects[0].Name != "Build" || ws[0].Projects[0].KeyPrefix != "BLD" || ws[0].Projects[1].ID != p2 {
				t.Fatalf("workspaces = %+v", ws)
			}
			if p := got.Orgs[1].Workspaces[0].Projects; p == nil || len(p) != 0 {
				t.Fatalf("empty projects = %#v", p)
			}
			// The same JSON is there as text, for clients without structured content.
			text, ok := res.Content[0].(*sdk.TextContent)
			var fromText orgs
			if !ok || json.Unmarshal([]byte(text.Text), &fromText) != nil || len(fromText.Orgs) != 2 {
				t.Fatalf("content = %+v", res.Content)
			}
			// Arguments may be omitted.
			if res := call(t, cs, nil); res.IsError {
				t.Fatalf("no arguments = %+v", res.StructuredContent)
			}
		})
	}
	// Reads create no version (and nothing else in the org file).
	var versions, items, results int
	e.query(pipeline.OrgFile(orgID), `SELECT (SELECT count(*) FROM version), (SELECT count(*) FROM version_item),
		(SELECT count(*) FROM command_results WHERE name <> 'issues.CreateProject')`, &versions, &items, &results)
	if versions != 0 || items != 0 || results != 0 {
		t.Fatalf("versions = %d, version items = %d, other results = %d", versions, items, results)
	}
}

// A client of an older revision negotiates 2025-11-25.
func TestOlderClientNegotiates(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("Old")
	h := map[string][]string{
		"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"},
		"Authorization": {"Bearer " + raw},
	}
	r := e.post("/mcp", h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"1"}}}`)
	if r.status != 200 || !strings.Contains(r.body, `"protocolVersion":"2025-11-25"`) {
		t.Fatalf("initialize = %d %s", r.status, r.body)
	}
	if r := e.post("/mcp", mcpHeaders("2025-06-18", "Authorization", "Bearer "+raw), legacyCall); r.status != 400 {
		t.Fatalf("an unserved revision = %d %s", r.status, r.body)
	}
}

func TestAttribution(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE users SET username = 'Vipin', username_fold = 'vipin' WHERE user_id = ?`, org.RootUserID)
	_, raw := e.token("Claude Code")
	auth := "Bearer " + raw

	expect := func(what, label string) {
		t.Helper()
		lines := e.toolLines()
		if len(lines) == 0 {
			t.Fatalf("%s: no tool line", what)
		}
		l := lines[len(lines)-1]
		if l.ActorLabel != label || l.ActorID != org.RootUserID || l.Tool != "org_list" || l.Outcome != "ok" || l.RequestID == "" {
			t.Errorf("%s: line = %+v, want label %q", what, l, label)
		}
	}

	// 2026-07-28 sends clientInfo with every request.
	call(t, e.mustConnect(raw, v2026, "claude-code"), nil)
	expect("2026 client", "Vipin (claude-code)")
	// 2025-11-25 sends it only on initialize, which stateless mode does not
	// keep: the token's name labels the call.
	call(t, e.mustConnect(raw, v2025, "claude-code"), nil)
	expect("2025 client", "Vipin (Claude Code)")

	for what, c := range map[string]struct{ info, label string }{
		"no clientInfo":  {"", "Vipin (Claude Code)"},
		"empty name":     {`{"name":"","version":"1"}`, "Vipin (Claude Code)"},
		"unsafe name":    {`{"name":"  cur\u0000so‮r\n ","version":"1"}`, "Vipin (cursor)"},
		"very long name": {`{"name":"` + strings.Repeat("x", 300) + `","version":"1"}`, "Vipin (" + strings.Repeat("x", 80) + ")"},
	} {
		if r := e.post("/mcp", mcpHeaders(v2026, "Authorization", auth), modernCall(c.info)); r.status != 200 || strings.Contains(r.body, `"isError":true`) {
			t.Fatalf("%s = %d %s", what, r.status, r.body)
		}
		expect(what, c.label)
	}
	if n := len(e.toolLines()); n != 6 {
		t.Errorf("%d tool lines for 6 calls", n)
	}
}

// Requests share one MCP server; each still acts as its own token.
func TestConcurrentTokensKeepTheirOwnActor(t *testing.T) {
	e := newEnv(t)
	e.createOrg("A")
	_, one := e.token("one")
	_, two := e.token("two")
	var wg sync.WaitGroup
	const n = 20
	for i := range n {
		token := []string{one, two}[i%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := e.callWith(token); r.status != 200 {
				t.Errorf("call = %d %s", r.status, r.body)
			}
		}()
	}
	wg.Wait()
	count := map[string]int{}
	for _, l := range e.toolLines() {
		count[l.ActorLabel]++
	}
	if count["root (one)"] != n/2 || count["root (two)"] != n/2 {
		t.Fatalf("labels = %v", count)
	}
}

const bare401 = `{"code":"unauthenticated"}`

func isBare401(t *testing.T, what string, r reply) {
	t.Helper()
	if r.status != 401 || r.body != bare401 || r.header.Get("WWW-Authenticate") != "Bearer" || r.header.Get("Mcp-Session-Id") != "" {
		t.Errorf("%s = %d %q (%q)", what, r.status, r.body, r.header.Get("WWW-Authenticate"))
	}
}

func TestUnauthenticated(t *testing.T) {
	e := newEnv(t)
	e.createOrg("Secret org")
	_, raw := e.token("t")
	unknown, _, _, _ := org.NewTokenSecret()

	for what, h := range map[string][]string{
		"no header":      nil,
		"empty":          {""},
		"unknown token":  {"Bearer " + unknown},
		"malformed":      {"Bearer nuc_abc"},
		"not nuc":        {"Bearer abc"},
		"basic":          {"Basic " + raw},
		"no scheme":      {raw},
		"token scheme":   {"Token " + raw},
		"two headers":    {"Bearer " + raw, "Bearer " + raw},
		"one of two bad": {"Bearer " + raw, "Bearer " + unknown},
	} {
		hdr := mcpHeaders(v2025)
		if h != nil {
			hdr["Authorization"] = h
		}
		isBare401(t, what, e.post("/mcp", hdr, legacyCall))
	}
	// The token anywhere but the Authorization header is no credential.
	isBare401(t, "other header", e.post("/mcp", mcpHeaders(v2025, "X-Api-Key", raw, "X-Authorization", "Bearer "+raw), legacyCall))
	isBare401(t, "cookie", e.post("/mcp", mcpHeaders(v2025, "Cookie", "token="+raw+"; nucleus_session="+raw), legacyCall))
	isBare401(t, "body", e.post("/mcp", mcpHeaders(v2025),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{"token":"`+raw+`"}}}`))
	// In the URL it is refused even beside a valid header.
	encoded := "%6e%75%63%5F" + raw[4:]
	for _, q := range []string{
		"token=" + raw, "access_token=" + raw, "token=", "access_token=x", "Access_Token=x", "%74oken=x",
		"x=" + raw, "x=" + encoded, raw, "x=%zz", "a=1;token=2",
	} {
		isBare401(t, "?"+q+" with header", e.post("/mcp?"+q, mcpHeaders(v2025, "Authorization", "Bearer "+raw), legacyCall))
		isBare401(t, "?"+q, e.post("/mcp?"+q, mcpHeaders(v2025), legacyCall))
	}
	// Other methods too.
	for _, method := range []string{"GET", "DELETE", "OPTIONS", "PUT"} {
		isBare401(t, method, do(t, e.ts.Client(), method, e.ts.URL+"/mcp", "", nil, ""))
	}
	if n := len(e.toolLines()); n != 0 {
		t.Fatalf("%d tool calls ran", n)
	}
	for _, rev := range revisions {
		if _, err := e.connect(unknown, rev, "c"); err == nil {
			t.Errorf("%s: connected with an unknown token", rev)
		}
	}
	// A harmless query and a lower-case scheme are accepted.
	if r := e.post("/mcp?tokens=1", mcpHeaders(v2025, "Authorization", "bearer "+raw), legacyCall); r.status != 200 {
		t.Errorf("lower-case scheme = %d %s", r.status, r.body)
	}
	// A stateless server only takes POST.
	r := do(t, e.ts.Client(), "GET", e.ts.URL+"/mcp", "", map[string][]string{"Authorization": {"Bearer " + raw}, "Accept": {"text/event-stream"}}, "")
	if r.status != 405 {
		t.Errorf("GET = %d %s", r.status, r.body)
	}
}

func TestSessionCookieIsIgnored(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	jar, _ := cookiejar.New(nil)
	browser := &nethttp.Client{Jar: jar}
	signIn := `{"commandId":"` + uuid.NewV7().String() + `","payload":{"username":"root","password":"` + rootPassword + `"}}`
	if r := do(t, browser, "POST", e.ts.URL+"/api/v1/cmd/org.SignIn", "", nil, signIn); r.status != 200 {
		t.Fatalf("sign in = %d %s", r.status, r.body)
	}
	if r := do(t, browser, "GET", e.ts.URL+"/api/v1/orgs", "", nil, ""); r.status != 200 {
		t.Fatalf("session = %d %s", r.status, r.body)
	}
	isBare401(t, "session cookie", do(t, browser, "POST", e.ts.URL+"/mcp", "", mcpHeaders(v2025), legacyCall))
	// Beside a bearer token the cookie changes nothing: the actor is the agent.
	if r := do(t, browser, "POST", e.ts.URL+"/mcp", "", mcpHeaders(v2025, "Authorization", "Bearer "+raw), legacyCall); r.status != 200 {
		t.Fatalf("bearer = %d %s", r.status, r.body)
	}
	if l := e.toolLines(); len(l) != 1 || l[0].ActorLabel != "root (t)" {
		t.Fatalf("lines = %+v", l)
	}
	// And the token does not open /api/v1 (AD-18).
	if r := do(t, e.ts.Client(), "GET", e.ts.URL+"/api/v1/orgs", "", map[string][]string{"Authorization": {"Bearer " + raw}}, ""); r.status != 401 {
		t.Fatalf("bearer on /api/v1 = %d %s", r.status, r.body)
	}
}

func TestRevokedAndDeactivatedAreRefusedAtOnce(t *testing.T) {
	for _, rev := range revisions {
		t.Run(rev, func(t *testing.T) {
			e := newEnv(t)
			e.createOrg("Hidden")
			id, raw := e.token("t")
			cs := e.mustConnect(raw, rev, "c")
			call(t, cs, nil)
			e.revoke(id)
			if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_list"}); err == nil {
				t.Fatal("a revoked token still calls tools")
			}
			isBare401(t, "revoked", e.callWith(raw))
			if _, err := e.connect(raw, rev, "c"); err == nil {
				t.Fatal("a revoked token connects")
			}

			_, second := e.token("t2")
			cs = e.mustConnect(second, rev, "c")
			call(t, cs, nil)
			e.exec(`UPDATE users SET deactivated_at = '2026-11-28T00:00:00.000000000Z' WHERE user_id = ?`, org.RootUserID)
			if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_list"}); err == nil {
				t.Fatal("a deactivated user's token still calls tools")
			}
			isBare401(t, "deactivated", e.callWith(second))
		})
	}
}

func TestOrigin(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	auth := "Bearer " + raw
	host := strings.TrimPrefix(e.ts.URL, "http://")
	forbidden := func(what string, r reply) {
		t.Helper()
		var body pipeline.Error
		if r.status != 403 || json.Unmarshal([]byte(r.body), &body) != nil || body.Code != pipeline.CodeForbidden {
			t.Errorf("%s = %d %s", what, r.status, r.body)
		}
	}
	for _, o := range []string{
		"https://evil.example", "http://evil.example", "https://" + host, "null", "", e.ts.URL + "/", e.ts.URL + ".evil.example",
		"http://localhost:1",
	} {
		forbidden("Origin "+o, e.post("/mcp", mcpHeaders(v2025, "Authorization", auth, "Origin", o), legacyCall))
		// Checked before the credential: the answer is the same without one.
		forbidden("Origin "+o+", no token", e.post("/mcp", mcpHeaders(v2025, "Origin", o), legacyCall))
	}
	forbidden("two origins", e.post("/mcp", mcpHeaders(v2025, "Authorization", auth, "Origin", e.ts.URL, "Origin", e.ts.URL), legacyCall))
	if r := e.post("/mcp", mcpHeaders(v2025, "Authorization", auth, "Origin", e.ts.URL), legacyCall); r.status != 200 {
		t.Errorf("own origin = %d %s", r.status, r.body)
	}

	// Over TLS the own origin is https, with or without the default port.
	tls := httptest.NewTLSServer(e.h)
	t.Cleanup(tls.Close)
	tlsHost := strings.TrimPrefix(tls.URL, "https://")
	if r := do(t, tls.Client(), "POST", tls.URL+"/mcp", "", mcpHeaders(v2025, "Authorization", auth, "Origin", tls.URL), legacyCall); r.status != 200 {
		t.Errorf("own TLS origin = %d %s", r.status, r.body)
	}
	forbidden("http origin over TLS", do(t, tls.Client(), "POST", tls.URL+"/mcp", "", mcpHeaders(v2025, "Authorization", auth, "Origin", "http://"+tlsHost), legacyCall))
	// (A localhost Host satisfies the SDK's DNS-rebinding protection.)
	for _, c := range []struct{ host, origin string }{
		{"localhost:443", "https://localhost"}, {"localhost", "https://localhost:443"}, {"localhost", "https://LOCALHOST"},
	} {
		r := do(t, tls.Client(), "POST", tls.URL+"/mcp", c.host, mcpHeaders(v2025, "Authorization", auth, "Origin", c.origin), legacyCall)
		if r.status != 200 {
			t.Errorf("host %s origin %s = %d %s", c.host, c.origin, r.status, r.body)
		}
	}
}

// TestOriginThroughTrustedProxy: behind a trusted proxy the Origin check
// uses the forwarded scheme and host (RequestOrigin); the same headers from
// an untrusted peer change nothing.
func TestOriginThroughTrustedProxy(t *testing.T) {
	for _, tc := range []struct {
		name    string
		proxies string
		want    int
	}{
		{"trusted", "127.0.0.0/8,::1", 200},
		{"untrusted", "192.0.2.0/24", 403},
		{"off", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnvWith(t, options{password: rootPassword, trustedProxies: tc.proxies})
			_, raw := e.token("t")
			r := e.post("/mcp", mcpHeaders(v2025, "Authorization", "Bearer "+raw,
				"Origin", "https://nucleus.example.com",
				"X-Forwarded-Proto", "https", "X-Forwarded-Host", "nucleus.example.com"), legacyCall)
			if r.status != tc.want {
				t.Fatalf("status = %d %s, want %d", r.status, r.body, tc.want)
			}
		})
	}
}

// The SDK's DNS-rebinding protection stays on: a loopback listener refuses a
// foreign Host, even from a page whose Origin agrees with it.
func TestForeignHostOnLoopbackIsRefused(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	r := do(t, e.ts.Client(), "POST", e.ts.URL+"/mcp", "evil.example",
		mcpHeaders(v2025, "Authorization", "Bearer "+raw, "Origin", "http://evil.example"), legacyCall)
	if r.status != 403 || len(e.toolLines()) != 0 {
		t.Fatalf("rebinding = %d %s", r.status, r.body)
	}
}

func TestBodyIsCapped(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{"cursor":"` +
		strings.Repeat("a", 48<<20) + `"}}}`
	if r := e.post("/mcp", mcpHeaders(v2025, "Authorization", "Bearer "+raw), body); r.status != 413 {
		t.Fatalf("oversized = %d", r.status)
	}
}

// No request holds a stream open (no listChanged), so shutdown never waits.
func TestNoLongLivedStreams(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	h := mcpHeaders(v2026, "Authorization", "Bearer "+raw)
	h["Mcp-Method"] = []string{"subscriptions/listen"}
	delete(h, "Mcp-Name")
	start := time.Now()
	r := e.post("/mcp", h, `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true,"promptsListChanged":true,"resourcesListChanged":true},`+
		`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	if r.status != 200 || time.Since(start) > 5*time.Second {
		t.Fatalf("listen = %d after %s: %s", r.status, time.Since(start), r.body)
	}
}

func TestLastUsedAtMostOncePerMinute(t *testing.T) {
	e := newEnv(t)
	id, raw := e.token("t")
	_, idle := e.token("idle")
	ctx := context.Background()
	start := e.now()
	lastUsed := func() *time.Time {
		t.Helper()
		if err := e.sink.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		l, err := e.org.Tokens(ctx, rootActor(), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, tk := range l.Tokens {
			if tk.ID == id {
				return tk.LastUsedAt
			}
		}
		t.Fatal("token missing")
		return nil
	}
	// Refused requests are not uses.
	e.post("/mcp?token="+idle, mcpHeaders(v2025, "Authorization", "Bearer "+idle), legacyCall)
	if lastUsed() != nil || len(e.w.writes) != 0 {
		t.Fatal("used before any call")
	}
	e.callWith(raw)
	if got := lastUsed(); got == nil || !got.Equal(start) {
		t.Fatalf("last used = %v, want %v", got, start)
	}
	// A few seconds later: nothing is written again.
	e.advance(5 * time.Second)
	e.callWith(raw)
	if got := lastUsed(); !got.Equal(start) || len(e.w.writes) != 1 {
		t.Fatalf("last used = %v after %d writes", got, len(e.w.writes))
	}
	e.advance(time.Minute)
	e.callWith(raw)
	if got := lastUsed(); !got.Equal(start.Add(65*time.Second)) || len(e.w.writes) != 2 {
		t.Fatalf("last used = %v after %d writes", got, len(e.w.writes))
	}
	// Two calls before the sink writes are one write.
	e.advance(2 * time.Minute)
	e.callWith(idle)
	e.callWith(idle)
	lastUsed()
	if len(e.w.writes) != 3 || len(e.w.writes[2]) != 1 {
		t.Fatalf("writes = %v", e.w.writes)
	}
}

func TestToolErrors(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	for _, rev := range revisions {
		cs := e.mustConnect(raw, rev, "c")
		for what, c := range map[string]struct {
			args   any
			reason string
		}{
			"bad cursor":       {map[string]any{"cursor": "nonsense"}, "cursor"},
			"long cursor":      {map[string]any{"cursor": strings.Repeat("a", 5000)}, "cursor"},
			"foreign cursor":   {map[string]any{"cursor": "eyJvIjoiMDE5OGM5YTAtMDAwMC03MDAwLTgwMDAtMDAwMDAwMDAwMGFhIn0"}, "cursor"},
			"unknown argument": {map[string]any{"limit": 3}, "arguments"},
			"wrong type":       {map[string]any{"cursor": 7}, "arguments"},
			"not an object":    {[]int{1}, "arguments"},
		} {
			before := len(e.toolLines())
			res := call(t, cs, c.args)
			got := structured[pipeline.Error](t, res)
			if !res.IsError || got.Code != pipeline.CodeValidation || got.Message == "" || got.Details["reason"] != c.reason {
				t.Errorf("%s %s = %v %+v", rev, what, res.IsError, got)
				continue
			}
			var asText pipeline.Error
			if text, ok := res.Content[0].(*sdk.TextContent); !ok || json.Unmarshal([]byte(text.Text), &asText) != nil || asText.Code != got.Code {
				t.Errorf("%s %s content = %+v", rev, what, res.Content)
			}
			lines := e.toolLines()
			if len(lines) != before+1 || lines[before].Outcome != "validation" || lines[before].Error != "" {
				t.Errorf("%s %s lines = %+v", rev, what, lines[before:])
			}
		}
		before := len(e.toolLines())
		if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_delete"}); err == nil {
			t.Errorf("%s: unknown tool ran", rev)
		}
		if lines := e.toolLines(); len(lines) != before+1 || lines[before].Tool != "org_delete" || lines[before].Outcome != "validation" {
			t.Errorf("%s unknown tool lines = %+v", rev, lines[before:])
		}
	}
}

// A panic in a tool is recovered: the client gets an AD-18 error, the log the
// stack, and the server lives.
func TestToolPanicIsRecovered(t *testing.T) {
	e := newEnvWith(t, options{password: rootPassword, noIssues: true})
	e.createOrg("A")
	_, raw := e.token("t")
	for _, rev := range revisions {
		cs := e.mustConnect(raw, rev, "c")
		for range 2 {
			res := call(t, cs, nil)
			got := structured[pipeline.Error](t, res)
			if !res.IsError || got.Code != pipeline.CodeUnavailable || got.Message != "internal error" {
				t.Fatalf("%s = %v %+v", rev, res.IsError, got)
			}
		}
	}
	logs := e.logs.String()
	lines := e.toolLines()
	if !strings.Contains(logs, `"msg":"panic"`) || !strings.Contains(logs, `"stack":`) || len(lines) != 4 || lines[0].Outcome != "unavailable" {
		t.Fatalf("lines = %+v", lines)
	}
}

// A store failure while looking a token up is `unavailable`; its cause goes
// to the log, not to the client.
func TestTokenLookupFailure(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	if r := e.callWith(raw); r.status != 200 {
		t.Fatalf("before = %d %s", r.status, r.body)
	}
	e.exec(`ALTER TABLE access_token RENAME TO access_token_broken`)
	r := e.callWith(raw)
	var body pipeline.Error
	if r.status != 503 || json.Unmarshal([]byte(r.body), &body) != nil || body.Code != pipeline.CodeUnavailable {
		t.Fatalf("broken lookup = %d %s", r.status, r.body)
	}
	if strings.Contains(r.body, "access_token") || strings.Contains(r.body, "no such table") {
		t.Errorf("the cause reached the client: %s", r.body)
	}
	if !strings.Contains(e.logs.String(), `"msg":"mcp: token lookup failed"`) {
		t.Error("the failure is not logged")
	}
}

func TestSetupPending(t *testing.T) {
	e := newEnvWith(t, options{})
	if e.setup == "" {
		t.Fatal("root is already set up")
	}
	unknown, _, _, _ := org.NewTokenSecret()
	for _, h := range [][]string{nil, {"Authorization", "Bearer " + unknown}} {
		r := e.post("/mcp", mcpHeaders(v2025, h...), legacyCall)
		var body pipeline.Error
		if r.status != 503 || json.Unmarshal([]byte(r.body), &body) != nil || body.Code != pipeline.CodeUnavailable {
			t.Fatalf("setup pending = %d %s", r.status, r.body)
		}
	}
	if _, err := e.connect(unknown, v2026, "c"); err == nil {
		t.Fatal("connected before setup")
	}
}

// NFR-8: a token created over HTTP and used on /mcp leaves no secret in
// instance.db, command_results or the logs, and its hash only in
// access_token.token_hash.
func TestSecretIsStoredNowhere(t *testing.T) {
	e := newEnv(t)
	e.createOrg("A")
	jar, _ := cookiejar.New(nil)
	browser := &nethttp.Client{Jar: jar}
	signIn := `{"commandId":"` + uuid.NewV7().String() + `","payload":{"username":"root","password":"` + rootPassword + `"}}`
	r := do(t, browser, "POST", e.ts.URL+"/api/v1/cmd/org.SignIn", "", nil, signIn)
	var session struct {
		Session struct {
			CSRFToken string `json:"csrfToken"`
		} `json:"session"`
	}
	if err := json.Unmarshal([]byte(r.body), &session); err != nil || r.status != 200 {
		t.Fatalf("sign in = %d %s", r.status, r.body)
	}
	command := func(name, payload string) string {
		t.Helper()
		r := do(t, browser, "POST", e.ts.URL+"/api/v1/cmd/"+name, "", map[string][]string{"X-CSRF-Token": {session.Session.CSRFToken}},
			`{"commandId":"`+uuid.NewV7().String()+`","payload":`+payload+`}`)
		if r.status != 200 {
			t.Fatalf("%s = %d %s", name, r.status, r.body)
		}
		return r.body
	}
	id := uuid.NewV7().String()
	var created struct {
		Result struct {
			Token string `json:"token"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(command(org.CmdCreateAccessToken, `{"tokenId":"`+id+`","name":"Claude Code"}`)), &created); err != nil {
		t.Fatal(err)
	}
	raw := created.Result.Token
	if !strings.HasPrefix(raw, "nuc_") {
		t.Fatalf("token = %q", raw)
	}
	for _, rev := range revisions {
		call(t, e.mustConnect(raw, rev, "c"), nil)
	}
	e.post("/mcp?token="+raw, mcpHeaders(v2025, "Authorization", "Bearer "+raw), legacyCall)
	if err := e.sink.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	command(org.CmdRevokeAccessToken, `{"tokenId":"`+id+`"}`)
	isBare401(t, "revoked", e.callWith(raw))

	var hash string
	e.query(pipeline.InstanceFile(), `SELECT token_hash FROM access_token`, &hash)
	var holders []string
	if err := e.m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
		ctx := context.Background()
		columns := [][2]string{}
		rows, err := q.QueryContext(ctx, `SELECT m.name, c.name FROM sqlite_master m, pragma_table_info(m.name) c WHERE m.type = 'table'`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var table, column string
			if err := rows.Scan(&table, &column); err != nil {
				return err
			}
			columns = append(columns, [2]string{table, column})
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, c := range columns {
			var n int
			query := `SELECT count(*) FROM "` + c[0] + `" WHERE instr(CAST("` + c[1] + `" AS TEXT), ?) > 0`
			if err := q.QueryRowContext(ctx, query, hash).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				holders = append(holders, c[0]+"."+c[1])
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(holders, []string{"access_token.token_hash"}) {
		t.Fatalf("the hash is in %v", holders)
	}

	if err := e.m.Close(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(e.dir, "instance.db*"))
	var db []byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		db = append(db, b...)
	}
	if !bytes.Contains(db, []byte(hash)) {
		t.Fatal("instance.db was not read")
	}
	logs := e.logs.String()
	for _, secret := range []string{raw, raw[4:], raw[len(raw)-20:]} {
		if bytes.Contains(db, []byte(secret)) {
			t.Errorf("the secret is in instance.db")
		}
		if strings.Contains(logs, secret) {
			t.Errorf("the secret is in the logs")
		}
	}
	if strings.Contains(logs, hash) || !strings.Contains(logs, `"cmd":"org.CreateAccessToken"`) {
		t.Error("the hash is in the logs, or the dispatch line is missing")
	}
}
