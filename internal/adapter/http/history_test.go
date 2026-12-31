package http

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// versionedPage has root signed in to an organization with the page Spec.
// base is the path of its versions.
type versionedPage struct {
	*client
	orgID, pageID, base string
}

func newVersionedPage(t *testing.T) versionedPage {
	t.Helper()
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, _, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	base := "/api/v1/o/" + orgID + "/pages/" + pageID + "/versions"
	return versionedPage{c, orgID, pageID, base}
}

type versionsJSON struct {
	Versions []map[string]any `json:"versions"`
}

// save saves the page's first version.
func (c versionedPage) save() history.Saved {
	t := c.s.t
	t.Helper()
	save := c.cmd(history.CmdSaveVersion, map[string]any{"orgId": c.orgID, "itemKind": "page", "itemId": c.pageID})
	var out struct {
		Result history.Saved `json:"result"`
	}
	if _ = json.Unmarshal(save.Body.Bytes(), &out); save.Code != 200 || out.Result.Version.Number != 1 || out.Result.Version.AuthorLabel != "root" {
		t.Fatalf("save = %d %s", save.Code, save.Body)
	}
	return out.Result
}

func TestVersionRoutes(t *testing.T) {
	c := newVersionedPage(t)
	orgID, pageID, base := c.orgID, c.pageID, c.base
	var list versionsJSON
	rec := c.do("GET", base, nil, nil)
	if _ = json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != 200 || list.Versions == nil || len(list.Versions) != 0 {
		t.Fatalf("empty list = %d %s", rec.Code, rec.Body)
	}
	saved := c.save()
	rec = c.do("GET", base, nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Versions) != 1 || list.Versions[0]["number"] != float64(1) || list.Versions[0]["authorLabel"] != "root" {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	rec = c.do("GET", base+"/"+saved.Version.ID, nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tree"`) || !strings.Contains(rec.Body.String(), `"name":"Spec"`) {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	other, _, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/pages/" + pageID + "/versions",
		"/api/v1/o/" + other + "/pages/" + pageID + "/versions/" + saved.Version.ID,
		"/api/v1/o/" + orgID + "/issues/" + pageID + "/versions",
		base + "/" + uuid.NewV7().String(),
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	if rec := c.s.client().do("GET", base, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous list = %d", rec.Code)
	}
	if rec := c.do("GET", base+"?cursor=abc", nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
		t.Errorf("bad cursor = %d %s", rec.Code, rec.Body)
	}
}

// An agent's write is labelled "User (Client)". There is no MCP adapter here:
// it is dispatched directly.
func TestAgentVersionIsLabelled(t *testing.T) {
	c := newVersionedPage(t)
	c.save()
	agent := access.AgentActor(org.RootUserID, "root", "Claude Code")
	agent.Root = true
	rename, _ := json.Marshal(map[string]any{"orgId": c.orgID, "pageId": c.pageID, "name": "Spec by agent"})
	if _, err := c.s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: kb.CmdRenamePage, Payload: rename, Actor: agent}); err != nil {
		t.Fatal(err)
	}
	var list versionsJSON
	rec := c.do("GET", c.base, nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Versions) != 2 || list.Versions[0]["authorLabel"] != "root (Claude Code)" || list.Versions[0]["kind"] != "agent" {
		t.Fatalf("agent list = %s", rec.Body)
	}
}

func TestActivityRoute(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, home := c.createOrg("Acme")
	pageID := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": pageID, "folderId": home, "name": "Spec"}); rec.Code != 200 {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body)
	}
	base := "/api/v1/o/" + orgID + "/w/" + wsID + "/activity"
	var list history.ActivityList
	rec := c.do("GET", base+"?itemKind=page", nil, nil)
	if _ = json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != 200 || len(list.Entries) != 1 ||
		list.Entries[0].ItemID != pageID || list.Entries[0].Action != "create" || list.Entries[0].ActorLabel != "root" {
		t.Fatalf("activity = %d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"?since=yesterday", "?action=delete", "?limit=0", "?cursor=x"} {
		if rec := c.do("GET", base+q, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("GET %s = %d %s", q, rec.Code, rec.Body)
		}
	}
	// Two malformed dates always name the same one; repeated, since the order
	// must not be left to chance.
	for range 20 {
		rec := c.do("GET", base+"?until=x&since=x", nil, nil)
		if rec.Code != 400 || errOf(t, rec).Details["reason"] != "since" {
			t.Fatalf("both dates malformed = %d %s", rec.Code, rec.Body)
		}
	}
	if rec := c.do("GET", base+"?since=&until=x", nil, nil); rec.Code != 400 || errOf(t, rec).Details["reason"] != "until" {
		t.Errorf("only until malformed = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+uuid.NewV7().String()+"/activity", nil, nil); rec.Code != 404 {
		t.Errorf("unknown workspace = %d", rec.Code)
	}
	if rec := s.client().do("GET", base, nil, nil); rec.Code != 401 {
		t.Errorf("anonymous = %d", rec.Code)
	}
}

// The timeline and the feed tell what a change was from and to.
func TestActivityTellsValues(t *testing.T) {
	c := newAPITour(t)
	c.instance()
	c.emptyOrg()
	c.content()
	o := "/api/v1/o/" + c.orgID
	for _, path := range []string{o + "/issues/" + c.issueID + "/timeline", o + "/w/" + c.wsID + "/activity"} {
		rec := c.do("GET", path, nil, nil)
		for _, want := range []string{
			`"changes":[{"field":"dueDate","from":null,"to":{"text":"2020-01-02"}}]`,
			`"changes":[{"field":"labels","from":null,"to":null,"added":["Urgent"]}]`,
			`"changes":[{"field":"custom:Estimate","from":null,"to":{"text":"3"}}]`,
			`"changes":[{"field":"assignee","from":null,"to":{"text":"editor","id":"` + c.editorID + `"}}]`,
		} {
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET %s = %d without %s", path, rec.Code, want)
			}
		}
	}
}
