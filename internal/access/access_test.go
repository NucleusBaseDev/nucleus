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
	if !Can(user, Action{Name: "auth.SignIn", MinRole: RoleNone}, Target{Kind: "instance"}) {
		t.Error("RoleNone action denied")
	}
}
