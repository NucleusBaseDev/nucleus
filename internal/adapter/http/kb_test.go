package http

import (
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// specPage has root signed in to an organization with the page Spec in the
// folder Specs.
type specPage struct {
	*client
	orgID, wsID, homeID, folderID, pageID string
}

func newSpecPage(t *testing.T) specPage {
	t.Helper()
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	folderID, pageID := uuid.NewV7().String(), uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreateFolder, map[string]string{"orgId": orgID, "folderId": folderID, "parentId": home, "name": "Specs"}); rec.Code != 200 {
		t.Fatalf("create folder = %d %s", rec.Code, rec.Body)
	}
	content := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "text", "text": "hello"}},
	}}}
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": folderID, "name": "Spec", "content": content}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	return specPage{c, orgID, wsID, home, folderID, pageID}
}

func TestKBRoutes(t *testing.T) {
	c := newSpecPage(t)
	orgID, wsID, home, folderID, pageID := c.orgID, c.wsID, c.homeID, c.folderID, c.pageID

	rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/tree", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("tree = %d %s", rec.Code, rec.Body)
	}
	var tree struct {
		HomeFolderID string           `json:"homeFolderId"`
		Folders      []map[string]any `json:"folders"`
		Pages        []map[string]any `json:"pages"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tree)
	if tree.HomeFolderID != home || len(tree.Folders) != 2 || len(tree.Pages) != 1 {
		t.Fatalf("tree = %s", rec.Body)
	}
	if _, has := tree.Pages[0]["content"]; has {
		t.Fatal("tree carries page content")
	}

	rec = c.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID, nil, nil)
	var page struct {
		Name            string          `json:"name"`
		Revision        int             `json:"revision"`
		ContentRevision int             `json:"contentRevision"`
		Content         json.RawMessage `json:"content"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if rec.Code != 200 || page.Name != "Spec" || page.Revision != 1 || page.ContentRevision != 1 || !strings.Contains(string(page.Content), "hello") {
		t.Fatalf("page = %d %s", rec.Code, rec.Body)
	}

	// Templates (FR-36): marked pages are listed, with their folder path.
	if rec := c.cmd(kb.CmdSetPageTemplate, map[string]any{"orgId": orgID, "pageId": pageID, "isTemplate": true}); rec.Code != 200 {
		t.Fatalf("set template = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/templates", nil, nil)
	var templates struct {
		Templates []kb.Template `json:"templates"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &templates)
	if rec.Code != 200 || len(templates.Templates) != 1 || templates.Templates[0] != (kb.Template{PageID: pageID, Name: "Spec", FolderID: folderID, FolderPath: "Specs"}) {
		t.Fatalf("templates = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+uuid.NewV7().String()+"/templates", nil, nil); rec.Code != 404 {
		t.Fatalf("templates of an unknown workspace = %d %s", rec.Code, rec.Body)
	}
}

func TestKBRoutesRefuse(t *testing.T) {
	c := newSpecPage(t)
	orgID, wsID, pageID := c.orgID, c.wsID, c.pageID

	// A stale content write is 409 stale_revision carrying the latest content.
	// (It must differ from the stored tree: an identical tree is an own write
	// that already landed, which the server accepts.)
	edited := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()},
		"content": []any{map[string]any{"type": "text", "text": "hello from another tab"}},
	}}}
	stale := c.cmd(kb.CmdUpdatePageContent, map[string]any{"orgId": orgID, "pageId": pageID, "baseContentRevision": 0, "content": edited})
	if e := errOf(t, stale); stale.Code != 409 || e.Code != "stale_revision" || e.Details["contentRevision"] != float64(1) || e.Details["content"] == nil {
		t.Fatalf("stale write = %d %s", stale.Code, stale.Body)
	}

	// Another org's ids, unknown ids and no session are refused.
	other, otherWS, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID,
		"/api/v1/o/" + other + "/w/" + wsID + "/tree",
		"/api/v1/o/" + orgID + "/w/" + otherWS + "/tree",
		"/api/v1/o/" + orgID + "/pages/" + uuid.NewV7().String(),
		"/api/v1/o/not-an-id/pages/" + pageID,
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	anon := c.s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/pages/"+pageID, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous page read = %d", rec.Code)
	}
}
