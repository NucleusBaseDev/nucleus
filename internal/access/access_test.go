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
