package mcp_test

import (
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Page templates through MCP (FR-36): list, mark, create from one, and the
// Non-AI rules for agents.
func TestTemplateTools(t *testing.T) {
	s := newSpace(t)
	specs := s.folder(s.home, "Specs")
	tpl := s.page(specs, "Spec template", "## Goal\n\nWrite it.\n")
	s.page(s.home, "Plain", "x")
	if got := s.ok("kb_list_templates", args{"workspaceId": s.ws}).list("templates"); len(got) != 0 {
		t.Fatalf("templates before = %+v", got)
	}
	if got := s.ok("kb_set_template", args{"pageId": tpl, "isTemplate": true}); got["isTemplate"] != true {
		t.Fatalf("set = %+v", got)
	}
	list := s.ok("kb_list_templates", args{"workspaceId": s.ws}).list("templates")
	if len(list) != 1 || list[0].str("pageId") != tpl || list[0].str("folderPath") != "Specs" || list[0].str("name") != "Spec template" {
		t.Fatalf("templates = %+v", list)
	}
	if got := s.ok("kb_read_page", args{"pageId": tpl}); got["isTemplate"] != true {
		t.Fatalf("read = %+v", got)
	}

	// No name: the copy takes the template's, and its content.
	made := s.ok("kb_create_page", args{"folderId": s.home, "templateId": tpl})
	if made.str("name") != "Spec template" || made["isTemplate"] != nil {
		t.Fatalf("created = %+v", made)
	}
	if got := s.ok("kb_read_page", args{"pageId": made.str("pageId")}); got.str("markdown") != "## Goal\n\nWrite it.\n" {
		t.Fatalf("copy = %q", got.str("markdown"))
	}
	s.refused(pipeline.CodeValidation, "kb_create_page", args{"folderId": s.home, "templateId": tpl, "name": "X", "markdown": "y"})
	s.refused(pipeline.CodeConflict, "kb_create_page", args{"folderId": s.home, "templateId": tpl})

	// A Non-AI template is not offered to agents, nor usable by them.
	s.tagByUser(kb.CmdSetNonAITag, "folder", specs)
	if got := s.ok("kb_list_templates", args{"workspaceId": s.ws}).list("templates"); len(got) != 0 {
		t.Fatalf("agent sees a Non-AI template: %+v", got)
	}
	s.refused(pipeline.CodeNonAI, "kb_create_page", args{"folderId": s.home, "templateId": tpl, "name": "Again"})
	s.refused(pipeline.CodeNonAI, "kb_set_template", args{"pageId": tpl, "isTemplate": false})
	s.refused(pipeline.CodeNotFound, "kb_list_templates", args{"workspaceId": s.project})
}
