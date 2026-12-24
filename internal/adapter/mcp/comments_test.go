package mcp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// TestMCPCommentsAndCustomAttributes: an agent's comment shows as "User
// (Client)" in the timeline and bumps the issue once; custom attributes are
// defined, set and read back by name through the tools.
func TestMCPCommentsAndCustomAttributes(t *testing.T) {
	s := newSpace(t)
	issue := s.issue("Paint")
	key := issue.str("key")
	c := s.ok("issue_comment_add", args{"key": key, "markdown": "Looks **good**."})
	if !strings.HasPrefix(c.str("author"), "Vipin (") || c.str("actorKind") != "agent" || c.str("markdown") != "Looks **good**.\n" {
		t.Fatalf("comment = %+v", c)
	}
	if got := s.ok("issue_get", args{"key": key}); got.num("revision") != issue.num("revision")+1 {
		t.Fatalf("revision %d after a comment, was %d", got.num("revision"), issue.num("revision"))
	}
	tl := s.ok("issue_timeline", args{"key": key})
	entries := tl.list("entries")
	if len(entries) != 2 || entries[0].str("kind") != "event" || entries[1].str("id") != c.str("id") {
		t.Fatalf("timeline = %+v", entries)
	}
	if got := s.ok("issue_comment_trash", args{"key": key, "commentId": c.str("id")}); got["trashed"] != true {
		t.Fatalf("trash = %+v", got)
	}
	if n := len(s.ok("issue_timeline", args{"key": key}).list("entries")); n != 1 {
		t.Fatalf("timeline after trash has %d entries", n)
	}
	if got := s.ok("issue_comment_restore", args{"key": key, "commentId": c.str("id")}); got.str("id") != c.str("id") {
		t.Fatalf("restore = %+v", got)
	}
	if tl := s.ok("issue_timeline", args{"key": key, "limit": 1}); len(tl.list("entries")) != 1 || tl.str("nextCursor") == "" {
		t.Fatalf("timeline page of 1 = %+v", tl)
	}
	if n := len(s.ok("issue_timeline", args{"key": key}).list("entries")); n != 2 {
		t.Fatalf("timeline after restore has %d entries", n)
	}

	checkCustomAttributes(t, s, key)
}

// checkCustomAttributes defines attributes, sets them on the issue and deletes
// one.
func checkCustomAttributes(t *testing.T, s *space, key string) {
	t.Helper()
	size := s.ok("attribute_define", args{"name": "Size", "type": "select", "options": []string{"S", "M"}})
	s.ok("attribute_define", args{"workspaceId": s.ws, "name": "Points", "type": "number"})
	e := s.refused(pipeline.CodeValidation, "attribute_define", args{"workspaceId": s.ws, "name": "size", "type": "text"})
	if e.Details["reason"] != "name_taken" {
		t.Fatalf("refusal = %+v", e.Details)
	}
	if l := s.ok("attribute_list", args{"workspaceId": s.ws}); len(l.list("attributes")) != 2 || l.num("used") != 2 || l.num("limit") != 20 {
		t.Fatalf("list = %+v", l)
	}
	s.ok("issue_set_attribute", args{"key": key, "attribute": "size", "value": "m"})
	got := s.ok("issue_set_attribute", args{"key": key, "attribute": "Points", "value": "5"})
	if fmt.Sprint(got.obj("custom")) != "map[Points:5 Size:M]" {
		t.Fatalf("custom = %+v", got.obj("custom"))
	}
	e = s.refused(pipeline.CodeValidation, "issue_set_attribute", args{"key": key, "attribute": "Points", "value": "abc"})
	if e.Details["reason"] != "attribute_value" || e.Details["type"] != "number" {
		t.Fatalf("refusal = %+v", e.Details)
	}
	read := s.ok("issue_get", args{"key": key})
	if len(read.list("attributes")) != 2 || fmt.Sprint(read.obj("custom")) != "map[Points:5 Size:M]" {
		t.Fatalf("issue_get = %+v %+v", read.list("attributes"), read.obj("custom"))
	}
	if l := s.ok("issue_list", args{"projectId": s.project}); fmt.Sprint(l.list("issues")[0].obj("custom")) != "map[Points:5 Size:M]" {
		t.Fatalf("issue_list = %+v", l.list("issues")[0])
	}
	other := s.issue("Sand").str("key")
	s.ok("issue_set_attribute", args{"key": other, "attribute": "Size", "value": "S"})
	s.ok("attribute_delete", args{"attributeId": size.str("id")})
	if got := s.ok("issue_get", args{"key": key}); fmt.Sprint(got.obj("custom")) != "map[Points:5]" {
		t.Fatalf("after delete = %+v", got.obj("custom"))
	}
	if got := s.ok("issue_get", args{"key": other}); fmt.Sprint(got.obj("custom")) != "map[]" {
		t.Fatalf("other after delete = %+v", got.obj("custom"))
	}
}
