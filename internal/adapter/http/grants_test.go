package http

import (
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
)

const arjunPassword = "arjun's long password"

// addArjun makes the user arjun and signs them in.
func addArjun(t *testing.T, s *server, root *client) (*client, string) {
	t.Helper()
	return newUserClient(t, s, root, "arjun", arjunPassword, "192.0.2.9")
}

// TestUsersOverHTTP: root adds a user, and the password never enters the
// payload or instance.db in clear. The user has no role yet.
func TestUsersOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if !root.session().User.ManagesUsers {
		t.Fatal("root does not manage users")
	}
	root.createOrg("Acme")
	const pw = arjunPassword
	u, _ := addArjun(t, s, root)
	if n := s.count(`SELECT count(*) FROM command_results WHERE result LIKE ?`, "%"+pw+"%"); n != 0 {
		t.Fatal("password stored")
	}
	if rec := root.cmd(org.CmdCreateUser, map[string]string{"userId": uuid.NewV7().String(), "username": "ARJUN", "password": pw}); rec.Code != 409 || errOf(t, rec).Details["reason"] != "username_taken" {
		t.Fatalf("taken = %d %s", rec.Code, rec.Body)
	}
	rec := root.do("GET", "/api/v1/users", nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"arjun"`) || !strings.Contains(rec.Body.String(), `"root"`) {
		t.Fatalf("users = %d %s", rec.Code, rec.Body)
	}

	if u.session().User.ManagesUsers {
		t.Fatal("no-role user manages users")
	}
	// No role yet: no organizations, and the users list is refused.
	if rec := u.do("GET", "/api/v1/orgs", nil, nil); !strings.Contains(rec.Body.String(), `"orgs":[]`) {
		t.Fatalf("orgs = %s", rec.Body)
	}
	if rec := u.do("GET", "/api/v1/users", nil, nil); rec.Code != 403 {
		t.Fatalf("users as no-role = %d", rec.Code)
	}
}

// TestGrantsOverHTTP: root grants a workspace read-only, and the user's
// session then reads the page, sees no write, and loses access on the request
// after a revoke.
func TestGrantsOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	orgID, wsID, home := root.createOrg("Acme")
	page := uuid.NewV7().String()
	if rec := root.cmd(kb.CmdCreatePage, map[string]string{"orgId": orgID, "pageId": page, "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	u, userID := addArjun(t, s, root)
	grant := map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}
	if rec := root.cmd(org.CmdGrantRole, grant); rec.Code != 200 {
		t.Fatalf("grant = %d %s", rec.Code, rec.Body)
	}
	if rec := u.do("GET", "/api/v1/o/"+orgID+"/pages/"+page, nil, nil); rec.Code != 200 {
		t.Fatalf("read page = %d", rec.Code)
	}
	rec := u.do("GET", "/api/v1/orgs/"+orgID+"/access", nil, nil)
	var acc org.AccessJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &acc)
	if rec.Code != 200 || acc.Role != "none" || len(acc.Grants) != 1 || acc.Grants[0].Role != "read_only" || acc.Grants[0].ResourceID != wsID {
		t.Fatalf("access = %d %s", rec.Code, rec.Body)
	}
	if rec := u.cmd(kb.CmdRenamePage, map[string]string{"orgId": orgID, "pageId": page, "name": "Mine"}); rec.Code != 403 {
		t.Fatalf("read-only rename = %d %s", rec.Code, rec.Body)
	}
	rec = root.do("GET", "/api/v1/orgs/"+orgID+"/members?kind=workspace&id="+wsID, nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"username":"arjun"`) || strings.Contains(rec.Body.String(), `"root"`) {
		t.Fatalf("members = %d %s", rec.Code, rec.Body)
	}
	// Grants and members are never agent tools, nor reachable without a session.
	if rec := s.client().do("GET", "/api/v1/orgs/"+orgID+"/members?kind=workspace&id="+wsID, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous members = %d", rec.Code)
	}

	delete(grant, "role")
	if rec := root.cmd(org.CmdRevokeRole, grant); rec.Code != 200 {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	if rec := u.do("GET", "/api/v1/o/"+orgID+"/pages/"+page, nil, nil); rec.Code != 404 {
		t.Fatalf("read after revoke = %d", rec.Code)
	}
	if rec := u.do("GET", "/api/v1/orgs/"+orgID+"/access", nil, nil); rec.Code != 404 {
		t.Fatalf("access after revoke = %d", rec.Code)
	}
}

// TestSignInNamesManagesUsersForAnAdmin: the sign-in response and the
// session read agree, through one path, that a non-root admin may add
// users, and that a read-only user may not.
func TestSignInNamesManagesUsersForAnAdmin(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	orgID, wsID, _ := root.createOrg("Acme")
	const pw = "a long enough password"
	for i, tc := range []struct {
		name, role string
		want       bool
	}{{"wsadmin", "admin", true}, {"reader", "read_only", false}} {
		id := uuid.NewV7().String()
		if rec := root.cmd(org.CmdCreateUser, map[string]string{"userId": id, "username": tc.name, "password": pw}); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		if rec := root.cmd(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": id, "resourceKind": "workspace", "resourceId": wsID, "role": tc.role}); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		u := s.client()
		u.ip = []string{"192.0.2.20", "192.0.2.21"}[i]
		rec := u.cmdWith(org.CmdSignIn, map[string]string{"username": tc.name, "password": pw}, nil)
		var out struct {
			Session sessionJSON `json:"session"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Session.User == nil {
			t.Fatalf("%s sign in = %d %s", tc.name, rec.Code, rec.Body)
		}
		if out.Session.User.ManagesUsers != tc.want {
			t.Errorf("%s: sign-in managesUsers = %v, want %v", tc.name, out.Session.User.ManagesUsers, tc.want)
		}
		if got := u.session().User.ManagesUsers; got != tc.want {
			t.Errorf("%s: session managesUsers = %v, want %v", tc.name, got, tc.want)
		}
	}
}
