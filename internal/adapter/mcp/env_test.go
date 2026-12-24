package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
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
