package mcp_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// htmlTree is a page's tree of HTML blocks, as the web editor sends it.
func htmlTree(sources ...string) args {
	content := []any{}
	for _, s := range sources {
		content = append(content, args{"type": "htmlBlock", "attrs": args{"id": uuid.NewV7().String()},
			"content": []any{args{"type": "text", "text": s}}})
	}
	return args{"schemaVersion": 1, "content": content}
}

// tryUser is user, for a command that may be refused.
func (s *space) tryUser(name string, payload args) (json.RawMessage, error) {
	s.t.Helper()
	payload["orgId"] = s.org
	b, err := json.Marshal(payload)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.d.Dispatch(context.Background(), pipeline.Envelope{
		CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: rootActor(),
	})
}

func TestHTMLBlockReadableThroughMCP(t *testing.T) {
	s := newSpace(t)
	html := "<style>\n# x{}\n</style>\n<h2>Steps</h2>\n\n<script>run('```')</script>\n"
	readable := ":::html\n" + html + "\n:::"
	encoded := ":::html{base64=" + base64.StdEncoding.EncodeToString([]byte(html)) + "}\n:::"
	before, after := "## Page\n\nIntro\n\n", "\n\n## Links\n\nEnd\n"

	a, b := s.page(s.home, "Readable", before+readable+after), s.page(s.home, "Encoded", before+encoded+after)
	ta, tb := s.pageTree(a), s.pageTree(b)
	if len(ta.Content) != 5 || ta.Content[2].Type != "htmlBlock" || ta.Content[2].Content[0].Text != html {
		t.Fatalf("stored = %+v", ta.Content)
	}
	if len(tb.Content) != 5 || tb.Content[2].Type != "htmlBlock" || tb.Content[2].Content[0].Text != html {
		t.Fatalf("stored from base64 = %+v", tb.Content)
	}
	for _, page := range []string{a, b} {
		if got := s.ok("kb_read_page", args{"pageId": page}).str("markdown"); got != before+readable+after {
			t.Errorf("read = %q", got)
		}
	}

	// Part of the HTML is changed through its section, without base64.
	section := s.ok("kb_read_section", args{"pageId": a, "section": "Page"}).str("markdown")
	s.ok("kb_update_section", args{"pageId": a, "section": "Page", "baseContentRevision": 1,
		"markdown": strings.Replace(section, "<h2>Steps</h2>", "<h2>Edited</h2>", 1)})
	next := s.pageTree(a)
	if n := next.Content[2]; n.Attrs["id"] != ta.Content[2].Attrs["id"] || n.Content[0].Text != strings.Replace(html, "Steps", "Edited", 1) {
		t.Fatalf("edited = %+v", n)
	}

	// An issue description reads and writes the same way.
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "HTML", "description": encoded})
	if got := s.ok("issue_get", args{"key": issue.str("key")}).str("description"); got != readable+"\n" {
		t.Errorf("description = %q", got)
	}

	// A block that isn't closed is refused, and changes nothing.
	e := s.refused(pipeline.CodeValidation, "kb_update_page", args{"pageId": b, "baseContentRevision": 1, "markdown": before + ":::html\n" + html + after})
	if e.Details["reason"] != "markdown" || !strings.Contains(e.Message, "not closed") {
		t.Errorf("unclosed = %+v", e)
	}
}

func TestHTMLBlockCap(t *testing.T) {
	s := newSpace(t)
	limit := strings.Repeat("x", doc.MaxHTMLBlockBytes)
	over := limit + "x"
	refused := func(what string, e pipeline.Error) {
		t.Helper()
		if e.Details["reason"] != "html_block" {
			t.Errorf("%s = %+v", what, e)
		}
	}
	encoded := ":::html{base64=" + base64.StdEncoding.EncodeToString([]byte(over)) + "}\n:::"
	for what, md := range map[string]string{"readable": ":::html\n" + over + "\n:::", "base64": encoded} {
		refused("page "+what, s.refused(pipeline.CodeTooLarge, "kb_create_page", args{"folderId": s.home, "name": "Over " + what, "markdown": md}))
		refused("issue "+what, s.refused(pipeline.CodeTooLarge, "issue_create", args{"projectId": s.project, "title": "Over", "description": md}))
	}
	page := s.page(s.home, "At the limit", ":::html\n"+limit+"\n:::")
	issue := s.issue("Over")
	for _, c := range []struct {
		command string
		payload args
	}{
		{kb.CmdUpdatePageContent, args{"pageId": page, "baseContentRevision": 1, "content": htmlTree(over)}},
		{issues.CmdUpdateDescription, args{"issueId": issue.str("issueId"), "baseContentRevision": issue.num("contentRevision"), "content": htmlTree(over)}},
	} {
		_, err := s.tryUser(c.command, c.payload)
		refused(c.command, *pipeline.AsError(err))
	}

	// A larger block stored before the cap stays readable, and stays when the
	// page is edited around it, by an agent or in the web editor.
	tree := htmlTree(over)
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	s.orgExec(`UPDATE page SET content = ? WHERE page_id = ?`, string(raw), page)
	md := s.ok("kb_read_page", args{"pageId": page}).str("markdown")
	s.ok("kb_update_page", args{"pageId": page, "baseContentRevision": 1, "markdown": md + "\nAdded\n"})
	tree["content"] = append(tree["content"].([]any), htmlTree("<p>new</p>")["content"].([]any)...)
	if _, err := s.tryUser(kb.CmdUpdatePageContent, args{"pageId": page, "baseContentRevision": 2, "content": tree}); err != nil {
		t.Errorf("edit around the block: %v", err)
	}
	if got := s.pageTree(page); len(got.Content) != 2 || got.Content[0].Content[0].Text != over {
		t.Errorf("the stored block changed")
	}
	refused("the block edited", s.refused(pipeline.CodeTooLarge, "kb_update_page",
		args{"pageId": page, "baseContentRevision": 3, "markdown": strings.Replace(md, "xxx", "xxxx", 1)}))
}
