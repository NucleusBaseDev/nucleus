package org_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

type env struct {
	t     *testing.T
	m     *sqlite.Manager
	d     *pipeline.Dispatcher
	store sqlite.OrgStore
	r     *org.Reader
	logs  *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return openEnv(t, t.TempDir())
}

func openEnv(t *testing.T, dir string) *env {
	t.Helper()
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	st := sqlite.NewOrgStore(m)
	d := pipeline.New(m, pipeline.Hooks{Actors: org.NewReader(st), Auditor: sqlite.AuditHook{}}, log)
	t.Cleanup(org.DiscardSetupToken)
	return &env{t: t, m: m, d: d, store: st, r: org.NewReader(st), logs: logs}
}

func (e *env) dispatch(name string, payload any, actor access.Actor) (json.RawMessage, error) {
	e.t.Helper()
	return e.dispatchID(uuid.NewV7().String(), name, payload, actor)
}

// dispatchID dispatches like the HTTP adapter: a password in a sign-in or
// setup payload is taken out and checked or hashed before Dispatch.
func (e *env) dispatchID(id, name string, payload any, actor access.Actor) (json.RawMessage, error) {
	e.t.Helper()
	ctx := context.Background()
	if m, ok := payload.(map[string]string); ok {
		if pw, has := m["password"]; has {
			rest := map[string]string{}
			for k, v := range m {
				if k != "password" {
					rest[k] = v
				}
			}
			payload = rest
			var err error
			switch name {
			case org.CmdSignIn:
				ctx, err = e.r.CheckSignIn(ctx, m["username"], pw)
			case org.CmdChangePassword:
				delete(rest, "currentPassword")
				if ctx, _, err = e.r.CheckPassword(ctx, actor.UserID, m["currentPassword"]); err == nil {
					ctx, err = org.PrepareNewPassword(ctx, pw)
				}
			case org.CmdSetupRoot, org.CmdInitRootPassword, org.CmdCreateUser, org.CmdResetPassword:
				ctx, err = org.PrepareNewPassword(ctx, pw)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	b, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.d.Dispatch(ctx, pipeline.Envelope{CommandID: id, Name: name, Payload: b, Actor: actor})
}

func (e *env) count(file pipeline.FileRef, q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.m.Read(context.Background(), file, func(qr sqlite.Querier) error {
		return qr.QueryRowContext(context.Background(), q, args...).Scan(&n)
	}); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func codeOf(err error) (pipeline.Code, string) {
	var pe *pipeline.Error
	if errors.As(err, &pe) {
		r, _ := pe.Details["reason"].(string)
		return pe.Code, r
	}
	return "", ""
}

func sessionHash(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

var root = access.RootActor(org.RootUserID)

const password = "correct horse battery"

// setUp claims root through the setup token and returns that session's hash.
func (e *env) setUp() string {
	e.t.Helper()
	tok, err := org.PrepareRoot(context.Background(), e.d, e.store, "", nil)
	if err != nil || tok == "" {
		e.t.Fatalf("PrepareRoot = %q, %v", tok, err)
	}
	h := sessionHash("setup")
	if _, err := e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": password, "sessionHash": h}, access.Anonymous()); err != nil {
		e.t.Fatal(err)
	}
	org.DiscardSetupToken()
	return h
}

// ---- passwords ------------------------------------------------------------

func TestArgon2idParameters(t *testing.T) {
	h, err := org.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(h, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" {
		t.Fatalf("PHC = %q", h)
	}
	salt, _ := base64Raw(parts[4])
	key, _ := base64Raw(parts[5])
	if len(salt) != 16 || len(key) != 32 {
		t.Fatalf("salt %d bytes, key %d bytes", len(salt), len(key))
	}
	if !org.VerifyPassword(password, h) || org.VerifyPassword(password+"x", h) || org.VerifyPassword(password, "nope") {
		t.Fatal("VerifyPassword")
	}
	h2, _ := org.HashPassword(password)
	if h2 == h {
		t.Fatal("same salt twice")
	}
	if org.ValidPassword("short") || !org.ValidPassword("twelve chars") || !org.ValidPassword("ééééééééééé1") {
		t.Fatal("ValidPassword: 12 characters, counted as characters")
	}
}

// ---- root setup -------------------------------------------------------------

func TestFirstStartNeedsSetup(t *testing.T) {
	e := newEnv(t)
	if req, err := e.r.SetupRequired(context.Background()); err != nil || !req {
		t.Fatalf("SetupRequired = %v, %v", req, err)
	}
	root, err := e.store.RootUser(context.Background())
	if err != nil || root.Username != "root" || root.PasswordHash != "" || !root.Root {
		t.Fatalf("root = %+v, %v", root, err)
	}
}

func TestSetupTokenAcceptedOnce(t *testing.T) {
	e := newEnv(t)
	tok, err := org.PrepareRoot(context.Background(), e.d, e.store, "", nil)
	if err != nil || len(tok) != 64 {
		t.Fatalf("token %q (want 256-bit hex), %v", tok, err)
	}
	anon := access.Anonymous()
	h := sessionHash("a")

	_, err = e.dispatch(org.CmdSetupRoot, map[string]string{"token": strings.Repeat("0", 64), "password": password, "sessionHash": h}, anon)
	if c, r := codeOf(err); c != pipeline.CodeValidation || r != "token_invalid" {
		t.Fatalf("wrong token: %v", err)
	}
	_, err = e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": "short", "sessionHash": h}, anon)
	if c, r := codeOf(err); c != pipeline.CodeValidation || r != "password_short" {
		t.Fatalf("short password: %v", err)
	}
	res, err := e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": password, "sessionHash": h}, anon)
	if err != nil {
		t.Fatal(err)
	}
	var sr org.SessionResult
	_ = json.Unmarshal(res, &sr)
	if !sr.Authenticated || sr.UserID != org.RootUserID || !sr.Root {
		t.Fatalf("result = %s", res)
	}
	if e.count(pipeline.InstanceFile(), "SELECT count(*) FROM sessions WHERE session_hash = ?", h) != 1 {
		t.Fatal("setup did not create the session")
	}
	// Reuse: refused even before the adapter discards the token.
	_, err = e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": password, "sessionHash": sessionHash("b")}, anon)
	if c, r := codeOf(err); c != pipeline.CodeValidation || r != "token_used" {
		t.Fatalf("reuse: %v", err)
	}
	if req, _ := e.r.SetupRequired(context.Background()); req {
		t.Fatal("still setup required")
	}
	if e.count(pipeline.InstanceFile(), "SELECT count(*) FROM audit_log WHERE kind = 'root_setup' AND actor_kind = 'anonymous'") != 1 {
		t.Fatal("root setup not audited once")
	}
	// Once root has a password, no token is made.
	if tok2, err := org.PrepareRoot(context.Background(), e.d, e.store, "", nil); tok2 != "" || err != nil {
		t.Fatalf("PrepareRoot after setup = %q, %v", tok2, err)
	}
}

func TestEnvRootPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := org.PrepareRoot(ctx, e.d, e.store, "too short", nil); err == nil {
		t.Fatal("short env password accepted")
	}
	tok, err := org.PrepareRoot(ctx, e.d, e.store, password, nil)
	if err != nil || tok != "" {
		t.Fatalf("env password: token %q, %v", tok, err)
	}
	root, _ := e.store.RootUser(ctx)
	if !org.VerifyPassword(password, root.PasswordHash) {
		t.Fatal("root password not set from env")
	}
	// The setup endpoint refuses: root already has a password.
	_, err = e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": password, "sessionHash": sessionHash("a")}, access.Anonymous())
	if c, _ := codeOf(err); c != pipeline.CodeValidation {
		t.Fatalf("setup after env: %v", err)
	}
	// Later starts ignore the env var, warning when it differs.
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	if tok, err := org.PrepareRoot(ctx, e.d, e.store, "another-secret-pw", log); tok != "" || err != nil {
		t.Fatalf("restart: %q, %v", tok, err)
	}
	if !strings.Contains(logs.String(), "ignored") || strings.Contains(logs.String(), "another-secret-pw") {
		t.Fatalf("warning log = %q", logs.String())
	}
	logs.Reset()
	_, _ = org.PrepareRoot(ctx, e.d, e.store, password, log)
	if logs.Len() != 0 {
		t.Fatalf("warned for the same password: %q", logs.String())
	}
	root2, _ := e.store.RootUser(ctx)
	if root2.PasswordHash != root.PasswordHash {
		t.Fatal("env var changed an existing password")
	}
}

func TestInitRootPasswordIsRootOnly(t *testing.T) {
	e := newEnv(t)
	_, err := e.dispatch(org.CmdInitRootPassword, map[string]string{"password": password}, access.Anonymous())
	if c, _ := codeOf(err); c != pipeline.CodeUnauthenticated {
		t.Fatalf("anonymous: %v", err)
	}
	_, err = e.dispatch(org.CmdInitRootPassword, map[string]string{"password": password}, access.UserActor("u"))
	if c, _ := codeOf(err); c != pipeline.CodeNotFound && c != pipeline.CodeForbidden {
		t.Fatalf("non-root: %v", err)
	}
}

// ---- sign-in and sign-out ---------------------------------------------------

func TestSignIn(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	anon := access.Anonymous()
	sign := func(user, pw, h string) org.SessionResult {
		t.Helper()
		res, err := e.dispatch(org.CmdSignIn, map[string]string{"username": user, "password": pw, "sessionHash": h}, anon)
		if err != nil {
			t.Fatalf("sign in %s: %v", user, err)
		}
		var sr org.SessionResult
		_ = json.Unmarshal(res, &sr)
		return sr
	}
	if sr := sign(" Root ", password, sessionHash("s1")); !sr.Authenticated || sr.UserID != org.RootUserID {
		t.Fatalf("right password = %+v", sr)
	}
	if sr := sign("root", "wrong password!", sessionHash("s2")); sr.Authenticated {
		t.Fatal("wrong password accepted")
	}
	if sr := sign("nobody", password, sessionHash("s3")); sr.Authenticated {
		t.Fatal("unknown user accepted")
	}
	inst := pipeline.InstanceFile()
	if n := e.count(inst, "SELECT count(*) FROM sessions"); n != 2 { // setup + s1
		t.Fatalf("sessions = %d, want 2", n)
	}
	if n := e.count(inst, "SELECT count(*) FROM audit_log WHERE kind = 'sign_in' AND actor_kind = 'anonymous'"); n != 1 {
		t.Fatalf("sign_in audits = %d", n)
	}
	if n := e.count(inst, "SELECT count(*) FROM audit_log WHERE kind = 'sign_in_failed'"); n != 2 {
		t.Fatalf("sign_in_failed audits = %d", n)
	}
	// A fresh session id at every sign-in: the same hash twice is refused.
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "root", "password": password, "sessionHash": sessionHash("s1")}, anon); err == nil {
		t.Fatal("reused session hash accepted")
	}
	// Bad session hash shape.
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "root", "password": password, "sessionHash": "x"}, anon); err == nil {
		t.Fatal("bad session hash accepted")
	}
}

// Unknown users and wrong passwords cost one argon2id derivation, like a
// right password. Measure all three together so a burst of CI load can't
// slow a whole block of samples for just one path.
func TestSignInCostsTheSameForUnknownUsers(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	e := newEnv(t)
	e.setUp()
	org.WarmUp() // Match server startup even when this test runs alone.
	paths := []struct {
		name, user, password string
		best                 time.Duration
	}{
		{name: "right password", user: "root", password: password},
		{name: "wrong password", user: "root", password: "wrong password!"},
		{name: "unknown user", user: "nobody", password: password},
	}
	for round := range 15 {
		// Give every path equal turns in each position.
		for i := range paths {
			path := &paths[(round+i)%len(paths)]
			payload := map[string]string{
				"username":    path.user,
				"password":    path.password,
				"sessionHash": sessionHash(uuid.NewV7().String()),
			}
			start := time.Now()
			_, err := e.dispatch(org.CmdSignIn, payload, access.Anonymous())
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("%s: %v", path.name, err)
			}
			if round == 0 || elapsed < path.best {
				path.best = elapsed
			}
		}
	}
	// Scheduling delays add time. Compare the fastest samples for every
	// pair, including the two failures directly.
	for i, path := range paths {
		for _, other := range paths[:i] {
			if ratio := float64(path.best) / float64(other.best); ratio < 0.5 || ratio > 2 {
				t.Errorf("%s took %v, %s %v (ratio %.3f)", path.name, path.best, other.name, other.best, ratio)
			}
		}
	}
}

func TestSignOutDeletesOnlyOwnSession(t *testing.T) {
	e := newEnv(t)
	h := e.setUp()
	inst := pipeline.InstanceFile()
	// Another user's actor cannot delete root's session.
	if _, err := e.dispatch(org.CmdSignOut, map[string]string{"sessionHash": h}, access.UserActor("someone")); err != nil {
		t.Fatal(err)
	}
	if e.count(inst, "SELECT count(*) FROM sessions WHERE session_hash = ?", h) != 1 {
		t.Fatal("deleted another user's session")
	}
	if _, err := e.dispatch(org.CmdSignOut, map[string]string{"sessionHash": h}, root); err != nil {
		t.Fatal(err)
	}
	if e.count(inst, "SELECT count(*) FROM sessions WHERE session_hash = ?", h) != 0 {
		t.Fatal("session not deleted")
	}
	if _, ok, _ := e.r.Session(context.Background(), h, time.Now()); ok {
		t.Fatal("deleted session still valid")
	}
	if e.count(inst, "SELECT count(*) FROM audit_log WHERE kind = 'sign_out' AND actor_id = ?", org.RootUserID) != 1 {
		t.Fatal("sign-out not audited")
	}
}

func TestSessionExpiry(t *testing.T) {
	e := newEnv(t)
	h := e.setUp()
	ctx := context.Background()
	s, ok, err := e.r.Session(ctx, h, time.Now())
	if err != nil || !ok {
		t.Fatalf("fresh session: %v %v", ok, err)
	}
	base := s.CreatedAt
	cases := []struct {
		name     string
		lastSeen time.Time
		at       time.Time
		valid    bool
	}{
		{"idle 13 days", base, base.Add(13 * 24 * time.Hour), true},
		{"idle over 14 days", base, base.Add(14*24*time.Hour + time.Second), false},
		{"used daily, 29 days old", base.Add(28 * 24 * time.Hour), base.Add(29 * 24 * time.Hour), true},
		{"used daily, over 30 days old", base.Add(29 * 24 * time.Hour), base.Add(30*24*time.Hour + time.Second), false},
	}
	for _, c := range cases {
		si := s
		si.LastSeenAt = c.lastSeen
		if got := si.Valid(c.at); got != c.valid {
			t.Errorf("%s: Valid = %v", c.name, got)
		}
	}
	if _, ok, _ := e.r.Session(ctx, h, base.Add(15*24*time.Hour)); ok {
		t.Fatal("Reader accepted an idle session")
	}
	// The side-effect writer moves last_seen forward only.
	later := base.Add(10 * 24 * time.Hour)
	if err := e.m.TouchSessions(ctx, map[string]time.Time{h: later}); err != nil {
		t.Fatal(err)
	}
	if err := e.m.TouchSessions(ctx, map[string]time.Time{h: base}); err != nil {
		t.Fatal(err)
	}
	s2, ok, _ := e.r.Session(ctx, h, base.Add(20*24*time.Hour))
	if !ok || !s2.LastSeenAt.Equal(later) {
		t.Fatalf("after touch: ok %v last seen %v, want %v", ok, s2.LastSeenAt, later)
	}
}

// ---- organizations ----------------------------------------------------------

func TestCreateOrg(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	res, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "  Vipin's space "}, root)
	if err != nil {
		t.Fatal(err)
	}
	var cr org.CreateOrgResult
	_ = json.Unmarshal(res, &cr)
	if cr.OrgID != id || cr.Name != "Vipin's space" || len(cr.Workspaces) != 1 {
		t.Fatalf("result = %s", res)
	}
	w := cr.Workspaces[0]
	if w.Name != "Vipin's space" || !w.KBEnabled || w.KBID == "" || w.HomeFolderID == "" {
		t.Fatalf("workspace = %+v", w)
	}
	of := pipeline.OrgFile(id)
	if e.count(of, "SELECT count(*) FROM folder WHERE folder_id = ? AND is_home = 1 AND name = 'Home' AND parent_id IS NULL AND org_id = ?", w.HomeFolderID, id) != 1 {
		t.Fatal("no Home folder")
	}
	if e.count(pipeline.InstanceFile(), "SELECT count(*) FROM org_registry WHERE org_id = ? AND name_fold = ?", id, "vipin's space") != 1 {
		t.Fatal("no registry row")
	}
	if _, err := os.Stat(filepath.Join(e.m.Dir(), "orgs", id, "files")); err != nil {
		t.Fatalf("files dir: %v", err)
	}

	// The same id again returns that entity; nothing new is created.
	again, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Other"}, root)
	if err != nil || !strings.Contains(string(again), w.ID) {
		t.Fatalf("same id: %s, %v", again, err)
	}
	if e.count(of, "SELECT count(*) FROM workspace") != 1 {
		t.Fatal("second workspace")
	}

	for name, want := range map[string]string{"VIPIN'S SPACE": "name_taken", "   ": "name_empty", strings.Repeat("x", 81): "name_long"} {
		_, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": uuid.NewV7().String(), "name": name}, root)
		if c, r := codeOf(err); c != pipeline.CodeValidation || r != want {
			t.Errorf("name %q: %v, want %s", name, err, want)
		}
	}
	// A rejected name leaves no org file behind.
	entries, _ := os.ReadDir(filepath.Join(e.m.Dir(), "orgs"))
	dbs := 0
	for _, en := range entries {
		if strings.HasSuffix(en.Name(), ".db") {
			dbs++
		}
	}
	if dbs != 1 {
		t.Fatalf("org files = %d, want 1", dbs)
	}
	if _, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": "not-a-uuid", "name": "X"}, root); err == nil {
		t.Fatal("bad org id accepted")
	}
	if _, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": uuid.NewV7().String(), "name": "X"}, access.UserActor("u")); err == nil {
		t.Fatal("non-root created an org")
	}

	// Reads filter by access: root sees it, a user without grants does not.
	orgs, _ := e.r.Orgs(context.Background(), root)
	if len(orgs) != 1 || orgs[0].ID != id {
		t.Fatalf("root orgs = %+v", orgs)
	}
	if orgs, _ := e.r.Orgs(context.Background(), access.UserActor("u")); len(orgs) != 0 {
		t.Fatalf("user orgs = %+v", orgs)
	}
	if _, ok, _ := e.r.Org(context.Background(), access.UserActor("u"), id); ok {
		t.Fatal("user read the org")
	}
}

func TestSetOrgMode(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	if _, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Mode"}, root); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"team", "solo"} {
		if _, err := e.dispatch(org.CmdSetOrgMode, map[string]string{"orgId": id, "mode": m}, root); err != nil {
			t.Fatal(err)
		}
		d, ok, _ := e.r.Org(context.Background(), root, id)
		if !ok || d.Mode != m {
			t.Fatalf("mode = %+v", d)
		}
	}
	if _, err := e.dispatch(org.CmdSetOrgMode, map[string]string{"orgId": id, "mode": "crowd"}, root); err == nil {
		t.Fatal("bad mode accepted")
	}
	if _, err := e.dispatch(org.CmdSetOrgMode, map[string]string{"orgId": uuid.NewV7().String(), "mode": "solo"}, root); err == nil {
		t.Fatal("missing org accepted")
	}
}

// AD-2: a crash between the org file and the registry row leaves an orphan
// file; restart quarantines it and a retry with the same commandId succeeds.
func TestCrashMidCreateIsQuarantinedAndRetried(t *testing.T) {
	dir := t.TempDir()
	e := openEnv(t, dir)
	e.setUp()
	id := uuid.NewV7().String()
	cmdID := uuid.NewV7().String()

	// Step one ran (the org file is seeded), then the process died before
	// the instance transaction committed: run the failing command so its
	// instance transaction rolls back after the org file was written.
	failing := map[string]string{"orgId": id, "name": "Crash"}
	if err := seedOnly(e, id); err != nil {
		t.Fatal(err)
	}
	if e.count(pipeline.InstanceFile(), "SELECT count(*) FROM org_registry") != 0 {
		t.Fatal("registry row written")
	}
	_ = e.m.Close()

	e2 := openEnv(t, dir)
	moved, err := e2.m.QuarantineOrphans(context.Background())
	if err != nil || len(moved) != 1 || moved[0] != id {
		t.Fatalf("quarantined %v, %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "orgs", id+".db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan still in orgs/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "orgs", id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan files dir still in orgs/: %v", err)
	}
	if fd, _ := filepath.Glob(filepath.Join(dir, "quarantine", id+"-*", "files-dir")); len(fd) != 1 {
		t.Fatalf("quarantined files dir = %v", fd)
	}
	q, _ := filepath.Glob(filepath.Join(dir, "quarantine", id+"-*", id+".db"))
	if len(q) != 1 {
		t.Fatalf("quarantine contents = %v", q)
	}
	res, err := e2.dispatchID(cmdID, org.CmdCreateOrg, failing, root)
	if err != nil || !strings.Contains(string(res), id) {
		t.Fatalf("retry: %s, %v", res, err)
	}
	if e2.count(pipeline.OrgFile(id), "SELECT count(*) FROM workspace") != 1 {
		t.Fatal("retry did not seed the org file")
	}
	// A registered org is never quarantined.
	if moved, _ := e2.m.QuarantineOrphans(context.Background()); len(moved) != 0 {
		t.Fatalf("quarantined a registered org: %v", moved)
	}
	// And the replay of that command id returns the stored result.
	again, err := e2.dispatchID(cmdID, org.CmdCreateOrg, failing, root)
	if err != nil || string(again) != string(res) {
		t.Fatalf("replay = %s, %v", again, err)
	}
}

// seedOnly runs the org-file step of create org (AD-2 step one) and rolls
// the instance transaction back, as a crash before the registry row would.
func seedOnly(e *env, id string) error {
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return tx.Port(org.PortInstance).(org.InstancePort).SeedOrgFile(ctx, id, func(f org.OrgFilePort) error {
		if err := f.InsertOrg(ctx, org.Org{ID: id, Name: "Crash", CreatedBy: org.RootUserID, CreatedAt: time.Now()}); err != nil {
			return err
		}
		return f.InsertWorkspace(ctx, org.Workspace{
			ID: uuid.NewV7().String(), Name: "Crash", KBEnabled: true,
			KBID: uuid.NewV7().String(), HomeFolderID: uuid.NewV7().String(),
			CreatedBy: org.RootUserID, CreatedAt: time.Now(),
		})
	})
}

// ---- secrets ----------------------------------------------------------------

// Neither passwords nor setup tokens reach command_results, the audit log or
// the Dispatch log.
func TestNoSecretStored(t *testing.T) {
	dir := t.TempDir()
	e := openEnv(t, dir)
	tok, _ := org.PrepareRoot(context.Background(), e.d, e.store, "", nil)
	anon := access.Anonymous()
	if _, err := e.dispatch(org.CmdSetupRoot, map[string]string{"token": tok, "password": password, "sessionHash": sessionHash("x")}, anon); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "root", "password": password, "sessionHash": sessionHash("y")}, anon); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "root", "password": "wrong but long", "sessionHash": sessionHash("z")}, anon); err != nil {
		t.Fatal(err)
	}
	// A password pasted into the username field is not recorded either.
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "pasted secret pw", "password": "x", "sessionHash": sessionHash("w")}, anon); err != nil {
		t.Fatal(err)
	}
	inst := pipeline.InstanceFile()
	if n := e.count(inst, "SELECT count(*) FROM command_results WHERE name IN (?, ?)", org.CmdSignIn, org.CmdSetupRoot); n != 0 {
		t.Fatalf("sign-in/setup stored %d results", n)
	}
	if n := e.count(inst, "SELECT count(*) FROM audit_log WHERE kind = 'sign_in_failed' AND details IS NULL"); n != 1 {
		t.Fatalf("unknown-user failure details = %d rows without details, want 1", n)
	}
	_ = e.m.Close()
	var all []byte
	files, _ := filepath.Glob(filepath.Join(dir, "instance.db*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		all = append(all, b...)
	}
	all = append(all, e.logs.Bytes()...)
	for _, secret := range []string{password, "wrong but long", "pasted secret pw", tok} {
		sum := sha256.Sum256([]byte(secret))
		for _, form := range []string{secret, hex.EncodeToString(sum[:])} {
			if bytes.Contains(all, []byte(form)) {
				t.Errorf("%q (or its SHA-256) found in instance.db or logs", secret)
			}
		}
	}
}

func TestExpiredSessionsDeleted(t *testing.T) {
	e := newEnv(t)
	h := e.setUp()
	ctx := context.Background()
	inst := pipeline.InstanceFile()
	// Idle 15 days: deleted when the user next signs in.
	if err := e.m.TouchSessions(ctx, map[string]time.Time{h: time.Now()}); err != nil {
		t.Fatal(err)
	}
	old := sessionHash("old")
	tx, _ := e.m.Begin(ctx, inst)
	_ = tx.Port(org.PortInstance).(org.InstancePort).InsertSession(ctx, org.Session{
		Hash: old, UserID: org.RootUserID, CreatedAt: time.Now().Add(-20 * 24 * time.Hour), LastSeenAt: time.Now().Add(-15 * 24 * time.Hour),
	})
	_ = tx.Commit()
	if _, err := e.dispatch(org.CmdSignIn, map[string]string{"username": "root", "password": password, "sessionHash": sessionHash("new")}, access.Anonymous()); err != nil {
		t.Fatal(err)
	}
	if e.count(inst, "SELECT count(*) FROM sessions WHERE session_hash = ?", old) != 0 {
		t.Fatal("idle session survived sign-in")
	}
	if e.count(inst, "SELECT count(*) FROM sessions WHERE session_hash = ?", h) != 1 {
		t.Fatal("live session deleted")
	}
	// At startup, every expired session goes: 31 days on, all of them.
	n, err := e.m.DeleteExpiredSessions(ctx, time.Now().Add(31*24*time.Hour))
	if err != nil || n != 2 || e.count(inst, "SELECT count(*) FROM sessions") != 0 {
		t.Fatalf("startup delete = %d, %v", n, err)
	}
}

func TestInitRootPasswordAlreadySet(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	_, err := e.dispatch(org.CmdInitRootPassword, map[string]string{"password": password}, root)
	if c, r := codeOf(err); c != pipeline.CodeValidation || r != "already_set" {
		t.Fatalf("err = %v", err)
	}
}

// seedWithoutWorkspace writes an org file with only the org row named name,
// optionally followed by its registry row.
func seedWithoutWorkspace(e *env, id, name string, register bool) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	p := tx.Port(org.PortInstance).(org.InstancePort)
	if err := p.SeedOrgFile(ctx, id, func(f org.OrgFilePort) error {
		return f.InsertOrg(ctx, org.Org{ID: id, Name: name, CreatedBy: org.RootUserID, CreatedAt: time.Now()})
	}); err != nil {
		e.t.Fatal(err)
	}
	if register {
		if err := p.InsertRegistry(ctx, org.RegistryOrg{ID: id, Name: name, NameFold: strings.ToLower(name), Status: "active", CreatedBy: org.RootUserID, CreatedAt: time.Now()}); err != nil {
			e.t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestCreateOrgWithRegisteredIDDoesNotSeed(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	seedWithoutWorkspace(e, id, "Registered", true)
	res, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Other"}, root)
	if err != nil {
		t.Fatal(err)
	}
	var cr org.CreateOrgResult
	_ = json.Unmarshal(res, &cr)
	if cr.Name != "Registered" || len(cr.Workspaces) != 0 {
		t.Fatalf("result = %s", res)
	}
	if e.count(pipeline.OrgFile(id), "SELECT count(*) FROM workspace") != 0 {
		t.Fatal("seeded again")
	}
}

func TestCreateOrgRetryKeepsSeededName(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	seedWithoutWorkspace(e, id, "First try", false) // registry insert never happened
	res, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Second try"}, root)
	if err != nil {
		t.Fatal(err)
	}
	var cr org.CreateOrgResult
	_ = json.Unmarshal(res, &cr)
	if cr.Name != "First try" || len(cr.Workspaces) != 1 {
		t.Fatalf("result = %s", res)
	}
	if e.count(pipeline.InstanceFile(), "SELECT count(*) FROM org_registry WHERE org_id = ? AND name = 'First try' AND name_fold = 'first try'", id) != 1 {
		t.Fatal("registry name differs from the org file")
	}
}

func TestSetOrgModeBumpsRevisionAndNeedsRegistry(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	if _, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Rev"}, root); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispatch(org.CmdSetOrgMode, map[string]string{"orgId": id, "mode": "solo"}, root); err != nil {
		t.Fatal(err)
	}
	if e.count(pipeline.OrgFile(id), "SELECT revision FROM org") != 2 {
		t.Fatal("revision not bumped")
	}
	orphan := uuid.NewV7().String()
	seedWithoutWorkspace(e, orphan, "Orphan", false)
	_, err := e.dispatch(org.CmdSetOrgMode, map[string]string{"orgId": orphan, "mode": "solo"}, root)
	if c, _ := codeOf(err); c != pipeline.CodeNotFound {
		t.Fatalf("unregistered org: %v", err)
	}
}

func base64Raw(s string) ([]byte, error) { return base64.RawStdEncoding.DecodeString(s) }

// FR-14 (BEN-35): an organization admin adds workspaces; names are unique in
// the organization, the KB inherits off, a repeat with the same id returns
// it, and the create is audited.
func TestCreateWorkspace(t *testing.T) {
	e := newEnv(t)
	e.setUp()
	id := uuid.NewV7().String()
	if _, err := e.dispatch(org.CmdCreateOrg, map[string]string{"orgId": id, "name": "Spaces"}, root); err != nil {
		t.Fatal(err)
	}
	wsID := uuid.NewV7().String()
	out, err := e.dispatch(org.CmdCreateWorkspace, map[string]string{"orgId": id, "workspaceId": wsID, "name": " Design "}, root)
	if err != nil {
		t.Fatal(err)
	}
	var w org.Workspace
	if err := json.Unmarshal(out, &w); err != nil || w.ID != wsID || w.Name != "Design" || w.KBEnabled || w.HomeFolderID == "" {
		t.Fatalf("created %+v, %v", w, err)
	}
	if again, err := e.dispatch(org.CmdCreateWorkspace, map[string]string{"orgId": id, "workspaceId": wsID, "name": "Design"}, root); err != nil || !strings.Contains(string(again), wsID) {
		t.Fatalf("repeat = %s, %v", again, err)
	}
	for name, reason := range map[string]string{"design": "name_taken", "Spaces": "name_taken", "  ": "name_empty", strings.Repeat("x", 81): "name_long"} {
		_, err := e.dispatch(org.CmdCreateWorkspace, map[string]string{"orgId": id, "workspaceId": uuid.NewV7().String(), "name": name}, root)
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != reason {
			t.Fatalf("%q: %v", name, err)
		}
	}
	d, ok, _ := e.r.Org(context.Background(), root, id)
	if !ok || len(d.Workspaces) != 2 || d.Workspaces[1].ID != wsID || !d.Workspaces[0].KBEnabled {
		t.Fatalf("org = %+v", d)
	}
	// One row per dispatched create, the repeat included (as org.CreateOrg).
	if n := e.audits(org.AuditWorkspaceCreated); n != 2 {
		t.Fatalf("audit rows = %d", n)
	}
	// Someone without a role on the organization is refused as not found.
	u := e.addUser("outsider")
	_, err = e.dispatch(org.CmdCreateWorkspace, map[string]string{"orgId": id, "workspaceId": uuid.NewV7().String(), "name": "Mine"}, u)
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeNotFound {
		t.Fatalf("outsider: %v", err)
	}
}
