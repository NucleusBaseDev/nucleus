package http

import (
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// buildProject has root signed in to an organization with the project Build
// and three issues.
type buildProject struct {
	*client
	orgID, wsID, projectID string
}

func newBuildProject(t *testing.T) buildProject {
	t.Helper()
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	orgID, wsID, _ := c.createOrg("Acme")
	projectID := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": projectID, "workspaceId": wsID, "name": "Build", "keyPrefix": "BLD"}); rec.Code != 200 {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body)
	}
	for _, title := range []string{"Fix login", "Second", "Third"} {
		rec := c.cmd(issues.CmdCreateIssue, map[string]string{"orgId": orgID, "issueId": uuid.NewV7().String(), "projectId": projectID, "title": title})
		if rec.Code != 200 {
			t.Fatalf("create issue = %d %s", rec.Code, rec.Body)
		}
	}
	return buildProject{c, orgID, wsID, projectID}
}

func TestProjectRoutes(t *testing.T) {
	c := newBuildProject(t)
	orgID, wsID, projectID := c.orgID, c.wsID, c.projectID
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": uuid.NewV7().String(), "workspaceId": wsID, "name": "Again", "keyPrefix": "BLD"}); rec.Code != 409 || errOf(t, rec).Details["reason"] != "prefix_taken" {
		t.Fatalf("prefix clash = %d %s", rec.Code, rec.Body)
	}

	rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/projects", nil, nil)
	var projects issues.ProjectList
	_ = json.Unmarshal(rec.Body.Bytes(), &projects)
	if rec.Code != 200 || len(projects.Projects) != 1 || projects.Projects[0].KeyPrefix != "BLD" || projects.Projects[0].OpenCount != 3 {
		t.Fatalf("projects = %d %s", rec.Code, rec.Body)
	}

	// Projects page one at a time.
	second := uuid.NewV7().String()
	if rec := c.cmd(issues.CmdCreateProject, map[string]string{"orgId": orgID, "projectId": second, "workspaceId": wsID, "name": "Ops", "keyPrefix": "OPS"}); rec.Code != 200 {
		t.Fatalf("second project = %d %s", rec.Code, rec.Body)
	}
	var seen []string
	cursor := ""
	for range 3 {
		rec := c.do("GET", "/api/v1/o/"+orgID+"/w/"+wsID+"/projects?limit=1&cursor="+cursor, nil, nil)
		var l issues.ProjectList
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		if rec.Code != 200 || len(l.Projects) != 1 {
			t.Fatalf("projects page = %d %s", rec.Code, rec.Body)
		}
		seen = append(seen, l.Projects[0].ID)
		if cursor = l.NextCursor; cursor == "" {
			break
		}
	}
	if strings.Join(seen, ",") != projectID+","+second {
		t.Fatalf("paged projects = %v", seen)
	}
}

func TestIssueListRoute(t *testing.T) {
	c := newBuildProject(t)
	orgID, projectID := c.orgID, c.projectID
	rec := c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?limit=2", nil, nil)
	var list issues.IssueList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 2 || list.Issues[0].Key != "BLD-3" || list.NextCursor == "" || len(list.Statuses) != 5 || len(list.Types) != 3 {
		t.Fatalf("issues = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"description"`) {
		t.Fatal("issue list carries descriptions")
	}
	rec = c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?cursor="+list.NextCursor, nil, nil)
	list = issues.IssueList{}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 1 || list.Issues[0].Key != "BLD-1" || list.NextCursor != "" {
		t.Fatalf("second page = %d %s", rec.Code, rec.Body)
	}

	// Filters, sort and group as query parameters (FR-47).
	rec = c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?status=Todo&status=Done&q=LOGIN&sort=title&dir=asc&group=status&due=none", nil, nil)
	list = issues.IssueList{}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Issues) != 1 || list.Issues[0].Key != "BLD-1" || len(list.Groups) != 5 || list.Groups[1].Count != 1 {
		t.Fatalf("filtered = %d %s", rec.Code, rec.Body)
	}
}

// The overview takes the list's query, and places one issue in it.
func TestIssueOverviewRoute(t *testing.T) {
	c := newBuildProject(t)
	path := "/api/v1/o/" + c.orgID + "/projects/" + c.projectID + "/issues/overview"
	list := issues.IssueList{}
	_ = json.Unmarshal(c.do("GET", "/api/v1/o/"+c.orgID+"/projects/"+c.projectID+"/issues", nil, nil).Body.Bytes(), &list)
	rec := c.do("GET", path+"?sort=number&dir=asc&group=none&layout=board&issue="+list.Issues[1].ID, nil, nil)
	var o issues.ListOverview
	_ = json.Unmarshal(rec.Body.Bytes(), &o)
	if rec.Code != 200 || o.Open != 3 || o.Total != 3 || o.Position != 2 || o.Previous.Key != "BLD-1" || o.Next.Key != "BLD-3" {
		t.Fatalf("overview = %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", path+"?layout=grid", nil, nil); rec.Code != 400 {
		t.Fatalf("unknown layout = %d %s", rec.Code, rec.Body)
	}
}

func TestIssueListsRefuseBadQueries(t *testing.T) {
	c := newBuildProject(t)
	orgID, wsID, projectID := c.orgID, c.wsID, c.projectID
	if rec := c.do("GET", "/api/v1/o/"+orgID+"/projects/"+projectID+"/issues?status=Nope", nil, nil); rec.Code != 400 || errOf(t, rec).Details["reason"] != "status" {
		t.Fatalf("unknown status filter = %d %s", rec.Code, rec.Body)
	}

	for _, p := range []string{
		"/api/v1/o/" + orgID + "/w/" + wsID + "/projects?limit=-1",
		"/api/v1/o/" + orgID + "/w/" + wsID + "/projects?cursor=x",
		"/api/v1/o/" + orgID + "/projects/" + projectID + "/issues?cursor=x",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
}

func TestIssueRoute(t *testing.T) {
	c := newBuildProject(t)
	orgID, projectID := c.orgID, c.projectID
	rec := c.do("GET", "/api/v1/o/"+orgID+"/issue/bld-1", nil, nil)
	var view issues.IssueView
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if rec.Code != 200 || view.Issue.Key != "BLD-1" || view.Issue.Title != "Fix login" || view.Project.Name != "Build" || view.Issue.Description == nil {
		t.Fatalf("issue = %d %s", rec.Code, rec.Body)
	}
	if view.IntoStatus == nil || view.IntoStatus.ActorLabel == "" || view.IntoStatus.At.IsZero() {
		t.Fatalf("who put it in its status = %+v", view.IntoStatus)
	}

	// An unknown status: 400 validation listing the valid ones.
	bad := c.cmd(issues.CmdSetStatus, map[string]string{"orgId": orgID, "issueId": view.Issue.ID, "statusId": uuid.NewV7().String()})
	if e := errOf(t, bad); bad.Code != 400 || e.Code != "validation" || len(e.Details["valid"].([]any)) != 5 {
		t.Fatalf("bad status = %d %s", bad.Code, bad.Body)
	}

	other, otherWS, _ := c.createOrg("Other")
	for _, p := range []string{
		"/api/v1/o/" + other + "/issue/BLD-1",
		"/api/v1/o/" + other + "/projects/" + projectID + "/issues",
		"/api/v1/o/" + orgID + "/w/" + otherWS + "/projects",
		"/api/v1/o/" + orgID + "/issue/BLD-9",
		"/api/v1/o/" + orgID + "/issue/nonsense",
	} {
		if rec := c.do("GET", p, nil, nil); rec.Code != 404 || errOf(t, rec).Code != "not_found" {
			t.Errorf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
	anon := c.s.client()
	if rec := anon.do("GET", "/api/v1/o/"+orgID+"/issue/BLD-1", nil, nil); rec.Code != 401 {
		t.Errorf("anonymous issue read = %d", rec.Code)
	}
}
