package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Trash and restore by agents (FR-64, AD-4, AD-14, AD-28).

// as dispatches a command with the space's user and their current roles, as
// an agent or as the signed-in user.
func (s *space) as(kind access.ActorKind, commandID, name string, payload args) (result, error) {
	s.t.Helper()
	client := ""
	if kind == access.KindAgent {
		client = "codex"
	}
	a, err := s.env.org.ActorFor(context.Background(), s.userID, kind, client)
	if err != nil {
		s.t.Fatal(err)
	}
	if _, ok := payload["orgId"]; !ok {
		payload["orgId"] = s.org
	}
	b, err := json.Marshal(payload)
	if err != nil {
		s.t.Fatal(err)
	}
	raw, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: commandID, Name: name, Payload: b, Actor: a})
	if err != nil {
		return nil, err
	}
	var out result
	return out, json.Unmarshal(raw, &out)
}

// inWeb runs a command as the space's user signed in to the web app.
func (s *space) inWeb(name string, payload args) result {
	s.t.Helper()
	res, err := s.as(access.KindUser, uuid.NewV7().String(), name, payload)
	if err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (s *space) refusedFor(reason string, code pipeline.Code, tool string, a args) {
	s.t.Helper()
	if e := s.refused(code, tool, a); e.Details["reason"] != reason {
		s.t.Fatalf("%s reason = %v, want %s", tool, e.Details["reason"], reason)
	}
}

func (s *space) trashed() []result {
	s.t.Helper()
	return s.ok("trash_list", args{"workspaceId": s.ws}).list("items")
}

func (s *space) restoreArgs(unit result) args {
	return args{"workspaceId": s.ws, "trashUnitId": unit.str("trashUnitId")}
}

func (s *space) subIssue(title, parent string) string {
	s.t.Helper()
	return s.ok("issue_create", args{"projectId": s.project, "title": title, "parent": parent}).str("key")
}

// An Editor's agent trashes what the Editor created and nothing else.
func TestEditorAgentTrash(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")

	theirs := s.page(s.home, "Theirs", "t")
	ed.refusedFor("created_by", pipeline.CodeForbidden, "kb_trash_page", args{"pageId": theirs})
	ed.refusedFor("created_by", pipeline.CodeForbidden, "kb_trash_folder", args{"folderId": s.folder(s.home, "Their folder")})
	ed.refusedFor("created_by", pipeline.CodeForbidden, "issue_trash", args{"key": s.issue("Their issue").str("key")})

	box := ed.folder(ed.home, "Box")
	inner := ed.folder(box, "Inner")
	ed.page(inner, "Mine", "m")
	guest := s.page(inner, "Guest", "g")
	if e := ed.refused(pipeline.CodeForbidden, "kb_trash_folder", args{"folderId": box}); e.Details["reason"] != "created_by" || e.Details["count"] != 1.0 {
		t.Fatalf("details = %+v", e.Details)
	}
	if n := s.count("trash_unit"); n != 0 {
		t.Fatalf("a refusal left %d trash units", n)
	}
	s.ok("kb_move_page", args{"pageId": guest, "folderId": s.home})
	if got := ed.ok("kb_trash_folder", args{"folderId": box}); len(got.list("items")) != 3 {
		t.Fatalf("own folder = %+v", got)
	}
	ed.ok("kb_trash_page", args{"pageId": ed.page(ed.home, "Alone", "a")})

	ro := s.agent("rita", "read_only")
	ro.refused(pipeline.CodeForbidden, "kb_trash_page", args{"pageId": theirs})
}

func TestEditorAgentTrashSubIssues(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	parent := ed.issue("Epic").str("key")
	ed.subIssue("Mine", parent)
	deep := ed.subIssue("Middle", parent)
	theirs := s.subIssue("Theirs", deep)

	ed.refusedFor("sub_issues", pipeline.CodeValidation, "issue_trash", args{"key": parent})
	ed.refusedFor("sub_issues", pipeline.CodeForbidden, "issue_trash", args{"key": parent, "subIssues": "trash"})
	s.ok("issue_set_parent", args{"key": theirs, "parent": ""})
	if got := ed.ok("issue_trash", args{"key": parent, "subIssues": "trash"}); len(got.list("items")) != 3 {
		t.Fatalf("own set = %+v", got)
	}

	// Keeping the sub-issues needs only the issue to be the Editor's own.
	other := ed.issue("Second epic").str("key")
	kept := s.subIssue("Kept", other)
	if got := ed.ok("issue_trash", args{"key": other, "subIssues": "detach"}); len(got.list("detached")) != 1 {
		t.Fatalf("detach = %+v", got)
	}
	if got := s.ok("issue_get", args{"key": kept}); got["parent"] != nil {
		t.Fatalf("kept parent = %+v", got["parent"])
	}
}

// Projects and workspaces need an Admin, for users and agents alike.
func TestEditorTrashesNoContainer(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	for _, kind := range []access.ActorKind{access.KindUser, access.KindAgent} {
		for item, id := range map[string]string{"project": s.project, "workspace": s.ws} {
			t.Run(string(kind)+" "+item, func(t *testing.T) {
				_, err := ed.as(kind, uuid.NewV7().String(), history.CmdTrashItem, args{"itemKind": item, "itemId": id})
				wantCode(t, err, pipeline.CodeForbidden)
			})
		}
	}
}

func wantCode(t *testing.T, err error, code pipeline.Code) {
	t.Helper()
	if err == nil || pipeline.AsError(err).Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// An agent finds and restores what its user trashed, here or in the web app,
// and each trash and restore is one activity entry labelled with both.
func TestAgentRestore(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	folder := ed.folder(ed.home, "Box")
	page := ed.page(folder, "Spec", "text")
	epic := ed.issue("Epic")
	sub := ed.subIssue("Part", epic.str("key"))

	before := s.count("activity")
	folderUnit := ed.ok("kb_trash_folder", args{"folderId": folder})
	issueUnit := ed.inWeb(history.CmdTrashItem, args{"itemKind": "issue", "itemId": epic.str("issueId"), "subIssues": "trash"})
	items := ed.trashed()
	if len(items) != 2 || items[0].str("trashUnitId") != issueUnit.str("trashUnitId") || items[0].str("trashedBy") != "dev" ||
		items[1].str("trashedBy") != "dev (codex)" || items[1].str("name") != "Box" || items[1].str("location") != "Home" {
		t.Fatalf("trash = %+v", items)
	}
	if got := ed.ok("trash_restore", ed.restoreArgs(folderUnit)); got.str("itemId") != folder || got.str("location") != "Home" {
		t.Fatalf("restored folder = %+v", got)
	}
	ed.ok("trash_restore", ed.restoreArgs(issueUnit))
	if got := ed.ok("kb_read_page", args{"pageId": page}); got.str("markdown") != "text\n" {
		t.Fatalf("page = %+v", got)
	}
	ed.ok("issue_get", args{"key": sub})
	if len(ed.trashed()) != 0 {
		t.Fatal("restored units are still listed")
	}
	// Already restored.
	ed.refused(pipeline.CodeNotFound, "trash_restore", ed.restoreArgs(folderUnit))

	if n := s.count("activity") - before; n != 4 {
		t.Fatalf("activity entries = %d, want one per command", n)
	}
	feed := s.activity(args{"itemKind": "folder"})
	if len(feed) < 2 || feed[0].str("command") != history.CmdRestoreWorkspaceItem || feed[1].str("command") != history.CmdTrashItem ||
		feed[0].str("actorLabel") != "dev (codex)" || feed[1].str("actorLabel") != "dev (codex)" {
		t.Fatalf("activity = %+v", feed)
	}
}

func TestAgentRestoreConflicts(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	folder := ed.folder(ed.home, "Box")
	page := ed.page(folder, "Spec", "x")
	pageUnit := ed.ok("kb_trash_page", args{"pageId": page})
	folderUnit := ed.ok("kb_trash_folder", args{"folderId": folder})

	ed.refusedFor("parent_trashed", pipeline.CodeConflict, "trash_restore", ed.restoreArgs(pageUnit))
	ed.ok("trash_restore", ed.restoreArgs(folderUnit))
	taken := ed.page(folder, "spec", "y")
	ed.refusedFor("name_taken", pipeline.CodeConflict, "trash_restore", ed.restoreArgs(pageUnit))
	ed.ok("kb_rename_page", args{"pageId": taken, "name": "Other"})

	// The folder is deleted for good: the page returns to Home.
	folderUnit = ed.ok("kb_trash_folder", args{"folderId": folder})
	s.user(history.CmdPurgeWorkspaceItem, args{"workspaceId": s.ws, "itemKind": "folder", "itemId": folder, "trashUnitId": folderUnit.str("trashUnitId")})
	if got := ed.ok("trash_restore", ed.restoreArgs(pageUnit)); got.str("location") != "Home" {
		t.Fatalf("restored = %+v", got)
	}
}

// Deleting a Non-AI folder for good moves what was trashed from it earlier to
// Home, where it stays off limits to agents.
func TestPurgedFolderLeavesItsNonAITag(t *testing.T) {
	s := newSpace(t)
	outer := s.folder(s.home, "Outer")
	middle := s.folder(outer, "Middle")
	page, sub := s.page(middle, "Page", "x"), s.folder(middle, "Sub")
	plain := s.folder(s.home, "Plain")
	free := s.page(plain, "Free", "x")
	units := map[string]result{
		"page":   s.ok("kb_trash_page", args{"pageId": page}),
		"folder": s.ok("kb_trash_folder", args{"folderId": sub}),
	}
	freeUnit := s.ok("kb_trash_page", args{"pageId": free})
	s.tagByUser(kb.CmdSetNonAITag, kb.KindFolder, outer)
	for _, f := range []string{middle, plain} {
		unit := s.inWeb(history.CmdTrashItem, args{"itemKind": "folder", "itemId": f})
		s.user(history.CmdPurgeWorkspaceItem, args{"workspaceId": s.ws, "itemKind": "folder", "itemId": f, "trashUnitId": unit.str("trashUnitId")})
	}
	for kind, unit := range units {
		s.refused(pipeline.CodeNonAI, "trash_restore", s.restoreArgs(unit))
		s.inWeb(history.CmdRestoreWorkspaceItem, args{"workspaceId": s.ws, "itemKind": kind,
			"itemId": unit.list("items")[0].str("id"), "trashUnitId": unit.str("trashUnitId")})
	}
	s.refused(pipeline.CodeNonAI, "kb_rename_page", args{"pageId": page, "name": "Mine"})
	s.refused(pipeline.CodeNonAI, "kb_rename_folder", args{"folderId": sub, "name": "Mine"})
	s.ok("trash_restore", s.restoreArgs(freeUnit))
	s.ok("kb_rename_page", args{"pageId": free, "name": "Free again"})
}

// A replay returns the first result and restores nothing again.
func TestAgentRestoreReplay(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	page := ed.page(ed.home, "Spec", "x")
	restore := func(id, unit string) (result, error) {
		return ed.as(access.KindAgent, id, history.CmdRestoreWorkspaceItem,
			args{"workspaceId": s.ws, "itemKind": "page", "itemId": page, "trashUnitId": unit})
	}
	unit := ed.ok("kb_trash_page", args{"pageId": page}).str("trashUnitId")
	id := uuid.NewV7().String()
	first, err := restore(id, unit)
	if err != nil {
		t.Fatal(err)
	}
	ed.ok("kb_trash_page", args{"pageId": page})
	rows := s.count("activity")
	again, err := restore(id, unit)
	if err != nil || again.str("itemId") != first.str("itemId") || s.count("activity") != rows || len(ed.trashed()) != 1 {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	// The old unit id under a new command names nothing.
	_, err = restore(uuid.NewV7().String(), unit)
	wantCode(t, err, pipeline.CodeNotFound)
}

// Only the token's user's own deletions, whatever the role.
func TestAgentRestoresOnlyItsUsersDeletions(t *testing.T) {
	s := newSpace(t)
	ed, boss := s.agent("dev", "editor"), s.agent("boss", "admin")

	byRoot := s.ok("kb_trash_page", args{"pageId": ed.page(ed.home, "Dev's", "x")})
	byDev := ed.ok("kb_trash_page", args{"pageId": ed.page(ed.home, "Dev's other", "x")})
	if len(ed.trashed()) != 1 || len(boss.trashed()) != 0 || len(s.trashed()) != 1 {
		t.Fatalf("lists = %+v, %+v, %+v", ed.trashed(), boss.trashed(), s.trashed())
	}
	// An Editor can't see others' deletions; an Admin and root can, and are refused.
	ed.refused(pipeline.CodeNotFound, "trash_restore", ed.restoreArgs(byRoot))
	boss.refusedFor("trashed_by", pipeline.CodeForbidden, "trash_restore", boss.restoreArgs(byRoot))
	s.refusedFor("trashed_by", pipeline.CodeForbidden, "trash_restore", s.restoreArgs(byDev))
	s.refused(pipeline.CodeValidation, "trash_restore", args{"workspaceId": s.ws, "trashUnitId": "nope"})
	s.agent("nobody", "").refused(pipeline.CodeNotFound, "trash_restore", s.restoreArgs(byDev))

	// The person restores in the web app what their agent may not.
	boss.inWeb(history.CmdRestoreWorkspaceItem, args{"workspaceId": s.ws, "itemKind": "page",
		"itemId": byRoot.list("items")[0].str("id"), "trashUnitId": byRoot.str("trashUnitId")})

	// Without edit access any more, not even their own.
	s.dispatch(org.CmdGrantRole, args{"orgId": s.org, "userId": ed.userID, "resourceKind": "org", "resourceId": s.org, "role": "read_only"})
	if len(ed.trashed()) != 0 {
		t.Fatal("a reader's agent lists restorable items")
	}
	ed.refused(pipeline.CodeNotFound, "trash_restore", ed.restoreArgs(byDev))
}

// The Non-AI guard covers the item, the folders above it and what comes back
// with it, however they came to be tagged.
func TestAgentRestoreNonAI(t *testing.T) {
	s := newSpace(t)
	trash := func(kind, id string) result {
		return s.inWeb(history.CmdTrashItem, args{"itemKind": kind, "itemId": id})
	}

	tagged := s.page(s.home, "Tagged", "x")
	s.tagByUser(kb.CmdSetNonAITag, kb.KindPage, tagged)
	outer := s.folder(s.home, "Outer")
	middle := s.folder(outer, "Middle")
	below := s.page(middle, "Below", "x")
	inBelow := s.ok("kb_trash_page", args{"pageId": below})
	sub := s.folder(middle, "Sub")
	underOuter := s.ok("kb_trash_folder", args{"folderId": sub})
	s.tagByUser(kb.CmdSetNonAITag, kb.KindFolder, outer)
	holder := s.folder(s.home, "Holder")
	deep := s.folder(holder, "Deep")
	s.tagByUser(kb.CmdSetNonAITag, kb.KindPage, s.page(deep, "Secret", "x"))
	holder2 := s.folder(s.home, "Holder 2")
	s.tagByUser(kb.CmdSetNonAITag, kb.KindFolder, s.folder(holder2, "Secret folder"))

	units := map[string]result{
		"the page":             trash("page", tagged),
		"a folder far above":   inBelow,
		"above a folder":       underOuter,
		"a page inside":        trash("folder", holder),
		"a folder inside":      trash("folder", holder2),
		"inside a trashed one": trash("folder", middle),
	}
	for name, unit := range units {
		t.Run(name, func(t *testing.T) {
			if e := structured[pipeline.Error](t, s.tool("trash_restore", s.restoreArgs(unit))); e.Code != pipeline.CodeNonAI {
				t.Fatalf("code = %s, want non_ai", e.Code)
			}
		})
	}
	if n := s.count("trash_unit"); n != len(units) {
		t.Fatalf("units left = %d", n)
	}
	// Once the tag is gone the agent may restore.
	s.tagByUser(kb.CmdRemoveTag, kb.KindFolder, outer)
	s.ok("trash_restore", s.restoreArgs(units["inside a trashed one"]))
	s.ok("trash_restore", s.restoreArgs(inBelow))
}

// The comment tools follow the same restore rule.
func TestAgentRestoreComment(t *testing.T) {
	s := newSpace(t)
	ed := s.agent("dev", "editor")
	key := s.issue("Paint").str("key")
	comment := func(by *space) args {
		return args{"key": key, "commentId": by.ok("issue_comment_add", args{"key": key, "markdown": "hi"}).str("id")}
	}
	own := comment(ed)
	ed.ok("issue_comment_trash", own)
	s.refusedFor("trashed_by", pipeline.CodeForbidden, "issue_comment_restore", own)
	ed.ok("issue_comment_restore", own)

	// An Admin trashed it: the author's agent can't bring it back, the author can.
	s.ok("issue_comment_trash", own)
	ed.refusedFor("trashed_by", pipeline.CodeForbidden, "issue_comment_restore", own)
	issueID := s.ok("issue_get", args{"key": key}).str("issueId")
	ed.inWeb(issues.CmdRestoreComment, args{"issueId": issueID, "commentId": own["commentId"]})
	s.ok("issue_comment_trash", own)
	s.ok("issue_comment_restore", own)
}

// No agent deletes permanently, nor trashes or restores a container, whatever its
// user's role and whoever trashed the item.
func TestAgentsNeverPurge(t *testing.T) {
	s := newSpace(t)
	agents := map[string]*space{"root": s, "admin": s.agent("boss", "admin"), "editor": s.agent("dev", "editor")}
	for role, a := range agents {
		page := a.page(a.home, "Page of "+role, "x")
		pageUnit := a.ok("kb_trash_page", args{"pageId": page}).str("trashUnitId")
		key := a.issue("Issue of " + role)
		c := a.ok("issue_comment_add", args{"key": key.str("key"), "markdown": "hi"}).str("id")
		a.ok("issue_comment_trash", args{"key": key.str("key"), "commentId": c})
		issue := a.issue("Trashed of " + role).str("key")
		issueUnit := a.ok("issue_trash", args{"key": issue})
		project := s.createProject(s.org, s.ws, "Project of "+role, "P"+strings.ToUpper(role))
		s.user(history.CmdTrashItem, args{"itemKind": "project", "itemId": project})
		workspace := uuid.NewV7().String()
		s.user(org.CmdCreateWorkspace, args{"workspaceId": workspace, "name": "Workspace of " + role})
		s.user(history.CmdTrashItem, args{"itemKind": "workspace", "itemId": workspace})
		gone, _ := s.createOrg("Org of " + role)
		s.dispatch(org.CmdTrashOrg, args{"orgId": gone})

		units := s.count("trash_unit")
		for name, tc := range map[string]struct {
			command string
			payload args
		}{
			"purge page": {history.CmdPurgeWorkspaceItem, args{"workspaceId": s.ws, "itemKind": "page", "itemId": page, "trashUnitId": pageUnit}},
			"purge issue": {history.CmdPurgeWorkspaceItem, args{"workspaceId": s.ws, "itemKind": "issue",
				"itemId": issueUnit.list("items")[0].str("id"), "trashUnitId": issueUnit.str("trashUnitId")}},
			"purge comment":     {issues.CmdPurgeComment, args{"issueId": key.str("issueId"), "commentId": c}},
			"purge project":     {history.CmdPurgeItem, args{"itemKind": "project", "itemId": project}},
			"purge workspace":   {history.CmdPurgeItem, args{"itemKind": "workspace", "itemId": workspace}},
			"purge org":         {org.CmdPurgeOrg, args{"orgId": gone}},
			"restore project":   {history.CmdRestoreItem, args{"itemKind": "project", "itemId": project}},
			"restore workspace": {history.CmdRestoreItem, args{"itemKind": "workspace", "itemId": workspace}},
			"restore org":       {org.CmdRestoreOrg, args{"orgId": gone}},
			"trash project":     {history.CmdTrashItem, args{"itemKind": "project", "itemId": s.project}},
			"trash workspace":   {history.CmdTrashItem, args{"itemKind": "workspace", "itemId": s.ws}},
			"trash org":         {org.CmdTrashOrg, args{"orgId": s.org}},
		} {
			t.Run(role+" "+name, func(t *testing.T) {
				_, err := a.as(access.KindAgent, uuid.NewV7().String(), tc.command, tc.payload)
				if err == nil {
					t.Fatal("allowed")
				}
				if got := pipeline.AsError(err).Code; got != pipeline.CodeForbidden && got != pipeline.CodeNotFound {
					t.Fatalf("code = %s", got)
				}
				if role == "root" && !strings.Contains(err.Error(), "only for signed-in users") {
					t.Fatalf("root's agent was refused for another reason: %v", err)
				}
			})
		}
		if n := s.count("trash_unit"); n != units {
			t.Fatalf("%s's agent changed the trash: %d units, had %d", role, n, units)
		}
	}
}

// A long trash pages by nextCursor, also when the last unit of a page was
// restored meanwhile.
func TestTrashListPages(t *testing.T) {
	s := newSpace(t)
	const n = 200
	for i := range n {
		id := uuid.NewV7().String()
		s.user(kb.CmdCreatePage, args{"pageId": id, "folderId": s.home, "name": fmt.Sprintf("Old page number %d", i)})
		s.user(history.CmdTrashItem, args{"itemKind": "page", "itemId": id})
	}
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for pages == 0 || cursor != "" {
		a := args{"workspaceId": s.ws}
		if cursor != "" {
			a["cursor"] = cursor
		}
		got := s.ok("trash_list", a)
		items := got.list("items")
		for _, it := range items {
			seen[it.str("itemId")] = true
		}
		cursor = got.str("nextCursor")
		if cursor != "" {
			s.ok("trash_restore", s.restoreArgs(items[len(items)-1]))
		}
		pages++
	}
	if pages < 2 || len(seen) != n {
		t.Fatalf("%d pages list %d of %d items", pages, len(seen), n)
	}
	s.refused(pipeline.CodeValidation, "trash_list", args{"workspaceId": s.ws, "cursor": "nonsense"})
}
