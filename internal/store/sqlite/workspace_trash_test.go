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
	e := newWorkspaceTrashEnv(t)
	folder, child, separate, pageUnit, folderUnit := e.trashedFolderComesBack(t)
	e.purgeMovesOtherUnitsHome(t, folder, child, pageUnit, folderUnit)
	e.editorsRestoreTheirOwn(t, separate, pageUnit)
	e.purgedIssueLeavesNothing(t, separate)
	if n := e.auditKinds()[history.AuditItemPurged]; n != 2 {
		t.Fatalf("purge events = %d", n)
	}
}

type workspaceTrashEnv struct {
	*trashEnv
	orgID string
	ws    org.Workspace
}

func newWorkspaceTrashEnv(t *testing.T) *workspaceTrashEnv {
	t.Helper()
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	return &workspaceTrashEnv{trashEnv: e, orgID: orgID, ws: created.Workspaces[0]}
}

func (e *workspaceTrashEnv) list(a access.Actor) []history.TrashedItem {
	e.t.Helper()
	items, err := history.NewReader(NewHistoryStore(e.m)).WorkspaceTrash(e.ctx, a, e.orgID, e.ws.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return items
}

// trash moves an item to the trash and returns the payload that restores or
// purges its unit.
func (e *workspaceTrashEnv) trash(kind, id string) map[string]any {
	e.t.Helper()
	p := map[string]any{"orgId": e.orgID, "itemKind": kind, "itemId": id}
	var unit history.Trashed
	_ = json.Unmarshal(e.run(history.CmdTrashItem, p), &unit)
	p["trashUnitId"], p["workspaceId"] = unit.TrashUnitID, e.ws.ID
	return p
}

// A folder comes back with the page trashed with it; a page trashed before
// it is a unit of its own, and waits for the folder.
func (e *workspaceTrashEnv) trashedFolderComesBack(t *testing.T) (folder, child, separate string, pageUnit, folderUnit map[string]any) {
	t.Helper()
	nested := newID()
	folder, child, separate = newID(), newID(), newID()
	e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.orgID, "folderId": folder, "parentId": e.ws.HomeFolderID, "name": "Folder"})
	e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.orgID, "folderId": nested, "parentId": folder, "name": "Nested"})
	e.run(kb.CmdCreatePage, map[string]any{"orgId": e.orgID, "pageId": child, "folderId": nested, "name": "Child"})
	e.run(kb.CmdCreatePage, map[string]any{"orgId": e.orgID, "pageId": separate, "folderId": nested, "name": "Separate"})
	pageUnit = e.trash("page", separate)
	folderUnit = e.trash("folder", folder)
	if rows := e.list(e.root); len(rows) != 2 || rows[0].ItemID != folder || !rows[0].CanPurge || !rows[1].ParentTrashed {
		t.Fatalf("trash = %+v", rows)
	}
	_, err := e.as(e.root, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeConflict, "parent_trashed")
	e.run(history.CmdRestoreWorkspaceItem, folderUnit)
	if page, ok, _, err := NewKBStore(e.m).Page(e.ctx, e.orgID, child); err != nil || !ok || page.FolderID != nested {
		t.Fatalf("missing child after folder restore: %v %v", ok, err)
	}
	if rows := e.list(e.root); len(rows) != 1 || rows[0].Location != "Nested" || rows[0].ParentTrashed {
		t.Fatalf("independent unit = %+v", rows)
	}
	return folder, child, separate, pageUnit, folderUnit
}

func (e *workspaceTrashEnv) purgeMovesOtherUnitsHome(t *testing.T, folder, child string, pageUnit, folderUnit map[string]any) {
	t.Helper()
	// A stale confirmation cannot delete a newly trashed unit.
	newUnit := e.trash("folder", folder)
	_, err := e.as(e.root, history.CmdPurgeWorkspaceItem, folderUnit)
	refusedWith(t, err, pipeline.CodeNotFound, "")
	e.run(history.CmdPurgeWorkspaceItem, newUnit)
	if _, ok, _, err := NewKBStore(e.m).Page(e.ctx, e.orgID, child); err != nil || ok {
		t.Fatalf("purged child still accessible: %v %v", ok, err)
	}
	if rows := e.list(e.root); len(rows) != 1 || rows[0].Location != "Home" {
		t.Fatalf("fallback = %+v", rows)
	}
	replacement := newID()
	e.run(kb.CmdCreatePage, map[string]any{"orgId": e.orgID, "pageId": replacement, "folderId": e.ws.HomeFolderID, "name": "Separate"})
	_, err = e.as(e.root, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeConflict, "name_taken")
	e.trash("page", replacement)
}

func (e *workspaceTrashEnv) editorsRestoreTheirOwn(t *testing.T, separate string, pageUnit map[string]any) {
	t.Helper()
	// Simulate an administrator whose access was reduced after deleting.
	editor := func(id string) access.Actor {
		return access.UserActor(id).WithGrants([]access.Grant{{OrgID: e.orgID, Kind: "kb", ID: e.ws.KBID, Role: access.RoleEditor}}, ancestry{e.m})
	}
	owner, other := editor(e.root.UserID), editor(newID())
	if rows := e.list(owner); len(rows) != 2 || rows[0].CanPurge || len(e.list(other)) != 0 {
		t.Fatalf("editor trash = %+v", rows)
	}
	_, err := e.as(other, history.CmdRestoreWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeForbidden, "")
	_, err = e.as(owner, history.CmdPurgeWorkspaceItem, pageUnit)
	refusedWith(t, err, pipeline.CodeForbidden, "")
	if _, err = e.as(owner, history.CmdRestoreWorkspaceItem, pageUnit); err != nil {
		t.Fatal(err)
	}
	if page, ok, _, err := NewKBStore(e.m).Page(e.ctx, e.orgID, separate); err != nil || !ok || page.FolderID != e.ws.HomeFolderID {
		t.Fatalf("restore to Home: %v %v", ok, err)
	}
}

func (e *workspaceTrashEnv) purgedIssueLeavesNothing(t *testing.T, separate string) {
	t.Helper()
	project, issue := newID(), newID()
	e.run(issues.CmdCreateProject, map[string]any{"orgId": e.orgID, "projectId": project, "workspaceId": e.ws.ID, "name": "Flow", "keyPrefix": "FLW"})
	e.run(issues.CmdCreateIssue, map[string]any{"orgId": e.orgID, "issueId": issue, "projectId": project, "title": "Ship"})
	e.run(links.CmdLinkIssuePage, map[string]any{"orgId": e.orgID, "linkId": newID(), "issueId": issue, "pageId": separate})
	issueUnit := e.trash("issue", issue)
	if rows := e.list(e.root); len(rows) != 2 || rows[0].Name != "FLW-1 Ship" || rows[0].Location != "Flow" {
		t.Fatalf("issue trash = %+v", rows)
	}
	e.run(history.CmdRestoreWorkspaceItem, issueUnit)
	issueUnit = e.trash("issue", issue)
	agent := access.AgentActor(e.root.UserID, "Root", "Agent")
	agent.Root = true
	_, err := e.as(agent, history.CmdPurgeWorkspaceItem, issueUnit)
	refusedWith(t, err, pipeline.CodeForbidden, "")
	e.run(history.CmdPurgeWorkspaceItem, issueUnit)
	if leftovers := e.leftovers(e.orgID, issue); len(leftovers) != 0 {
		t.Fatalf("permanent delete left rows: %v", leftovers)
	}
}

// Items trashed within one clock tick still list newest first.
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
