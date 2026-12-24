package http

import (
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

type tokenJSON struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PrefixHint string  `json:"prefixHint"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt"`
	RevokedAt  *string `json:"revokedAt"`
}

type tokenListJSON struct {
	Tokens      []tokenJSON `json:"tokens"`
	ActiveCount int         `json:"activeCount"`
	NextCursor  string      `json:"nextCursor"`
}

func resultOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("command = %d %s", rec.Code, rec.Body)
	}
	return out.Result
}

func (c *client) tokens(query string) tokenListJSON {
	c.s.t.Helper()
	rec := c.do("GET", "/api/v1/tokens"+query, nil, nil)
	var l tokenListJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || rec.Code != 200 {
		c.s.t.Fatalf("tokens = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		c.s.t.Fatal("token list is cacheable")
	}
	return l
}

// tokenClient has root signed in with one access token, Claude Code.
type tokenClient struct {
	*client
	id, raw string // the token's id and secret
	create  map[string]string
}

func newTokenClient(t *testing.T) tokenClient {
	t.Helper()
	c := newServer(t, rootPassword).client()
	c.signIn(rootPassword)
	id := uuid.NewV7().String()
	create := map[string]string{"tokenId": id, "name": "Claude Code"}
	if rec := c.cmdWith(org.CmdCreateAccessToken, create, nil); rec.Code != 403 {
		t.Fatalf("without CSRF = %d %s", rec.Code, rec.Body)
	}
	rec := c.cmd(org.CmdCreateAccessToken, create)
	res := resultOf(t, rec)
	raw, _ := res["token"].(string)
	if len(res) != 3 || res["id"] != id || res["name"] != "Claude Code" || !strings.HasPrefix(raw, "nuc_") || len(raw) != 56 {
		t.Fatalf("create = %v", res)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the secret's response is cacheable")
	}
	return tokenClient{c, id, raw, create}
}

func TestTokenRouteStartsEmpty(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.do("GET", "/api/v1/tokens", nil, nil); rec.Code != 401 || errOf(t, rec).Code != "unauthenticated" {
		t.Fatalf("signed out = %d %s", rec.Code, rec.Body)
	}
	c.signIn(rootPassword)
	if rec := c.do("GET", "/api/v1/tokens", nil, nil); strings.TrimSpace(rec.Body.String()) != `{"tokens":[],"activeCount":0}` {
		t.Fatalf("empty = %s", rec.Body)
	}
}

func TestTokenIsListedWithoutItsSecret(t *testing.T) {
	c := newTokenClient(t)
	id, raw := c.id, c.raw
	l := c.tokens("")
	if l.ActiveCount != 1 || len(l.Tokens) != 1 || l.Tokens[0].ID != id || l.Tokens[0].Name != "Claude Code" ||
		l.Tokens[0].PrefixHint != raw[4:12] || l.Tokens[0].CreatedAt == "" || l.Tokens[0].LastUsedAt != nil || l.Tokens[0].RevokedAt != nil {
		t.Fatalf("list = %+v", l)
	}
	if body := c.do("GET", "/api/v1/tokens", nil, nil).Body.String(); strings.Contains(body, raw) || strings.Contains(strings.ToLower(body), "hash") {
		t.Fatalf("secret listed: %s", body)
	}
	// /api/v1 takes only session cookies.
	bearer := c.s.client().do("GET", "/api/v1/tokens", nil, map[string]string{"Authorization": "Bearer " + raw})
	if bearer.Code != 401 {
		t.Fatalf("bearer on /api/v1 = %d", bearer.Code)
	}
}

func TestTokenNameAndReplay(t *testing.T) {
	c := newTokenClient(t)
	id, create := c.id, c.create
	// A replay (a new command id, the same tokenId) shows no secret.
	res := resultOf(t, c.cmd(org.CmdCreateAccessToken, create))
	if len(res) != 2 || res["id"] != id || res["name"] != "Claude Code" {
		t.Fatalf("replay = %v", res)
	}
	dup := c.cmd(org.CmdCreateAccessToken, map[string]string{"tokenId": uuid.NewV7().String(), "name": "claude code"})
	if e := errOf(t, dup); dup.Code != 409 || e.Code != "conflict" || e.Details["reason"] != "name_taken" {
		t.Fatalf("duplicate = %d %s", dup.Code, dup.Body)
	}
}

func TestTokenPagesAndRevoke(t *testing.T) {
	c := newTokenClient(t)
	id := c.id
	second := uuid.NewV7().String()
	resultOf(t, c.cmd(org.CmdCreateAccessToken, map[string]string{"tokenId": second, "name": "Cursor"}))
	page := c.tokens("?limit=1")
	if len(page.Tokens) != 1 || page.Tokens[0].ID != second || page.NextCursor != second || page.ActiveCount != 2 {
		t.Fatalf("page 1 = %+v", page)
	}
	page = c.tokens("?limit=1&cursor=" + page.NextCursor)
	if len(page.Tokens) != 1 || page.Tokens[0].ID != id || page.NextCursor != "" {
		t.Fatalf("page 2 = %+v", page)
	}
	for _, q := range []string{"?limit=0", "?cursor=x"} {
		if rec := c.do("GET", "/api/v1/tokens"+q, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("%s = %d %s", q, rec.Code, rec.Body)
		}
	}

	resultOf(t, c.cmd(org.CmdRevokeAccessToken, map[string]string{"tokenId": id}))
	resultOf(t, c.cmd(org.CmdRevokeAccessToken, map[string]string{"tokenId": id}))
	l := c.tokens("")
	if l.ActiveCount != 1 || len(l.Tokens) != 2 || l.Tokens[1].RevokedAt == nil || l.Tokens[0].RevokedAt != nil {
		t.Fatalf("after revoke = %+v", l)
	}
	if n := c.s.count(`SELECT count(*) FROM audit_log WHERE kind IN ('access_token_created', 'access_token_revoked')`); n != 3 {
		t.Fatalf("%d token audit rows, want 2 creates and 1 revoke", n)
	}
}

// The adapter owns the secret: whatever hash, hint or session hash a client
// sends, in any spelling, is replaced.
func TestClientCannotChooseTokenOrSessionHashes(t *testing.T) {
	s := newServer(t, rootPassword)
	chosen := strings.Repeat("a", 64)
	c := s.client()
	if rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "root", "password": rootPassword, "sessionhash": chosen, "SESSIONHASH": chosen}, nil); rec.Code != 200 {
		t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	if n := s.count(`SELECT count(*) FROM sessions WHERE session_hash = ?`, chosen); n != 0 {
		t.Fatal("the client chose the session hash")
	}
	res := resultOf(t, c.cmd(org.CmdCreateAccessToken, map[string]string{
		"tokenId": uuid.NewV7().String(), "name": "n",
		"tokenHash": chosen, "tokenhash": chosen, "TokenHash": chosen, "toKenHash": chosen,
		"prefixHint": "AAAAAAAA", "prefixhint": "AAAAAAAA",
	}))
	raw, _ := res["token"].(string)
	if raw == "" {
		t.Fatalf("create = %v", res)
	}
	if s.count(`SELECT count(*) FROM access_token WHERE token_hash = ?`, chosen) != 0 ||
		s.count(`SELECT count(*) FROM access_token WHERE prefix_hint = ?`, raw[4:12]) != 1 {
		t.Fatal("the client chose the hash or hint")
	}
}

// Sign-out ends the caller's own session, whatever session hash it sends.
func TestSignOutIgnoresAClientSessionHash(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	c.signIn(rootPassword)
	old := c.cookies[sessionCookie]
	other := strings.Repeat("b", 64)
	if rec := c.cmd(org.CmdSignOut, map[string]string{"sessionhash": other, "SESSIONHASH": other}); rec.Code != 200 {
		t.Fatalf("sign out = %d %s", rec.Code, rec.Body)
	}
	c.cookies[sessionCookie] = old
	if rec := c.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 401 {
		t.Fatalf("the old cookie still works: %d %s", rec.Code, rec.Body)
	}
}

// /mcp is behind the setup gate; nothing under it, or under /.well-known/,
// falls through to the web app.
func TestMCPMount(t *testing.T) {
	var hits int
	mcp := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) { hits++; w.WriteHeader(204) })
	for _, setupDone := range []bool{false, true} {
		password := ""
		if setupDone {
			password = rootPassword
		}
		s := newServer(t, password)
		h := New(Config{Static: testStatic, Dispatcher: s.d, Org: org.NewReader(sqlite.NewOrgStore(s.m)), MCP: mcp})
		serve := func(method, path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			return rec
		}
		for _, method := range []string{"GET", "POST", "DELETE"} {
			rec := serve(method, "/mcp")
			if setupDone && rec.Code != 204 {
				t.Errorf("%s /mcp = %d %s", method, rec.Code, rec.Body)
			}
			if !setupDone && (rec.Code != 503 || errOf(t, rec).Code != "unavailable") {
				t.Errorf("%s /mcp before setup = %d %s", method, rec.Code, rec.Body)
			}
		}
		for _, p := range []string{"/mcp/", "/mcp/sse", "/.well-known/", "/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server"} {
			for _, method := range []string{"GET", "POST"} {
				if rec := serve(method, p); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
					t.Errorf("%s %s = %d %s", method, p, rec.Code, rec.Body)
				}
			}
		}
	}
	if hits != 3 {
		t.Errorf("the handler ran %d times", hits)
	}
	// Without an MCP handler, /mcp is not the web app either.
	if rec := serve(t, "GET", "/mcp"); rec.Code != 404 {
		t.Errorf("no handler: /mcp = %d %s", rec.Code, rec.Body)
	}
}
