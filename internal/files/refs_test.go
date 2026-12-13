package files_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// refsEnv adds to env a Secret page holding an uploaded file, a second
// workspace with a page Mine, and an attacker who edits that workspace and
// the issue's project but cannot read Secret (grants are per workspace,
// KB or project).
type refsEnv struct {
	*env
	ws1, folder, secret, project string
	ws2, folder2, mine           string
	file                         string
	attacker                     access.Actor
}

func (e *refsEnv) actor(grants ...access.Grant) access.Actor {
	for i := range grants {
		grants[i].OrgID = e.org
	}
	return access.UserActor(uuid.NewV7().String()).WithGrants(grants, sqlite.NewOrgStore(e.m).Ancestry())
}

func newRefsEnv(t *testing.T) *refsEnv {
	t.Helper()
	e := &refsEnv{env: newEnv(t)}
	ctx := context.Background()
	pg, ok, err := kb.NewReader(sqlite.NewKBStore(e.m)).Page(ctx, e.root, e.org, e.page)
	if err != nil || !ok {
		t.Fatalf("page: %v %v", ok, err)
	}
	e.ws1, e.folder = pg.WorkspaceID, pg.FolderID
	var ws org.Workspace
	e.decode(e.run(e.root, org.CmdCreateWorkspace, map[string]any{"orgId": e.org, "workspaceId": uuid.NewV7().String(), "name": "Two"}), &ws)
	if ws.HomeFolderID == "" {
		t.Fatalf("workspace: %+v", ws)
	}
	e.ws2, e.folder2 = ws.ID, ws.HomeFolderID
	e.run(e.root, settings.CmdSet, map[string]any{"orgId": e.org, "level": "workspace", "scopeId": e.ws2, "key": settings.KeyKBEnabled, "value": true})
	e.secret, e.mine = uuid.NewV7().String(), uuid.NewV7().String()
	e.run(e.root, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": e.secret, "folderId": e.folder, "name": "Secret"})
	e.run(e.root, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": e.mine, "folderId": e.folder2, "name": "Mine"})
	info, err := e.upload(e.root, files.Item{Kind: files.KindPage, ID: e.secret}, "plan.png", "image/png", int64(len(png)), png)
	if err != nil {
		t.Fatal(err)
	}
	e.file = info.ID
	e.run(e.root, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.secret, "baseContentRevision": e.pageRev(e.secret),
		"markdown": "![plan](nucleus://file/" + e.file + ")\n"})
	v, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(ctx, e.root, e.org, "BRD-1")
	if err != nil || !ok {
		t.Fatalf("issue: %v %v", ok, err)
	}
	e.project = v.Project.ID
	e.attacker = e.actor(access.Grant{Kind: "workspace", ID: e.ws2, Role: access.RoleEditor},
		access.Grant{Kind: "project", ID: e.project, Role: access.RoleEditor})
	if access.CanRead(e.attacker, access.Target{Kind: "page", ID: e.secret, OrgID: e.org}) ||
		!access.Can(e.attacker, access.Action{Name: kb.CmdUpdatePageContent, MinRole: access.RoleEditor}, access.Target{Kind: "page", ID: e.mine, OrgID: e.org}) {
		t.Fatal("the attacker's grants are not as the test needs")
	}
	return e
}

func (e *refsEnv) pageRev(id string) int64 {
	e.t.Helper()
	pg, ok, err := kb.NewReader(sqlite.NewKBStore(e.m)).Page(context.Background(), e.root, e.org, id)
	if err != nil || !ok {
		e.t.Fatalf("page %s: %v %v", id, ok, err)
	}
	return pg.ContentRevision
}

func (e *refsEnv) issueRev() int64 {
	e.t.Helper()
	v, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(context.Background(), e.root, e.org, "BRD-1")
	if err != nil || !ok {
		e.t.Fatalf("issue: %v %v", ok, err)
	}
	return v.Issue.ContentRevision
}

// try dispatches and returns the error.
func (e *refsEnv) try(a access.Actor, name string, payload map[string]any) error {
	b, _ := json.Marshal(payload)
	_, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: a})
	return err
}

// textDoc is a tree of one paragraph holding text.
func textDoc(text string) map[string]any {
	return map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "text", "text": text}},
	}}}
}

func refused(t *testing.T, what string, err error) {
	t.Helper()
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != "file_ref" {
		t.Fatalf("%s: want validation file_ref, got %v", what, err)
	}
}

// unreadable checks the attacker cannot read the file through item.
func (e *refsEnv) unreadable(what string, item files.Item) {
	e.t.Helper()
	if _, err := e.r.Meta(context.Background(), e.attacker, e.org, e.file, item); code(err) != pipeline.CodeNotFound {
		e.t.Fatalf("%s: the file is served through %s %s: %v", what, item.Kind, item.ID, err)
	}
}

// A user who knows a file's id but cannot read the item that owns it (nor
// any item referring to it) cannot make an item they edit refer to it, by
// any content writer, so they cannot read it through that item.
func TestFileRefsRefusedWithoutAccess(t *testing.T) {
	e := newRefsEnv(t)
	mine := files.Item{Kind: files.KindPage, ID: e.mine}
	issue := files.Item{Kind: files.KindIssue, ID: e.issue}
	img := "![x](nucleus://file/" + e.file + ")\n"
	text := "see nucleus://file/" + e.file

	// Pages: tree, Markdown, section, link text, a new page.
	refused(t, "page tree", e.try(e.attacker, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "content": textDoc(text)}))
	refused(t, "page markdown", e.try(e.attacker, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "markdown": img}))
	refused(t, "page section", e.try(e.attacker, kb.CmdUpdatePageSection, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "section": "Notes", "after": "end", "markdown": "## Notes\n\n" + img}))
	refused(t, "link text", e.try(e.attacker, kb.CmdLinkPage, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "targetPageId": e.mine, "text": text}))
	e.unreadable("page writers", mine)

	// Issues: a new issue, the description (tree and section), comments.
	refused(t, "issue create", e.try(e.attacker, issues.CmdCreateIssue, map[string]any{"orgId": e.org, "issueId": uuid.NewV7().String(),
		"projectId": e.project, "title": "Copy", "markdown": img}))
	refused(t, "description tree", e.try(e.attacker, issues.CmdUpdateDescription, map[string]any{"orgId": e.org, "issueId": e.issue,
		"baseContentRevision": e.issueRev(), "content": textDoc(text)}))
	refused(t, "description section", e.try(e.attacker, issues.CmdUpdateDescriptionSection, map[string]any{"orgId": e.org, "issueId": e.issue,
		"baseContentRevision": e.issueRev(), "section": "Problem", "markdown": "## Problem\n\n" + img}))
	refused(t, "comment markdown", e.try(e.attacker, issues.CmdAddComment, map[string]any{"orgId": e.org, "issueId": e.issue,
		"commentId": uuid.NewV7().String(), "markdown": text}))
	refused(t, "comment tree", e.try(e.attacker, issues.CmdAddComment, map[string]any{"orgId": e.org, "issueId": e.issue,
		"commentId": uuid.NewV7().String(), "content": textDoc(text)}))
	e.unreadable("issue writers", issue)

	// A kept version is a reference too.
	refused(t, "kept version", e.try(e.attacker, history.CmdKeepAsVersion, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "content": textDoc(text)}))
	e.unreadable("kept version", mine)

	// A Markdown attachment is dropped as an unknown file.
	e.run(e.attacker, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "markdown": "Hi\n\n:::attachment{id=" + e.file + "}\n:::\n"})
	e.unreadable("attachment", mine)

	refused(t, "new page", e.try(e.attacker, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": uuid.NewV7().String(),
		"folderId": e.folder2, "name": "Copy", "markdown": img}))
	// An editor of the first workspace reads Secret: their copy is allowed.
	editor1 := e.actor(access.Grant{Kind: "workspace", ID: e.ws2, Role: access.RoleEditor},
		access.Grant{Kind: "workspace", ID: e.ws1, Role: access.RoleReadOnly})
	e.run(editor1, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": uuid.NewV7().String(), "folderId": e.folder2, "name": "Copy", "markdown": img})
}

// Legitimate copies keep working: a reader of the owner copies the ref; an
// edit that keeps a reference the editor could not add; a restore of a
// version that held it; copying from a page made from a template.
func TestFileRefsAllowedWithAccess(t *testing.T) {
	e := newRefsEnv(t)
	ctx := context.Background()
	mine := files.Item{Kind: files.KindPage, ID: e.mine}
	img := "![x](nucleus://file/" + e.file + ")\n"

	// Root (who reads Secret) pastes the ref into Mine.
	e.run(e.root, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "markdown": "Intro\n\n" + img})
	// The attacker edits Mine around it: the reference was there before.
	e.run(e.attacker, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "markdown": "Intro, edited\n\n" + img})
	if _, err := e.r.Meta(ctx, e.attacker, e.org, e.file, mine); err != nil {
		t.Fatalf("through Mine: %v", err)
	}
	// They save a version, remove the file and restore that version.
	var saved history.Saved
	e.decode(e.run(e.attacker, history.CmdSaveVersion, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.mine}), &saved)
	e.run(e.attacker, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.mine,
		"baseContentRevision": e.pageRev(e.mine), "markdown": "Gone\n"})
	with := saved.Version.ID
	pg, _, _ := kb.NewReader(sqlite.NewKBStore(e.m)).Page(ctx, e.root, e.org, e.mine)
	e.run(e.attacker, history.CmdRestoreVersion, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.mine,
		"versionId": with, "baseRevision": pg.Revision})
	if pg, _, _ = kb.NewReader(sqlite.NewKBStore(e.m)).Page(ctx, e.root, e.org, e.mine); !strings.Contains(string(pg.Content), e.file) {
		t.Fatalf("the restore lost the image: %s", pg.Content)
	}
	// They copy it into a comment: Mine, which they read, refers to it.
	e.run(e.attacker, issues.CmdAddComment, map[string]any{"orgId": e.org, "issueId": e.issue,
		"commentId": uuid.NewV7().String(), "markdown": img})

	// Templates: a file uploaded into Mine (the second workspace) is
	// referred to by a template in the first. A user of the first workspace
	// only makes a page from it, edits that page by Markdown, and copies
	// its attachment into another page there: the owner is unreadable to
	// them, but the template-made page they read refers to it.
	own, err := e.upload(e.root, mine, "notes.txt", "text/plain", 5, []byte("notes"))
	if err != nil {
		t.Fatal(err)
	}
	tpl := uuid.NewV7().String()
	e.run(e.root, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": tpl, "folderId": e.folder, "name": "Template",
		"markdown": ":::attachment{id=" + own.ID + "}\n:::\n"})
	e.run(e.root, kb.CmdSetPageTemplate, map[string]any{"orgId": e.org, "pageId": tpl, "isTemplate": true})
	user1 := e.actor(access.Grant{Kind: "workspace", ID: e.ws1, Role: access.RoleEditor})
	if access.CanRead(user1, access.Target{Kind: "page", ID: e.mine, OrgID: e.org}) {
		t.Fatal("user1 reads Mine")
	}
	made, other := uuid.NewV7().String(), uuid.NewV7().String()
	e.run(user1, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": made, "folderId": e.folder, "name": "Made", "templateId": tpl})
	e.run(user1, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": made, "baseContentRevision": e.pageRev(made),
		"markdown": "New intro\n\n:::attachment{id=" + own.ID + "}\n:::\n"})
	e.run(e.root, kb.CmdSetPageTemplate, map[string]any{"orgId": e.org, "pageId": tpl, "isTemplate": false})
	e.run(e.root, history.CmdTrashItem, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": tpl})
	e.run(user1, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": other, "folderId": e.folder, "name": "Other",
		"markdown": "Pasted\n\n:::attachment{id=" + own.ID + "}\n:::\n"})
	for _, id := range []string{made, other} {
		pg, _, _ := kb.NewReader(sqlite.NewKBStore(e.m)).Page(ctx, e.root, e.org, id)
		if !strings.Contains(string(pg.Content), `"fileId":"`+own.ID+`"`) {
			t.Fatalf("page %s lost the attachment: %s", id, pg.Content)
		}
		if _, err := e.r.Meta(ctx, user1, e.org, own.ID, files.Item{Kind: files.KindPage, ID: id}); err != nil {
			t.Fatalf("through %s: %v", id, err)
		}
	}
}
