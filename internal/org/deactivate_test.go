package org_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// setActive deactivates or activates the user as by.
func (w *world) setActive(by access.Actor, userID string, active bool) (org.UserActiveResult, error) {
	w.t.Helper()
	var res org.UserActiveResult
	b, err := w.dispatch(org.CmdSetUserActive, map[string]any{"userId": userID, "active": active}, by)
	if err == nil {
		w.decode(b, &res)
	}
	return res, err
}

// newToken makes an access token of the actor's and returns its secret.
func (w *world) newToken(a access.Actor, name string) (string, error) {
	w.t.Helper()
	raw, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		w.t.Fatal(err)
	}
	_, err = w.dispatch(org.CmdCreateAccessToken,
		map[string]string{"tokenId": uuid.NewV7().String(), "name": name, "tokenHash": hash, "prefixHint": hint}, a)
	return raw, err
}

func (w *world) mustToken(a access.Actor, name string) string {
	w.t.Helper()
	raw, err := w.newToken(a, name)
	if err != nil {
		w.t.Fatal(err)
	}
	return raw
}

func (w *world) tokenWorks(raw string) bool {
	w.t.Helper()
	_, ok, err := w.r.Token(context.Background(), raw)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

// Who may deactivate is who may reset the password: nobody else, never an
// agent and never oneself.
func TestDeactivateScope(t *testing.T) {
	w := newWorld(t)
	admin := w.user("wsadmin")
	w.mustGrant(admin, "workspace", w.ws, "admin")
	a := w.actor(admin)
	inScope, wider, stranger, creator := w.user("inscope"), w.user("wider"), w.user("stranger"), w.user("creator")
	w.mustGrant(inScope, "workspace", w.ws, "editor")
	w.mustGrant(wider, "workspace", w.ws, "editor")
	w.mustGrant(wider, "workspace", w.ws2, "read_only")
	w.mustGrant(creator, "workspace", w.ws, "read_only")
	w.must(w.root, org.CmdSetOrgCreator, map[string]any{"userId": creator, "allowed": true})
	own := uuid.NewV7().String()
	w.must(a, org.CmdCreateUser, map[string]string{"userId": own, "username": "fresh", "password": firstPassword})
	agent, err := w.r.ActorFor(context.Background(), admin, access.KindAgent, "Client")
	if err != nil {
		t.Fatal(err)
	}
	rootAgent := access.AgentActor(org.RootUserID, "root", "Client")
	rootAgent.Root = true

	for _, c := range []struct {
		name string
		by   access.Actor
		user string
		want pipeline.Code
	}{
		{"role outside the admin's scope", a, wider, pipeline.CodeNotFound},
		{"no role, made by someone else", a, stranger, pipeline.CodeNotFound},
		{"create-organization holder", a, creator, pipeline.CodeNotFound},
		{"admin on root", a, org.RootUserID, pipeline.CodeNotFound},
		{"unknown", a, uuid.NewV7().String(), pipeline.CodeNotFound},
		{"not an id", a, "inscope", pipeline.CodeValidation},
		{"oneself", a, admin, pipeline.CodeValidation},
		{"the last root user", w.root, org.RootUserID, pipeline.CodeValidation},
		{"an admin's agent", agent, inScope, pipeline.CodeForbidden},
		{"root's agent", rootAgent, inScope, pipeline.CodeForbidden},
		{"an editor", w.actor(inScope), stranger, pipeline.CodeForbidden},
		{"nobody", access.Anonymous(), inScope, pipeline.CodeUnauthenticated},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, active := range []bool{false, true} {
				_, err := w.setActive(c.by, c.user, active)
				wantCode(t, c.name, err, c.want)
			}
		})
	}
	if n := w.count(pipeline.InstanceFile(), "SELECT count(*) FROM users WHERE deactivated_at IS NOT NULL"); n != 0 || w.audits(org.AuditUserDeactivated) != 0 {
		t.Fatalf("refusals deactivated %d", n)
	}
	for _, c := range []struct {
		name string
		by   access.Actor
		user string
	}{{"in scope", a, inScope}, {"own account without roles", a, own}, {"root", w.root, wider}} {
		t.Run(c.name, func(t *testing.T) {
			for _, active := range []bool{false, true} {
				if res, err := w.setActive(c.by, c.user, active); err != nil || !res.Changed || res.Active != active {
					t.Fatalf("active %v: %+v %v", active, res, err)
				}
			}
		})
	}
	_, err = w.dispatch(org.CmdSetUserActive, map[string]any{"userId": inScope}, w.root)
	wantCode(t, "without active", err, pipeline.CodeValidation)
}

// signInFully starts a session in a browser of its own; it returns the session's hash.
func (w *world) signInFully(username, seed string) string {
	w.t.Helper()
	h := sessionHash(seed)
	w.must(access.Anonymous(), org.CmdSignIn, map[string]string{"username": username, "password": firstPassword, "sessionHash": h, "browserHash": browserHash(seed)})
	return h
}

// Deactivating ends everything the account could be used with, once: a repeat
// changes nothing, and a new password doesn't open the account.
func TestDeactivateEndsEverything(t *testing.T) {
	w := newWorld(t)
	u := w.user("dana")
	w.signInFully("dana", "one")
	w.signInFully("dana", "two")
	token := w.mustToken(w.actor(u), "build")
	w.mustToken(w.actor(u), "deploy")
	if w.sessions(u) != 2 || w.browsers(u) != 2 || !w.tokenWorks(token) {
		t.Fatal("setup")
	}

	res, err := w.setActive(w.root, u, false)
	if want := (org.UserActiveResult{UserID: u, Changed: true, SessionsEnded: 2, TokensRevoked: 2}); err != nil || res != want {
		t.Fatalf("deactivated = %+v %v, want %+v", res, err, want)
	}
	if w.sessions(u) != 0 || w.browsers(u) != 0 || w.tokenWorks(token) {
		t.Fatal("something of the account still works")
	}
	if res, err = w.setActive(w.root, u, false); err != nil || res.Changed || w.audits(org.AuditUserDeactivated) != 1 {
		t.Fatalf("repeat = %+v %v, %d audits", res, err, w.audits(org.AuditUserDeactivated))
	}
	if n := w.count(pipeline.InstanceFile(), `SELECT count(*) FROM audit_log WHERE kind = ? AND actor_id = ? AND details->>'userId' = ?
		AND details->>'sessionsEnded' = 2 AND details->>'tokensRevoked' = 2`, org.AuditUserDeactivated, org.RootUserID, u); n != 1 {
		t.Fatal("the audit record lacks who, whom or what ended")
	}
	w.must(w.root, org.CmdResetPassword, map[string]string{"userId": u, "password": "a reset long password"})
	for _, password := range []string{firstPassword, "a reset long password"} {
		if _, err := w.signIn("dana", password, "three"); err == nil {
			t.Fatalf("signed in with %q while deactivated", password)
		}
	}
	w.noSecrets(firstPassword, strings.TrimPrefix(token, org.TokenPrefix))
}

// Activating gives back sign-in and the roles, not what was ended.
func TestActivate(t *testing.T) {
	w := newWorld(t)
	u := w.user("dana")
	w.mustGrant(u, "workspace", w.ws, "editor")
	session, token := w.signInFully("dana", "one"), w.mustToken(w.actor(u), "build")
	if _, err := w.setActive(w.root, u, false); err != nil {
		t.Fatal(err)
	}
	if res, err := w.setActive(w.root, u, true); err != nil || !res.Changed || !res.Active {
		t.Fatalf("activated = %+v %v", res, err)
	}
	if res, err := w.setActive(w.root, u, true); err != nil || res.Changed || w.audits(org.AuditUserActivated) != 1 {
		t.Fatalf("repeat = %+v %v, %d audits", res, err, w.audits(org.AuditUserActivated))
	}
	if w.tokenWorks(token) || w.count(pipeline.InstanceFile(), "SELECT count(*) FROM sessions WHERE session_hash = ?", session) != 0 {
		t.Fatal("activating brought an old session or token back")
	}
	if _, err := w.signIn("dana", firstPassword, "two"); err != nil {
		t.Fatalf("sign in after activating: %v", err)
	}
	if access.RoleOn(w.actor(u), access.Target{Kind: "workspace", ID: w.ws, OrgID: w.org}) != access.RoleEditor {
		t.Fatal("the role did not come back")
	}
	w.mustToken(w.actor(u), "build")
}

// A request on its way when its user is deactivated leaves nothing behind that
// would work later: its actor was read before, and is read again.
func TestRequestsOnTheirWayFindTheAccountClosed(t *testing.T) {
	w := newWorld(t)
	u, other := w.user("dana"), w.user("other")
	w.mustGrant(u, "org", w.org, "admin")
	w.mustGrant(other, "org", w.org, "editor")
	a := w.actor(u)
	if _, err := w.setActive(w.root, u, false); err != nil {
		t.Fatal(err)
	}
	_, err := w.newToken(a, "late")
	wantCode(t, "token", err, pipeline.CodeUnauthenticated)
	_, err = w.dispatch(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "late", "password": firstPassword}, a)
	wantCode(t, "account", err, pipeline.CodeUnauthenticated)
	_, err = w.dispatch(org.CmdResetPassword, map[string]string{"userId": other, "password": firstPassword}, a)
	wantCode(t, "reset", err, pipeline.CodeUnauthenticated)
	_, err = w.dispatch(org.CmdChangePassword, map[string]string{"sessionHash": sessionHash("x"), "currentPassword": firstPassword, "password": "another long password"}, a)
	wantCode(t, "own password", err, pipeline.CodeUnauthenticated)
	wantCode(t, "role", w.grant(a, other, "workspace", w.ws, "admin"), pipeline.CodeUnauthenticated)
	_, err = w.setActive(a, other, false)
	wantCode(t, "deactivation", err, pipeline.CodeUnauthenticated)
}

// The scope is checked in the transaction: a role given meanwhile counts.
func TestDeactivateSeesRolesGivenMeanwhile(t *testing.T) {
	w := newWorld(t)
	admin, u := w.user("wsadmin"), w.user("dana")
	w.mustGrant(admin, "workspace", w.ws, "admin")
	w.mustGrant(u, "workspace", w.ws, "editor")
	a := w.actor(admin)
	w.mustGrant(u, "workspace", w.ws2, "read_only")
	_, err := w.setActive(a, u, false)
	wantCode(t, "wider now", err, pipeline.CodeNotFound)
}

// Two people who deactivate each other at the same moment leave one.
func TestDeactivatingEachOtherLeavesOne(t *testing.T) {
	for _, c := range []struct {
		name string
		pair func(w *world) [2]string
	}{
		{"admins", func(w *world) [2]string {
			p := [2]string{w.user("ana"), w.user("bo")}
			for _, id := range p {
				w.mustGrant(id, "org", w.org, "admin")
			}
			return p
		}},
		{"roots", func(w *world) [2]string {
			id := w.user("second")
			w.exec(`UPDATE users SET is_root = 1 WHERE user_id = ?`, id)
			return [2]string{org.RootUserID, id}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			ids := c.pair(w)
			actors := [2]access.Actor{w.actor(ids[0]), w.actor(ids[1])}
			var errs [2]error
			var wg sync.WaitGroup
			for k := range ids {
				wg.Go(func() { _, errs[k] = w.setActive(actors[k], ids[1-k], false) })
			}
			wg.Wait()
			if (errs[0] == nil) == (errs[1] == nil) {
				t.Fatalf("errors = %v, want one", errs)
			}
			for _, err := range errs {
				if err != nil {
					wantCode(t, "the later one", err, pipeline.CodeUnauthenticated)
				}
			}
			if n := w.count(pipeline.InstanceFile(), "SELECT count(*) FROM users WHERE deactivated_at IS NULL AND user_id IN (?, ?)", ids[0], ids[1]); n != 1 {
				t.Fatalf("%d of two are active", n)
			}
		})
	}
}

// A deactivated person stays in the lists, marked, so an admin can activate
// them; their role can be revoked but not given.
func TestListsKeepDeactivatedPeople(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	admin, u := w.user("wsadmin"), w.user("dana")
	w.mustGrant(admin, "workspace", w.ws, "admin")
	w.mustGrant(u, "workspace", w.ws, "editor")
	a := w.actor(admin)
	if _, err := w.setActive(a, u, false); err != nil {
		t.Fatal(err)
	}
	users, err := w.r.Users(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range users {
		if s.Deactivated != (s.ID == u) {
			t.Errorf("%s deactivated = %v", s.Username, s.Deactivated)
		}
		found = found || (s.ID == u && s.CanManage)
	}
	if !found {
		t.Fatalf("the admin can't activate dana: %+v", users)
	}
	members := func() map[string]bool {
		t.Helper()
		ms, ok, err := w.r.Members(ctx, a, w.org, "workspace", w.ws)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		out := map[string]bool{}
		for _, m := range ms {
			out[m.UserID] = m.Deactivated
		}
		return out
	}
	if m := members(); len(m) != 2 || !m[u] || m[admin] {
		t.Fatalf("members deactivated = %v", m)
	}
	wantCode(t, "a new role", w.grant(a, u, "workspace", w.ws, "admin"), pipeline.CodeNotFound)
	wantCode(t, "revoking", w.revoke(a, u, "workspace", w.ws), "")
	if m := members(); len(m) != 1 {
		t.Fatalf("after revoking = %v", m)
	}
}
