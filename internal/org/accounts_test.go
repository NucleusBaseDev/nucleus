package org_test

import (
	"context"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"uuid"
)

const firstPassword = "a long enough password"

func (w *world) signIn(username, password, seed string) (string, error) {
	w.t.Helper()
	h := sessionHash(seed)
	b, err := w.dispatch(org.CmdSignIn, map[string]string{"username": username, "password": password, "sessionHash": h}, access.Anonymous())
	if err != nil {
		return "", err
	}
	var sr org.SessionResult
	w.decode(b, &sr)
	if !sr.Authenticated {
		return "", pipeline.Errorf(pipeline.CodeUnauthenticated, "not signed in")
	}
	return h, nil
}

func (w *world) sessions(userID string) int {
	return w.count(pipeline.InstanceFile(), "SELECT count(*) FROM sessions WHERE user_id = ?", userID)
}

func (w *world) audits(kind string) int {
	return w.count(pipeline.InstanceFile(), "SELECT count(*) FROM audit_log WHERE kind = ?", kind)
}

func TestChangePassword(t *testing.T) {
	w := newWorld(t)
	u := w.user("changer")
	keep, err := w.signIn("changer", firstPassword, "keep")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.signIn("changer", firstPassword, "other"); err != nil {
		t.Fatal(err)
	}
	a := w.actor(u)
	const next = "the second long password"

	_, err = w.dispatch(org.CmdChangePassword, map[string]string{"sessionHash": keep, "currentPassword": "wrong password here", "password": next}, a)
	if code, reason := codeOf(err); code != pipeline.CodeValidation || reason != "current_password" {
		t.Fatalf("wrong current password: %v", err)
	}
	_, err = w.dispatch(org.CmdChangePassword, map[string]string{"sessionHash": keep, "currentPassword": firstPassword, "password": "short"}, a)
	wantCode(t, "weak password", err, pipeline.CodeValidation)

	// An agent never changes its user's password (not offered through MCP).
	agent, err := w.r.ActorFor(context.Background(), u, access.KindAgent, "Client")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.dispatch(org.CmdChangePassword, map[string]string{"sessionHash": keep, "currentPassword": firstPassword, "password": next}, agent)
	wantCode(t, "agent", err, pipeline.CodeForbidden)

	var res org.PasswordResult
	w.decode(w.must(a, org.CmdChangePassword, map[string]string{"sessionHash": keep, "currentPassword": firstPassword, "password": next}), &res)
	if res.SessionsEnded != 1 {
		t.Fatalf("sessions ended = %d, want 1", res.SessionsEnded)
	}
	if n := w.count(pipeline.InstanceFile(), "SELECT count(*) FROM sessions WHERE user_id = ? AND session_hash = ?", u, keep); n != 1 || w.sessions(u) != 1 {
		t.Fatalf("the current session should be the only one left (%d of %d)", n, w.sessions(u))
	}
	if _, err := w.signIn("changer", firstPassword, "old"); err == nil {
		t.Fatal("the old password still signs in")
	}
	if _, err := w.signIn("changer", next, "new"); err != nil {
		t.Fatalf("the new password: %v", err)
	}
	if w.audits(org.AuditPasswordChanged) != 1 {
		t.Fatal("password change not audited once")
	}
	w.noSecrets(firstPassword, next)
}

// noSecrets checks that no password reached the audit log or the stored
// command results.
func (w *world) noSecrets(secrets ...string) {
	w.t.Helper()
	for _, s := range secrets {
		for _, q := range []string{
			"SELECT count(*) FROM audit_log WHERE instr(COALESCE(details, ''), ?) > 0",
			"SELECT count(*) FROM command_results WHERE instr(CAST(result AS TEXT), ?) > 0",
		} {
			if n := w.count(pipeline.InstanceFile(), q, s); n != 0 {
				w.t.Fatalf("a password is stored: %s", q)
			}
		}
	}
}

func TestResetPasswordScope(t *testing.T) {
	w := newWorld(t)
	admin := w.user("wsadmin")
	w.mustGrant(admin, "workspace", w.ws, "admin")
	a := w.actor(admin)

	inScope := w.user("inscope")
	w.mustGrant(inScope, "workspace", w.ws, "editor")
	// Also holds a role outside the admin's workspace: resetting it would
	// hand the admin that role.
	wider := w.user("wider")
	w.mustGrant(wider, "workspace", w.ws, "editor")
	w.mustGrant(wider, "workspace", w.ws2, "read_only")
	stranger := w.user("stranger")
	creator := w.user("creator")
	w.mustGrant(creator, "workspace", w.ws, "read_only")
	w.must(w.root, org.CmdSetOrgCreator, map[string]any{"userId": creator, "allowed": true})
	// An account the admin made, with no role yet.
	own := uuid.NewV7().String()
	w.must(a, org.CmdCreateUser, map[string]string{"userId": own, "username": "fresh", "password": firstPassword})

	if _, err := w.signIn("inscope", firstPassword, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.signIn("inscope", firstPassword, "s2"); err != nil {
		t.Fatal(err)
	}
	const next = "a reset long password"
	reset := func(by access.Actor, id string) error {
		_, err := w.dispatch(org.CmdResetPassword, map[string]string{"userId": id, "password": next}, by)
		return err
	}

	wantCode(t, "in scope", reset(a, inScope), "")
	if w.sessions(inScope) != 0 {
		t.Fatal("a reset must end every session of the user")
	}
	if _, err := w.signIn("inscope", next, "s3"); err != nil {
		t.Fatalf("reset password: %v", err)
	}
	wantCode(t, "own account without roles", reset(a, own), "")
	wantCode(t, "role outside the admin's scope", reset(a, wider), pipeline.CodeNotFound)
	wantCode(t, "no role, made by someone else", reset(a, stranger), pipeline.CodeNotFound)
	wantCode(t, "create-organization holder", reset(a, creator), pipeline.CodeNotFound)
	wantCode(t, "root", reset(a, org.RootUserID), pipeline.CodeNotFound)
	wantCode(t, "unknown", reset(a, uuid.NewV7().String()), pipeline.CodeNotFound)
	_, err := w.dispatch(org.CmdResetPassword, map[string]string{"userId": admin, "password": next}, a)
	if _, reason := codeOf(err); reason != "self" {
		t.Fatalf("resetting oneself: %v", err)
	}
	// Root resets anyone; an editor resets no one.
	wantCode(t, "root resets", reset(w.root, wider), "")
	wantCode(t, "editor", reset(w.actor(inScope), stranger), pipeline.CodeForbidden)

	// The users list offers a reset exactly where the command accepts one.
	list, err := w.r.Users(context.Background(), w.actor(admin))
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{}
	for _, s := range list {
		offered[s.ID] = s.CanManage
	}
	for id, want := range map[string]bool{inScope: true, own: true, wider: false, creator: false, admin: false} {
		if offered[id] != want {
			t.Errorf("canManage for %s = %v, want %v", id, offered[id], want)
		}
	}

	if got := w.audits(org.AuditPasswordReset); got != 3 {
		t.Fatalf("password_reset audits = %d, want 3", got)
	}
	w.noSecrets(firstPassword, next)
}

func TestOrgCreatorPermission(t *testing.T) {
	w := newWorld(t)
	u := w.user("founder")
	create := func(name string) (string, error) {
		id := uuid.NewV7().String()
		_, err := w.dispatch(org.CmdCreateOrg, map[string]any{"orgId": id, "name": name}, w.actor(u))
		return id, err
	}
	_, err := create("Before")
	wantCode(t, "without the permission", err, pipeline.CodeForbidden)

	var res org.OrgCreatorResult
	w.decode(w.must(w.root, org.CmdSetOrgCreator, map[string]any{"userId": u, "allowed": true}), &res)
	if !res.Changed || !res.Allowed {
		t.Fatalf("grant: %+v", res)
	}
	w.decode(w.must(w.root, org.CmdSetOrgCreator, map[string]any{"userId": u, "allowed": true}), &res)
	if res.Changed {
		t.Fatal("granting twice changed something")
	}
	id, err := create("Founded")
	if err != nil {
		t.Fatalf("with the permission: %v", err)
	}
	a := w.actor(u)
	if access.RoleOn(a, access.Target{Kind: "org", ID: id, OrgID: id}) != access.RoleAdmin {
		t.Fatal("the creator should administer the new organization")
	}
	if !a.CreatesOrgs {
		t.Fatal("the actor should carry the permission")
	}
	users, err := w.r.Users(context.Background(), w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range users {
		if (s.ID == u || s.Root) != s.CreatesOrgs {
			t.Errorf("users list: %s createsOrgs = %v", s.Username, s.CreatesOrgs)
		}
	}

	w.must(w.root, org.CmdSetOrgCreator, map[string]any{"userId": u, "allowed": false})
	_, err = create("After")
	wantCode(t, "after revoke, on the next request", err, pipeline.CodeForbidden)

	_, err = w.dispatch(org.CmdSetOrgCreator, map[string]any{"userId": org.RootUserID, "allowed": false}, w.root)
	if _, reason := codeOf(err); reason != "root" {
		t.Fatalf("root keeps the permission: %v", err)
	}
	other := w.user("other")
	w.mustGrant(other, "org", w.org, "admin")
	_, err = w.dispatch(org.CmdSetOrgCreator, map[string]any{"userId": u, "allowed": true}, w.actor(other))
	wantCode(t, "an admin is not root", err, pipeline.CodeForbidden)

	if w.audits(org.AuditOrgCreatorGranted) != 1 || w.audits(org.AuditOrgCreatorRevoked) != 1 {
		t.Fatal("grant and revoke should be audited once each")
	}
}

func TestRootAccessIsAuditedDaily(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	trail := org.NewRootTrail(w.d)
	second := uuid.NewV7().String()
	w.must(w.root, org.CmdCreateOrg, map[string]any{"orgId": second, "name": "Second"})

	s1 := org.SessionInfo{Session: org.Session{Hash: sessionHash("r1"), UserID: org.RootUserID}, Root: true}
	s2 := org.SessionInfo{Session: org.Session{Hash: sessionHash("r2"), UserID: org.RootUserID}, Root: true}
	for range 3 {
		if err := trail.EnterSession(ctx, s1, w.org); err != nil {
			t.Fatal(err)
		}
	}
	// A second trail (the other adapter, or a restart) adds nothing.
	if err := org.NewRootTrail(w.d).EnterSession(ctx, s1, w.org); err != nil {
		t.Fatal(err)
	}
	if got := w.audits(org.AuditRootOrgAccess); got != 1 {
		t.Fatalf("one session, one org, one day: %d audits", got)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(trail.EnterSession(ctx, s1, second))
	must(trail.EnterSession(ctx, s2, w.org))
	must(trail.EnterToken(ctx, org.TokenInfo{AccessToken: org.AccessToken{ID: uuid.NewV7().String()}, Root: true}, w.org))
	// Not root, or no live organization: nothing.
	must(trail.EnterSession(ctx, org.SessionInfo{Session: org.Session{Hash: sessionHash("u")}}, w.org))
	must(trail.EnterSession(ctx, s1, uuid.NewV7().String()))
	must(trail.EnterSession(ctx, s1, "not-an-id"))
	if got := w.audits(org.AuditRootOrgAccess); got != 4 {
		t.Fatalf("root_org_access audits = %d, want 4", got)
	}
	if n := w.count(pipeline.InstanceFile(), "SELECT count(*) FROM audit_log WHERE kind = ? AND instr(details, ?) > 0",
		org.AuditRootOrgAccess, s1.Hash); n != 0 {
		t.Fatal("the session hash must not be stored in the audit")
	}
	// Adapters cannot send the record themselves.
	if !org.Internal(org.CmdRecordRootAccess) {
		t.Fatal("RecordRootAccess must be internal")
	}
}

// Root holds no grants: it is never listed as a member (FR-12).
func TestRootIsNeverAMember(t *testing.T) {
	w := newWorld(t)
	u := w.user("member")
	w.mustGrant(u, "org", w.org, "editor")
	for _, kind := range []string{"org", "workspace", "kb"} {
		id := map[string]string{"org": w.org, "workspace": w.ws, "kb": w.kbID}[kind]
		ms, ok, err := w.r.Members(context.Background(), w.root, w.org, kind, id)
		if err != nil || !ok {
			t.Fatalf("%s members: %v %v", kind, ok, err)
		}
		for _, m := range ms {
			if m.UserID == org.RootUserID {
				t.Fatalf("root listed as a member of the %s", kind)
			}
		}
	}
	err := w.grant(w.root, org.RootUserID, "org", w.org, "admin")
	wantCode(t, "granting root a role", err, pipeline.CodeNotFound)
}
