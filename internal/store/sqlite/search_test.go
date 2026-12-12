package sqlite

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
)

// FR-52, FR-53 (BEN-51, AD-24): titles and text of pages and issues are
// found, best first, an issue by its key; filters narrow; only what the
// reader can read comes back; writes keep the index current.
func TestSearch(t *testing.T) {
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	ws1, home1 := created.Workspaces[0].ID, created.Workspaces[0].HomeFolderID
	alpha, beta := newID(), newID()
	e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": alpha, "workspaceId": ws1, "name": "Alpha", "keyPrefix": "ALP"})
	e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": beta, "workspaceId": ws1, "name": "Beta", "keyPrefix": "BET"})
	md := func(s string) *string { return &s }
	i1, i2 := newID(), newID()
	e.run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": i1, "projectId": alpha, "title": "Launch the rocket",
		"markdown": md("Check the **fuel** gauge before liftoff.\n\n- second block about weather")})
	e.run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": i2, "projectId": beta, "title": "Paint the hangar",
		"markdown": md("Rocket parts go in the corner.")})
	page := newID()
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": page, "folderId": home1, "name": "Fuel handbook",
		"markdown": md("# Storage\n\nKeep the rocket fuel cold.")})

	r := search.NewReader(NewSearchStore(e.m))
	find := func(a access.Actor, in search.Input) []search.Result {
		t.Helper()
		res, err := r.Search(e.ctx, a, orgID, in)
		if err != nil {
			t.Fatalf("search %+v: %v", in, err)
		}
		return res.Results
	}
	titles := func(rs []search.Result) string {
		var out []string
		for _, x := range rs {
			out = append(out, x.Title)
		}
		return strings.Join(out, "|")
	}

	// A title match ranks above text; the text match carries its snippet.
	got := find(e.root, search.Input{Q: "rocket"})
	if titles(got) != "Launch the rocket|Paint the hangar|Fuel handbook" && titles(got) != "Launch the rocket|Fuel handbook|Paint the hangar" {
		t.Fatalf("rocket = %s", titles(got))
	}
	if got[0].Key != "ALP-1" || got[0].ProjectName != "Alpha" || got[0].WorkspaceID != ws1 {
		t.Fatalf("first result = %+v", got[0])
	}
	for _, x := range got[1:] {
		marked := false
		for _, s := range x.Snippet {
			marked = marked || (s.Match && strings.EqualFold(s.Text, "rocket"))
		}
		if !marked {
			t.Fatalf("snippet of %s = %+v", x.Title, x.Snippet)
		}
	}
	// Every word must match; the last is a prefix; case and accents fold.
	if got := find(e.root, search.Input{Q: "FUEL gau"}); titles(got) != "Launch the rocket" {
		t.Fatalf("fuel gau = %s", titles(got))
	}
	if got := find(e.root, search.Input{Q: "wéather"}); titles(got) != "Launch the rocket" {
		t.Fatalf("weather = %s", titles(got))
	}
	// An issue key finds its issue first, any case.
	if got := find(e.root, search.Input{Q: "bet-1"}); len(got) == 0 || got[0].Key != "BET-1" {
		t.Fatalf("bet-1 = %+v", got)
	}
	// Filters: kind, project, workspace.
	if got := find(e.root, search.Input{Q: "rocket", Kind: "page"}); titles(got) != "Fuel handbook" {
		t.Fatalf("pages only = %s", titles(got))
	}
	if got := find(e.root, search.Input{Q: "rocket", ProjectIDs: []string{beta}}); titles(got) != "Paint the hangar" {
		t.Fatalf("project beta = %s", titles(got))
	}
	if got := find(e.root, search.Input{Q: "rocket", WorkspaceIDs: []string{newID()}}); len(got) != 0 {
		t.Fatalf("other workspace = %s", titles(got))
	}
	if _, err := r.Search(e.ctx, e.root, orgID, search.Input{Q: "x", Kind: "folder"}); err == nil {
		t.Fatal("kind folder accepted")
	}

	// A reader with a role on project Beta only sees Beta's issue.
	user := access.UserActor(newID()).WithGrants([]access.Grant{{OrgID: orgID, Kind: "project", ID: beta, Role: access.RoleReadOnly}}, ancestry{e.m})
	if got := find(user, search.Input{Q: "rocket"}); titles(got) != "Paint the hangar" {
		t.Fatalf("beta reader = %s", titles(got))
	}
	if _, err := r.Search(e.ctx, access.UserActor(newID()), orgID, search.Input{Q: "rocket"}); err == nil {
		t.Fatal("a stranger searched the organization")
	}

	// Writes keep it current: a rename, a description edit, a trash.
	e.run(issues.CmdSetTitle, map[string]any{"orgId": orgID, "issueId": i2, "title": "Paint the shed"})
	if got := find(e.root, search.Input{Q: "shed"}); titles(got) != "Paint the shed" {
		t.Fatalf("after rename = %s", titles(got))
	}
	e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": orgID, "pageId": page, "baseContentRevision": 1,
		"markdown": md("# Storage\n\nKeep the oxidiser warm.")})
	if got := find(e.root, search.Input{Q: "oxidiser"}); titles(got) != "Fuel handbook" {
		t.Fatalf("after edit = %s", titles(got))
	}
	if got := find(e.root, search.Input{Q: "rocket", Kind: "page"}); len(got) != 0 {
		t.Fatalf("old text still found: %s", titles(got))
	}
	e.run(history.CmdTrashItem, map[string]any{"orgId": orgID, "itemKind": "issue", "itemId": i1})
	if got := find(e.root, search.Input{Q: "launch"}); len(got) != 0 {
		t.Fatalf("trashed issue found: %s", titles(got))
	}
}

// AD-24: an edit rewrites only the blocks whose text changed.
func TestSearchReindexTouchesChangedBlocks(t *testing.T) {
	e := newTrashEnv(t)
	orgID := newID()
	var created org.CreateOrgResult
	_ = json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created)
	page := newID()
	md := func(s string) *string { return &s }
	e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": page, "folderId": created.Workspaces[0].HomeFolderID,
		"name": "Notes", "markdown": md("one\n\ntwo\n\nthree")})
	rowIDs := func() map[string]int64 {
		out := map[string]int64{}
		_ = e.m.Read(e.ctx, pipeline.OrgFile(orgID), func(q Querier) error {
			rows, err := q.QueryContext(e.ctx, `SELECT body, id FROM search_block WHERE item_id = ? AND block_id <> ''`, page)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var body string
				var id int64
				_ = rows.Scan(&body, &id)
				out[body] = id
			}
			return rows.Err()
		})
		return out
	}
	before := rowIDs()
	e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": orgID, "pageId": page, "baseContentRevision": 1,
		"markdown": md("one\n\ntwo changed\n\nthree")})
	after := rowIDs()
	if len(before) != 3 || len(after) != 3 || after["one"] != before["one"] || after["three"] != before["three"] {
		t.Fatalf("rows before %v, after %v", before, after)
	}
}
