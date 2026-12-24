package http

import (
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
)

// An Editor signed in to the web app trashes what they created, with
// everything inside it, and nothing that holds someone else's work (AD-4).
func TestEditorTrashOverHTTP(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	orgID, wsID, home := root.createOrg("Acme")
	run := func(c *client, name string, payload map[string]any) {
		t.Helper()
		payload["orgId"] = orgID
		if rec := c.cmd(name, payload); rec.Code != 200 {
			t.Fatalf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	const pw = "arjun's long password"
	userID := uuid.NewV7().String()
	if rec := root.cmd(org.CmdCreateUser, map[string]string{"userId": userID, "username": "arjun", "password": pw}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	run(root, org.CmdGrantRole, map[string]any{"userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "editor"})
	ed := s.client()
	if rec := ed.cmdWith(org.CmdSignIn, map[string]string{"username": "arjun", "password": pw}, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	// The CSRF token of the session goes with every later command.
	ed.session()

	project := uuid.NewV7().String()
	run(root, issues.CmdCreateProject, map[string]any{"projectId": project, "workspaceId": wsID, "name": "Build", "keyPrefix": "BLD"})
	issue := func(c *client, title, parent string) string {
		id := uuid.NewV7().String()
		run(c, issues.CmdCreateIssue, map[string]any{"issueId": id, "projectId": project, "title": title, "parent": parent})
		return id
	}
	page := func(c *client, folder, name string) string {
		id := uuid.NewV7().String()
		run(c, kb.CmdCreatePage, map[string]any{"pageId": id, "folderId": folder, "name": name})
		return id
	}
	folder := func(name string) string {
		id := uuid.NewV7().String()
		run(ed, kb.CmdCreateFolder, map[string]any{"folderId": id, "parentId": home, "name": name})
		return id
	}
	own, mixed := issue(ed, "Own", ""), issue(ed, "Mixed", "")
	issue(ed, "Own part", own)
	issue(root, "Their part", mixed)
	ownFolder, mixedFolder := folder("Own"), folder("Mixed")
	page(ed, ownFolder, "Mine")
	page(root, mixedFolder, "Theirs")

	for _, tc := range []struct {
		name, kind, id, subIssues, reason string
	}{
		{"own page", "page", page(ed, home, "Mine"), "", ""},
		{"their page", "page", page(root, home, "Theirs"), "", "created_by"},
		{"own folder", "folder", ownFolder, "", ""},
		{"folder with their page", "folder", mixedFolder, "", "created_by"},
		{"own issue and sub-issue", "issue", own, "trash", ""},
		{"their issue", "issue", issue(root, "Theirs", ""), "", "created_by"},
		{"their sub-issue too", "issue", mixed, "trash", "sub_issues"},
		{"their sub-issue stays", "issue", mixed, "detach", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := ed.cmd(history.CmdTrashItem, map[string]any{"orgId": orgID, "itemKind": tc.kind, "itemId": tc.id, "subIssues": tc.subIssues})
			if tc.reason == "" {
				if rec.Code != 200 {
					t.Fatalf("trash = %d %s", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != 403 || errOf(t, rec).Details["reason"] != tc.reason {
				t.Fatalf("trash = %d %s, want forbidden %s", rec.Code, rec.Body, tc.reason)
			}
		})
	}
	for kind, id := range map[string]string{"project": project, "workspace": wsID} {
		if rec := ed.cmd(history.CmdTrashItem, map[string]any{"orgId": orgID, "itemKind": kind, "itemId": id}); rec.Code != 403 {
			t.Fatalf("trash %s = %d %s", kind, rec.Code, rec.Body)
		}
	}
}
