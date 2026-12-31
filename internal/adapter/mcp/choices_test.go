package mcp_test

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// An agent writes a question, someone chooses, and the mark reads back with
// who made it, whether it is current, and in the activity.
func TestMCPChoicesDone(t *testing.T) {
	s := newSpace(t)
	a := s.named(machineA)
	page := s.page(s.home, "Colors", choiceList)
	read := s.ok("kb_read_page", args{"pageId": page})
	if done, there := read["choicesDone"]; read.str("markdown") != choiceList || !there || done != nil {
		t.Fatalf("page = %+v", read)
	}
	if got := a.ok("kb_set_choices_done", args{"pageId": page, "done": true}).obj("choicesDone"); got.str("by") != machineA || got["current"] != true {
		t.Fatalf("mark = %+v", got)
	}
	got := s.ok("kb_read_page", args{"pageId": page}).obj("choicesDone")
	if got.str("by") != machineA || got.str("kind") != "agent" || got.str("client") != "claude-code" || got.str("at") == "" || got["current"] != true {
		t.Fatalf("mark read = %+v", got)
	}
	entry := s.activity(args{})[0]
	if entry.str("command") != kb.CmdSetChoicesDone || entry.str("itemId") != page {
		t.Fatalf("activity = %+v", entry)
	}
	if c := entry.list("changes")[0]; c.str("field") != "choicesDone" || c.obj("to").str("text") != machineA || c["from"] != nil {
		t.Fatalf("change = %+v", c)
	}

	s.ok("kb_update_page", args{"pageId": page, "baseContentRevision": read.num("contentRevision"),
		"markdown": strings.NewReplacer("[x]", "[ ]", "[ ]", "[x]").Replace(choiceList)})
	if got := s.ok("kb_read_page", args{"pageId": page}).obj("choicesDone"); got["current"] != false {
		t.Fatalf("mark after another choice = %+v", got)
	}
}

func TestMCPIssueChoices(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Paint").str("key")
	s.refused(pipeline.CodeValidation, "issue_set_choices_done", args{"key": key, "done": true})
	s.ok("issue_update_description", args{"key": key, "description": choiceList,
		"baseContentRevision": s.ok("issue_get", args{"key": key}).num("contentRevision")})
	// The argument names an agent that can't set the header.
	s.ok("issue_set_choices_done", args{"key": key, "done": true, "agent": machineB})
	if got := s.ok("issue_get", args{"key": key}).obj("choicesDone"); got.str("by") != machineB || got["current"] != true {
		t.Fatalf("mark = %+v", got)
	}
	s.ok("issue_check_criterion", args{"key": key, "items": []any{args{"text": "Blue"}}, "checked": true})
	read := s.ok("issue_get", args{"key": key})
	if want := ":::choose-one\n- [ ] Red\n- [x] Blue\n:::\n"; read.str("description") != want || read.obj("choicesDone")["current"] != false {
		t.Fatalf("issue = %+v", read)
	}
	if got := s.ok("issue_set_choices_done", args{"key": key, "done": false}); got.obj("choicesDone") != nil || got.str("key") != key {
		t.Fatalf("cleared = %+v", got)
	}
}
