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

// An issue comes with its status as it is now, found by its words or by its
// key; a page has none.
func TestSearchStatus(t *testing.T) {
	e := newSearchEnv(t)
	found := append(e.find(e.root, search.Input{Q: "rocket"}), e.find(e.root, search.Input{Q: "alp-1"})...)
	issues := 0
	for _, x := range found {
		if x.Kind == search.KindPage {
			if x.Status != nil {
				t.Errorf("page %s has the status %+v", x.Title, x.Status)
			}
			continue
		}
		issues++
		if x.Status == nil || x.Status.ID == "" || x.Status.Name != "Todo" || x.Status.Category != "unstarted" {
			t.Errorf("status of %s = %+v", x.Title, x.Status)
		}
	}
	if issues != 3 {
		t.Fatalf("%d issues found, want 3", issues)
	}
}

// FR-52, FR-53 (AD-24): titles and text of pages and issues are
// found, best first, an issue by its key; filters narrow; only what the
// reader can read comes back; writes keep the index current.
func TestSearch(t *testing.T) {
	e := newSearchEnv(t)
	// A title match ranks above text; the text match carries its snippet.
	got := e.find(e.root, search.Input{Q: "rocket"})
	if titles(got) != "Launch the rocket|Paint the hangar|Fuel handbook" && titles(got) != "Launch the rocket|Fuel handbook|Paint the hangar" {
		t.Fatalf("rocket = %s", titles(got))
	}
	if got[0].Key != "ALP-1" || got[0].ProjectName != "Alpha" || got[0].WorkspaceID != e.ws1 {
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
	if got := e.find(e.root, search.Input{Q: "FUEL gau"}); titles(got) != "Launch the rocket" {
		t.Fatalf("fuel gau = %s", titles(got))
	}
	if got := e.find(e.root, search.Input{Q: "wéather"}); titles(got) != "Launch the rocket" {
		t.Fatalf("weather = %s", titles(got))
	}
	// An issue key finds its issue first, any case.
	if got := e.find(e.root, search.Input{Q: "bet-1"}); len(got) == 0 || got[0].Key != "BET-1" {
		t.Fatalf("bet-1 = %+v", got)
	}
}

type searchEnv struct {
	*trashEnv
	r                       *search.Reader
	orgID, ws1, beta        string
	launch, paint, handbook string // two issues, one in each project, and a page
}

func newSearchEnv(t *testing.T) *searchEnv {
	t.Helper()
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

	return &searchEnv{trashEnv: e, r: search.NewReader(NewSearchStore(e.m)), orgID: orgID, ws1: ws1, beta: beta,
		launch: i1, paint: i2, handbook: page}
}

func (e *searchEnv) find(a access.Actor, in search.Input) []search.Result {
	e.t.Helper()
	res, err := e.r.Search(e.ctx, a, e.orgID, in)
	if err != nil {
		e.t.Fatalf("search %+v: %v", in, err)
	}
	return res.Results
}

func titles(rs []search.Result) string {
	var out []string
	for _, x := range rs {
		out = append(out, x.Title)
	}
	return strings.Join(out, "|")
}

func TestSearchFilters(t *testing.T) {
	e := newSearchEnv(t)
	// Filters: kind, project, workspace.
	if got := e.find(e.root, search.Input{Q: "rocket", Kind: "page"}); titles(got) != "Fuel handbook" {
		t.Fatalf("pages only = %s", titles(got))
	}
	if got := e.find(e.root, search.Input{Q: "rocket", ProjectIDs: []string{e.beta}}); titles(got) != "Paint the hangar" {
		t.Fatalf("project beta = %s", titles(got))
	}
	if got := e.find(e.root, search.Input{Q: "rocket", WorkspaceIDs: []string{newID()}}); len(got) != 0 {
		t.Fatalf("other workspace = %s", titles(got))
	}
	if _, err := e.r.Search(e.ctx, e.root, e.orgID, search.Input{Q: "x", Kind: "folder"}); err == nil {
		t.Fatal("kind folder accepted")
	}
}

func TestSearchFindsOnlyWhatTheActorReads(t *testing.T) {
	e := newSearchEnv(t)
	// A reader with a role on project Beta only sees Beta's issue.
	user := access.UserActor(newID()).WithGrants([]access.Grant{{OrgID: e.orgID, Kind: "project", ID: e.beta, Role: access.RoleReadOnly}}, ancestry{e.m})
	if got := e.find(user, search.Input{Q: "rocket"}); titles(got) != "Paint the hangar" {
		t.Fatalf("beta reader = %s", titles(got))
	}
	if _, err := e.r.Search(e.ctx, access.UserActor(newID()), e.orgID, search.Input{Q: "rocket"}); err == nil {
		t.Fatal("a stranger searched the organization")
	}
}

func TestSearchFollowsWrites(t *testing.T) {
	e := newSearchEnv(t)
	md := func(s string) *string { return &s }
	// Writes keep it current: a rename, a description edit, a trash.
	e.run(issues.CmdSetTitle, map[string]any{"orgId": e.orgID, "issueId": e.paint, "title": "Paint the shed"})
	if got := e.find(e.root, search.Input{Q: "shed"}); titles(got) != "Paint the shed" {
		t.Fatalf("after rename = %s", titles(got))
	}
	e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.orgID, "pageId": e.handbook, "baseContentRevision": 1,
		"markdown": md("# Storage\n\nKeep the oxidiser warm.")})
	if got := e.find(e.root, search.Input{Q: "oxidiser"}); titles(got) != "Fuel handbook" {
		t.Fatalf("after edit = %s", titles(got))
	}
	if got := e.find(e.root, search.Input{Q: "rocket", Kind: "page"}); len(got) != 0 {
		t.Fatalf("old text still found: %s", titles(got))
	}
	e.run(history.CmdTrashItem, map[string]any{"orgId": e.orgID, "itemKind": "issue", "itemId": e.launch})
	if got := e.find(e.root, search.Input{Q: "launch"}); len(got) != 0 {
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
			return eachRow(e.ctx, q, func(row scanner) error {
				var body string
				var id int64
				err := row.Scan(&body, &id)
				out[body] = id
				return err
			}, `SELECT body, id FROM search_block WHERE item_id = ? AND block_id <> ''`, page)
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
