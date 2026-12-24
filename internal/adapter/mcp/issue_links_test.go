package mcp_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Issues and what they are linked to: pages, sub-issues and other issues.

func TestIssueLinkedPagesPagination(t *testing.T) {
	s := newSpace(t)
	s.issue("Many links")
	folder := s.home
	for i := range 8 {
		folder = s.folder(folder, fmt.Sprintf("%s-%d", strings.Repeat("x", 40), i))
	}
	s.tagByUser(kb.CmdSetUserAITag, "folder", folder)
	want := map[string]string{}
	for i := range 1005 {
		name := fmt.Sprintf("page-%04d", i)
		id := s.page(folder, name, "About [BLD-1].")
		want[id] = name
		s.ok("issue_link_page", args{"key": "BLD-1", "pageId": id})
	}
	if s.ok("issue_get", args{"key": "BLD-1"}).obj("linkedPages")["truncated"] != true {
		t.Fatal("legacy issue_get must report truncated links")
	}
	for _, direction := range []string{"incoming", "outgoing"} {
		checkLinkedPages(t, s, direction, want)
	}
	s.refused(pipeline.CodeValidation, "issue_list_linked_pages", args{"key": "BLD-1", "direction": "incoming", "cursor": "bad"})
}

// checkLinkedPages reads every page linked with BLD-1 in the direction, each
// once, over several batches.
func checkLinkedPages(t *testing.T, s *space, direction string, want map[string]string) {
	t.Helper()
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for {
		result := s.ok("issue_list_linked_pages", args{"key": "BLD-1", "direction": direction, "cursor": cursor})
		pages++
		if pages == 1 && len(result.list("pages")) >= 100 {
			t.Fatalf("%s first batch did not respect the byte budget", direction)
		}
		for _, p := range result.list("pages") {
			checkLinkedPage(t, p, direction, want, seen)
		}
		cursor = result.str("nextCursor")
		if pages == 1 && cursor != "" {
			other := "incoming"
			if direction == other {
				other = "outgoing"
			}
			s.refused(pipeline.CodeValidation, "issue_list_linked_pages", args{"key": "BLD-1", "direction": other, "cursor": cursor})
		}
		if cursor == "" {
			break
		}
		if pages > 30 {
			t.Fatal("cursor did not advance")
		}
	}
	if pages < 2 || len(seen) != len(want) {
		t.Fatalf("%s got %d pages in %d batches, want %d", direction, len(seen), pages, len(want))
	}
}

func checkLinkedPage(t *testing.T, p result, direction string, want map[string]string, seen map[string]bool) {
	t.Helper()
	id := p.str("pageId")
	if seen[id] || want[id] == "" {
		t.Fatalf("%s duplicate or unknown page %s", direction, id)
	}
	if p.str("name") != want[id] || !strings.Contains(p.str("path"), strings.Repeat("x", 40)+"-7") || p.str("tag") != "ai" {
		t.Fatalf("%s incorrect page metadata: %v", direction, p)
	}
	if p["content"] != (direction == "incoming") || p["explicit"] != (direction == "outgoing") {
		t.Fatalf("%s incorrect link origins: %v", direction, p)
	}
	seen[id] = true
}

func TestIssueLinkedPagesCursorRejectsMovedGroup(t *testing.T) {
	s := newSpace(t)
	issue := s.issue("Concurrent links")
	victim := s.page(s.home, "Victim", "Body")
	issue = s.ok("issue_update_description", args{"key": issue.str("key"), "baseContentRevision": issue.num("contentRevision"), "description": "[victim](nucleus://page/" + victim + ")"})
	for i := range 101 {
		id := s.page(s.home, fmt.Sprintf("other-%03d", i), "About [BLD-1].")
		s.ok("issue_link_page", args{"key": "BLD-1", "pageId": id})
	}
	// Cursors issued before the indexed format continue through the original
	// fingerprint implementation after migration.
	legacy, fingerprint, err := sqlite.NewLinksStore(s.m).IssuePageGroups(context.Background(), s.org, issue.str("issueId"), false, time.Time{}, "", 1)
	if err != nil || len(legacy) != 1 {
		t.Fatalf("legacy cursor fixture: %v %v", legacy, err)
	}
	encoded, err := json.Marshal(map[string]any{"o": s.org, "i": issue.str("issueId"), "d": "outgoing", "t": legacy[0].LinkedAt, "p": legacy[0].ID, "s": fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	oldCursor := base64.RawURLEncoding.EncodeToString(encoded)
	expected, _, err := sqlite.NewLinksStore(s.m).IssuePageGroups(context.Background(), s.org, issue.str("issueId"), false, legacy[0].LinkedAt, legacy[0].ID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for cursor := oldCursor; cursor != ""; {
		result := s.ok("issue_list_linked_pages", args{"key": "BLD-1", "direction": "outgoing", "cursor": cursor})
		for _, page := range result.list("pages") {
			got = append(got, page.str("pageId"))
		}
		cursor = result.str("nextCursor")
	}
	wantIDs := make([]string, len(expected))
	for i, group := range expected {
		wantIDs[i] = group.ID
	}
	if !slices.Equal(got, wantIDs) {
		t.Fatalf("legacy continuation = %v, want %v", got, wantIDs)
	}
	// The victim's content link is oldest and its explicit link is newest.
	// Removing its content link moves the still-linked page across the cursor.
	s.ok("issue_link_page", args{"key": "BLD-1", "pageId": victim})
	first := s.ok("issue_list_linked_pages", args{"key": "BLD-1", "direction": "outgoing"})
	cursor := first.str("nextCursor")
	if cursor == "" {
		t.Fatal("expected a continuation cursor")
	}
	for _, p := range first.list("pages") {
		if p.str("pageId") == victim {
			t.Fatal("victim unexpectedly on first page")
		}
	}
	s.ok("issue_update_description", args{"key": "BLD-1", "baseContentRevision": issue.num("contentRevision"), "description": "No reference."})
	refusal := s.refused(pipeline.CodeValidation, "issue_list_linked_pages", args{"key": "BLD-1", "direction": "outgoing", "cursor": cursor})
	if refusal.Details["reason"] != "cursor" {
		t.Fatalf("error details: %v", refusal.Details)
	}
	// Starting again is valid and still returns the victim's explicit link.
	restarted := s.ok("issue_list_linked_pages", args{"key": "BLD-1", "direction": "outgoing"})
	found := false
	for _, p := range restarted.list("pages") {
		if p.str("pageId") == victim {
			found = true
		}
	}
	if !found {
		t.Fatal("restarted traversal missed victim")
	}
	incoming := s.ok("issue_list_linked_pages", args{"key": "BLD-1", "direction": "incoming"})
	incomingCursor := incoming.str("nextCursor")
	if incomingCursor == "" {
		t.Fatal("expected an incoming continuation cursor")
	}
	s.page(s.home, "New incoming", "About [BLD-1].")
	s.refused(pipeline.CodeValidation, "issue_list_linked_pages", args{"key": "BLD-1", "direction": "incoming", "cursor": incomingCursor})
}

// TestMCPSubIssuesAndLinks: sub-issues and typed links through the tools.
// Acceptance: issues an agent creates with a parent are
// listed under it with their status.
func TestMCPSubIssuesAndLinks(t *testing.T) {
	s := newSpace(t)
	parent := s.issue("Epic").str("key")
	one := s.ok("issue_create", args{"projectId": s.project, "title": "Step one", "parent": parent, "status": "In Progress"})
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Step two", "parent": parent}, {"title": "Loose"}}})
	got := s.ok("issue_get", args{"key": parent})
	subs := got.list("subIssues")
	if len(subs) != 2 || subs[0].str("key") != one.str("key") || subs[0].str("status") != "In progress" ||
		subs[1].str("title") != "Step two" || subs[1].str("status") == "" || got["parent"] != nil {
		t.Fatalf("parent read = %+v", got)
	}
	if p := s.ok("issue_get", args{"key": one.str("key")}).obj("parent"); p.str("key") != parent {
		t.Errorf("child's parent = %+v", p)
	}
	if e := s.refused(pipeline.CodeValidation, "issue_set_parent", args{"key": parent, "parent": one.str("key")}); e.Details["reason"] != "cycle" {
		t.Errorf("cycle = %+v", e.Details)
	}
	loose := s.issue("Other").str("key")
	s.ok("issue_set_parent", args{"key": loose, "parent": parent})
	s.ok("issue_set_parent", args{"key": loose, "parent": ""})

	checkTypedLinks(t, s, parent, loose)

	// Trashing a parent needs the sub-issues choice.
	if e := s.refused(pipeline.CodeValidation, "issue_trash", args{"key": parent}); e.Details["reason"] != "sub_issues" {
		t.Errorf("trash = %+v", e.Details)
	}
	s.ok("issue_trash", args{"key": parent, "subIssues": "detach"})
	if got := s.ok("issue_get", args{"key": one.str("key")}); got["parent"] != nil {
		t.Errorf("detached = %+v", got)
	}
}

// checkTypedLinks links two issues and unlinks them from either side.
func checkTypedLinks(t *testing.T, s *space, parent, loose string) {
	t.Helper()
	l := s.ok("issue_link", args{"key": parent, "type": "blocks", "to": loose})
	if l.str("linkId") == "" || l.str("type") != "blocks" || l.str("to") != loose {
		t.Fatalf("link = %+v", l)
	}
	if e := s.refused(pipeline.CodeConflict, "issue_link", args{"key": parent, "type": "blocks", "to": loose}); e.Details["reason"] != "link_taken" {
		t.Errorf("twice = %+v", e.Details)
	}
	if e := s.refused(pipeline.CodeValidation, "issue_link", args{"key": parent, "type": "relates", "to": parent}); e.Details["reason"] != "self" {
		t.Errorf("self = %+v", e.Details)
	}
	links := s.ok("issue_get", args{"key": loose}).list("links")
	if len(links) != 1 || links[0].str("type") != "is blocked by" || links[0].obj("issue").str("key") != parent {
		t.Fatalf("links = %+v", links)
	}
	if r := s.ok("issue_unlink", args{"key": loose, "linkId": links[0].str("linkId")}); r["removed"] != true || r.str("type") != "is blocked by" || r.str("to") != parent {
		t.Errorf("unlink = %+v", r)
	}
	s.ok("issue_link", args{"key": loose, "type": "relates", "to": parent})
	if r := s.ok("issue_unlink", args{"key": parent, "type": "relates", "to": loose}); r["removed"] != true {
		t.Errorf("unlink triple = %+v", r)
	}
	s.refused(pipeline.CodeValidation, "issue_unlink", args{"key": parent})
}
