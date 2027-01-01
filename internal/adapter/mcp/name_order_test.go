package mcp_test

import (
	"slices"
	"testing"
)

// Every tool that lists folders or pages puts "2 Plan" before "10 Release",
// as the web app does.
func TestToolsListNumbersByValue(t *testing.T) {
	s := newSpace(t)
	skills := s.folder(s.home, "Skills")
	want := []string{"1 Idea", "01 Idea", "2 Plan", "10 Release", "a 9", "A 10"}
	for _, name := range []string{"10 Release", "A 10", "01 Idea", "2 Plan", "a 9", "1 Idea"} {
		s.folder(skills, name)
		s.ok("kb_set_template", args{"pageId": s.page(skills, name, "x"), "isTemplate": true})
	}
	for _, c := range []struct {
		tool, list string
		a          args
	}{
		{"kb_list_folder", "folders", args{"folderId": skills}},
		{"kb_list_folder", "pages", args{"folderId": skills}},
		{"kb_read_folder", "pages", args{"folderId": skills}},
		{"kb_list_templates", "templates", args{"workspaceId": s.ws}},
		{"skill_list", "skills", args{"workspaceId": s.ws}},
	} {
		var got []string
		for _, x := range s.ok(c.tool, c.a).list(c.list) {
			got = append(got, x.str("name"))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s %s = %q, want %q", c.tool, c.list, got, want)
		}
	}
}
