package mcp_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The Markdown agents write: what a write warns of, and its limits.

func TestMarkdownWriteWarnings(t *testing.T) {
	s := newSpace(t)
	md := "Text <b>bold</b> and [bad](javascript:alert).\n\n:::attachment{id=" + uuid.NewV7().String() + "}\n[attachment](nucleus://file/ignored)\n:::"
	check := func(name string, r result) {
		t.Helper()
		got := fmt.Sprint(r["warnings"])
		for _, want := range []string{"raw_html_dropped", "unsafe_url_dropped", "unknown_attachment_dropped"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s warnings %s missing %s", name, got, want)
			}
		}
	}
	page := s.ok("kb_create_page", args{"folderId": s.home, "name": "Warning page", "markdown": md})
	check("page create", page)
	updated := s.ok("kb_update_page", args{"pageId": page.str("pageId"), "baseContentRevision": page.num("contentRevision"), "markdown": md})
	check("page update", updated)
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "Warning issue", "description": md})
	check("issue create", issue)
	updated = s.ok("issue_update_description", args{"key": issue.str("key"), "baseContentRevision": issue.num("contentRevision"), "description": md})
	check("issue update", updated)
	bulk := s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Bulk warning", "description": md}, {"title": "Clean", "description": "Plain text."}}})
	check("bulk", bulk.list("issues")[0])
	if _, exists := bulk.list("issues")[1]["warnings"]; exists {
		t.Error("clean content reported as dropped")
	}
}

func TestAdditionalMarkdownWarningsReachEveryWriteResult(t *testing.T) {
	s := newSpace(t)
	bad := ":::html{base64=PHA+aGk8L3A+}\nignored body\n:::\n\n:::chart{foo=1}\nbody\n:::\n\nbefore ![cat](https://x.y/cat.png) after\n\n| a | b |\n|---|---|\n| one | two | three |\n"
	clean := ":::html{base64=PHA+aGk8L3A+}\n:::\n\n- [x] task\n\n```html\n<div>literal</div>\n```\n"
	want := []string{"directive_body_dropped", "unknown_directive_dropped", "inline_image_converted", "table_cells_dropped"}
	check := func(label string, r result, expected []string) {
		t.Helper()
		var got []string
		if values, ok := r["warnings"].([]any); ok {
			for _, value := range values {
				if code, ok := value.(string); ok {
					got = append(got, code)
				}
			}
		}
		slices.Sort(got)
		copyWant := slices.Clone(expected)
		slices.Sort(copyWant)
		if !slices.Equal(got, copyWant) {
			t.Errorf("%s warnings = %v, want %v", label, got, copyWant)
		}
	}
	page := s.ok("kb_create_page", args{"folderId": s.home, "name": "Additional warnings", "markdown": bad})
	check("page create", page, want)
	pageAgain := s.ok("kb_update_page", args{"pageId": page.str("pageId"), "baseContentRevision": page.num("contentRevision"), "markdown": bad})
	check("unchanged page update", pageAgain, want)
	if pageAgain.num("contentRevision") != page.num("contentRevision") {
		t.Fatal("unchanged page update changed revision")
	}
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "Additional warnings", "description": bad})
	check("issue create", issue, want)
	issueAgain := s.ok("issue_update_description", args{"key": issue.str("key"), "baseContentRevision": issue.num("contentRevision"), "description": bad})
	check("unchanged issue update", issueAgain, want)
	if issueAgain.num("contentRevision") != issue.num("contentRevision") {
		t.Fatal("unchanged issue update changed revision")
	}
	bulk := s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Warnings", "description": bad}, {"title": "Clean", "description": clean}}})
	check("bulk warnings", bulk.list("issues")[0], want)
	check("bulk clean", bulk.list("issues")[1], nil)
	pageClean := s.ok("kb_create_page", args{"folderId": s.home, "name": "Clean markup", "markdown": clean})
	check("clean page", pageClean, nil)
}

func TestMarkdownComplexityRefusesWritesAtomically(t *testing.T) {
	s := newSpace(t)
	page := s.page(s.home, "Existing", "original")
	bad := strings.Repeat("[a](<) ", 8192)
	e := s.refused(pipeline.CodeTooLarge, "kb_update_page", args{"pageId": page, "baseContentRevision": 1, "markdown": bad})
	if e.Details["reason"] != "markdown_complexity" {
		t.Fatalf("error details = %v", e.Details)
	}
	read := s.ok("kb_read_page", args{"pageId": page})
	if read.str("markdown") != "original\n" || read.num("contentRevision") != 1 {
		t.Fatalf("page changed after refusal: %+v", read)
	}
	items := make([]args, 60)
	for i := range items {
		items[i] = args{"title": fmt.Sprintf("Issue %d", i), "description": strings.Repeat("*a", 3000)}
	}
	e = s.refused(pipeline.CodeTooLarge, "issue_create_many", args{"projectId": s.project, "issues": items})
	if e.Details["reason"] != "markdown_complexity" {
		t.Fatalf("bulk error details = %v", e.Details)
	}
	if got := s.ok("issue_list", args{"projectId": s.project}).list("issues"); len(got) != 0 {
		t.Fatalf("bulk refusal created %d issues", len(got))
	}
}

func TestIDMatchingComplexityRefusesWritesAtomically(t *testing.T) {
	var words, old, next strings.Builder
	for i := range 256 {
		fmt.Fprintf(&words, "w%d ", i)
	}
	for i := range 650 {
		fmt.Fprintf(&old, "%sold%d\n\n", words.String(), i)
		fmt.Fprintf(&next, "%snew%d\n\n", words.String(), i)
	}
	fmt.Fprintf(&next, "%sinserted\n\n", words.String())
	s := newSpace(t)
	page := s.ok("kb_create_page", args{"folderId": s.home, "name": "Matching budget", "markdown": old.String()})
	before := s.ok("kb_read_page", args{"pageId": page.str("pageId")})
	pageVersions := len(s.versions(page.str("pageId")))
	s.refused(pipeline.CodeStaleRevision, "kb_update_page", args{"pageId": page.str("pageId"), "baseContentRevision": 0, "markdown": next.String()})
	err := s.refused(pipeline.CodeTooLarge, "kb_update_page", args{"pageId": page.str("pageId"), "baseContentRevision": before.num("contentRevision"), "markdown": next.String()})
	if err.Details["reason"] != "block_matching_complexity" {
		t.Fatalf("page error details: %v", err.Details)
	}
	after := s.ok("kb_read_page", args{"pageId": page.str("pageId")})
	if after.str("markdown") != before.str("markdown") || after.num("contentRevision") != before.num("contentRevision") || after.num("revision") != before.num("revision") || len(s.versions(page.str("pageId"))) != pageVersions {
		t.Fatal("refused page write changed stored content")
	}

	issue := s.ok("issue_create", args{"projectId": s.project, "title": "Matching budget", "description": old.String()})
	issueBefore := s.ok("issue_get", args{"key": issue.str("key")})
	issueVersions := len(s.versions(issue.str("issueId")))
	s.refused(pipeline.CodeStaleRevision, "issue_update_description", args{"key": issue.str("key"), "baseContentRevision": 0, "description": next.String()})
	err = s.refused(pipeline.CodeTooLarge, "issue_update_description", args{"key": issue.str("key"), "baseContentRevision": issueBefore.num("contentRevision"), "description": next.String()})
	if err.Details["reason"] != "block_matching_complexity" {
		t.Fatalf("issue error details: %v", err.Details)
	}
	issueAfter := s.ok("issue_get", args{"key": issue.str("key")})
	if issueAfter.str("description") != issueBefore.str("description") || issueAfter.num("contentRevision") != issueBefore.num("contentRevision") || issueAfter.num("revision") != issueBefore.num("revision") || len(s.versions(issue.str("issueId"))) != issueVersions {
		t.Fatal("refused issue write changed stored content")
	}
}

func TestConcurrentMarkdownReplacementsKeepIDsAndRejectStale(t *testing.T) {
	s := newSpace(t)
	id := s.page(s.home, "Concurrent edits", "Alpha unchanged.\n\nBeta original.\n")
	before := blocks(s.pageTree(id))
	type reply struct {
		result *sdk.CallToolResult
		err    error
	}
	results := make(chan reply, 2)
	start := make(chan struct{})
	for _, body := range []string{"Alpha unchanged.\n\nBeta first.\n", "Alpha unchanged.\n\nBeta second.\n"} {
		go func() {
			<-start
			result, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "kb_update_page", Arguments: args{
				"orgId": s.org, "pageId": id, "baseContentRevision": 1, "markdown": body,
			}})
			results <- reply{result, err}
		}()
	}
	close(start)
	ok, stale := 0, 0
	for range 2 {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		if !r.result.IsError {
			ok++
			continue
		}
		if structured[pipeline.Error](t, r.result).Code == pipeline.CodeStaleRevision {
			stale++
		} else {
			t.Fatalf("unexpected error: %+v", r.result.StructuredContent)
		}
	}
	if ok != 1 || stale != 1 {
		t.Fatalf("successful writes %d, stale writes %d", ok, stale)
	}
	after := blocks(s.pageTree(id))
	if len(before) != len(after) {
		t.Fatal("block count changed")
	}
	for blockID := range before {
		if _, exists := after[blockID]; !exists {
			t.Fatalf("block %s lost its ID", blockID)
		}
	}
	if got := s.ok("kb_read_page", args{"pageId": id}); got.num("contentRevision") != 2 {
		t.Fatalf("revision after racing writes: %+v", got)
	}
}

// Matrix: oversized and too deeply nested Markdown.
func TestMarkdownLimits(t *testing.T) {
	s := newSpace(t)
	p := s.page(s.home, "P", "x")
	issue := s.issue("I")
	huge := strings.Repeat("a", doc.MaxMarkdownBytes+1)
	deep := strings.Repeat("> ", 100) + "a"
	for code, md := range map[pipeline.Code]string{pipeline.CodeTooLarge: huge, pipeline.CodeValidation: deep} {
		s.refused(code, "kb_create_page", args{"folderId": s.home, "name": "Big", "markdown": md})
		s.refused(code, "kb_update_page", args{"pageId": p, "markdown": md, "baseContentRevision": 1})
		s.refused(code, "issue_create", args{"projectId": s.project, "title": "t", "description": md})
		s.refused(code, "issue_update_description", args{"key": issue.str("key"), "description": md, "baseContentRevision": 1})
		e := s.refused(code, "issue_create_many", args{"projectId": s.project,
			"issues": []args{{"title": "ok"}, {"title": "t", "description": md}}})
		if items := result(e.Details).list("items"); len(items) != 1 || items[0].num("index") != 1 {
			t.Errorf("%s items = %+v", code, e.Details)
		}
	}
	if s.count("page") != 1 || s.count("issue") != 1 {
		t.Error("a refused write left something")
	}
	// Exactly 1 MiB is accepted.
	s.ok("kb_create_page", args{"folderId": s.home, "name": "Full", "markdown": strings.Repeat("a", 1<<20)})
}

func TestHTMLBlockMCPRoundTrip(t *testing.T) {
	s := newSpace(t)
	page := s.page(s.home, "HTML", "original")
	source := strings.Repeat("x", 500000) + "\n```\n"
	s.user(kb.CmdUpdatePageContent, args{"pageId": page, "baseContentRevision": 1, "content": htmlTree(source, source, source+"\r\n")})
	before := s.pageTree(page)
	read := s.ok("kb_read_page", args{"pageId": page})
	if len(read.str("markdown")) <= 1<<20 {
		t.Fatal("markdown did not exceed old limit")
	}
	s.ok("kb_update_page", args{"pageId": page, "markdown": read.str("markdown"), "baseContentRevision": 2})
	after := s.pageTree(page)
	if !slices.EqualFunc(before.Content, after.Content, func(a, b node) bool {
		return a.Type == b.Type && a.Attrs["id"] == b.Attrs["id"] && len(a.Content) == 1 && len(b.Content) == 1 && a.Content[0].Text == b.Content[0].Text
	}) {
		t.Fatal("HTML block changed in MCP round trip")
	}
}
