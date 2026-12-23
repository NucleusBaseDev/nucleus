package sqlite

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestWorkspaceTrash(t *testing.T) {
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	ws := created.Workspaces[0]
	hr := history.NewReader(NewHistoryStore(e.m))
	list := func(a access.Actor) []history.TrashedItem {
		t.Helper()
		items, err := hr.WorkspaceTrash(e.ctx, a, orgID, ws.ID)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	trash := func(kind, id string) map[string]any {
		t.Helper()
		p := map[string]any{"orgId": orgID, "itemKind": kind, "itemId": id}
		var unit history.Trashed
		_ = json.Unmarshal(e.run(history.CmdTrashItem, p), &unit)
		p["trashUnitId"], p["workspaceId"] = unit.TrashUnitID, ws.ID
		return p
	}
	folder, nested, child, separate := newID(), newID(), newID(), newID()
	e.run(kb.CmdCreateFolder, map[string]any{"orgId": orgID, "folderId": folder, "parentId": ws.HomeFolderID, "name": "Folder"})
	e.run(kb.CmdCreateFolder, map[string]any{"orgId": orgID, "folderId": nested, "parentId": folder, "name": "Nested"})
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": child, "folderId": nested, "name": "Child"})
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": separate, "folderId": nested, "name": "Separate"})
	pageUnit := trash("page", separate)
	folderUnit := trash("folder", folder)
	if rows := list(e.root); len(rows) != 2 || rows[0].ItemID != folder || !rows[0].CanPurge || !rows[1].ParentTrashed {
		t.Fatalf("trash = %+v", rows)
	}
	_, err := e.as(e.root, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeConflict, "parent_trashed")
	e.run(history.CmdRestoreWorkspaceItem, folderUnit)
	store := NewKBStore(e.m)
	if page, ok, _, err := store.Page(e.ctx, orgID, child); err != nil || !ok || page.FolderID != nested {
		t.Fatalf("missing child after folder restore: %v %v", ok, err)
	}
	if rows := list(e.root); len(rows) != 1 || rows[0].Location != "Nested" || rows[0].ParentTrashed {
		t.Fatalf("independent unit = %+v", rows)
	}

	// A stale confirmation cannot delete a newly trashed unit.
	newUnit := trash("folder", folder)
	_, err = e.as(e.root, history.CmdPurgeWorkspaceItem, folderUnit)
	refusedWith(t, err, pipeline.CodeNotFound, "")
	e.run(history.CmdPurgeWorkspaceItem, newUnit)
	if _, ok, _, err := store.Page(e.ctx, orgID, child); err != nil || ok {
		t.Fatalf("purged child still accessible: %v %v", ok, err)
	}
	if rows := list(e.root); len(rows) != 1 || rows[0].Location != "Home" {
		t.Fatalf("fallback = %+v", rows)
	}
	replacement := newID()
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": replacement, "folderId": ws.HomeFolderID, "name": "Separate"})
	_, err = e.as(e.root, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeConflict, "name_taken")
	trash("page", replacement)

	// Simulate an administrator whose access was reduced after deleting.
	editor := func(id string) access.Actor {
		return access.UserActor(id).WithGrants([]access.Grant{{OrgID: orgID, Kind: "kb", ID: ws.KBID, Role: access.RoleEditor}}, ancestry{e.m})
	}
	owner, other := editor(e.root.UserID), editor(newID())
	if rows := list(owner); len(rows) != 2 || rows[0].CanPurge || len(list(other)) != 0 {
		t.Fatalf("editor trash = %+v", rows)
	}
	_, err = e.as(other, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeForbidden, "")
	_, err = e.as(owner, history.CmdPurgeWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeForbidden, "")
	if _, err = e.as(owner, history.CmdRestoreWorkspaceItem, pageUnit); err != nil {
		t.Fatal(err)
	}
	if page, ok, _, err := store.Page(e.ctx, orgID, separate); err != nil || !ok || page.FolderID != ws.HomeFolderID {
		t.Fatalf("restore to Home: %v %v", ok, err)
	}

	project, issue := newID(), newID()
	e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": project, "workspaceId": ws.ID, "name": "Flow", "keyPrefix": "FLW"})
	e.run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": issue, "projectId": project, "title": "Ship"})
	e.run(links.CmdLinkIssuePage, map[string]any{"orgId": orgID, "linkId": newID(), "issueId": issue, "pageId": separate})
	issueUnit := trash("issue", issue)
	if rows := list(e.root); len(rows) != 2 || rows[0].Name != "FLW-1 Ship" || rows[0].Location != "Flow" {
		t.Fatalf("issue trash = %+v", rows)
	}
	e.run(history.CmdRestoreWorkspaceItem, issueUnit)
	issueUnit = trash("issue", issue)
	agent := access.AgentActor(e.root.UserID, "Root", "Agent")
	agent.Root = true
	for _, command := range []string{history.CmdPurgeWorkspaceItem, history.CmdRestoreWorkspaceItem} {
		_, err = e.as(agent, command, issueUnit)
		refusedWith(t, err, pipeline.CodeForbidden, "")
	}
	e.run(history.CmdPurgeWorkspaceItem, issueUnit)
	if leftovers := e.leftovers(orgID, issue); len(leftovers) != 0 {
		t.Fatalf("permanent delete left rows: %v", leftovers)
	}
	if n := e.auditKinds()[history.AuditItemPurged]; n != 2 {
		t.Fatalf("purge events = %d", n)
	}
}

// Items trashed within one clock tick still list newest first (BEN-78).
func TestWorkspaceTrashNewestFirstOnEqualTimes(t *testing.T) {
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	ws := created.Workspaces[0]
	var want []string
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		id := newID()
		e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": id, "folderId": ws.HomeFolderID, "name": name})
		e.run(history.CmdTrashItem, map[string]any{"orgId": orgID, "itemKind": "page", "itemId": id})
		want = append([]string{id}, want...)
	}
	f, err := e.m.acquire(e.ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.writer.ExecContext(e.ctx, `UPDATE trash_unit SET created_at = '2026-12-15T00:00:00.000000000Z'`)
	e.m.release(f)
	if err != nil {
		t.Fatal(err)
	}
	items, err := history.NewReader(NewHistoryStore(e.m)).WorkspaceTrash(e.ctx, e.root, orgID, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.ItemID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("trash order = %v, want newest first %v", got, want)
	}
}
