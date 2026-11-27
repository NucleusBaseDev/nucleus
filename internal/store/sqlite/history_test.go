package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Versions of a trashed page or issue read as not found: the trash state
// is stamped directly (trash commands arrive in a later story).
func TestVersionsOfTrashedItemsAreNotFound(t *testing.T) {
	ctx := context.Background()
	m, err := Open(ctx, t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := pipeline.New(m, pipeline.Hooks{Auditor: AuditHook{}, Versions: history.Versions{}}, nil)
	root := access.RootActor(org.RootUserID)
	id := func() string { return uuid.NewV7().String() }
	run := func(name string, payload map[string]any) json.RawMessage {
		t.Helper()
		b, _ := json.Marshal(payload)
		raw, err := d.Dispatch(ctx, pipeline.Envelope{CommandID: id(), Name: name, Payload: b, Actor: root})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return raw
	}
	orgID := id()
	var created org.CreateOrgResult
	_ = json.Unmarshal(run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	ws, home := created.Workspaces[0].ID, created.Workspaces[0].HomeFolderID
	page := id()
	run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": page, "folderId": home, "name": "Spec"})
	var pr issues.ProjectResult
	_ = json.Unmarshal(run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": id(), "workspaceId": ws, "name": "B", "keyPrefix": "TRS"}), &pr)
	issue := id()
	run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": issue, "projectId": pr.ID, "title": "T"})

	r := history.NewReader(NewHistoryStore(m))
	versions := map[string]string{}
	for kind, itemID := range map[string]string{"page": page, "issue": issue} {
		var s history.Saved
		_ = json.Unmarshal(run(history.CmdSaveVersion, map[string]any{"orgId": orgID, "itemKind": kind, "itemId": itemID}), &s)
		versions[kind] = s.Version.ID
		if _, ok, err := r.Version(ctx, root, orgID, kind, itemID, s.Version.ID); err != nil || !ok {
			t.Fatalf("%s version before trash: ok=%v err=%v", kind, ok, err)
		}
	}
	f, err := m.acquire(ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`UPDATE page SET trash_unit_id = ? WHERE page_id = ?`, `UPDATE issue SET trash_unit_id = ? WHERE issue_id = ?`} {
		item := page
		if q[7:12] == "issue" {
			item = issue
		}
		if _, err := f.writer.ExecContext(ctx, q, id(), item); err != nil {
			t.Fatal(err)
		}
	}
	m.release(f)
	for kind, itemID := range map[string]string{"page": page, "issue": issue} {
		if _, ok, err := r.Version(ctx, root, orgID, kind, itemID, versions[kind]); err != nil || ok {
			t.Errorf("%s version after trash: ok=%v err=%v", kind, ok, err)
		}
		if _, ok, err := r.Versions(ctx, root, orgID, kind, itemID, "", 0); err != nil || ok {
			t.Errorf("%s list after trash: ok=%v err=%v", kind, ok, err)
		}
	}
}
