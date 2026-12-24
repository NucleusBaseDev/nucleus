package access

import "testing"

func TestRootBypassOnly(t *testing.T) {
	root := Actor{UserID: "r", Kind: KindUser, Root: true}
	user := Actor{UserID: "u", Kind: KindUser}
	page := Target{Kind: "page", ID: "p", OrgID: "o"}
	for _, min := range []Role{RoleReadOnly, RoleEditor, RoleAdmin, RoleRoot} {
		a := Action{Name: "x.Y", MinRole: min}
		if !Can(root, a, page) {
			t.Errorf("root denied %s", min)
		}
		if Can(user, a, page) {
			t.Errorf("non-root allowed %s without grants", min)
		}
	}
	if !CanRead(root, page) || CanRead(user, page) {
		t.Error("CanRead: want root only")
	}
	if !Can(user, Action{Name: "org.SignOut", MinRole: RoleNone}, Target{Kind: "instance"}) {
		t.Error("RoleNone action denied to a signed-in user")
	}
}

func TestPublicAndAnonymous(t *testing.T) {
	anon := Anonymous()
	inst := Target{Kind: "instance"}
	if !Can(anon, Action{Name: "org.SignIn", MinRole: RolePublic}, inst) {
		t.Error("public action denied to anonymous")
	}
	for _, min := range []Role{RoleNone, RoleReadOnly, RoleEditor, RoleAdmin, RoleRoot} {
		if Can(anon, Action{Name: "x.Y", MinRole: min}, inst) {
			t.Errorf("anonymous allowed %s", min)
		}
	}
	// A root flag without a user id is still anonymous.
	if Can(Actor{Root: true}, Action{Name: "x.Y", MinRole: RoleRoot}, inst) || CanRead(anon, inst) {
		t.Error("anonymous treated as root or reader")
	}
	r := RootActor("u1")
	if !r.Root || r.Kind != KindUser || r.UserID != "u1" || !Can(r, Action{Name: "x.Y", MinRole: RoleRoot}, inst) {
		t.Errorf("RootActor = %+v", r)
	}
	if RolePublic.String() != "public" || RoleNone.String() != "none" {
		t.Error("role spelling")
	}
}

// fakeAncestry places page p and folder f in KB k of workspace w, and
// issue i in project j of workspace w; workspace x is elsewhere.
type fakeAncestry struct{ calls *int }

func (f fakeAncestry) Containers(orgID, kind, id string) ([]Ref, bool, error) {
	*f.calls++
	if orgID != "o" {
		return nil, false, nil
	}
	w := Ref{Kind: "workspace", ID: "w"}
	switch kind + ":" + id {
	case "page:p", "folder:f", "kb:k":
		return []Ref{w, {Kind: "kb", ID: "k"}}, true, nil
	case "issue:i", "project:j":
		return []Ref{w, {Kind: "project", ID: "j"}}, true, nil
	case "workspace:w":
		return []Ref{w}, true, nil
	case "workspace:x":
		return []Ref{{Kind: "workspace", ID: "x"}}, true, nil
	}
	return nil, false, nil
}

func TestGrantsResolveThroughAncestors(t *testing.T) {
	calls := 0
	anc := fakeAncestry{&calls}
	page := Target{Kind: "page", ID: "p", OrgID: "o"}
	issue := Target{Kind: "issue", ID: "i", OrgID: "o"}
	ws := Target{Kind: "workspace", ID: "w", OrgID: "o"}
	org := Target{Kind: "org", ID: "o", OrgID: "o"}
	for _, tc := range []struct {
		name         string
		grants       []Grant
		page, issue  Role
		ws, org      Role
		visibleWS    bool
		visibleOther bool
	}{
		{"none", nil, RoleNone, RoleNone, RoleNone, RoleNone, false, false},
		{"org read-only", []Grant{{OrgID: "o", Kind: "org", ID: "o", Role: RoleReadOnly}}, RoleReadOnly, RoleReadOnly, RoleReadOnly, RoleReadOnly, true, true},
		{"ws editor", []Grant{{OrgID: "o", Kind: "workspace", ID: "w", Role: RoleEditor}}, RoleEditor, RoleEditor, RoleEditor, RoleNone, true, false},
		{"kb only", []Grant{{OrgID: "o", Kind: "kb", ID: "k", Role: RoleAdmin}}, RoleAdmin, RoleNone, RoleNone, RoleNone, true, false},
		{"project only", []Grant{{OrgID: "o", Kind: "project", ID: "j", Role: RoleEditor}}, RoleNone, RoleEditor, RoleNone, RoleNone, true, false},
		// The highest grant wins; a lower grant inside never takes away.
		{"highest wins", []Grant{
			{OrgID: "o", Kind: "org", ID: "o", Role: RoleReadOnly},
			{OrgID: "o", Kind: "workspace", ID: "w", Role: RoleAdmin},
			{OrgID: "o", Kind: "project", ID: "j", Role: RoleReadOnly},
		}, RoleAdmin, RoleAdmin, RoleAdmin, RoleReadOnly, true, true},
		{"other org", []Grant{{OrgID: "z", Kind: "org", ID: "z", Role: RoleAdmin}}, RoleNone, RoleNone, RoleNone, RoleNone, false, false},
	} {
		a := UserActor("u").WithGrants(tc.grants, anc)
		if got := RoleOn(a, page); got != tc.page {
			t.Errorf("%s: page = %s, want %s", tc.name, got, tc.page)
		}
		if got := RoleOn(a, issue); got != tc.issue {
			t.Errorf("%s: issue = %s, want %s", tc.name, got, tc.issue)
		}
		if got := RoleOn(a, ws); got != tc.ws {
			t.Errorf("%s: workspace = %s, want %s", tc.name, got, tc.ws)
		}
		if got := RoleOn(a, org); got != tc.org {
			t.Errorf("%s: org = %s, want %s", tc.name, got, tc.org)
		}
		if got := Visible(a, ws); got != tc.visibleWS {
			t.Errorf("%s: visible workspace = %v", tc.name, got)
		}
		if got := Visible(a, Target{Kind: "workspace", ID: "x", OrgID: "o"}); got != tc.visibleOther {
			t.Errorf("%s: visible other workspace = %v", tc.name, got)
		}
	}
	// A request resolves a target once.
	calls = 0
	a := UserActor("u").WithGrants([]Grant{{OrgID: "o", Kind: "kb", ID: "k", Role: RoleEditor}}, anc)
	for range 3 {
		RoleOn(a, page)
	}
	if calls != 1 {
		t.Fatalf("ancestry calls = %d, want 1", calls)
	}
}

func TestGrantCeilingAndAccounts(t *testing.T) {
	calls := 0
	anc := fakeAncestry{&calls}
	ws := Target{Kind: "workspace", ID: "w", OrgID: "o"}
	admin := UserActor("a").WithGrants([]Grant{{OrgID: "o", Kind: "workspace", ID: "w", Role: RoleAdmin}}, anc)
	editor := UserActor("e").WithGrants([]Grant{{OrgID: "o", Kind: "workspace", ID: "w", Role: RoleEditor}}, anc)
	if !CanGrant(admin, ws, RoleAdmin) || !CanGrant(admin, ws, RoleReadOnly) {
		t.Error("workspace admin cannot grant on it")
	}
	if CanGrant(admin, Target{Kind: "org", ID: "o", OrgID: "o"}, RoleReadOnly) {
		t.Error("workspace admin granted on the org")
	}
	if CanGrant(editor, ws, RoleReadOnly) {
		t.Error("editor granted")
	}
	if !ManagesAccounts(admin) || ManagesAccounts(editor) || !ManagesAccounts(RootActor("r")) || ManagesAccounts(Anonymous()) {
		t.Error("ManagesAccounts")
	}
	if r, ok := ParseRole("read_only"); !ok || r != RoleReadOnly {
		t.Error("ParseRole")
	}
	if _, ok := ParseRole("root"); ok {
		t.Error("root is not grantable")
	}
}

// AdminOrOwner (AD-4): an Admin on anything, an Editor on their own, nobody else.
func TestAdminOrOwner(t *testing.T) {
	target := Target{Kind: "org", ID: "o", OrgID: "o"}
	as := func(user string, r Role) Actor {
		return UserActor(user).WithGrants([]Grant{{OrgID: "o", Kind: "org", ID: "o", Role: r}}, nil)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		owner string
		want  bool
	}{
		{"admin, another's", as("a", RoleAdmin), "b", true},
		{"editor, own", as("a", RoleEditor), "a", true},
		{"editor, another's", as("a", RoleEditor), "b", false},
		{"editor, no owner", as("a", RoleEditor), "", false},
		{"read-only, own", as("a", RoleReadOnly), "a", false},
		{"no role, own", UserActor("a"), "a", false},
		{"anonymous", Anonymous(), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AdminOrOwner(tc.actor, target, tc.owner); got != tc.want {
				t.Fatalf("AdminOrOwner = %v, want %v", got, tc.want)
			}
		})
	}
}
