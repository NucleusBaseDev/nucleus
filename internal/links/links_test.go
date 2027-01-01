package links_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var root = access.RootActor(org.RootUserID)

type env struct {
	t    *testing.T
	m    *sqlite.Manager
	d    *pipeline.Dispatcher
	r    *links.Reader
	org  string
	ws   string
	home string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	e := &env{t: t, m: m, d: pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, nil), r: links.NewReader(sqlite.NewLinksStore(m))}
	e.org, e.ws, e.home = e.newOrg("Acme")
	return e
}

func id() string { return uuid.NewV7().String() }

func (e *env) newOrg(name string) (orgID, wsID, home string) {
	e.t.Helper()
	orgID = id()
	raw := e.mustAs(root, org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": name})
	var res org.CreateOrgResult
	if err := json.Unmarshal(raw, &res); err != nil {
		e.t.Fatal(err)
	}
	return orgID, res.Workspaces[0].ID, res.Workspaces[0].HomeFolderID
}

func (e *env) dispatch(a access.Actor, name string, payload map[string]any) (json.RawMessage, error) {
	e.t.Helper()
	if _, ok := payload["orgId"]; !ok && name != org.CmdCreateOrg {
		payload["orgId"] = e.org
	}
	b, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: id(), Name: name, Payload: b, Actor: a})
}

func (e *env) mustAs(a access.Actor, name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	raw, err := e.dispatch(a, name, payload)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return raw
}

func (e *env) must(name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	return e.mustAs(root, name, payload)
}

// ---- trees ------------------------------------------------------------------

type node = map[string]any

func text(s string) node { return node{"type": "text", "text": s} }
func pageLink(pageID string) node {
	return node{"type": "pageLink", "attrs": node{"pageId": pageID, "text": "p"}}
}
func sectionLink(pageID, blockID string) node {
	return node{"type": "sectionLink", "attrs": node{"pageId": pageID, "blockId": blockID, "text": "s"}}
}
func issueRef(issueID string) node {
	return node{"type": "issueRef", "attrs": node{"issueId": issueID, "text": "K"}}
}
func para(blockID string, inline ...node) node {
	return node{"type": "paragraph", "attrs": node{"id": blockID}, "content": inline}
}
func heading(blockID, s string) node {
	return node{"type": "heading", "attrs": node{"id": blockID, "level": 2}, "content": []node{text(s)}}
}
func tree(blocks ...node) node {
	if blocks == nil {
		blocks = []node{}
	}
	return node{"schemaVersion": 1, "content": blocks}
}

// ---- fixtures ---------------------------------------------------------------

func (e *env) page(name string, content node) string {
	e.t.Helper()
	pageID := id()
	p := map[string]any{"pageId": pageID, "folderId": e.home, "name": name}
	if content != nil {
		p["content"] = content
	}
	e.must(kb.CmdCreatePage, p)
	return pageID
}

func (e *env) pageRev(pageID string) (rev, contentRev int64) {
	e.t.Helper()
	pg, ok, err := kb.NewReader(sqlite.NewKBStore(e.m)).Page(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page: %v %v", ok, err)
	}
	return pg.Revision, pg.ContentRevision
}

func (e *env) writePage(pageID string, content node) {
	e.t.Helper()
	_, rev := e.pageRev(pageID)
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": pageID, "baseContentRevision": rev, "content": content})
}

func (e *env) project(prefix string) issues.ProjectResult {
	e.t.Helper()
	raw := e.must(issues.CmdCreateProject, map[string]any{"projectId": id(), "workspaceId": e.ws, "name": "Life " + prefix, "keyPrefix": prefix})
	var p issues.ProjectResult
	if err := json.Unmarshal(raw, &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) issue(projectID, title string, description node) issues.Issue {
	e.t.Helper()
	p := map[string]any{"issueId": id(), "projectId": projectID, "title": title}
	if description != nil {
		p["description"] = description
	}
	var i issues.Issue
	if err := json.Unmarshal(e.must(issues.CmdCreateIssue, p), &i); err != nil {
		e.t.Fatal(err)
	}
	return i
}

func (e *env) describe(issueID string, content node) issues.IssueWritten {
	e.t.Helper()
	var rev int64
	err := e.m.Read(context.Background(), pipeline.OrgFile(e.org), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT content_revision FROM issue WHERE issue_id = ?`, issueID).Scan(&rev)
	})
	if err != nil {
		e.t.Fatal(err)
	}
	var w issues.IssueWritten
	if err := json.Unmarshal(e.must(issues.CmdUpdateDescription, map[string]any{"issueId": issueID, "baseContentRevision": rev, "content": content}), &w); err != nil {
		e.t.Fatal(err)
	}
	return w
}

type row struct {
	id, origin, sourceKind, sourceID, sourceBlock, targetKind, targetID, targetBlock, createdAt string
}

// rows lists the org file's link rows, ordered for comparison.
func (e *env) rows() []row {
	e.t.Helper()
	var out []row
	err := e.m.Read(context.Background(), pipeline.OrgFile(e.org), func(q sqlite.Querier) error {
		rs, err := q.QueryContext(context.Background(), `SELECT link_id, origin, source_kind, source_id, COALESCE(source_block_id, ''),
			target_kind, target_id, COALESCE(target_block_id, ''), created_at FROM link
			ORDER BY source_id, source_block_id, target_id, origin`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.id, &r.origin, &r.sourceKind, &r.sourceID, &r.sourceBlock, &r.targetKind, &r.targetID, &r.targetBlock, &r.createdAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rs.Err()
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) backlinks(pageID string) links.Backlinks {
	e.t.Helper()
	b, ok, err := e.r.Backlinks(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("backlinks: ok=%v err=%v", ok, err)
	}
	return b
}

func (e *env) issueLinks(issueID string) links.IssueLinks {
	e.t.Helper()
	l, ok, err := e.r.IssueLinks(context.Background(), root, e.org, issueID)
	if err != nil || !ok {
		e.t.Fatalf("issue links: ok=%v err=%v", ok, err)
	}
	return l
}

func code(t *testing.T, err error, want pipeline.Code) *pipeline.Error {
	t.Helper()
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
	return pe
}

func doneStatus(p issues.ProjectResult) string {
	for _, s := range p.Statuses {
		if s.Category == issues.CategoryDone {
			return s.ID
		}
	}
	return ""
}

// ---- tests ------------------------------------------------------------------

// Acceptance: a Squats page and two workout issues whose descriptions link
// it: the page's backlinks list both with key, title and status.
func TestSquatsBacklinks(t *testing.T) {
	e := newEnv(t)
	squats := e.page("Squats", nil)
	p := e.project("LIFE")
	a := e.issue(p.ID, "Monday workout", tree(para(id(), text("Do "), pageLink(squats))))
	b := e.issue(p.ID, "Thursday workout", nil)
	e.describe(b.ID, tree(para(id(), pageLink(squats), text(" again"))))

	bl := e.backlinks(squats)
	if len(bl.Issues) != 2 || len(bl.Pages) != 0 {
		t.Fatalf("backlinks = %+v", bl)
	}
	got := map[string]links.IssueBacklink{}
	for _, i := range bl.Issues {
		got[i.ID] = i
	}
	for _, want := range []issues.Issue{a, b} {
		i, ok := got[want.ID]
		if !ok || i.Key != want.Key || i.Title != want.Title || i.Status.Name != "Todo" || i.Status.Category != issues.CategoryUnstarted ||
			i.Origin != links.OriginContent || i.LinkedAt.IsZero() || i.ProjectName != p.Name {
			t.Errorf("backlink %s = %+v", want.Key, i)
		}
	}
	// Newest first.
	if bl.Issues[0].ID != b.ID {
		t.Errorf("order = %s, %s", bl.Issues[0].Key, bl.Issues[1].Key)
	}
	// The issue side lists the page as outgoing content.
	il := e.issueLinks(a.ID)
	if len(il.Outgoing) != 1 || il.Outgoing[0].ID != squats || !il.Outgoing[0].Content || il.Outgoing[0].Explicit || len(il.Incoming) != 0 {
		t.Fatalf("issue links = %+v", il)
	}
}

func TestPageToPageAndLinksOut(t *testing.T) {
	e := newEnv(t)
	b := e.page("B", nil)
	h := id()
	c := e.page("C", tree(heading(h, "Setup")))
	p := e.project("BLD")
	i := e.issue(p.ID, "Wire it", nil)
	a := e.page("A", tree(para(id(), pageLink(b)), para(id(), sectionLink(c, h), issueRef(i.ID))))

	bl := e.backlinks(b)
	if len(bl.Pages) != 1 || bl.Pages[0].ID != a || bl.Pages[0].Name != "A" || bl.Pages[0].Path != "Acme" || len(bl.Issues) != 0 {
		t.Fatalf("B backlinks = %+v", bl)
	}
	out := e.backlinks(a).LinksOut
	if len(out) != 3 {
		t.Fatalf("A links out = %+v", out)
	}
	kinds := map[string]bool{}
	for _, o := range out {
		switch {
		case o.Page != nil && o.Page.ID == b, o.Page != nil && o.Page.ID == c:
			kinds[o.Page.Name] = true
		case o.Issue != nil && o.Issue.ID == i.ID && o.Issue.Key == "BLD-1":
			kinds["issue"] = true
		}
	}
	if len(kinds) != 3 {
		t.Fatalf("links out = %+v", out)
	}
	// The section link keeps its heading id.
	var section bool
	for _, r := range e.rows() {
		section = section || (r.targetID == c && r.targetBlock == h)
	}
	if !section {
		t.Fatalf("section link not stored with its heading: %+v", e.rows())
	}
	// The issue sees the page linking to it.
	if il := e.issueLinks(i.ID); len(il.Incoming) != 1 || il.Incoming[0].ID != a || len(il.Outgoing) != 0 {
		t.Fatalf("issue incoming = %+v", il)
	}
	// A page linking to itself stores nothing.
	self := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": self, "folderId": e.home, "name": "Self",
		"content": tree(para(id(), pageLink(self)))})
	if bl := e.backlinks(self); len(bl.Pages) != 0 || len(bl.LinksOut) != 0 {
		t.Fatalf("self link = %+v", bl)
	}
}

// Only the rows of changed blocks are touched; removing a chip removes its
// row; explicit links survive description autosaves.
func TestDerivationTouchesOnlyChangedBlocks(t *testing.T) {
	e := newEnv(t)
	x := e.page("X", nil)
	y := e.page("Y", nil)
	p := e.project("OPS")
	b1, b2 := id(), id()
	i := e.issue(p.ID, "Task", tree(para(b1, pageLink(x)), para(b2, text("plain"))))
	first := e.rows()
	if len(first) != 1 || first[0].sourceBlock != b1 || first[0].targetID != x || first[0].origin != links.OriginContent {
		t.Fatalf("rows = %+v", first)
	}

	// An explicit link to Y, then a description autosave that adds a chip in
	// the second block: the first block's row is untouched (same id and
	// date), and the explicit link stays.
	e.must(links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": y})
	later := time.Now().UTC().Add(time.Hour)
	defer links.SetClock(func() time.Time { return later })()
	w := e.describe(i.ID, tree(para(b1, pageLink(x)), para(b2, text("now "), pageLink(y))))
	if !sameItems(w.LinksChanged, ref(links.KindIssue, i.ID), ref(links.KindPage, y)) {
		t.Fatalf("linksChanged = %+v", w.LinksChanged)
	}
	rows := e.rows()
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	var kept, explicit, added bool
	for _, r := range rows {
		switch {
		case r.sourceBlock == b1:
			kept = r.id == first[0].id && r.createdAt == first[0].createdAt
		case r.origin == links.OriginExplicit:
			explicit = r.targetID == y
		case r.sourceBlock == b2:
			added = r.targetID == y
		}
	}
	if !kept || !explicit || !added {
		t.Fatalf("kept=%v explicit=%v added=%v rows=%+v", kept, explicit, added, rows)
	}
	il := e.issueLinks(i.ID)
	if len(il.Outgoing) != 2 {
		t.Fatalf("outgoing = %+v", il.Outgoing)
	}
	for _, lp := range il.Outgoing {
		if lp.ID == y && (!lp.Content || !lp.Explicit || lp.LinkID == "") {
			t.Errorf("Y = %+v", lp)
		}
	}

	// A second chip in the first block: its first row keeps its id and date.
	z := e.page("Z", nil)
	e.describe(i.ID, tree(para(b1, pageLink(x), pageLink(z)), para(b2, text("now "), pageLink(y))))
	var keptX, addedZ bool
	for _, r := range e.rows() {
		keptX = keptX || (r.sourceBlock == b1 && r.targetID == x && r.id == first[0].id && r.createdAt == first[0].createdAt)
		addedZ = addedZ || (r.sourceBlock == b1 && r.targetID == z && r.createdAt != first[0].createdAt)
	}
	if !keptX || !addedZ {
		t.Fatalf("keptX=%v addedZ=%v rows=%+v", keptX, addedZ, e.rows())
	}

	// A save that changes no link reports nothing to refresh.
	if w := e.describe(i.ID, tree(para(b1, text("edit "), pageLink(x), pageLink(z)), para(b2, text("now "), pageLink(y)))); len(w.LinksChanged) != 0 {
		t.Fatalf("linksChanged on a text edit = %+v", w.LinksChanged)
	}

	// Removing every chip: the content rows go, the explicit link stays.
	e.describe(i.ID, tree(para(b1, text("gone")), para(b2)))
	rows = e.rows()
	if len(rows) != 1 || rows[0].origin != links.OriginExplicit {
		t.Fatalf("after removal rows = %+v", rows)
	}
	if bl := e.backlinks(x); len(bl.Issues) != 0 {
		t.Fatalf("X backlinks after removal = %+v", bl)
	}
	if bl := e.backlinks(y); len(bl.Issues) != 1 || bl.Issues[0].Origin != links.OriginExplicit {
		t.Fatalf("Y backlinks = %+v", bl)
	}

	// The same tree again writes nothing.
	before := e.rows()
	e.describe(i.ID, tree(para(b1, text("gone")), para(b2)))
	if after := e.rows(); len(after) != len(before) || after[0].id != before[0].id {
		t.Fatalf("rows changed on a no-op save")
	}
}

func TestExplicitLinks(t *testing.T) {
	e := newEnv(t)
	pg := e.page("Spec", nil)
	p := e.project("ENG")
	i := e.issue(p.ID, "Build it", nil)
	rev0, _ := e.pageRev(pg)

	linkID := id()
	var l links.Link
	if err := json.Unmarshal(e.must(links.CmdLinkIssuePage, map[string]any{"linkId": linkID, "issueId": i.ID, "pageId": pg}), &l); err != nil {
		t.Fatal(err)
	}
	if l.ID != linkID || l.Origin != links.OriginExplicit || l.SourceID != i.ID || l.TargetID != pg {
		t.Fatalf("link = %+v", l)
	}
	// Both ends are affected: the page's revision moved.
	if rev, _ := e.pageRev(pg); rev != rev0+1 {
		t.Fatalf("page revision %d, want %d", rev, rev0+1)
	}
	// Idempotent: the same pair again (another link id) returns the link.
	var again links.Link
	_ = json.Unmarshal(e.must(links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": pg}), &again)
	if again.ID != linkID || len(e.rows()) != 1 {
		t.Fatalf("again = %+v rows=%d", again, len(e.rows()))
	}
	if rev, _ := e.pageRev(pg); rev != rev0+1 {
		t.Fatalf("idempotent link bumped the page")
	}
	// The issue shows on the page's backlinks with origin explicit.
	bl := e.backlinks(pg)
	if len(bl.Issues) != 1 || bl.Issues[0].Origin != links.OriginExplicit || bl.Issues[0].Key != "ENG-1" {
		t.Fatalf("backlinks = %+v", bl)
	}
	// A link id already used by another link is a conflict.
	other := e.page("Other", nil)
	_, err := e.dispatch(root, links.CmdLinkIssuePage, map[string]any{"linkId": linkID, "issueId": i.ID, "pageId": other})
	if pe := code(t, err, pipeline.CodeConflict); pe.Details["reason"] != "id_taken" {
		t.Fatalf("details = %v", pe.Details)
	}
	// Unknown ends are not_found; bad ids validation.
	_, err = e.dispatch(root, links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": id()})
	code(t, err, pipeline.CodeNotFound)
	_, err = e.dispatch(root, links.CmdLinkIssuePage, map[string]any{"linkId": "x", "issueId": i.ID, "pageId": pg})
	code(t, err, pipeline.CodeValidation)

	// Unlink, then unlink the missing pair: success, no change.
	var res links.UnlinkResult
	_ = json.Unmarshal(e.must(links.CmdUnlinkIssuePage, map[string]any{"issueId": i.ID, "pageId": pg}), &res)
	if !res.Removed || len(e.rows()) != 0 {
		t.Fatalf("unlink = %+v rows=%d", res, len(e.rows()))
	}
	rev1, _ := e.pageRev(pg)
	_ = json.Unmarshal(e.must(links.CmdUnlinkIssuePage, map[string]any{"issueId": i.ID, "pageId": pg}), &res)
	if res.Removed {
		t.Fatal("second unlink removed something")
	}
	if rev, _ := e.pageRev(pg); rev != rev1 {
		t.Fatal("no-op unlink bumped the page")
	}
	// Unlink leaves content links alone.
	e.describe(i.ID, tree(para(id(), pageLink(pg))))
	e.must(links.CmdUnlinkIssuePage, map[string]any{"issueId": i.ID, "pageId": pg})
	if rows := e.rows(); len(rows) != 1 || rows[0].origin != links.OriginContent {
		t.Fatalf("rows = %+v", rows)
	}

	// Editor minimum: a user without a role reads not_found.
	nobody := access.UserActor(id())
	_, err = e.dispatch(nobody, links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": pg})
	code(t, err, pipeline.CodeNotFound)
	if r, ok := pipeline.Lookup(links.CmdLinkIssuePage); !ok || r.MinRole != access.RoleEditor {
		t.Fatalf("registry = %+v", r)
	}
	if r, ok := pipeline.Lookup(links.CmdUnlinkIssuePage); !ok || r.MinRole != access.RoleEditor {
		t.Fatalf("registry = %+v", r)
	}
}

// Renaming or moving a linked page keeps its links; the title index shows
// the new name. A done issue shows done in backlinks and the index.
func TestRenameMoveAndDone(t *testing.T) {
	e := newEnv(t)
	pg := e.page("Squats", nil)
	p := e.project("FIT")
	i := e.issue(p.ID, "Leg day", tree(para(id(), pageLink(pg))))
	e.must(kb.CmdRenamePage, map[string]any{"pageId": pg, "name": "Back squats"})
	folder := id()
	e.must(kb.CmdCreateFolder, map[string]any{"folderId": folder, "parentId": e.home, "name": "Fitness"})
	e.must(kb.CmdMovePage, map[string]any{"pageId": pg, "folderId": folder})

	il := e.issueLinks(i.ID)
	if len(il.Outgoing) != 1 || il.Outgoing[0].Name != "Back squats" || il.Outgoing[0].Path != "Acme / Fitness" {
		t.Fatalf("outgoing = %+v", il.Outgoing)
	}
	titles, ok, err := e.r.Titles(context.Background(), root, e.org)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	var found bool
	for _, tp := range titles.Pages {
		found = found || (tp.ID == pg && tp.Name == "Back squats" && tp.Path == "Acme / Fitness")
	}
	if !found {
		t.Fatalf("titles = %+v", titles.Pages)
	}

	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": doneStatus(p)})
	bl := e.backlinks(pg)
	if len(bl.Issues) != 1 || bl.Issues[0].Status.Category != issues.CategoryDone || bl.Issues[0].Status.Name != "Done" {
		t.Fatalf("backlinks = %+v", bl)
	}
	titles, _, _ = e.r.Titles(context.Background(), root, e.org)
	if len(titles.Issues) != 1 || titles.Issues[0].StatusCategory != issues.CategoryDone || titles.Issues[0].Key != "FIT-1" ||
		titles.Issues[0].ProjectID != p.ID || len(titles.Projects) != 1 || titles.Projects[0].KeyPrefix != "FIT" {
		t.Fatalf("titles = %+v", titles)
	}
}

// The link pickers show the title index's pages in the order of the tree.
func TestTitlesListNumbersByValue(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"10 Release", "01 Idea", "2 Plan", "1 Idea"} {
		e.page(name, nil)
	}
	titles, ok, err := e.r.Titles(context.Background(), root, e.org)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	var got []string
	for _, p := range titles.Pages {
		got = append(got, p.Name)
	}
	if want := []string{"1 Idea", "01 Idea", "2 Plan", "10 Release"}; !slices.Equal(got, want) {
		t.Fatalf("pages = %q, want %q", got, want)
	}
}

// A reference to another org's page, or to an id that names nothing, is
// not stored; reads never cross organizations.
func TestCrossOrgAndBogusIDs(t *testing.T) {
	e := newEnv(t)
	otherOrg, _, otherHome := e.newOrg("Other")
	theirs := id()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": otherOrg, "pageId": theirs, "folderId": otherHome, "name": "Secret"})
	mine := e.page("Mine", tree(para(id(), pageLink(theirs), pageLink(id()), issueRef(id()))))
	if rows := e.rows(); len(rows) != 0 {
		t.Fatalf("rows = %+v", rows)
	}
	if bl := e.backlinks(mine); len(bl.LinksOut) != 0 {
		t.Fatalf("links out = %+v", bl.LinksOut)
	}
	// The other org's page is not found through this org.
	if _, ok, err := e.r.Backlinks(context.Background(), root, e.org, theirs); ok || err != nil {
		t.Fatalf("cross-org backlinks ok=%v err=%v", ok, err)
	}
	titles, _, _ := e.r.Titles(context.Background(), root, e.org)
	for _, tp := range titles.Pages {
		if tp.ID == theirs {
			t.Fatal("title index lists another org's page")
		}
	}
	// An explicit link to another org's page is not_found.
	p := e.project("X1")
	i := e.issue(p.ID, "T", nil)
	_, err := e.dispatch(root, links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": theirs})
	code(t, err, pipeline.CodeNotFound)
}

// The title index and link reads are filtered by access: an actor with no
// role sees nothing and reads not found.
func TestAccessFiltering(t *testing.T) {
	e := newEnv(t)
	pg := e.page("Visible to root", nil)
	p := e.project("ACC")
	i := e.issue(p.ID, "Root's", tree(para(id(), pageLink(pg))))
	nobody := access.UserActor(id())

	if _, ok, err := e.r.Titles(context.Background(), nobody, e.org); ok || err != nil {
		t.Fatalf("nobody read titles: ok=%v err=%v", ok, err)
	}
	if _, ok, err := e.r.Titles(context.Background(), root, id()); ok || err != nil {
		t.Fatalf("a missing org read titles: ok=%v err=%v", ok, err)
	}
	if _, ok, _ := e.r.Backlinks(context.Background(), nobody, e.org, pg); ok {
		t.Fatal("nobody read backlinks")
	}
	if _, ok, _ := e.r.IssueLinks(context.Background(), nobody, e.org, i.ID); ok {
		t.Fatal("nobody read issue links")
	}
	if _, ok, _ := e.r.Titles(context.Background(), access.Anonymous(), e.org); ok {
		t.Fatal("anonymous read titles")
	}
	if _, ok, _ := e.r.Titles(context.Background(), root, "nonsense"); ok {
		t.Fatal("malformed org read titles")
	}
	titles, _, _ := e.r.Titles(context.Background(), root, e.org)
	if len(titles.Pages) != 1 || len(titles.Issues) != 1 {
		t.Fatalf("root's titles = %+v", titles)
	}
}

func ref(kind, id string) pipeline.ItemRef { return pipeline.ItemRef{Kind: kind, ID: id} }

func sameItems(got []pipeline.ItemRef, want ...pipeline.ItemRef) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			return false
		}
	}
	return true
}

// An issue linking a page both from its description and explicitly shows
// once on the page's backlinks, with origin explicit.
func TestBothOriginsBacklinkIsExplicit(t *testing.T) {
	e := newEnv(t)
	pg := e.page("Both", nil)
	p := e.project("BTH")
	i := e.issue(p.ID, "Two ways", tree(para(id(), pageLink(pg))))
	e.must(links.CmdLinkIssuePage, map[string]any{"linkId": id(), "issueId": i.ID, "pageId": pg})
	bl := e.backlinks(pg)
	if len(bl.Issues) != 1 || bl.Issues[0].Origin != links.OriginExplicit || bl.Truncated {
		t.Fatalf("backlinks = %+v", bl)
	}
	il := e.issueLinks(i.ID)
	if len(il.Outgoing) != 1 || !il.Outgoing[0].Content || !il.Outgoing[0].Explicit {
		t.Fatalf("issue links = %+v", il)
	}
}

// A section link whose heading is not in the target page is stored as a
// page link; Links out names the heading of one that exists.
func TestSectionLinkToMissingHeading(t *testing.T) {
	e := newEnv(t)
	h := id()
	target := e.page("Target", tree(heading(h, "Setup")))
	src := e.page("Source", tree(para(id(), sectionLink(target, h)), para(id(), sectionLink(target, id()))))
	var headings []string
	for _, r := range e.rows() {
		headings = append(headings, r.targetBlock)
	}
	if len(headings) != 2 || !((headings[0] == h && headings[1] == "") || (headings[0] == "" && headings[1] == h)) {
		t.Fatalf("stored headings = %q", headings)
	}
	out := e.backlinks(src).LinksOut
	var withHeading bool
	for _, o := range out {
		withHeading = withHeading || (o.Page != nil && o.Page.ID == target && o.TargetBlockID == h)
	}
	if len(out) != 2 || !withHeading {
		t.Fatalf("links out = %+v", out)
	}
}

// issues.CreateIssue with a description that fails validation is refused,
// but a replay of an existing issue returns it whatever the description.
func TestCreateIssueDescription(t *testing.T) {
	e := newEnv(t)
	p := e.project("DSC")
	bad := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "nope"}}}
	_, err := e.dispatch(root, issues.CmdCreateIssue, map[string]any{"issueId": id(), "projectId": p.ID, "title": "Bad", "description": bad})
	code(t, err, pipeline.CodeValidation)
	i := e.issue(p.ID, "Good", nil)
	raw, err := e.dispatch(root, issues.CmdCreateIssue, map[string]any{"issueId": i.ID, "projectId": p.ID, "title": "Good", "description": bad})
	if err != nil {
		t.Fatalf("replay with a bad description: %v", err)
	}
	var again issues.Issue
	_ = json.Unmarshal(raw, &again)
	if again.ID != i.ID || again.Key != i.Key {
		t.Fatalf("replay = %+v", again)
	}
}
