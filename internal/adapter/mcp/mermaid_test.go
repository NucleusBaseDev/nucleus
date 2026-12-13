package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// mermaidBlock is the tree's one mermaid code block: its id and text.
func mermaidBlock(t *testing.T, n node) (string, string) {
	t.Helper()
	for _, b := range n.Content {
		if b.Type == "codeBlock" && b.Attrs["language"] == "mermaid" {
			text := ""
			for _, c := range b.Content {
				text += c.Text
			}
			id, _ := b.Attrs["id"].(string)
			return id, text
		}
	}
	t.Fatalf("no mermaid block in %+v", n)
	return "", ""
}

// TestMermaidThroughMCP (BEN-55): a ```mermaid fence written by an agent is
// stored and read back byte for byte, in pages, issue descriptions and
// versions, and keeps its block id when edited in place.
func TestMermaidThroughMCP(t *testing.T) {
	s := newSpace(t)
	source := "%% kept as written\nflowchart TD\n  A[\"say \\\"hi\\\"\"] --> B   \n\n\n  B -->> C\n  C --> D[```]"
	fence := "````mermaid\n" + source + "\n````\n"
	md := "## Flow\n\n" + fence + "\nAfter.\n"

	page := s.page(s.home, "Diagram", md)
	read := s.ok("kb_read_page", args{"pageId": page})
	if read.str("markdown") != md {
		t.Fatalf("page markdown\n--- got\n%s\n--- want\n%s", read.str("markdown"), md)
	}
	id, text := mermaidBlock(t, s.pageTree(page))
	if text != source {
		t.Fatalf("stored source %q", text)
	}

	edited := source + "\n  D --> E"
	md2 := "## Flow\n\n````mermaid\n" + edited + "\n````\n\nAfter.\n"
	s.ok("kb_update_page", args{"pageId": page, "markdown": md2, "baseContentRevision": read.num("contentRevision")})
	if got := s.ok("kb_read_page", args{"pageId": page}).str("markdown"); got != md2 {
		t.Fatalf("edited markdown\n--- got\n%s\n--- want\n%s", got, md2)
	}
	id2, text2 := mermaidBlock(t, s.pageTree(page))
	if id2 != id || text2 != edited {
		t.Fatalf("edited block %s %q, want %s %q", id2, text2, id, edited)
	}

	// The agent's write recorded a version holding the edited source.
	hr := history.NewReader(sqlite.NewHistoryStore(s.m))
	ctx := context.Background()
	vs, ok, err := hr.Versions(ctx, rootActor(), s.org, history.ItemPage, page, "", 10)
	if err != nil || !ok || len(vs.Versions) == 0 {
		t.Fatalf("versions: %v %v %+v", ok, err, vs)
	}
	v, ok, err := hr.Version(ctx, rootActor(), s.org, history.ItemPage, page, vs.Versions[0].ID)
	if err != nil || !ok {
		t.Fatalf("version: %v %v", ok, err)
	}
	var vt node
	if err := json.Unmarshal(v.Tree, &vt); err != nil {
		t.Fatal(err)
	}
	if _, vtext := mermaidBlock(t, vt); vtext != edited {
		t.Fatalf("version source %q", vtext)
	}

	issue := s.ok("issue_create", args{"projectId": s.project, "title": "Diagram", "description": "~~~mermaid\ngraph LR\n  A --> B\n~~~\n"})
	key := issue.str("key")
	if got := s.ok("issue_get", args{"key": key}).str("description"); got != "```mermaid\ngraph LR\n  A --> B\n```\n" {
		t.Fatalf("issue description %q", got)
	}
	s.ok("issue_update_description", args{"key": key, "baseContentRevision": issue.num("contentRevision"), "description": fence})
	if got := s.ok("issue_get", args{"key": key}).str("description"); got != fence {
		t.Fatalf("issue description\n--- got\n%s\n--- want\n%s", got, fence)
	}
	if _, itext := mermaidBlock(t, s.tree(`SELECT description FROM issue WHERE issue_id = ?`, issue.str("issueId"))); itext != source {
		t.Fatalf("issue source %q", itext)
	}
	tools, err := s.cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "kb_update_page" && !strings.Contains(tool.Description, "```mermaid fenced code block is a Mermaid diagram") {
			t.Fatalf("kb_update_page does not explain Mermaid: %s", tool.Description)
		}
	}
}
