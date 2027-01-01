package http

import (
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
)

// newUserClient makes a user with password pw and signs them in from ip.
func newUserClient(t *testing.T, s *server, root *client, name, pw, ip string) (*client, string) {
	t.Helper()
	id := uuid.NewV7().String()
	if rec := root.cmd(org.CmdCreateUser, map[string]string{"userId": id, "username": name, "password": pw}); rec.Code != 200 {
		t.Fatalf("create user = %d %s", rec.Code, rec.Body)
	}
	c := s.client()
	c.ip = ip
	if rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": name, "password": pw}, nil); rec.Code != 200 {
		t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	return c, id
}

// TestChangePasswordOverHTTP: the current password is checked and counts
// toward the sign-in limit, the request's own session survives while the
// user's other sessions end, and no password is stored or logged.
func TestChangePasswordOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	const pw, next = "meera's long password", "meera's newer password"
	u, _ := newUserClient(t, s, root, "meera", pw, "192.0.2.20")
	other := s.client()
	other.ip = "192.0.2.21"
	if rec := other.cmdWith(org.CmdSignIn, map[string]string{"username": "meera", "password": pw}, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}

	rec := u.cmd(org.CmdChangePassword, map[string]string{"currentPassword": "not the password", "password": next})
	if rec.Code != 400 || errOf(t, rec).Details["reason"] != "current_password" {
		t.Fatalf("wrong current = %d %s", rec.Code, rec.Body)
	}
	if rec := u.cmd(org.CmdChangePassword, map[string]string{"currentPassword": pw, "password": "short"}); rec.Code != 400 {
		t.Fatalf("weak = %d %s", rec.Code, rec.Body)
	}
	if rec := u.cmd(org.CmdChangePassword, map[string]string{"currentPassword": pw, "password": next}); rec.Code != 200 {
		t.Fatalf("change = %d %s", rec.Code, rec.Body)
	}
	if u.session().User == nil {
		t.Fatal("the session that changed the password ended")
	}
	if other.session().User != nil {
		t.Fatal("the other session survived the change")
	}
	for _, secret := range []string{pw, next} {
		if n := s.count(`SELECT count(*) FROM command_results WHERE instr(result, ?) > 0`, secret); n != 0 {
			t.Fatal("password stored")
		}
		if strings.Contains(s.logs.String(), secret) {
			t.Fatal("password logged")
		}
	}

	// Wrong current passwords lock sign-in like failed sign-ins do: each
	// attempt from a new address, so only the browser's own key fills up.
	limited := false
	for i := range 10 {
		u.ip = "198.51.100." + strconv.Itoa(i+1)
		rec := u.cmd(org.CmdChangePassword, map[string]string{"currentPassword": "still not it", "password": "whatever long enough"})
		if rec.Code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("wrong current passwords were never rate limited")
	}
	u.ip = "192.0.2.22"
	if rec := u.cmdWith(org.CmdSignIn, map[string]string{"username": "meera", "password": next}, nil); rec.Code != 429 {
		t.Fatalf("sign-in after the lock = %d %s", rec.Code, rec.Body)
	}
}

// TestResetPasswordOverHTTP: root resets a user's password; their sessions
// end and the new password signs in.
func TestResetPasswordOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	const pw, next = "dev's long password", "dev's reset password"
	u, id := newUserClient(t, s, root, "dev", pw, "192.0.2.30")
	rec := root.cmd(org.CmdResetPassword, map[string]string{"userId": id, "password": next})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sessionsEnded":1`) {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}
	if u.session().User != nil {
		t.Fatal("the user's session survived the reset")
	}
	if rec := u.cmdWith(org.CmdSignIn, map[string]string{"username": "dev", "password": next}, nil); rec.Code != 200 {
		t.Fatalf("sign in with reset password = %d", rec.Code)
	}
	if strings.Contains(s.logs.String(), next) || s.count(`SELECT count(*) FROM audit_log WHERE instr(COALESCE(details, ''), ?) > 0`, next) != 0 {
		t.Fatal("reset password leaked")
	}
}

// TestDeactivateOverHTTP: the user's session and sign-in stop, only the right
// password learns why, and activating lets them in with a new session.
func TestDeactivateOverHTTP(t *testing.T) {
	s, ana, id := anaServer(t)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	setActive := func(c *client, active bool) int {
		t.Helper()
		return c.cmd(org.CmdSetUserActive, map[string]any{"userId": id, "active": active}).Code
	}
	if code := setActive(ana, false); code != 403 {
		t.Fatalf("a user without a role = %d", code)
	}
	if code := setActive(root, false); code != 200 {
		t.Fatalf("deactivate = %d", code)
	}
	old := ana.cookies[sessionCookie]
	if ana.session().User != nil {
		t.Fatal("the session survived")
	}
	if rec := ana.cmd(org.CmdChangePassword, map[string]string{"currentPassword": anaPassword, "password": "ana's newer password"}); rec.Code != 401 {
		t.Fatalf("a write with the old session = %d", rec.Code)
	}
	signIn := func(username, password string) (int, string, any) {
		t.Helper()
		c := s.visitor("192.0.2.70", "")
		rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": username, "password": password}, nil)
		e := errOf(t, rec)
		return rec.Code, e.Message, e.Details["reason"]
	}
	code, message, why := signIn("ana", "a wrong password")
	strangerCode, strangerMessage, strangerWhy := signIn("nobody", "a wrong password")
	if code != 401 || why != nil || code != strangerCode || message != strangerMessage || why != strangerWhy {
		t.Fatalf("a wrong password tells the account from an unknown one: %d %q %v", code, message, why)
	}
	if code, _, why := signIn("ana", anaPassword); code != 401 || why != "deactivated" {
		t.Fatalf("the right password = %d %v", code, why)
	}

	if code := setActive(root, true); code != 200 {
		t.Fatalf("activate = %d", code)
	}
	ana.cookies[sessionCookie] = old
	if ana.session().User != nil {
		t.Fatal("activating brought the old session back")
	}
	s.mustSignIn(s.visitor("192.0.2.71", ""), "after activating", 200)
}

// TestRootEntryIsAuditedOverHTTP: root reading an organization, or writing
// in it, is recorded once a day per session; listing organizations is not
// entering one.
func TestRootEntryIsAuditedOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	orgID, wsID, home := root.createOrg("Acme")
	if rec := root.do("GET", "/api/v1/orgs", nil, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if n := s.count(`SELECT count(*) FROM audit_log WHERE kind = 'root_org_access'`); n != 0 {
		t.Fatalf("listing (or creating) recorded %d entries", n)
	}
	if rec := root.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/tree", nil, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if rec := root.cmd("kb.CreatePage", map[string]string{"orgId": orgID, "pageId": uuid.NewV7().String(), "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if n := s.count(`SELECT count(*) FROM audit_log WHERE kind = 'root_org_access' AND instr(details, ?) > 0`, orgID); n != 1 {
		t.Fatalf("root entries = %d, want 1", n)
	}
	// Another session of root is another entry.
	again := s.client()
	again.ip = "192.0.2.40"
	if rec := again.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if rec := again.do("GET", "/api/v1/orgs/"+orgID, nil, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if n := s.count(`SELECT count(*) FROM audit_log WHERE kind = 'root_org_access'`); n != 2 {
		t.Fatalf("root entries = %d, want 2", n)
	}
}

// TestCreateOrgPermissionOverHTTP: a holder sees createsOrgs in the session
// and creates an organization they then administer.
func TestCreateOrgPermissionOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if !root.session().User.CreatesOrgs {
		t.Fatal("root must create organizations")
	}
	u, id := newUserClient(t, s, root, "founder", "founder's long password", "192.0.2.50")
	if u.session().User.CreatesOrgs {
		t.Fatal("no permission yet")
	}
	if rec := u.cmd(org.CmdCreateOrg, map[string]string{"orgId": uuid.NewV7().String(), "name": "Nope"}); rec.Code != 403 {
		t.Fatalf("create without permission = %d %s", rec.Code, rec.Body)
	}
	if rec := root.cmd(org.CmdSetOrgCreator, map[string]any{"userId": id, "allowed": true}); rec.Code != 200 {
		t.Fatalf("grant = %d %s", rec.Code, rec.Body)
	}
	if !u.session().User.CreatesOrgs {
		t.Fatal("the permission did not apply on the next request")
	}
	orgID, _, _ := u.createOrg("Founded")
	rec := u.do("GET", "/api/v1/orgs/"+orgID+"/access", nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"admin"`) {
		t.Fatalf("creator access = %d %s", rec.Code, rec.Body)
	}
	if rec := root.do("GET", "/api/v1/users", nil, nil); !strings.Contains(rec.Body.String(), `"createsOrgs":true`) {
		t.Fatalf("users list = %s", rec.Body)
	}
}
