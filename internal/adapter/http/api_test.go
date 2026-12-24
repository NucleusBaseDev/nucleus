package http

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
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

const rootPassword = "correct horse battery"

type seenRec struct {
	mu   sync.Mutex
	seen []string
}

func (s *seenRec) SessionSeen(hash string, _ time.Time) {
	s.mu.Lock()
	s.seen = append(s.seen, hash)
	s.mu.Unlock()
}

type server struct {
	t     *testing.T
	dir   string
	m     *sqlite.Manager
	d     *pipeline.Dispatcher
	h     nethttp.Handler
	logs  *bytes.Buffer
	token string
	clock time.Time
	seen  *seenRec
}

// newServer is the adapter over a real store and Dispatcher on a fresh data
// dir. With envPassword "" root setup is pending and token holds the setup
// token.
func newServer(t *testing.T, envPassword string) *server {
	t.Helper()
	return newServerWith(t, envPassword, nil)
}

// newServerWith is newServer with a hook that adjusts the Config first.
func newServerWith(t *testing.T, envPassword string, adjust func(*Config)) *server {
	t.Helper()
	dir := t.TempDir()
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	d := pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}}, log)
	st := sqlite.NewOrgStore(m)
	tok, err := org.PrepareRoot(context.Background(), d, st, envPassword, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(org.DiscardSetupToken)
	s := &server{t: t, dir: dir, m: m, d: d, logs: logs, token: tok, clock: time.Now().UTC(), seen: &seenRec{}}
	cfg := Config{
		Logger: log, Static: testStatic, Dispatcher: d, Org: org.NewReader(st), Seen: s.seen,
		KB:       kb.NewReader(sqlite.NewKBStore(m)),
		Issues:   issues.NewReader(sqlite.NewIssuesStore(m), settings.NewReader(sqlite.NewSettingsStore(m))),
		Links:    links.NewReader(sqlite.NewLinksStore(m)),
		Search:   search.NewReader(sqlite.NewSearchStore(m)),
		History:  history.NewReader(sqlite.NewHistoryStore(m)),
		Settings: settings.NewReader(sqlite.NewSettingsStore(m)),
		Now:      func() time.Time { return s.clock },
	}
	if adjust != nil {
		adjust(&cfg)
	}
	s.h = New(cfg)
	return s
}

// client keeps cookies like a browser.
type client struct {
	s       *server
	cookies map[string]*nethttp.Cookie
	csrf    string
	ip      string
	// tls marks requests as having come over TLS.
	tls bool
}

func (s *server) client() *client {
	return &client{s: s, cookies: map[string]*nethttp.Cookie{}, ip: "192.0.2.1"}
}

func (c *client) do(method, path string, body any, hdr map[string]string) *httptest.ResponseRecorder {
	c.s.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = c.ip + ":5555"
	if c.tls {
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
	}
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.s.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.MaxAge < 0 {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
	}
	checkAPIType(c.s.t, req, rec)
	return rec
}

// cmd posts a command with the client's CSRF token.
func (c *client) cmd(name string, payload any) *httptest.ResponseRecorder {
	c.s.t.Helper()
	return c.cmdWith(name, payload, map[string]string{csrfHeader: c.csrf})
}

func (c *client) cmdWith(name string, payload any, hdr map[string]string) *httptest.ResponseRecorder {
	c.s.t.Helper()
	rec := c.do("POST", "/api/v1/cmd/"+name, map[string]any{"commandId": uuid.NewV7().String(), "payload": payload}, hdr)
	if rec.Code == 200 {
		var out struct {
			Session *sessionJSON `json:"session"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if out.Session != nil {
			c.csrf = out.Session.CSRFToken
		}
	}
	return rec
}

func (c *client) session() sessionJSON {
	c.s.t.Helper()
	rec := c.do("GET", "/api/v1/session", nil, nil)
	if rec.Code != 200 {
		c.s.t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
	var s sessionJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	return s
}

type errBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

func errOf(t *testing.T, rec *httptest.ResponseRecorder) errBody {
	t.Helper()
	var e errBody
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Code == "" {
		t.Fatalf("not an AD-18 error: %d %s", rec.Code, rec.Body)
	}
	return e
}

func (s *server) count(q string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.m.Read(context.Background(), pipeline.InstanceFile(), func(qr sqlite.Querier) error {
		return qr.QueryRowContext(context.Background(), q, args...).Scan(&n)
	}); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (c *client) signIn(password string) *httptest.ResponseRecorder {
	return c.cmdWith(org.CmdSignIn, map[string]string{"username": "root", "password": password}, nil)
}

// ---- tests ------------------------------------------------------------------

func TestFirstStartGate(t *testing.T) {
	s := newServer(t, "")
	c := s.client()
	if got := c.session(); !got.SetupRequired || got.User != nil {
		t.Fatalf("session = %+v", got)
	}
	for _, p := range []string{"/api/v1/orgs", "/api/v1/nope"} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 503 || errOf(t, rec).Code != "unavailable" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	if rec := c.signIn(rootPassword); errOf(t, rec).Code != "unavailable" {
		t.Errorf("sign-in before setup = %d %s", rec.Code, rec.Body)
	}
	// /healthz and static assets stay open.
	if rec := c.do("GET", "/healthz", nil, nil); rec.Code != 200 {
		t.Errorf("healthz = %d", rec.Code)
	}
	if rec := c.do("GET", "/assets/app-1.js", nil, nil); rec.Code != 200 {
		t.Errorf("asset = %d", rec.Code)
	}
	if rec := c.do("GET", "/login", nil, nil); rec.Code != 200 {
		t.Errorf("spa = %d", rec.Code)
	}
}

func TestSetupFlow(t *testing.T) {
	s := newServer(t, "")
	c := s.client()
	bad := c.cmdWith(org.CmdSetupRoot, map[string]string{"token": "nope", "password": rootPassword}, nil)
	if e := errOf(t, bad); e.Code != "validation" || e.Details["reason"] != "token_invalid" {
		t.Fatalf("wrong token = %+v", e)
	}
	rec := c.cmdWith(org.CmdSetupRoot, map[string]string{"token": s.token, "password": rootPassword}, nil)
	if rec.Code != 200 {
		t.Fatalf("setup = %d %s", rec.Code, rec.Body)
	}
	ck := c.cookies[sessionCookie]
	if ck == nil || !ck.HttpOnly || ck.SameSite != nethttp.SameSiteLaxMode || ck.Path != "/" || ck.Secure {
		t.Fatalf("cookie = %+v", ck)
	}
	got := c.session()
	if got.SetupRequired || got.User == nil || !got.User.Root || got.CSRFToken != c.csrf || c.csrf == "" {
		t.Fatalf("session after setup = %+v (csrf %q)", got, c.csrf)
	}
	// The token was used: a second setup (any client) is refused.
	again := s.client().cmdWith(org.CmdSetupRoot, map[string]string{"token": s.token, "password": rootPassword}, nil)
	if e := errOf(t, again); e.Code != "validation" || e.Details["reason"] != "token_used" {
		t.Fatalf("reuse = %+v", e)
	}
	// The gate is open now.
	if rec := c.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"orgs":[]`) {
		t.Fatalf("orgs = %d %s", rec.Code, rec.Body)
	}
}

func TestEnvPasswordRefusesSetup(t *testing.T) {
	s := newServer(t, rootPassword)
	if s.token != "" {
		t.Fatal("token made despite NUCLEUS_ROOT_PASSWORD")
	}
	c := s.client()
	if c.session().SetupRequired {
		t.Fatal("setup required")
	}
	if e := errOf(t, c.cmdWith(org.CmdSetupRoot, map[string]string{"token": "x", "password": rootPassword}, nil)); e.Code != "validation" {
		t.Fatalf("setup = %+v", e)
	}
}

// Over TLS the session cookie is Secure and every response carries HSTS.
func TestSecureCookieAndHSTSOverTLS(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	c.tls = true
	rec := c.signIn(rootPassword)
	if rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	if ck := c.cookies[sessionCookie]; ck == nil || !ck.Secure || !ck.HttpOnly {
		t.Fatalf("cookie over TLS = %+v", ck)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("HSTS = %q", got)
	}
	plain := s.client()
	if rec := plain.signIn(rootPassword); rec.Header().Get("Strict-Transport-Security") != "" || plain.cookies[sessionCookie].Secure {
		t.Fatalf("plain HTTP: HSTS %q, cookie %+v", rec.Header().Get("Strict-Transport-Security"), plain.cookies[sessionCookie])
	}
}

func TestSignInOutAndCSRF(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn("wrong password!"); rec.Code != 401 || errOf(t, rec).Code != "unauthenticated" {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "ghost", "password": rootPassword}, nil); errOf(t, rec).Code != "unauthenticated" {
		t.Fatalf("unknown user = %s", rec.Body)
	}
	if len(c.cookies) != 0 {
		t.Fatal("cookie set on failure")
	}
	if n := s.count("SELECT count(*) FROM audit_log WHERE kind = 'sign_in_failed'"); n != 2 {
		t.Fatalf("failed sign-in audits = %d", n)
	}

	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	first := c.cookies[sessionCookie].Value
	orgID := uuid.NewV7().String()
	create := map[string]string{"orgId": orgID, "name": "Vipin's space"}

	// Commands without or with a wrong CSRF token fail before any handler.
	for name, hdr := range map[string]map[string]string{
		"missing": nil,
		"wrong":   {csrfHeader: "x" + c.csrf},
	} {
		rec := c.cmdWith(org.CmdCreateOrg, create, hdr)
		if rec.Code != 403 || errOf(t, rec).Code != "forbidden" {
			t.Fatalf("%s csrf = %d %s", name, rec.Code, rec.Body)
		}
	}
	// Without a session: unauthenticated, even with a token.
	anon := s.client()
	if rec := anon.cmdWith(org.CmdCreateOrg, create, map[string]string{csrfHeader: c.csrf}); rec.Code != 401 {
		t.Fatalf("no session = %d %s", rec.Code, rec.Body)
	}
	if n := s.count("SELECT count(*) FROM org_registry"); n != 0 {
		t.Fatal("a handler ran")
	}
	if n := s.count("SELECT count(*) FROM command_results WHERE name = ?", org.CmdCreateOrg); n != 0 {
		t.Fatal("a refused command stored a result")
	}

	if rec := c.cmd(org.CmdCreateOrg, create); rec.Code != 200 {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/orgs/"+orgID, nil, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "homeFolderId") {
		t.Fatalf("org = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/orgs/"+uuid.NewV7().String(), nil, nil); rec.Code != 404 {
		t.Fatalf("missing org = %d", rec.Code)
	}

	// A fresh session id at every sign-in.
	c2 := s.client()
	c2.signIn(rootPassword)
	if c2.cookies[sessionCookie].Value == first {
		t.Fatal("session id reused")
	}

	// Sign-out deletes the session and clears the cookie.
	if rec := c.cmd(org.CmdSignOut, map[string]any{}); rec.Code != 200 {
		t.Fatalf("sign out = %d %s", rec.Code, rec.Body)
	}
	if _, ok := c.cookies[sessionCookie]; ok {
		t.Fatal("cookie not cleared")
	}
	c.cookies[sessionCookie] = &nethttp.Cookie{Name: sessionCookie, Value: first}
	if rec := c.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 401 {
		t.Fatalf("after sign-out = %d", rec.Code)
	}
	if n := s.count("SELECT count(*) FROM audit_log WHERE kind IN ('sign_in', 'sign_out')"); n != 3 {
		t.Fatalf("sign-in/out audits = %d", n)
	}
	// c2 is unaffected.
	if rec := c2.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 200 {
		t.Fatalf("other session = %d", rec.Code)
	}
}

func TestUnknownCommandIsNotFound(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.cmdWith("kb.Nope", map[string]any{}, nil); rec.Code != 404 {
		t.Fatalf("unknown = %d %s", rec.Code, rec.Body)
	}
}

func TestCrossOriginSignInRefused(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "root", "password": rootPassword}, map[string]string{"Origin": "https://evil.example"})
	if rec.Code != 403 {
		t.Fatalf("cross-origin = %d %s", rec.Code, rec.Body)
	}
	rec = c.cmdWith(org.CmdSignIn, map[string]string{"username": "root", "password": rootPassword}, map[string]string{"Origin": "http://example.com"})
	if rec.Code != 200 { // httptest host is example.com
		t.Fatalf("same origin = %d %s", rec.Code, rec.Body)
	}
}

func TestRateLimit(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	for i := range 5 {
		if rec := c.signIn("wrong password!"); rec.Code != 401 {
			t.Fatalf("failure %d = %d %s", i+1, rec.Code, rec.Body)
		}
	}
	signIns := s.count("SELECT count(*) FROM audit_log WHERE kind IN ('sign_in', 'sign_in_failed')")
	rec := c.signIn(rootPassword) // the 6th attempt, even with the right password
	e := errOf(t, rec)
	if rec.Code != 429 || e.Code != "rate_limited" || e.Details["retryAfterSeconds"] != float64(900) {
		t.Fatalf("6th = %d %+v", rec.Code, e)
	}
	if s.count("SELECT count(*) FROM audit_log WHERE kind IN ('sign_in', 'sign_in_failed')") != signIns {
		t.Fatal("a rate-limited attempt reached the sign-in handler")
	}
	if s.count("SELECT count(*) FROM audit_log WHERE kind = 'sign_in_rate_limited' AND actor_kind = 'anonymous' AND details IS NULL") != 1 {
		t.Fatal("rate-limited attempt not audited")
	}
	// The IP key: another username from the same IP is locked too.
	if rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "other", "password": "x"}, nil); rec.Code != 429 {
		t.Fatalf("same ip = %d", rec.Code)
	}
	// The username key: root from another IP is locked too.
	other := s.client()
	other.ip = "192.0.2.2"
	if rec := other.signIn(rootPassword); rec.Code != 429 {
		t.Fatalf("same user = %d", rec.Code)
	}
	s.clock = s.clock.Add(10 * time.Minute)
	if e := errOf(t, other.signIn(rootPassword)); e.Details["retryAfterSeconds"] != float64(300) {
		t.Fatalf("countdown = %+v", e)
	}
	s.clock = s.clock.Add(5*time.Minute + time.Second)
	if rec := other.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("after the lock = %d %s", rec.Code, rec.Body)
	}
	// Success clears the username key: four new failures do not lock it.
	for range 4 {
		other.signIn("wrong password!")
	}
	if rec := other.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("after success and 4 failures = %d", rec.Code)
	}
}

func TestSessionExpiryAndLastSeen(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	c.signIn(rootPassword)
	start := s.clock
	if rec := c.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if len(s.seen.seen) != 0 {
		t.Fatal("last_seen recorded within the first minute")
	}
	s.clock = start.Add(2 * time.Minute)
	c.do("GET", "/api/v1/orgs", nil, nil)
	if len(s.seen.seen) != 1 {
		t.Fatalf("seen = %v", s.seen.seen)
	}
	s.clock = start.Add(14*24*time.Hour + time.Minute)
	if rec := c.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 401 {
		t.Fatalf("idle session = %d", rec.Code)
	}
	if got := c.session(); got.User != nil {
		t.Fatalf("idle session = %+v", got)
	}
}

// Acceptance: neither the password nor a raw session id is in instance.db,
// and no secret is logged.
func TestNoSecretInInstanceDBOrLogs(t *testing.T) {
	s := newServer(t, "")
	c := s.client()
	c.cmdWith(org.CmdSetupRoot, map[string]string{"token": s.token, "password": rootPassword}, nil)
	raws := []string{c.cookies[sessionCookie].Value}
	c2 := s.client()
	c2.signIn(rootPassword)
	raws = append(raws, c2.cookies[sessionCookie].Value)
	c2.signIn("wrong password!")
	c2.cmd(org.CmdSignOut, map[string]any{})
	_ = s.m.Close()
	var all []byte
	files, _ := filepath.Glob(filepath.Join(s.dir, "instance.db*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		all = append(all, b...)
	}
	logs := s.logs.Bytes()
	for _, secret := range append(raws, rootPassword, "wrong password!", s.token, c.csrf) {
		if bytes.Contains(all, []byte(secret)) {
			t.Errorf("%q found in instance.db", secret)
		}
		if bytes.Contains(logs, []byte(secret)) {
			t.Errorf("%q found in the logs", secret)
		}
	}
	if !bytes.Contains(logs, []byte(`"cmd":"org.SignIn"`)) {
		t.Fatal("dispatch log line missing")
	}
}

func TestConcurrentSignInsCannotPassTheLimit(t *testing.T) {
	s := newServer(t, rootPassword)
	var wg sync.WaitGroup
	codes := make(chan int, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- s.client().signIn("wrong password!").Code
		}()
	}
	wg.Wait()
	close(codes)
	reached := 0
	for c := range codes {
		switch c {
		case 401:
			reached++
		case 429:
		default:
			t.Fatalf("status %d", c)
		}
	}
	if reached > limitFailures {
		t.Fatalf("%d attempts reached the password check, limit %d", reached, limitFailures)
	}
	if n := s.count("SELECT count(*) FROM audit_log WHERE kind = 'sign_in_failed'"); n > limitFailures {
		t.Fatalf("failed sign-ins dispatched = %d", n)
	}
}

func TestSignInNeedsStringUsername(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	for _, p := range []map[string]any{{"password": rootPassword}, {"username": 7, "password": rootPassword}} {
		rec := c.cmdWith(org.CmdSignIn, p, nil)
		if rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Fatalf("%v = %d %s", p, rec.Code, rec.Body)
		}
	}
	if n := s.count("SELECT count(*) FROM audit_log WHERE kind LIKE 'sign_in%'"); n != 0 {
		t.Fatalf("audit rows = %d", n)
	}
}

func TestOversizedBodyIsTooLarge(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	rec := c.cmdWith(org.CmdSignIn, map[string]any{"username": strings.Repeat("x", maxBody+10), "password": "x"}, nil)
	if rec.Code != 413 || errOf(t, rec).Code != "too_large" {
		t.Fatalf("oversized = %d %s", rec.Code, rec.Body)
	}
}

func TestInternalCommandsAreNotRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	c.signIn(rootPassword)
	for _, name := range []string{org.CmdInitRootPassword, org.CmdRecordSignInLimited} {
		if rec := c.cmd(name, map[string]any{}); rec.Code != 404 {
			t.Fatalf("%s = %d", name, rec.Code)
		}
	}
}

// createOrg creates an organization as the signed-in root and returns its
// id, first workspace and Home folder.
func (c *client) createOrg(name string) (orgID, wsID, homeID string) {
	c.s.t.Helper()
	orgID = uuid.NewV7().String()
	rec := c.cmd(org.CmdCreateOrg, map[string]string{"orgId": orgID, "name": name})
	if rec.Code != 200 {
		c.s.t.Fatalf("create org = %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Result org.CreateOrgResult `json:"result"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return orgID, out.Result.Workspaces[0].ID, out.Result.Workspaces[0].HomeFolderID
}

func TestKBRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	folderID, pageID := uuid.NewV7().String(), uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreateFolder, map[string]string{"orgId": orgID, "folderId": folderID, "parentId": home, "name": "Specs"}); rec.Code != 200 {
		t.Fatalf("create folder = %d %s", rec.Code, rec.Body)
	}
	content := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "text", "text": "hello"}},
	}}}
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": folderID, "name": "Spec", "content": content}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}

	rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/tree", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("tree = %d %s", rec.Code, rec.Body)
	}
	var tree struct {
		HomeFolderID string           `json:"homeFolderId"`
		Folders      []map[string]any `json:"folders"`
		Pages        []map[string]any `json:"pages"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tree)
	if tree.HomeFolderID != home || len(tree.Folders) != 2 || len(tree.Pages) != 1 {
		t.Fatalf("tree = %s", rec.Body)
	}
	if _, has := tree.Pages[0]["content"]; has {
		t.Fatal("tree carries page content")
	}

	rec = c.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID, nil, nil)
	var page struct {
		Name            string          `json:"name"`
		Revision        int             `json:"revision"`
		ContentRevision int             `json:"contentRevision"`
		Content         json.RawMessage `json:"content"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if rec.Code != 200 || page.Name != "Spec" || page.Revision != 1 || page.ContentRevision != 1 || !strings.Contains(string(page.Content), "hello") {
		t.Fatalf("page = %d %s", rec.Code, rec.Body)
	}

	// Templates (FR-36): marked pages are listed, with their folder path.
	if rec := c.cmd(kb.CmdSetPageTemplate, map[string]any{"orgId": orgID, "pageId": pageID, "isTemplate": true}); rec.Code != 200 {
		t.Fatalf("set template = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/templates", nil, nil)
	var templates struct {
		Templates []kb.Template `json:"templates"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &templates)
	if rec.Code != 200 || len(templates.Templates) != 1 || templates.Templates[0] != (kb.Template{PageID: pageID, Name: "Spec", FolderID: folderID, FolderPath: "Specs"}) {
		t.Fatalf("templates = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+uuid.NewV7().String()+"/templates", nil, nil); rec.Code != 404 {
		t.Fatalf("templates of an unknown workspace = %d %s", rec.Code, rec.Body)
	}

	// A stale content write is 409 stale_revision carrying the latest content.
	// (It must differ from the stored tree: an identical tree is an own write
	// that already landed, which the server accepts.)
	edited := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "text", "text": "hello from another tab"}},
	}}}
	stale := c.cmd(kb.CmdUpdatePageContent, map[string]any{"orgId": orgID, "pageId": pageID, "baseContentRevision": 0, "content": edited})
	if e := errOf(t, stale); stale.Code != 409 || e.Code != "stale_revision" || e.Details["contentRevision"] != float64(1) || e.Details["content"] == nil {
		t.Fatalf("stale write = %d %s", stale.Code, stale.Body)
	}

	// Another org's ids, unknown ids and no session are refused.
	other, otherWS, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID,
		"/api/v1/o/" + other + "/w/" + wsID + "/tree",
		"/api/v1/o/" + orgID + "/w/" + otherWS + "/tree",
		"/api/v1/o/" + orgID + "/pages/" + uuid.NewV7().String(),
		"/api/v1/o/not-an-id/pages/" + pageID,
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	anon := s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous page read = %d", rec.Code)
	}
}

func TestIssueRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, _ := c.createOrg("Acme")
	projectID := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": projectID, "workspaceId": wsID, "name": "Build", "keyPrefix": "BLD"}); rec.Code != 200 {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": uuid.NewV7().String(), "workspaceId": wsID, "name": "Again", "keyPrefix": "BLD"}); rec.Code != 409 || errOf(t, rec).Details["reason"] != "prefix_taken" {
		t.Fatalf("prefix clash = %d %s", rec.Code, rec.Body)
	}
	for _, title := range []string{"Fix login", "Second", "Third"} {
		rec := c.cmd(issues.CmdCreateIssue, map[string]string{"orgId": orgID, "issueId": uuid.NewV7().String(), "projectId": projectID, "title": title})
		if rec.Code != 200 {
			t.Fatalf("create issue = %d %s", rec.Code, rec.Body)
		}
	}

	rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/projects", nil, nil)
	var projects issues.ProjectList
	_ = json.Unmarshal(rec.Body.Bytes(), &projects)
	if rec.Code != 200 || len(projects.Projects) != 1 || projects.Projects[0].KeyPrefix != "BLD" || projects.Projects[0].OpenCount != 3 {
		t.Fatalf("projects = %d %s", rec.Code, rec.Body)
	}

	rec = c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?limit=2", nil, nil)
	var list issues.IssueList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 2 || list.Issues[0].Key != "BLD-3" || list.NextCursor == "" || len(list.Statuses) != 5 || len(list.Types) != 3 {
		t.Fatalf("issues = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"description"`) {
		t.Fatal("issue list carries descriptions")
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?cursor="+list.NextCursor, nil, nil)
	list = issues.IssueList{}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 1 || list.Issues[0].Key != "BLD-1" || list.NextCursor != "" {
		t.Fatalf("second page = %d %s", rec.Code, rec.Body)
	}

	// Filters, sort and group as query parameters (FR-47).
	rec = c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?status=Todo&status=Done&q=LOGIN&sort=title&dir=asc&group=status&due=none", nil, nil)
	list = issues.IssueList{}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 1 || list.Issues[0].Key != "BLD-1" || len(list.Groups) != 5 || list.Groups[1].Count != 1 {
		t.Fatalf("filtered = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?status=Nope", nil, nil); rec.Code != 400 || errOf(t, rec).Details["reason"] != "status" {
		t.Fatalf("unknown status filter = %d %s", rec.Code, rec.Body)
	}

	rec = c.do("GET", "/api/v1/o/"+orgID+"/issue/bld-1", nil, nil)
	var view issues.IssueView
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if rec.Code != 200 || view.Issue.Key != "BLD-1" || view.Issue.Title != "Fix login" || view.Project.Name != "Build" || view.Issue.Description == nil {
		t.Fatalf("issue = %d %s", rec.Code, rec.Body)
	}

	// An unknown status: 400 validation listing the valid ones.
	bad := c.cmd(issues.CmdSetStatus, map[string]string{"orgId": orgID, "issueId": view.Issue.ID, "statusId": uuid.NewV7().String()})
	if e := errOf(t, bad); bad.Code != 400 || e.Code != "validation" || len(e.Details["valid"].([]any)) != 5 {
		t.Fatalf("bad status = %d %s", bad.Code, bad.Body)
	}

	other, otherWS, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/issue/BLD-1",
		"/api/v1/o/" + other + "/projects/" + projectID + "/issues",
		"/api/v1/o/" + orgID + "/w/" + otherWS + "/projects",
		"/api/v1/o/" + orgID + "/issue/BLD-9",
		"/api/v1/o/" + orgID + "/issue/nonsense",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	for _, p := range []string{
		"/api/v1/o/" + orgID + "/w/" + wsID + "/projects?limit=-1",
		"/api/v1/o/" + orgID + "/w/" + wsID + "/projects?cursor=x",
		"/api/v1/o/" + orgID + "/projects/" + projectID + "/issues?cursor=x",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}

	// Projects page one at a time.
	second := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": second, "workspaceId": wsID, "name": "Ops", "keyPrefix": "OPS"}); rec.Code != 200 {
		t.Fatalf("second project = %d %s", rec.Code, rec.Body)
	}
	var seen []string
	cursor := ""
	for range 3 {
		rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/projects?limit=1&cursor="+cursor, nil, nil)
		var l issues.ProjectList
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		if rec.Code != 200 || len(l.Projects) != 1 {
			t.Fatalf("projects page = %d %s", rec.Code, rec.Body)
		}
		seen = append(seen, l.Projects[0].ID)
		if cursor = l.NextCursor; cursor == "" {
			break
		}
	}
	if strings.Join(seen, ",") != projectID+","+second {
		t.Fatalf("paged projects = %v", seen)
	}
	anon := s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/issue/BLD-1", nil, nil); rec.Code != 401 {
		t.Errorf("anonymous issue read = %d", rec.Code)
	}
}

func TestLinkRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]string{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Squats"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	projectID := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": projectID, "workspaceId": wsID, "name": "Life", "keyPrefix": "LIFE"}); rec.Code != 200 {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body)
	}
	issueID := uuid.NewV7().String()
	desc := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "pageLink", "attrs": map[string]any{"pageId": pageID, "text": "Squats"}}},
	}}}
	if rec := c.cmd(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": issueID, "projectId": projectID, "title": "Workout", "description": desc}); rec.Code != 200 {
		t.Fatalf("create issue = %d %s", rec.Code, rec.Body)
	}

	rec := c.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID+"/backlinks", nil, nil)
	var bl links.Backlinks
	_ = json.Unmarshal(rec.Body.Bytes(), &bl)
	if rec.Code != 200 || len(bl.Issues) != 1 || bl.Issues[0].Key != "LIFE-1" || bl.Issues[0].Status.Name != "Todo" {
		t.Fatalf("backlinks = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/issues/"+issueID+"/links", nil, nil)
	var il links.IssueLinks
	_ = json.Unmarshal(rec.Body.Bytes(), &il)
	if rec.Code != 200 || len(il.Outgoing) != 1 || il.Outgoing[0].Name != "Squats" {
		t.Fatalf("issue links = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/titles", nil, nil)
	var titles links.Titles
	_ = json.Unmarshal(rec.Body.Bytes(), &titles)
	if rec.Code != 200 || len(titles.Pages) != 1 || len(titles.Issues) != 1 || titles.Issues[0].StatusCategory != "unstarted" {
		t.Fatalf("titles = %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmd(links.CmdLinkIssuePage, map[string]string{"orgId": orgID, "linkId": uuid.NewV7().String(), "issueId": issueID, "pageId": pageID}); rec.Code != 200 {
		t.Fatalf("link = %d %s", rec.Code, rec.Body)
	}
	for _, want := range []bool{true, false} {
		rec := c.cmd(links.CmdUnlinkIssuePage, map[string]string{"orgId": orgID, "issueId": issueID, "pageId": pageID})
		var out struct {
			Result links.UnlinkResult `json:"result"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 200 || out.Result.Removed != want {
			t.Fatalf("unlink (want removed=%v) = %d %s", want, rec.Code, rec.Body)
		}
	}

	other, _, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID + "/backlinks",
		"/api/v1/o/" + other + "/issues/" + issueID + "/links",
		"/api/v1/o/" + orgID + "/pages/nonsense/backlinks",
		"/api/v1/o/nonsense/titles",
		"/api/v1/o/" + uuid.NewV7().String() + "/titles",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	anon := s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/titles", nil, nil); rec.Code != 401 {
		t.Errorf("anonymous titles = %d", rec.Code)
	}
}

func TestVersionRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, _, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	base := "/api/v1/o/" + orgID + "/pages/" + pageID + "/versions"
	var list struct {
		Versions []map[string]any `json:"versions"`
	}
	rec := c.do("GET", base, nil, nil)
	if _ = json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != 200 || list.Versions == nil || len(list.Versions) != 0 {
		t.Fatalf("empty list = %d %s", rec.Code, rec.Body)
	}
	save := c.cmd(history.CmdSaveVersion, map[string]any{"orgId": orgID, "itemKind": "page", "itemId": pageID})
	var out struct {
		Result history.Saved `json:"result"`
	}
	if _ = json.Unmarshal(save.Body.Bytes(), &out); save.Code != 200 || out.Result.Version.Number != 1 || out.Result.Version.AuthorLabel != "root" {
		t.Fatalf("save = %d %s", save.Code, save.Body)
	}
	rec = c.do("GET", base, nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Versions) != 1 || list.Versions[0]["number"] != float64(1) || list.Versions[0]["authorLabel"] != "root" {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", base+"/"+out.Result.Version.ID, nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tree"`) || !strings.Contains(rec.Body.String(), `"name":"Spec"`) {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	other, _, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID + "/versions",
		"/api/v1/o/" + other + "/pages/" + pageID + "/versions/" + out.Result.Version.ID,
		"/api/v1/o/" + orgID + "/issues/" + pageID + "/versions",
		base + "/" + uuid.NewV7().String(),
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	if rec := s.client().do("GET", base, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous list = %d", rec.Code)
	}
	if rec := c.do("GET", base+"?cursor=abc", nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
		t.Errorf("bad cursor = %d %s", rec.Code, rec.Body)
	}

	// An agent's write is labelled "User (Client)" (no MCP adapter yet: dispatched directly).
	agent := access.AgentActor(org.RootUserID, "root", "Claude Code")
	agent.Root = true
	rename, _ := json.Marshal(map[string]any{"orgId": orgID, "pageId": pageID, "name": "Spec by agent"})
	if _, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: kb.CmdRenamePage, Payload: rename, Actor: agent}); err != nil {
		t.Fatal(err)
	}
	rec = c.do("GET", base, nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Versions) != 2 || list.Versions[0]["authorLabel"] != "root (Claude Code)" || list.Versions[0]["kind"] != "agent" {
		t.Fatalf("agent list = %s", rec.Body)
	}
}

func TestActivityRoute(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	base := "/api/v1/o/" + orgID + "/w/" + wsID + "/activity"
	var list history.ActivityList
	rec := c.do("GET", base+"?itemKind=page", nil, nil)
	if _ = json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != 200 || len(list.Entries) != 1 ||
		list.Entries[0].ItemID != pageID || list.Entries[0].Action != "create" || list.Entries[0].ActorLabel != "root" {
		t.Fatalf("activity = %d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"?since=yesterday", "?action=delete", "?limit=0", "?cursor=x"} {
		if rec := c.do("GET", base+q, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("GET %s = %d %s", q, rec.Code, rec.Body)
		}
	}
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+uuid.NewV7().String()+"/activity", nil, nil); rec.Code != 404 {
		t.Errorf("unknown workspace = %d", rec.Code)
	}
	if rec := s.client().do("GET", base, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous = %d", rec.Code)
	}
}
