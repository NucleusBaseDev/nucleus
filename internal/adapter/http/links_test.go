package http

import (
	"encoding/json"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
)

// linkedItems has root signed in to an organization with a page, and an issue
// whose description links to it.
type linkedItems struct {
	*client
	orgID, pageID, issueID string
}

func newLinkedItems(t *testing.T) linkedItems {
	t.Helper()
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]string{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Squats"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	projectID := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": projectID, "workspaceId": wsID, "name": "Life", "keyPrefix": "LIFE"}); rec.Code != 200 {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body)
	}
	issueID := uuid.NewV7().String()
	desc := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "pageLink", "attrs": map[string]any{"pageId": pageID, "text": "Squats"}}},
	}}}
	if rec := c.cmd(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": issueID, "projectId": projectID, "title": "Workout", "description": desc}); rec.Code != 200 {
		t.Fatalf("create issue = %d %s", rec.Code, rec.Body)
	}
	return linkedItems{c, orgID, pageID, issueID}
}

func TestLinkRoutes(t *testing.T) {
	c := newLinkedItems(t)
	orgID, pageID, issueID := c.orgID, c.pageID, c.issueID

	rec := c.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID+"/backlinks", nil, nil)
	var bl links.Backlinks
	_ = json.Unmarshal(rec.Body.Bytes(), &bl)
	if rec.Code != 200 || len(bl.Issues) != 1 || bl.Issues[0].Key != "LIFE-1" || bl.Issues[0].Status.Name != "Todo" {
		t.Fatalf("backlinks = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/issues/"+issueID+"/links", nil, nil)
	var il links.IssueLinks
	_ = json.Unmarshal(rec.Body.Bytes(), &il)
	if rec.Code != 200 || len(il.Outgoing) != 1 || il.Outgoing[0].Name != "Squats" {
		t.Fatalf("issue links = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/titles", nil, nil)
	var titles links.Titles
	_ = json.Unmarshal(rec.Body.Bytes(), &titles)
	if rec.Code != 200 || len(titles.Pages) != 1 || len(titles.Issues) != 1 || titles.Issues[0].StatusCategory != "unstarted" {
		t.Fatalf("titles = %d %s", rec.Code, rec.Body)
	}

	other, _, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID + "/backlinks",
		"/api/v1/o/" + other + "/issues/" + issueID + "/links",
		"/api/v1/o/" + orgID + "/pages/nonsense/backlinks",
		"/api/v1/o/nonsense/titles",
		"/api/v1/o/" + uuid.NewV7().String() + "/titles",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	anon := c.s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/titles", nil, nil); rec.Code != 401 {
		t.Errorf("anonymous titles = %d", rec.Code)
	}
}

func TestLinkAndUnlinkIssuePage(t *testing.T) {
	c := newLinkedItems(t)
	orgID, pageID, issueID := c.orgID, c.pageID, c.issueID
	if rec := c.cmd(links.CmdLinkIssuePage, map[string]string{"orgId": orgID, "linkId": uuid.NewV7().String(), "issueId": issueID, "pageId": pageID}); rec.Code != 200 {
		t.Fatalf("link = %d %s", rec.Code, rec.Body)
	}
	for _, want := range []bool{true, false} {
		rec := c.cmd(links.CmdUnlinkIssuePage, map[string]string{"orgId": orgID, "issueId": issueID, "pageId": pageID})
		var out struct {
			Result links.UnlinkResult `json:"result"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 200 || out.Result.Removed != want {
			t.Fatalf("unlink (want removed=%v) = %d %s", want, rec.Code, rec.Body)
		}
	}
}
