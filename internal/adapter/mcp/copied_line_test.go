package mcp_test

import (
	"regexp"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The line "Copy for agent" copies in the web app (web/src/ui/agentLine.ts) has
// all an agent needs to open what it names.

var copiedLink = regexp.MustCompile(`\(nucleus://(issue|page)/([0-9a-f-]{36})(?:#([0-9a-f-]{36}))?\)$`)
var copiedKey = regexp.MustCompile(`^[A-Z]+-\d+`)

// follow opens a copied line as an agent does that has nothing else: in each
// organization of org_list, where only one has the item with the link's id.
func (s *space) follow(line string) result {
	s.t.Helper()
	link := copiedLink.FindStringSubmatch(line)
	if link == nil {
		s.t.Fatalf("no link in %q", line)
	}
	kind, id, section := link[1], link[2], link[3]
	tool, a := "kb_read_page", args{"pageId": id}
	if kind == "issue" {
		tool, a = "issue_get", args{"key": copiedKey.FindString(line)}
	}
	if section != "" {
		tool = map[string]string{"issue": "issue_read_section", "page": "kb_read_section"}[kind]
		a["section"] = section
	}
	var found []result
	for _, o := range structured[orgs](s.t, call(s.t, s.cs, args{})).Orgs {
		a["orgId"] = o.ID
		res := s.tool(tool, a)
		if res.IsError {
			// The same key elsewhere has no heading with this id.
			if e := structured[pipeline.Error](s.t, res); e.Code != pipeline.CodeNotFound && e.Details["reason"] != "section_missing" {
				s.t.Fatalf("%s %v = %+v", tool, a, e)
			}
			continue
		}
		// Another organization can have the same key: the id says which is meant.
		if got := structured[result](s.t, res); got.str(kind+"Id") == id {
			found = append(found, got)
		}
	}
	if len(found) != 1 {
		s.t.Fatalf("%d items found for %q", len(found), line)
	}
	return found[0]
}

func TestCopiedLine(t *testing.T) {
	s := newSpace(t)
	const body = "## Goal\n\nOne.\n\n## Scope\n\nTwo.\n"
	page := s.page(s.home, "Plan", body)
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "Paint", "description": body}).str("issueId")
	// The same key in another organization.
	other, ws := s.createOrg("Other")
	s.ok("issue_create", args{"orgId": other, "projectId": s.createProject(other, ws, "Build", "BLD"), "title": "Not this one", "description": body})
	scope := s.ok("kb_read_page", args{"pageId": page}).list("sections")[1].str("id")
	issueScope := s.ok("issue_read_section", args{"key": "BLD-1", "section": "Scope"}).obj("section").str("id")

	if got := s.follow("BLD-1: Paint (nucleus://issue/" + issue + ")"); got.str("title") != "Paint" {
		t.Errorf("issue = %+v", got)
	}
	if got := s.follow("Plan (nucleus://page/" + page + ")"); got.str("name") != "Plan" {
		t.Errorf("page = %+v", got)
	}
	// A heading is found after it was renamed.
	s.ok("kb_update_section", args{"pageId": page, "section": "Scope", "markdown": "## Limits\n\nTwo.\n", "baseContentRevision": 1})
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Scope", "markdown": "## Limits\n\nTwo.\n", "baseContentRevision": 1})
	for _, line := range []string{
		`Plan, section "Scope" (nucleus://page/` + page + "#" + scope + ")",
		`BLD-1: Paint, section "Scope" (nucleus://issue/` + issue + "#" + issueScope + ")",
	} {
		if got := s.follow(line); got.str("markdown") != "## Limits\n\nTwo.\n" {
			t.Errorf("%s = %+v", line, got)
		}
	}
}
