package org_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// testSQL is a test-only port handing out the instance transaction, for rows
// no command can write yet (a second user, a deactivation).
const testSQL = "org_test.sql"

func init() {
	sqlite.RegisterPort(testSQL, func(q sqlite.Querier, _ pipeline.FileRef, _ *sqlite.Manager) any { return q })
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

func (e *env) addUser(name string) access.Actor {
	e.t.Helper()
	id := uuid.NewV7().String()
	e.exec(`INSERT INTO users (user_id, username, username_fold, created_at) VALUES (?, ?, ?, '2026-11-28T00:00:00.000000000Z')`,
		id, name, strings.ToLower(name))
	a := access.UserActor(id)
	a.Name = name
	return a
}

type newToken struct {
	id, raw, hash, hint string
	res                 org.AccessTokenResult
}

// createToken dispatches like the HTTP adapter: the secret is made outside
// and only its hash and hint go into the payload.
func (e *env) createToken(actor access.Actor, id, name string) (newToken, error) {
	e.t.Helper()
	raw, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		e.t.Fatal(err)
	}
	if id == "" {
		id = uuid.NewV7().String()
	}
	out := newToken{id: id, raw: raw, hash: hash, hint: hint}
	b, err := e.dispatch(org.CmdCreateAccessToken,
		map[string]string{"tokenId": id, "name": name, "tokenHash": hash, "prefixHint": hint}, actor)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out.res)
}

func (e *env) mustToken(actor access.Actor, name string) newToken {
	e.t.Helper()
	tk, err := e.createToken(actor, "", name)
	if err != nil {
		e.t.Fatal(err)
	}
	return tk
}

func (e *env) revoke(actor access.Actor, id string) error {
	e.t.Helper()
	_, err := e.dispatch(org.CmdRevokeAccessToken, map[string]string{"tokenId": id}, actor)
	return err
}

func (e *env) audits(kind string) int {
	e.t.Helper()
	return e.count(pipeline.InstanceFile(), `SELECT count(*) FROM audit_log WHERE kind = ?`, kind)
}

// rootUser creates root's password and returns the signed-in root actor.
func rootSignedIn(e *env) access.Actor {
	e.t.Helper()
	if _, err := org.PrepareRoot(context.Background(), e.d, e.store, password, nil); err != nil {
		e.t.Fatal(err)
	}
	a := root
	a.Name = "root"
	return a
}

func TestTokenSecretFormat(t *testing.T) {
	re := regexp.MustCompile(`^nuc_[A-Z2-7]{52}$`)
	seen := map[string]bool{}
	for range 20 {
		raw, hash, hint, err := org.NewTokenSecret()
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(raw))
		if !re.MatchString(raw) || hash != hex.EncodeToString(sum[:]) || hint != raw[4:12] || seen[raw] {
			t.Fatalf("token %q hash %q hint %q", raw, hash, hint)
		}
		seen[raw] = true
	}
}

func TestCreateAccessToken(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	tk := e.mustToken(me, "  Claude Code ")
	if tk.res != (org.AccessTokenResult{ID: tk.id, Name: "Claude Code", Created: true}) {
		t.Fatalf("result = %+v", tk.res)
	}
	if n := e.count(pipeline.InstanceFile(),
		`SELECT count(*) FROM access_token WHERE id = ? AND user_id = ? AND name = 'Claude Code' AND token_hash = ? AND prefix_hint = ?
		   AND revoked_at IS NULL AND last_used_at IS NULL`, tk.id, org.RootUserID, tk.hash, tk.hint); n != 1 {
		t.Fatal("token row missing")
	}
	// Never stored for replay, and the audit row names it without anything
	// derived from the secret.
	if n := e.count(pipeline.InstanceFile(), `SELECT count(*) FROM command_results WHERE name = ?`, org.CmdCreateAccessToken); n != 0 {
		t.Fatal("create stored a result")
	}
	if n := e.count(pipeline.InstanceFile(),
		`SELECT count(*) FROM audit_log WHERE kind = 'access_token_created' AND target_kind = 'access_token' AND target_id = ?
		   AND actor_id = ? AND details LIKE '%"name":"Claude Code"%'`, tk.id, org.RootUserID); n != 1 {
		t.Fatal("audit row missing")
	}
	for _, secret := range []string{tk.raw, tk.hash, tk.hint} {
		if n := e.count(pipeline.InstanceFile(),
			`SELECT count(*) FROM audit_log WHERE instr(COALESCE(details, ''), ?) > 0`, secret); n != 0 {
			t.Errorf("%q in the audit log", secret)
		}
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("%q in the logs", secret)
		}
	}
}

func TestTokenNames(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	first := e.mustToken(me, "Straße")
	// Unique per user among active tokens, ignoring case (full folding).
	for _, dup := range []string{"Straße", "STRASSE", " strasse "} {
		_, err := e.createToken(me, "", dup)
		if code, reason := codeOf(err); code != pipeline.CodeConflict || reason != "name_taken" {
			t.Errorf("%q = %v", dup, err)
		}
	}
	// Composed and decomposed spellings are one name (NFC).
	e.mustToken(me, "Caf\u00e9")
	_, err := e.createToken(me, "", "Cafe\u0301")
	if code, reason := codeOf(err); code != pipeline.CodeConflict || reason != "name_taken" {
		t.Errorf("decomposed duplicate = %v", err)
	}
	// Another user may use it; a revoked name is free again.
	e.mustToken(e.addUser("arjun"), "Straße")
	if err := e.revoke(me, first.id); err != nil {
		t.Fatal(err)
	}
	e.mustToken(me, "strasse")

	for name, want := range map[string]string{
		"":                      "name_empty",
		"   ":                   "name_empty",
		"​":                     "name_empty",
		strings.Repeat("é", 81): "name_long",
		"a\nb":                  "name_control",
	} {
		_, err := e.createToken(me, "", name)
		if code, reason := codeOf(err); code != pipeline.CodeValidation || reason != want {
			t.Errorf("%q = %v, want %s", name, err, want)
		}
	}
	e.mustToken(me, strings.Repeat("é", 80))
	e.mustToken(me, "x")
}

func TestCreateAccessTokenRefusesBadPayloads(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	_, hash, hint, _ := org.NewTokenSecret()
	id := uuid.NewV7().String()
	for name, p := range map[string]map[string]string{
		"token id":   {"tokenId": "nope", "name": "n", "tokenHash": hash, "prefixHint": hint},
		"no hash":    {"tokenId": id, "name": "n", "prefixHint": hint},
		"bad hash":   {"tokenId": id, "name": "n", "tokenHash": "zz", "prefixHint": hint},
		"no hint":    {"tokenId": id, "name": "n", "tokenHash": hash},
		"long hint":  {"tokenId": id, "name": "n", "tokenHash": hash, "prefixHint": hint + "A"},
		"raw secret": {"tokenId": id, "name": "n", "token": "nuc_x", "tokenHash": hash, "prefixHint": hint},
	} {
		_, err := e.dispatch(org.CmdCreateAccessToken, p, me)
		if code, _ := codeOf(err); code != pipeline.CodeValidation {
			t.Errorf("%s = %v", name, err)
		}
	}
	if n := e.count(pipeline.InstanceFile(), `SELECT count(*) FROM access_token`); n != 0 {
		t.Fatalf("%d tokens stored", n)
	}
}

func TestCreateAccessTokenReplay(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	first := e.mustToken(me, "Cursor")
	// The same tokenId, even with another name and secret, creates nothing.
	again, err := e.createToken(me, first.id, "Something else")
	if err != nil || again.res != (org.AccessTokenResult{ID: first.id, Name: "Cursor"}) {
		t.Fatalf("replay = %+v, %v", again.res, err)
	}
	if e.count(pipeline.InstanceFile(), `SELECT count(*) FROM access_token WHERE token_hash = ?`, first.hash) != 1 ||
		e.count(pipeline.InstanceFile(), `SELECT count(*) FROM access_token`) != 1 || e.audits(org.AuditTokenCreated) != 1 {
		t.Fatal("replay changed something")
	}
	// Another user's id is a conflict.
	_, err = e.createToken(e.addUser("arjun"), first.id, "Mine")
	if code, reason := codeOf(err); code != pipeline.CodeConflict || reason != "token_id_taken" {
		t.Fatalf("foreign id = %v", err)
	}
}

func TestRevokeAccessToken(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	other := e.addUser("arjun")
	tk := e.mustToken(me, "Codex")

	for name, c := range map[string]struct {
		actor access.Actor
		id    string
	}{
		"unknown":              {me, uuid.NewV7().String()},
		"not an id":            {me, "nope"},
		"foreign":              {other, tk.id},
		"empty id":             {me, ""},
		"root, another user's": {me, e.mustToken(other, "theirs").id},
	} {
		if code, _ := codeOf(e.revoke(c.actor, c.id)); code != pipeline.CodeNotFound {
			t.Errorf("%s: code = %s", name, code)
		}
	}
	if e.audits(org.AuditTokenRevoked) != 0 {
		t.Fatal("refusals audited")
	}
	// A secret sent as the id by mistake never reaches the log.
	if code, _ := codeOf(e.revoke(me, tk.raw)); code != pipeline.CodeNotFound || strings.Contains(e.logs.String(), tk.raw) {
		t.Errorf("secret as id: code = %s, or it was logged", code)
	}
	if err := e.revoke(me, tk.id); err != nil {
		t.Fatal(err)
	}
	revokedAt := func() (at string) {
		t.Helper()
		if err := e.m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
			return q.QueryRowContext(context.Background(), `SELECT revoked_at FROM access_token WHERE id = ?`, tk.id).Scan(&at)
		}); err != nil {
			t.Fatal(err)
		}
		return at
	}
	first := revokedAt()
	// A repeat succeeds with no second audit row and keeps the first time.
	if err := e.revoke(me, tk.id); err != nil {
		t.Fatal(err)
	}
	if again := revokedAt(); again != first || e.audits(org.AuditTokenRevoked) != 1 {
		t.Fatalf("revoked at %q then %q, audits = %d", first, again, e.audits(org.AuditTokenRevoked))
	}
}

// Token commands and the token list are for signed-in users only: an agent,
// even root's, is refused, and so is a request without a session.
func TestAgentsCannotManageTokens(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	tk := e.mustToken(me, "Claude Code")
	info, ok, err := e.r.Token(context.Background(), tk.raw)
	if err != nil || !ok {
		t.Fatalf("token = %v %v", ok, err)
	}
	agent := info.Actor("claude-code", "")
	if agent.Kind != access.KindAgent || !agent.Root {
		t.Fatalf("agent = %+v", agent)
	}
	_, err = e.createToken(agent, "", "another")
	if code, _ := codeOf(err); code != pipeline.CodeForbidden {
		t.Errorf("agent create = %v", err)
	}
	if code, _ := codeOf(e.revoke(agent, tk.id)); code != pipeline.CodeForbidden {
		t.Errorf("agent revoke code = %s", code)
	}
	_, err = e.r.Tokens(context.Background(), agent, "", 0)
	if code, _ := codeOf(err); code != pipeline.CodeForbidden {
		t.Errorf("agent list = %v", err)
	}
	_, err = e.createToken(access.Anonymous(), "", "anon")
	if code, _ := codeOf(err); code != pipeline.CodeUnauthenticated {
		t.Errorf("anonymous create = %v", err)
	}
	_, err = e.r.Tokens(context.Background(), access.Anonymous(), "", 0)
	if code, _ := codeOf(err); code != pipeline.CodeUnauthenticated {
		t.Errorf("anonymous list = %v", err)
	}
	if e.count(pipeline.InstanceFile(), `SELECT count(*) FROM access_token`) != 1 || e.audits(org.AuditTokenRevoked) != 0 {
		t.Fatal("a refused command wrote")
	}
}

func TestResolveToken(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	ctx := context.Background()
	arjun := e.addUser("arjun")
	mine, theirs := e.mustToken(me, "mine"), e.mustToken(arjun, "theirs")

	got, ok, err := e.r.Token(ctx, theirs.raw)
	if err != nil || !ok || got.UserID != arjun.UserID || got.Username != "arjun" || got.Root || got.ID != theirs.id {
		t.Fatalf("token = %+v %v %v", got, ok, err)
	}
	unknown, _, _, _ := org.NewTokenSecret()
	for name, raw := range map[string]string{
		"unknown": unknown, "empty": "", "prefix only": "nuc_", "short": mine.raw[:len(mine.raw)-1],
		"long": mine.raw + "A", "lowercase": strings.ToLower(mine.raw), "no prefix": mine.raw[4:], "the hash": mine.hash,
	} {
		if _, ok, err := e.r.Token(ctx, raw); ok || err != nil {
			t.Errorf("%s resolved (%v)", name, err)
		}
	}
	// Deactivation and revocation apply to the very next request.
	e.exec(`UPDATE users SET deactivated_at = '2026-11-28T00:00:00.000000000Z' WHERE user_id = ?`, arjun.UserID)
	if _, ok, _ := e.r.Token(ctx, theirs.raw); ok {
		t.Error("a deactivated user's token resolved")
	}
	if _, ok, _ := e.r.Token(ctx, mine.raw); !ok {
		t.Fatal("root's token refused")
	}
	if err := e.revoke(me, mine.id); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := e.r.Token(ctx, mine.raw); ok {
		t.Error("a revoked token resolved")
	}
}

func TestAgentActorLabel(t *testing.T) {
	info := org.TokenInfo{AccessToken: org.AccessToken{UserID: "u", Name: "Claude Code"}, Username: "Vipin"}
	long := strings.Repeat("ñ", 100)
	for client, want := range map[string]string{
		"claude-code":                  "Vipin (claude-code)",
		"":                             "Vipin (Claude Code)",
		"  \t\n ":                      "Vipin (Claude Code)",
		"\x00‮ ":                       "Vipin (Claude Code)",
		" cur\x00sor\r\n‮ ":            "Vipin (cursor)",
		"bad\xffutf8":                  "Vipin (badutf8)",
		long:                           "Vipin (" + strings.Repeat("ñ", 80) + ")",
		strings.Repeat("a", 79) + " b": "Vipin (" + strings.Repeat("a", 79) + ")",
	} {
		a := info.Actor(client, "")
		if a.Label() != want || a.Kind != access.KindAgent || a.UserID != "u" || a.Root {
			t.Errorf("Actor(%q) = %q (%+v), want %q", client, a.Label(), a, want)
		}
	}
}

func TestTokenList(t *testing.T) {
	e := newEnv(t)
	me := rootSignedIn(e)
	ctx := context.Background()
	empty, err := e.r.Tokens(ctx, me, "", 0)
	if b, _ := json.Marshal(empty); err != nil || string(b) != `{"tokens":[],"activeCount":0}` {
		t.Fatalf("empty = %s %v", b, err)
	}
	var made []newToken
	for i := range 5 {
		made = append(made, e.mustToken(me, fmt.Sprintf("t%d", i)))
	}
	e.mustToken(e.addUser("arjun"), "not mine")
	if err := e.revoke(me, made[1].id); err != nil {
		t.Fatal(err)
	}
	var names []string
	cursor := ""
	for pages := 0; ; pages++ {
		l, err := e.r.Tokens(ctx, me, cursor, 2)
		if err != nil || l.ActiveCount != 4 || pages > 3 {
			t.Fatalf("page %d = %+v %v", pages, l, err)
		}
		for _, tk := range l.Tokens {
			names = append(names, tk.Name)
			if (tk.Name == "t1") != (tk.RevokedAt != nil) || tk.LastUsedAt != nil || tk.CreatedAt.IsZero() || len(tk.PrefixHint) != 8 {
				t.Errorf("token = %+v", tk)
			}
		}
		b, _ := json.Marshal(l)
		for _, m := range made {
			if strings.Contains(string(b), m.raw) || strings.Contains(string(b), m.hash) {
				t.Fatalf("secret in the list: %s", b)
			}
		}
		if cursor = l.NextCursor; cursor == "" {
			break
		}
	}
	if got := strings.Join(names, ","); got != "t4,t3,t2,t1,t0" {
		t.Fatalf("order = %s", got)
	}
	_, err = e.r.Tokens(ctx, me, "nonsense", 0)
	if code, reason := codeOf(err); code != pipeline.CodeValidation || reason != "cursor" {
		t.Fatalf("bad cursor = %v", err)
	}
}
