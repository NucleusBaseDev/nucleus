package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	nethttp "net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Who may use /mcp: the Origin check, the token, and where its secret goes.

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
	command := e.browser()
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
	holders := e.columnsHolding(hash)
	if !slices.Equal(holders, []string{"access_token.token_hash"}) {
		t.Fatalf("the hash is in %v", holders)
	}

	if err := e.m.Close(); err != nil {
		t.Fatal(err)
	}
	db := e.instanceBytes()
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

// browser signs root in on the web app, and returns what runs a command there.
func (e *env) browser() func(name, payload string) string {
	e.t.Helper()
	jar, _ := cookiejar.New(nil)
	browser := &nethttp.Client{Jar: jar}
	signIn := `{"commandId":"` + uuid.NewV7().String() + `","payload":{"username":"root","password":"` + rootPassword + `"}}`
	r := do(e.t, browser, "POST", e.ts.URL+"/api/v1/cmd/org.SignIn", "", nil, signIn)
	var session struct {
		Session struct {
			CSRFToken string `json:"csrfToken"`
		} `json:"session"`
	}
	if err := json.Unmarshal([]byte(r.body), &session); err != nil || r.status != 200 {
		e.t.Fatalf("sign in = %d %s", r.status, r.body)
	}
	return func(name, payload string) string {
		e.t.Helper()
		r := do(e.t, browser, "POST", e.ts.URL+"/api/v1/cmd/"+name, "", map[string][]string{"X-CSRF-Token": {session.Session.CSRFToken}},
			`{"commandId":"`+uuid.NewV7().String()+`","payload":`+payload+`}`)
		if r.status != 200 {
			e.t.Fatalf("%s = %d %s", name, r.status, r.body)
		}
		return r.body
	}
}

// columnsHolding are the columns of instance.db, as table.column, with a value
// that contains the text.
func (e *env) columnsHolding(text string) (holders []string) {
	e.t.Helper()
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
			if err := q.QueryRowContext(ctx, query, text).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				holders = append(holders, c[0]+"."+c[1])
			}
		}
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	return holders
}

// instanceBytes is all of instance.db, with its journal files.
func (e *env) instanceBytes() (db []byte) {
	e.t.Helper()
	files, _ := filepath.Glob(filepath.Join(e.dir, "instance.db*"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			e.t.Fatal(err)
		}
		db = append(db, b...)
	}
	return db
}
