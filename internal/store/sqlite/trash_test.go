package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

type trashEnv struct {
	t    *testing.T
	ctx  context.Context
	m    *Manager
	d    *pipeline.Dispatcher
	root access.Actor
}

func newTrashEnv(t *testing.T) *trashEnv {
	ctx := context.Background()
	m, err := Open(ctx, t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	d := pipeline.New(m, pipeline.Hooks{
		Auditor: AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
		Committed: pipeline.Committers{NewTrashFiles(m, nil)},
	}, nil)
	return &trashEnv{t: t, ctx: ctx, m: m, d: d, root: access.RootActor(org.RootUserID)}
}

func newID() string { return uuid.NewV7().String() }

func (e *trashEnv) as(a access.Actor, name string, payload map[string]any) (json.RawMessage, error) {
	b, _ := json.Marshal(payload)
	return e.d.Dispatch(e.ctx, pipeline.Envelope{CommandID: newID(), Name: name, Payload: b, Actor: a})
}

func (e *trashEnv) run(name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	raw, err := e.as(e.root, name, payload)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return raw
}

// refused checks a refusal's code and reason.
func refusedWith(t *testing.T, err error, code pipeline.Code, reason string) {
	t.Helper()
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != code || (reason != "" && pe.Details["reason"] != reason) {
		t.Fatalf("err = %v, want %s %s", err, code, reason)
	}
}

// leftovers counts, in every table of the org file, the rows whose text
// columns equal one of ids: a permanent delete must leave none.
func (e *trashEnv) leftovers(orgID string, ids ...string) map[string]int {
	e.t.Helper()
	out := map[string]int{}
	err := e.m.Read(e.ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		tables, err := queryRows(e.ctx, q, scanText, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
		if err != nil {
			return err
		}
		for _, table := range tables {
			names, err := queryRows(e.ctx, q, scanText, `SELECT name FROM pragma_table_info(?)`, table)
			if err != nil {
				return err
			}
			for _, col := range names {
				for _, id := range ids {
					var n int
					if err := q.QueryRowContext(e.ctx, `SELECT count(*) FROM "`+table+`" WHERE "`+col+`" = ?`, id).Scan(&n); err != nil {
						return err
					}
					if n > 0 {
						out[table+"."+col] += n
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *trashEnv) auditKinds() map[string]int {
	e.t.Helper()
	out := map[string]int{}
	err := e.m.Read(e.ctx, pipeline.InstanceFile(), func(q Querier) error {
		return eachRow(e.ctx, q, func(row scanner) error {
			var k string
			var n int
			if err := row.Scan(&k, &n); err != nil {
				return err
			}
			out[k] = n
			return nil
		}, `SELECT kind, count(*) FROM audit_log GROUP BY kind`)
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

// FR-20, FR-21: a project and a workspace go to the trash as one
// unit, are hidden, come back intact, and a permanent delete leaves nothing.
func TestContainerTrash(t *testing.T) {
	e := newContainerTrashEnv(t)
	e.trashedProjectIsHidden(t)
	e.projectWaitsForItsWorkspace(t)
	e.takenNameIsRefused(t)
	e.purgeLeavesNothing(t)
	audit := e.auditKinds()
	if audit[history.AuditContainerTrashed] != 4 || audit[history.AuditContainerRestored] != 2 || audit[history.AuditContainerPurged] != 2 {
		t.Fatalf("audit = %v", audit)
	}
}

type containerTrashEnv struct {
	*trashEnv
	orgID, ws1, ws2, project, issue string
	w2                              org.Workspace // ws2 as created
}

func newContainerTrashEnv(t *testing.T) *containerTrashEnv {
	t.Helper()
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	ws1, home1 := created.Workspaces[0].ID, created.Workspaces[0].HomeFolderID
	ws2 := newID()
	var w2 org.Workspace
	_ = json.Unmarshal(e.run(org.CmdCreateWorkspace, map[string]any{"orgId": orgID, "workspaceId": ws2, "name": "Labs"}), &w2)

	project := newID()
	e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": project, "workspaceId": ws1, "name": "Flow", "keyPrefix": "FLW"})
	issue := newID()
	e.run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": issue, "projectId": project, "title": "Ship"})
	page := newID()
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": page, "folderId": home1, "name": "Spec"})
	e.run(links.CmdLinkIssuePage, map[string]any{"orgId": orgID, "linkId": newID(), "issueId": issue, "pageId": page})
	e.run(history.CmdSaveVersion, map[string]any{"orgId": orgID, "itemKind": "issue", "itemId": issue})
	e.run(issues.CmdOpenToday, map[string]any{"orgId": orgID})
	const choices = ":::choose-one\n- [ ] Red\n:::\n"
	e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": orgID, "pageId": page, "baseContentRevision": 1, "markdown": choices})
	e.run(kb.CmdSetChoicesDone, map[string]any{"orgId": orgID, "pageId": page, "done": true})
	e.run(issues.CmdUpdateDescription, map[string]any{"orgId": orgID, "issueId": issue, "baseContentRevision": 1, "markdown": choices})
	e.run(issues.CmdSetChoicesDone, map[string]any{"orgId": orgID, "issueId": issue, "done": true})
	return &containerTrashEnv{trashEnv: e, orgID: orgID, ws1: ws1, ws2: ws2, project: project, issue: issue, w2: w2}
}

func (e *containerTrashEnv) trash(kind, id string) error {
	_, err := e.as(e.root, history.CmdTrashItem, map[string]any{"orgId": e.orgID, "itemKind": kind, "itemId": id})
	return err
}

func (e *containerTrashEnv) trashedProjectIsHidden(t *testing.T) {
	t.Helper()
	ir := issues.NewReader(NewIssuesStore(e.m))
	hr := history.NewReader(NewHistoryStore(e.m))
	// A trashed project is hidden with its issues and listed in the trash.
	if err := e.trash("project", e.project); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := ir.Issues(e.ctx, e.root, e.orgID, e.project, issues.ListQuery{}, "", 1); err != nil || ok {
		t.Fatalf("trashed project readable: ok=%v err=%v", ok, err)
	}
	if _, ok, err := ir.IssueByKey(e.ctx, e.root, e.orgID, "FLW-1"); err != nil || ok {
		t.Fatalf("issue of a trashed project readable: ok=%v err=%v", ok, err)
	}
	list, err := hr.TrashedContainers(e.ctx, e.root, e.orgID)
	if err != nil || len(list) != 1 || list[0].ItemID != e.project || list[0].Issues != 1 || list[0].KeyPrefix != "FLW" {
		t.Fatalf("trash = %+v, %v", list, err)
	}
}

func (e *containerTrashEnv) projectWaitsForItsWorkspace(t *testing.T) {
	t.Helper()
	ir := issues.NewReader(NewIssuesStore(e.m))
	hr := history.NewReader(NewHistoryStore(e.m))
	// Its workspace goes too; the project waits for it.
	if err := e.trash("workspace", e.ws1); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, e.trash("workspace", e.ws2), pipeline.CodeConflict, "last")
	_, err := e.as(e.root, history.CmdRestoreItem, map[string]any{"orgId": e.orgID, "itemKind": "project", "itemId": e.project})
	refusedWith(t, err, pipeline.CodeConflict, "parent_trashed")
	if list, _ := hr.TrashedContainers(e.ctx, e.root, e.orgID); len(list) != 1 || list[0].ItemKind != "workspace" || list[0].Projects != 1 || list[0].Pages != 1 {
		t.Fatalf("trash with the workspace = %+v", list)
	}
	e.run(history.CmdRestoreItem, map[string]any{"orgId": e.orgID, "itemKind": "workspace", "itemId": e.ws1})
	e.run(history.CmdRestoreItem, map[string]any{"orgId": e.orgID, "itemKind": "project", "itemId": e.project})
	if _, ok, err := ir.IssueByKey(e.ctx, e.root, e.orgID, "FLW-1"); err != nil || !ok {
		t.Fatalf("restored issue: ok=%v err=%v", ok, err)
	}
	_, err = e.as(e.root, history.CmdRestoreItem, map[string]any{"orgId": e.orgID, "itemKind": "project", "itemId": e.project})
	refusedWith(t, err, pipeline.CodeConflict, "not_trashed")
}

func (e *containerTrashEnv) takenNameIsRefused(t *testing.T) {
	t.Helper()
	// A workspace whose name was taken while it was trashed is refused.
	if err := e.trash("workspace", e.ws2); err != nil {
		t.Fatal(err)
	}
	e.run(org.CmdCreateWorkspace, map[string]any{"orgId": e.orgID, "workspaceId": newID(), "name": "labs"})
	_, err := e.as(e.root, history.CmdRestoreItem, map[string]any{"orgId": e.orgID, "itemKind": "workspace", "itemId": e.ws2})
	refusedWith(t, err, pipeline.CodeConflict, "name_taken")
}

func (e *containerTrashEnv) purgeLeavesNothing(t *testing.T) {
	t.Helper()
	// Permanent delete: refused to agents and for a live container; then
	// nothing of the project is left.
	agent := access.AgentActor(org.RootUserID, "Root", "Claude Code")
	agent.Root = true
	if err := e.trash("project", e.project); err != nil {
		t.Fatal(err)
	}
	_, err := e.as(agent, history.CmdPurgeItem, map[string]any{"orgId": e.orgID, "itemKind": "project", "itemId": e.project})
	refusedWith(t, err, pipeline.CodeForbidden, "")
	_, err = e.as(e.root, history.CmdPurgeItem, map[string]any{"orgId": e.orgID, "itemKind": "workspace", "itemId": e.ws1})
	refusedWith(t, err, pipeline.CodeConflict, "not_trashed")
	themeStore := NewSettingsStore(e.m)
	projectImage, workspaceImage := newID(), newID()
	for id, scope := range map[string]settings.Scope{
		projectImage: {OrgID: e.orgID, ProjectID: e.project}, workspaceImage: {OrgID: e.orgID, WorkspaceID: e.ws2},
	} {
		if err := themeStore.SaveThemeAsset(e.ctx, settings.ThemeAsset{ID: id, Scope: scope, ContentType: "image/webp", Bytes: []byte("image")}); err != nil {
			t.Fatal(err)
		}
	}
	e.run(history.CmdPurgeItem, map[string]any{"orgId": e.orgID, "itemKind": "project", "itemId": e.project})
	if _, found, err := themeStore.ThemeAsset(e.ctx, projectImage); err != nil || found {
		t.Fatalf("project image after purge: found=%v err=%v", found, err)
	}
	if left := e.leftovers(e.orgID, e.project, e.issue); len(left) != 0 {
		t.Fatalf("after deleting the project: %v", left)
	}

	// The trashed workspace goes with its KB and pages.
	e.run(history.CmdPurgeItem, map[string]any{"orgId": e.orgID, "itemKind": "workspace", "itemId": e.ws2})
	if _, found, err := themeStore.ThemeAsset(e.ctx, workspaceImage); err != nil || found {
		t.Fatalf("workspace image after purge: found=%v err=%v", found, err)
	}
	if left := e.leftovers(e.orgID, e.ws2, e.w2.KBID, e.w2.HomeFolderID); len(left) != 0 {
		t.Fatalf("after deleting the workspace: %v", left)
	}
}

// A move that stopped part-way has moved the files and left the .db, so
// startup finds it and finishes the rest.
func TestStartupFinishesAPartWayOrgMove(t *testing.T) {
	e := newTrashEnv(t)
	orgID := newID()
	e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"})
	e.run(org.CmdTrashOrg, map[string]any{"orgId": orgID})
	live := filepath.Join(e.m.Dir(), "orgs", orgID+".db")
	trashed := filepath.Join(e.m.Dir(), "trash", "orgs", orgID+".db")
	if err := os.Rename(trashed, live); err != nil {
		t.Fatal(err)
	}
	if fixed, err := e.m.ReconcileTrash(e.ctx); err != nil || !slices.Equal(fixed, []string{orgID}) {
		t.Fatalf("fixed = %v, %v", fixed, err)
	}
	if _, err := os.Stat(trashed); err != nil {
		t.Fatal(err)
	}
}

// FR-20 (AD-28): an organization goes to the instance trash, its
// file to data/trash/orgs/; root restores or deletes it for good, and
// startup reconciliation finishes a file step that did not run.
func TestOrgTrash(t *testing.T) {
	e := newOrgTrashEnv(t)
	e.trashAndRestoreMoveTheFile(t)
	e.startupFinishesTheTrash(t)
	e.purgeDeletesTheOrg(t)
	audit := e.auditKinds()
	if audit[org.AuditOrgTrashed] != 1 || audit[org.AuditOrgRestored] != 1 || audit[org.AuditOrgPurged] != 1 {
		t.Fatalf("audit = %v", audit)
	}
}

type orgTrashEnv struct {
	*trashEnv
	orgID, live, trashed string // the organization, and its file's two places
}

func newOrgTrashEnv(t *testing.T) *orgTrashEnv {
	t.Helper()
	e := newTrashEnv(t)
	orgID := newID()
	e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"})
	return &orgTrashEnv{trashEnv: e, orgID: orgID, live: filepath.Join(e.m.Dir(), "orgs", orgID+".db"),
		trashed: filepath.Join(e.m.Dir(), "trash", "orgs", orgID+".db")}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func (e *orgTrashEnv) trashAndRestoreMoveTheFile(t *testing.T) {
	t.Helper()
	store := NewOrgStore(e.m)
	e.run(org.CmdTrashOrg, map[string]any{"orgId": e.orgID})
	if exists(e.live) || !exists(e.trashed) {
		t.Fatalf("after trash: live=%v trashed=%v", exists(e.live), exists(e.trashed))
	}
	if orgs, _ := store.Orgs(e.ctx); len(orgs) != 0 {
		t.Fatalf("orgs = %v", orgs)
	}
	if list, err := store.TrashedOrgs(e.ctx); err != nil || len(list) != 1 || list[0].Name != "Acme" || list[0].TrashedAt.IsZero() {
		t.Fatalf("trashed orgs = %+v, %v", list, err)
	}
	if _, _, ok, err := store.OrgFile(e.ctx, e.orgID); ok || err != nil && !strings.Contains(err.Error(), "not found") {
		t.Fatalf("trashed org file read: ok=%v err=%v", ok, err)
	}
	// Only root reads the instance trash.
	if _, err := org.NewReader(store).TrashedOrgs(e.ctx, access.UserActor(newID())); err == nil {
		t.Fatal("a user read the instance trash")
	}

	e.run(org.CmdRestoreOrg, map[string]any{"orgId": e.orgID})
	if !exists(e.live) || exists(e.trashed) {
		t.Fatalf("after restore: live=%v trashed=%v", exists(e.live), exists(e.trashed))
	}
	if _, _, ok, err := store.OrgFile(e.ctx, e.orgID); !ok || err != nil {
		t.Fatalf("restored org file: ok=%v err=%v", ok, err)
	}
}

func (e *orgTrashEnv) startupFinishesTheTrash(t *testing.T) {
	t.Helper()
	// A trash whose file step did not run is finished at startup.
	if err := e.m.Read(e.ctx, pipeline.OrgFile(e.orgID), func(Querier) error { return nil }); err != nil {
		t.Fatal(err)
	}
	f, _ := e.m.acquire(e.ctx, pipeline.InstanceFile(), false)
	if _, err := f.writer.ExecContext(e.ctx, `UPDATE org_registry SET status = 'trashed' WHERE org_id = ?`, e.orgID); err != nil {
		t.Fatal(err)
	}
	e.m.release(f)
	if fixed, err := e.m.ReconcileTrash(e.ctx); err != nil || len(fixed) != 1 || exists(e.live) || !exists(e.trashed) {
		t.Fatalf("reconcile: fixed=%v err=%v live=%v trashed=%v", fixed, err, exists(e.live), exists(e.trashed))
	}
}

func (e *orgTrashEnv) purgeDeletesTheOrg(t *testing.T) {
	t.Helper()
	agent := access.AgentActor(org.RootUserID, "Root", "Claude Code")
	agent.Root = true
	_, err := e.as(agent, org.CmdPurgeOrg, map[string]any{"orgId": e.orgID})
	refusedWith(t, err, pipeline.CodeForbidden, "")
	themeStore := NewSettingsStore(e.m)
	image := settings.ThemeAsset{ID: newID(), Scope: settings.Scope{OrgID: e.orgID}, ContentType: "image/webp", Bytes: []byte("image")}
	if err := themeStore.SaveThemeAsset(e.ctx, image); err != nil {
		t.Fatal(err)
	}
	e.run(org.CmdPurgeOrg, map[string]any{"orgId": e.orgID})
	if _, found, err := themeStore.ThemeAsset(e.ctx, image.ID); err != nil || found {
		t.Fatalf("organization image after purge: found=%v err=%v", found, err)
	}
	if exists(e.trashed) || exists(e.live) {
		t.Fatal("the purged org's file is still there")
	}
	if _, ok, _ := orgInstanceSQLFor(e.trashEnv).RegistryOrg(e.ctx, e.orgID); ok {
		t.Fatal("the purged org is still registered")
	}
}

// orgInstanceSQLFor reads instance.db through the org port.
func orgInstanceSQLFor(e *trashEnv) orgInstanceSQL {
	f, _ := e.m.acquire(e.ctx, pipeline.InstanceFile(), false)
	e.t.Cleanup(func() { e.m.release(f) })
	return orgInstanceSQL{q: f.reader, m: e.m}
}

// Projects, workspaces and organizations trashed at the same moment still
// list in a fixed order: containers newest trash first, organizations newest
// created first.
func TestTrashListsNewestFirstOnEqualTimes(t *testing.T) {
	e := newTrashEnv(t)
	const at = `'2026-12-15T00:00:00.000000000Z'`
	exec := func(ref pipeline.FileRef, q string) {
		t.Helper()
		f, err := e.m.acquire(e.ctx, ref, false)
		if err != nil {
			t.Fatal(err)
		}
		defer e.m.release(f)
		if _, err := f.writer.ExecContext(e.ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	orgIDs := []string{newID(), newID(), newID()}
	slices.Sort(orgIDs)
	orgID := orgIDs[0]
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)

	var want []string
	for _, c := range []struct{ kind, name string }{
		{history.ItemProject, "One"}, {history.ItemWorkspace, "Two"}, {history.ItemProject, "Three"}, {history.ItemWorkspace, "Four"},
	} {
		id := newID()
		if c.kind == history.ItemProject {
			e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": id, "workspaceId": created.Workspaces[0].ID,
				"name": c.name, "keyPrefix": strings.ToUpper(c.name[:3])})
		} else {
			e.run(org.CmdCreateWorkspace, map[string]any{"orgId": orgID, "workspaceId": id, "name": c.name})
		}
		want = append(want, id)
	}
	// Trashed neither in id order nor in its reverse.
	want[0], want[2] = want[2], want[0]
	kinds := []string{history.ItemProject, history.ItemWorkspace, history.ItemProject, history.ItemWorkspace}
	for i, id := range want {
		e.run(history.CmdTrashItem, map[string]any{"orgId": orgID, "itemKind": kinds[i], "itemId": id})
	}
	slices.Reverse(want)
	exec(pipeline.OrgFile(orgID), `UPDATE trash_unit SET created_at = `+at)
	list, err := NewHistoryStore(e.m).TrashedContainers(e.ctx, orgID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range list {
		got = append(got, c.ItemID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("container trash = %v, want newest first %v", got, want)
	}

	for i, id := range orgIDs {
		if i > 0 {
			e.run(org.CmdCreateOrg, map[string]any{"orgId": id, "name": "Org " + id})
		}
		e.run(org.CmdTrashOrg, map[string]any{"orgId": id})
	}
	exec(pipeline.InstanceFile(), `UPDATE org_registry SET trashed_at = `+at)
	orgs, err := NewOrgStore(e.m).TrashedOrgs(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, o := range orgs {
		got = append(got, o.ID)
	}
	slices.Reverse(orgIDs)
	if !slices.Equal(got, orgIDs) {
		t.Fatalf("organization trash = %v, want newest created first %v", got, orgIDs)
	}
}
