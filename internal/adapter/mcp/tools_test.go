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
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// The knowledge-base, issue and link tools end to end, through the SDK
// client: every row of story 11's I/O matrix.

// checkTools checks the served tools: exactly these, each saying whether it
// only reads, and none that AD-14 keeps from agents.
func checkTools(t *testing.T, tools []*sdk.Tool) {
	t.Helper()
	read := []string{"org_list", "kb_list_folder", "kb_read_page", "kb_read_section", "kb_read_folder", "issue_list", "issue_get", "issue_list_linked_pages",
		"issue_read_section", "activity_list", "skill_list", "skill_get", "settings_read", "issue_timeline", "issue_today", "attribute_list", "search", "kb_list_templates"}
	write := []string{"kb_create_folder", "kb_create_page", "kb_update_page", "kb_rename_folder", "kb_rename_page",
		"kb_move_folder", "kb_move_page", "kb_set_folder_purpose", "kb_set_template", "kb_set_ai_tag", "kb_link_page", "kb_update_section",
		"issue_update_section", "issue_check_criterion", "issue_create",
		"issue_create_many", "issue_set_title", "issue_set_status", "issue_set_type", "issue_set_priority", "issue_set_assignee", "issue_change_labels", "issue_set_due_date", "issue_reorder",
		"issue_set_parent", "issue_link", "issue_unlink", "issue_update_description", "issue_link_page",
		"issue_unlink_page", "kb_trash_page", "kb_trash_folder", "issue_trash", "settings_set", "settings_clear", "settings_lock",
		"project_status_create", "project_status_rename", "project_status_reorder", "project_status_delete",
		"project_type_create", "project_type_rename", "project_type_reorder", "project_type_delete",
		"project_label_create", "project_label_rename", "project_label_delete",
		"issue_comment_add", "issue_comment_trash", "issue_comment_restore", "issue_set_attribute", "attribute_define", "attribute_rename",
		"attribute_set_options", "attribute_delete", "file_upload"}
	var got []string
	for _, tool := range tools {
		got = append(got, tool.Name)
		a := tool.Annotations
		if a == nil || a.ReadOnlyHint != slices.Contains(read, tool.Name) || a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("%s annotations = %+v", tool.Name, a)
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil || tool.Description == "" || !strings.Contains(string(schema), `"additionalProperties":false`) {
			t.Errorf("%s: description %q, schema %s", tool.Name, tool.Description, schema)
		}
		if slices.Contains([]string{"issue_create", "issue_create_many", "issue_set_title"}, tool.Name) {
			var input struct {
				Properties map[string]json.RawMessage `json:"properties"`
			}
			if err := json.Unmarshal(schema, &input); err != nil {
				t.Fatal(err)
			}
			if tool.Name == "issue_create_many" {
				var array struct {
					Items struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"items"`
				}
				if err := json.Unmarshal(input.Properties["issues"], &array); err != nil {
					t.Fatal(err)
				}
				input.Properties = array.Items.Properties
			}
			var title struct {
				Description string `json:"description"`
			}
			if err := json.Unmarshal(input.Properties["title"], &title); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("issue title, at most %d characters", issues.MaxTitleLen)
			if title.Description != want {
				t.Errorf("%s title description = %q, want %q", tool.Name, title.Description, want)
			}
		}
	}
	want := slices.Concat(read, write)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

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
	s.refused(pipeline.CodeValidation, "issue_list_linked_pages", args{"key": "BLD-1", "direction": "incoming", "cursor": "bad"})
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

// space is one organization with a project, and an agent connected to it.
type space struct {
	*env
	t                      *testing.T
	cs                     *sdk.ClientSession
	token                  string
	org, ws, home, project string
}

func newSpace(t *testing.T) *space {
	t.Helper()
	e := newEnv(t)
	e.exec(`UPDATE users SET username = 'Vipin', username_fold = 'vipin' WHERE user_id = ?`, org.RootUserID)
	orgID, wsID := e.createOrg("Acme")
	project := e.createProject(orgID, wsID, "Build", "BLD")
	_, raw := e.token("Claude Code")
	s := &space{env: e, t: t, org: orgID, ws: wsID, project: project, token: raw,
		cs: e.mustConnect(raw, v2026, "claude-code")}
	s.home = s.ok("kb_list_folder", args{"workspaceId": wsID}).obj("folder").str("folderId")
	return s
}

type args map[string]any

// result is a tool's structured content.
type result map[string]any

func (r result) str(k string) string { s, _ := r[k].(string); return s }
func (r result) num(k string) int64  { f, _ := r[k].(float64); return int64(f) }
func (r result) obj(k string) result { m, _ := r[k].(map[string]any); return m }
func (r result) list(k string) (out []result) {
	l, _ := r[k].([]any)
	for _, v := range l {
		m, _ := v.(map[string]any)
		out = append(out, m)
	}
	return out
}

func (s *space) tool(name string, a args) *sdk.CallToolResult {
	s.t.Helper()
	if _, ok := a["orgId"]; !ok {
		a["orgId"] = s.org
	}
	res, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: a})
	if err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (s *space) ok(name string, a args) result {
	s.t.Helper()
	res := s.tool(name, a)
	if res.IsError {
		s.t.Fatalf("%s = %+v", name, res.StructuredContent)
	}
	return structured[result](s.t, res)
}

func (s *space) refused(code pipeline.Code, name string, a args) pipeline.Error {
	s.t.Helper()
	res := s.tool(name, a)
	e := structured[pipeline.Error](s.t, res)
	if !res.IsError || e.Code != code {
		s.t.Fatalf("%s = error %v, %+v; want %s", name, res.IsError, res.StructuredContent, code)
	}
	return e
}

func (s *space) folder(parent, name string) string {
	s.t.Helper()
	return s.ok("kb_create_folder", args{"parentId": parent, "name": name}).str("folderId")
}

func (s *space) page(folder, name, markdown string) string {
	s.t.Helper()
	return s.ok("kb_create_page", args{"folderId": folder, "name": name, "markdown": markdown}).str("pageId")
}

func (s *space) issue(title string) result {
	s.t.Helper()
	return s.ok("issue_create", args{"projectId": s.project, "title": title})
}

// user dispatches a command as the signed-in user.
func (s *space) user(name string, payload args) {
	s.t.Helper()
	payload["orgId"] = s.org
	s.dispatch(name, payload)
}

func (s *space) tagByUser(command, kind, id string) {
	s.t.Helper()
	s.user(command, args{"itemKind": kind, "itemId": id})
}

func TestMCPMoveDestinations(t *testing.T) {
	s := newSpace(t)
	source := s.folder(s.home, "Source")
	destination := s.folder(s.home, "Destination")
	page := s.page(source, "Page", "content")
	folder := s.folder(source, "Folder")
	s.ok("kb_move_page", args{"pageId": page, "folderId": destination})
	s.ok("kb_move_folder", args{"folderId": folder, "parentId": destination})
	for _, tc := range []struct{ query, id string }{
		{"SELECT folder_id FROM page WHERE page_id = ?", page},
		{"SELECT parent_id FROM folder WHERE folder_id = ?", folder},
	} {
		var got string
		s.sql(tc.query, func(sc interface{ Scan(...any) error }) {
			if err := sc.Scan(&got); err != nil {
				t.Fatal(err)
			}
		}, tc.id)
		if got != destination {
			t.Errorf("item %s destination = %q, want %q", tc.id, got, destination)
		}
	}
}

func (s *space) sql(query string, scan func(sc interface{ Scan(...any) error }), a ...any) {
	s.t.Helper()
	ctx := context.Background()
	if err := s.m.Read(ctx, pipeline.OrgFile(s.org), func(q sqlite.Querier) error {
		rows, err := q.QueryContext(ctx, query, a...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			scan(rows)
		}
		return rows.Err()
	}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *space) count(table string) (n int) {
	s.t.Helper()
	s.sql(`SELECT count(*) FROM `+table, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&n) })
	return n
}

// versions lists "kind label" of an item's versions, oldest first.
func (s *space) versions(itemID string) (out []string) {
	s.t.Helper()
	s.sql(`SELECT kind, author_label FROM version WHERE item_id = ? ORDER BY number`,
		func(sc interface{ Scan(...any) error }) {
			var kind, label string
			_ = sc.Scan(&kind, &label)
			out = append(out, kind+" "+label)
		}, itemID)
	return out
}

type node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs"`
	Content []node         `json:"content"`
	Text    string         `json:"text"`
}

// tree is a stored page tree or issue description.
func (s *space) tree(query, id string) node {
	s.t.Helper()
	var raw string
	s.sql(query, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&raw) }, id)
	var n node
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		s.t.Fatalf("tree %q: %v", raw, err)
	}
	return n
}

func (s *space) pageTree(id string) node {
	return s.tree(`SELECT content FROM page WHERE page_id = ?`, id)
}

// blocks maps each block's id to its type and own text.
func blocks(n node) map[string]string {
	out := map[string]string{}
	var walk func(n node) string
	walk = func(n node) string {
		text := n.Text
		for _, c := range n.Content {
			text += walk(c)
		}
		if id, ok := n.Attrs["id"].(string); ok {
			out[id] = n.Type + ":" + text
		}
		return text
	}
	walk(n)
	return out
}

// inline lists the nodes of a type anywhere in the tree.
func inline(n node, typ string) (out []node) {
	if n.Type == typ {
		out = append(out, n)
	}
	for _, c := range n.Content {
		out = append(out, inline(c, typ)...)
	}
	return out
}

const designPage = `# Design

Intro.

## API

- GET
- POST

| a | b |
| --- | --- |
| 1 | 2 |

## Storage

Rows.

# Rollout

Later.
`

// Matrix: read page.
func TestReadPage(t *testing.T) {
	s := newSpace(t)
	id := s.page(s.home, "Spec", "# Design\n\nSome *text*.\n\n## **API**\n\n__bold__\n")
	got := s.ok("kb_read_page", args{"pageId": id})
	// Canonical Markdown, whatever was written.
	if md := got.str("markdown"); md != "# Design\n\nSome *text*.\n\n## **API**\n\n**bold**\n" {
		t.Errorf("markdown = %q", md)
	}
	if got.num("revision") != 1 || got.num("contentRevision") != 1 || got.str("name") != "Spec" || got.str("folderId") != s.home ||
		got.str("workspaceId") != s.ws || got["tag"] != nil {
		t.Errorf("page = %+v", got)
	}
	sections := got.list("sections")
	if len(sections) != 2 || sections[1].str("text") != "API" || sections[1].str("path") != "Design > API" ||
		sections[1].num("level") != 2 || sections[1].str("id") == "" {
		t.Errorf("sections = %+v", sections)
	}
	s.refused(pipeline.CodeNotFound, "kb_read_page", args{"pageId": uuid.NewV7().String()})
	s.refused(pipeline.CodeNotFound, "kb_read_page", args{"pageId": "nonsense"})
	s.refused(pipeline.CodeNotFound, "kb_read_page", args{"pageId": id, "orgId": uuid.NewV7().String()})

	// Unreadable: a user without a role sees nothing, not even that it exists.
	other := uuid.NewV7().String()
	s.exec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, 'arjun', 'arjun', 'x', '2026-11-28T00:00:00.000000000Z')`, other)
	raw, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(args{"tokenId": uuid.NewV7().String(), "name": "theirs", "tokenHash": hash, "prefixHint": hint})
	if _, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(),
		Name: org.CmdCreateAccessToken, Payload: payload, Actor: access.UserActor(other)}); err != nil {
		t.Fatal(err)
	}
	theirs := &space{env: s.env, t: t, org: s.org, cs: s.mustConnect(raw, v2026, "c")}
	theirs.refused(pipeline.CodeNotFound, "kb_read_page", args{"pageId": id})
	theirs.refused(pipeline.CodeNotFound, "kb_read_section", args{"pageId": id, "section": "API"})
	theirs.refused(pipeline.CodeNotFound, "kb_list_folder", args{"folderId": s.home})
	theirs.refused(pipeline.CodeNotFound, "kb_read_folder", args{"workspaceId": s.ws})
	theirs.refused(pipeline.CodeNotFound, "kb_update_page", args{"pageId": id, "markdown": "x", "baseContentRevision": 1})
}

// Matrix: read section.
func TestReadSection(t *testing.T) {
	s := newSpace(t)
	id := s.page(s.home, "Spec", designPage+"\n## API\n\nAgain.\n")
	got := s.ok("kb_read_section", args{"pageId": id, "section": "design > api"})
	if md := got.str("markdown"); md != "## API\n\n- GET\n- POST\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n" {
		t.Errorf("section = %q", md)
	}
	if got.num("contentRevision") != 1 || got.str("pageId") != id || got.obj("section").str("path") != "Design > API" ||
		len(got) != 4 {
		t.Errorf("result = %+v", got)
	}
	byID := s.ok("kb_read_section", args{"pageId": id, "section": got.obj("section").str("id")})
	if byID.str("markdown") != got.str("markdown") {
		t.Errorf("by id = %q", byID.str("markdown"))
	}
	for ref, c := range map[string]struct {
		reason string
		paths  []string
	}{
		"API":     {"section_ambiguous", []string{"Design > API", "Rollout > API"}},
		"Missing": {"section_missing", []string{"Design", "Design > API", "Design > Storage", "Rollout", "Rollout > API"}},
	} {
		e := s.refused(pipeline.CodeValidation, "kb_read_section", args{"pageId": id, "section": ref})
		var paths []string
		for _, x := range result(e.Details).list("candidates") {
			if x.str("id") == "" {
				t.Errorf("%s: candidate without id", ref)
			}
			paths = append(paths, x.str("path"))
		}
		if e.Details["reason"] != c.reason || !slices.Equal(paths, c.paths) {
			t.Errorf("%s = %v %v", ref, e.Details["reason"], paths)
		}
	}
	// A section's text is content: it stays out of the log.
	if strings.Contains(s.logs.String(), "Rollout") {
		t.Error("heading text reached the log")
	}
}

// Matrix: update page. Also the acceptance criterion: an edit of one
// paragraph keeps every other block's id.
func TestUpdatePage(t *testing.T) {
	s := newSpace(t)
	id := s.page(s.home, "Spec", designPage)
	// The user saved last: the page's state has no version of its own.
	before := blocks(s.pageTree(id))
	read := s.ok("kb_read_page", args{"pageId": id})

	// The same Markdown again changes nothing.
	same := s.ok("kb_update_page", args{"pageId": id, "markdown": read.str("markdown"), "baseContentRevision": 1})
	if same.num("contentRevision") != 1 || same.num("revision") != 1 {
		t.Fatalf("unchanged = %+v", same)
	}

	edited := strings.Replace(read.str("markdown"), "Rows.", "Rows in SQLite.", 1)
	got := s.ok("kb_update_page", args{"pageId": id, "markdown": edited, "baseContentRevision": 1})
	if got.num("contentRevision") != 2 || got.num("revision") != 2 {
		t.Fatalf("update = %+v", got)
	}
	after := blocks(s.pageTree(id))
	if len(after) != len(before) {
		t.Fatalf("%d blocks, were %d", len(after), len(before))
	}
	var changed []string
	for blockID, was := range before {
		is, kept := after[blockID]
		if !kept {
			t.Errorf("block %q lost its id", was)
		} else if is != was {
			changed = append(changed, is)
		}
	}
	if !slices.Equal(changed, []string{"paragraph:Rows in SQLite."}) {
		t.Errorf("changed = %q", changed)
	}
	// The create and the update; the unchanged write made none.
	if v := s.versions(id); !slices.Equal(v, []string{"agent Vipin (claude-code)", "agent Vipin (claude-code)"}) {
		t.Errorf("versions = %q", v)
	}
	var latest string
	s.sql(`SELECT author_label FROM version WHERE item_id = ? AND content_revision = 2`,
		func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&latest) }, id)
	if latest != "Vipin (claude-code)" {
		t.Errorf("the update's version is labelled %q", latest)
	}

	// Old base: refused with the latest content, even for the same Markdown.
	for _, md := range []string{"Overwrite.", edited} {
		e := s.refused(pipeline.CodeStaleRevision, "kb_update_page", args{"pageId": id, "markdown": md, "baseContentRevision": 1})
		if e.Details["contentRevision"] != float64(2) || e.Details["markdown"] != edited || e.Details["content"] != nil {
			t.Errorf("stale = %+v", e.Details)
		}
	}
	if s.ok("kb_read_page", args{"pageId": id}).str("markdown") != edited {
		t.Error("a stale write changed the page")
	}
	// Both arguments are required; an empty page is a valid write.
	s.refused(pipeline.CodeValidation, "kb_update_page", args{"pageId": id, "markdown": "x"})
	s.refused(pipeline.CodeValidation, "kb_update_page", args{"pageId": id, "baseContentRevision": 2})
	s.refused(pipeline.CodeValidation, "kb_update_page", args{"pageId": id, "markdown": nil, "baseContentRevision": 2})
	if got := s.ok("kb_update_page", args{"pageId": id, "markdown": "", "baseContentRevision": 2}); got.num("contentRevision") != 3 {
		t.Errorf("emptied = %+v", got)
	}
}

// A user's unsaved-as-version state gets a pre_write before the agent's
// version (FR-63).
func TestAgentWriteAfterAUserEdit(t *testing.T) {
	s := newSpace(t)
	id := uuid.NewV7().String()
	s.user(kb.CmdCreatePage, args{"pageId": id, "folderId": s.home, "name": "Mine", "markdown": "Mine."})
	s.ok("kb_update_page", args{"pageId": id, "markdown": "Agent's.", "baseContentRevision": 1})
	// (The test's user dispatches carry no name, hence "Someone" or
	// "Unknown" for the earlier writer.)
	if v := s.versions(id); len(v) != 2 || !strings.HasPrefix(v[0], "pre_write ") || v[1] != "agent Vipin (claude-code)" {
		t.Errorf("versions = %q", v)
	}
	// A 2025-11-25 client is labelled with the token's name.
	s.cs = s.mustConnect(s.token, v2025, "claude-code")
	s.ok("kb_rename_page", args{"pageId": id, "name": "Renamed"})
	if v := s.versions(id); v[len(v)-1] != "agent Vipin (Claude Code)" {
		t.Errorf("versions = %q", v)
	}
}

// Matrix: create page with references.
func TestCreatePageResolvesReferences(t *testing.T) {
	s := newSpace(t)
	for i := range 3 {
		s.issue(fmt.Sprint("Issue ", i+1))
	}
	third := s.ok("issue_get", args{"key": "BLD-3"}).str("issueId")
	specs := s.folder(s.home, "Specs")
	target := s.page(specs, "Live updates", "# Events\n\nText.\n")
	events := s.ok("kb_read_page", args{"pageId": target}).list("sections")[0].str("id")

	id := s.page(s.home, "Plan", strings.Join([]string{
		"See [BLD-3] and [the spec](nucleus://page/specs/live%20UPDATES).",
		"Also [by workspace](<nucleus://page/Acme/Specs/Live updates>), [from Home](nucleus://page/Home/Specs/Live%20updates),",
		"[a section](nucleus://page/Specs/Live%20updates#" + events + ") and [BLD-3 again](nucleus://issue/bld-3).",
		"Unknown: [BLD-99], [NOPE-1] and [gone](nucleus://page/Specs/Gone).",
	}, "\n\n"))
	tree := s.pageTree(id)
	var issueRefs, pageIDs []string
	for _, n := range inline(tree, "issueRef") {
		issueRefs = append(issueRefs, n.Attrs["issueId"].(string))
	}
	for _, n := range inline(tree, "pageLink") {
		pageIDs = append(pageIDs, n.Attrs["pageId"].(string))
	}
	if !slices.Equal(issueRefs, []string{third, third}) || !slices.Equal(pageIDs, []string{target, target, target}) {
		t.Fatalf("issue refs %v, page links %v", issueRefs, pageIDs)
	}
	if sl := inline(tree, "sectionLink"); len(sl) != 1 || sl[0].Attrs["blockId"] != events {
		t.Errorf("section links = %+v", sl)
	}
	md := s.ok("kb_read_page", args{"pageId": id}).str("markdown")
	for _, want := range []string{
		"[BLD-3](nucleus://issue/" + third + ")", "[the spec](nucleus://page/" + target + ")",
		`\[BLD-99\], \[NOPE-1\] and [gone](nucleus://page/Specs/Gone).`,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	// The references are links now.
	var n int
	s.sql(`SELECT count(*) FROM link WHERE source_id = ?`, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&n) }, id)
	if n < 3 {
		t.Errorf("%d link rows", n)
	}
	// An issue description resolves the same way.
	desc := s.ok("issue_create", args{"projectId": s.project, "title": "T", "description": "Per [BLD-3], [spec](nucleus://page/Specs/Live%20updates)."})
	dt := s.tree(`SELECT description FROM issue WHERE issue_id = ?`, desc.str("issueId"))
	if len(inline(dt, "issueRef")) != 1 || len(inline(dt, "pageLink")) != 1 {
		t.Errorf("description = %+v", dt)
	}
	if v := s.versions(id); !slices.Equal(v, []string{"agent Vipin (claude-code)"}) {
		t.Errorf("versions = %q", v)
	}
}

// Matrix: folder listing with purpose and effective tag.
func TestListFolder(t *testing.T) {
	s := newSpace(t)
	adrs := s.folder(s.home, "ADRs")
	got := s.ok("kb_set_folder_purpose", args{"folderId": adrs, "purpose": "  ADRs  "})
	if got.str("purpose") != "ADRs" || got.num("revision") != 2 {
		t.Fatalf("purpose = %+v", got)
	}
	secret := s.folder(s.home, "Secret")
	inner := s.folder(secret, "Inner")
	hidden := s.page(secret, "Hidden", "x")
	s.tagByUser(kb.CmdSetNonAITag, "folder", secret)
	loose := s.page(s.home, "alpha", "a")
	s.ok("kb_set_ai_tag", args{"pageId": loose})

	l := s.ok("kb_list_folder", args{"folderId": s.home})
	folders, pages := l.list("folders"), l.list("pages")
	if len(folders) != 2 || folders[0].str("folderId") != adrs || folders[0].str("purpose") != "ADRs" || folders[0]["tag"] != nil ||
		folders[1].str("folderId") != secret || folders[1].str("tag") != "non_ai" || folders[1]["purpose"] != nil {
		t.Errorf("folders = %+v", folders)
	}
	if len(pages) != 1 || pages[0].str("pageId") != loose || pages[0].str("name") != "alpha" || pages[0].str("tag") != "ai" ||
		pages[0].num("revision") != 2 || pages[0].num("contentRevision") != 1 || l["nextCursor"] != nil {
		t.Errorf("pages = %+v", pages)
	}
	// The tag is inherited.
	l = s.ok("kb_list_folder", args{"folderId": secret})
	if l.obj("folder").str("tag") != "non_ai" || l.list("folders")[0].str("folderId") != inner ||
		l.list("folders")[0].str("tag") != "non_ai" || l.list("pages")[0].str("tag") != "non_ai" {
		t.Errorf("secret = %+v", l)
	}
	if got := s.ok("kb_read_page", args{"pageId": hidden}); got.str("tag") != "non_ai" {
		t.Errorf("hidden = %+v", got)
	}
	// Clearing the purpose.
	if got := s.ok("kb_set_folder_purpose", args{"folderId": adrs, "purpose": ""}); got["purpose"] != nil {
		t.Errorf("cleared = %+v", got)
	}
	s.refused(pipeline.CodeValidation, "kb_set_folder_purpose", args{"folderId": adrs, "purpose": "a\nb"})
	s.refused(pipeline.CodeValidation, "kb_set_folder_purpose", args{"folderId": adrs, "purpose": strings.Repeat("a", 501)})
	s.refused(pipeline.CodeValidation, "kb_list_folder", args{})
	s.refused(pipeline.CodeValidation, "kb_list_folder", args{"folderId": s.home, "workspaceId": s.ws})
	s.refused(pipeline.CodeNotFound, "kb_list_folder", args{"workspaceId": uuid.NewV7().String()})
}

// Matrix: bulk create.
func TestCreateMany(t *testing.T) {
	s := newSpace(t)
	batch := func(n int) []args {
		out := make([]args, n)
		for i := range out {
			out[i] = args{"clientId": fmt.Sprint("c", i), "title": fmt.Sprint("Item ", i)}
		}
		return out
	}
	bad := batch(100)
	bad[41]["status"] = "Doing"
	bad[77]["type"] = "Chore"
	e := s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": bad})
	items := result(e.Details).list("items")
	if len(items) != 2 || items[0].num("index") != 41 || items[0].str("clientId") != "c41" || items[0].str("code") != "validation" ||
		items[1].num("index") != 77 {
		t.Fatalf("details = %+v", e.Details)
	}
	var valid []string
	for _, v := range items[0].obj("details").list("valid") {
		valid = append(valid, v.str("name"))
	}
	if !slices.Equal(valid, []string{"Backlog", "Todo", "In progress", "Review", "Done"}) {
		t.Errorf("valid = %v", valid)
	}
	if got := items[1].obj("details").list("valid"); len(got) != 3 || got[0].str("name") != "Task" {
		t.Errorf("valid types = %+v", got)
	}
	if s.count("issue") != 0 || s.count("version") != 0 || s.count("command_results WHERE name LIKE 'issues.CreateIssue%'") != 0 {
		t.Fatal("a refused batch wrote something")
	}

	e = s.refused(pipeline.CodeTooLarge, "issue_create_many", args{"projectId": s.project, "issues": batch(101)})
	if e.Details["limit"] != float64(100) {
		t.Errorf("101 = %+v", e.Details)
	}
	s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": []args{}})
	s.refused(pipeline.CodeValidation, "issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "a", "nope": 1}}})
	s.refused(pipeline.CodeNotFound, "issue_create_many", args{"projectId": uuid.NewV7().String(), "issues": batch(1)})

	// Three, in order, in one command, from the first number: nothing was used.
	three := []args{
		{"title": "One", "status": "in progress", "type": "bug", "description": "First."},
		{"title": "Two"},
		{"clientId": "z", "title": "Three", "status": "Done"},
	}
	made := s.ok("issue_create_many", args{"projectId": s.project, "issues": three}).list("issues")
	var keys []string
	for i, m := range made {
		keys = append(keys, m.str("key"))
		if m.num("index") != int64(i) || m.str("title") != three[i]["title"] {
			t.Errorf("item %d = %+v", i, m)
		}
	}
	if !slices.Equal(keys, []string{"BLD-1", "BLD-2", "BLD-3"}) || made[2].str("clientId") != "z" {
		t.Fatalf("made = %+v", made)
	}
	if n := s.count("command_results"); s.count("command_results WHERE name = 'issues.CreateIssues'") != 1 ||
		s.count("command_results WHERE name = 'issues.CreateIssue'") != 0 {
		t.Errorf("%d command results", n)
	}
	for _, m := range made {
		if v := s.versions(m.str("issueId")); !slices.Equal(v, []string{"agent Vipin (claude-code)"}) {
			t.Errorf("%s versions = %q", m.str("key"), v)
		}
	}
	one := s.ok("issue_get", args{"key": "BLD-1"})
	if one.str("status") != "In progress" || one.str("type") != "Bug" || one.str("description") != "First.\n" ||
		one.num("contentRevision") != 1 || one.num("revision") != 1 {
		t.Errorf("BLD-1 = %+v", one)
	}
	// A full batch.
	if got := s.ok("issue_create_many", args{"projectId": s.project, "issues": batch(100)}).list("issues"); len(got) != 100 ||
		got[99].str("key") != "BLD-103" {
		t.Errorf("100 = %d", len(got))
	}
}

// A batch retried with its batchId returns the same keys and creates nothing.
func TestCreateManyRetry(t *testing.T) {
	s := newSpace(t)
	batch := uuid.NewV7().String()
	send := func(titles ...string) args {
		items := make([]args, len(titles))
		for i, title := range titles {
			items[i] = args{"title": title, "description": "About " + title}
		}
		return args{"projectId": s.project, "batchId": batch, "issues": items}
	}
	keys := func(r result) (out []string) {
		for _, i := range r.list("issues") {
			out = append(out, i.str("key")+" "+i.str("issueId"))
		}
		return out
	}
	first := keys(s.ok("issue_create_many", send("One", "Two")))
	again := keys(s.ok("issue_create_many", send("One", "Two")))
	if len(first) != 2 || !slices.Equal(first, again) {
		t.Fatalf("first %v, again %v", first, again)
	}
	if s.count("issue") != 2 || s.count("version") != 2 {
		t.Fatalf("%d issues, %d versions", s.count("issue"), s.count("version"))
	}
	// The id names that batch only.
	s.refused(pipeline.CodeValidation, "issue_create_many", send("Other"))
	batch = "not-a-uuid"
	s.refused(pipeline.CodeValidation, "issue_create_many", send("One"))
	// Without one, each call is a new batch.
	without := args{"projectId": s.project, "issues": []args{{"title": "One"}}}
	s.ok("issue_create_many", without)
	if got := s.ok("issue_create_many", without).list("issues"); got[0].str("key") != "BLD-4" {
		t.Errorf("without a batchId = %+v", got)
	}
}

// Matrix: the Non-AI guard, and moving across it.
func TestNonAIGuard(t *testing.T) {
	s := newSpace(t)
	secret := s.folder(s.home, "Secret")
	inside := s.page(secret, "Inside", "keep")
	sub := s.folder(secret, "Sub")
	open := s.folder(s.home, "Open")
	outside := s.page(open, "Outside", "free")
	// A folder holding a Non-AI page deeper down.
	mixed := s.folder(s.home, "Mixed")
	deeper := s.folder(mixed, "Deeper")
	locked := s.page(deeper, "Locked", "keep")
	// An AI page and an AI folder the user marked inside the Non-AI folder:
	// they keep agents out all the same, at any depth.
	carved := s.page(secret, "Carved", "keep")
	carvedFolder := s.folder(secret, "Carved folder")
	carvedDeep := s.folder(carvedFolder, "Deep")
	carvedPage := s.page(carvedDeep, "Deep page", "keep")
	// A folder whose only Non-AI descendant is a folder.
	parent := s.folder(s.home, "Parent")
	lockedFolder := s.folder(parent, "Locked folder")
	s.tagByUser(kb.CmdSetNonAITag, "folder", secret)
	s.tagByUser(kb.CmdSetNonAITag, "page", locked)
	s.tagByUser(kb.CmdSetNonAITag, "folder", lockedFolder)
	s.tagByUser(kb.CmdSetUserAITag, "page", carved)
	s.tagByUser(kb.CmdSetUserAITag, "folder", carvedFolder)
	if got := s.ok("kb_read_page", args{"pageId": carvedPage}); got.str("tag") != "ai" {
		t.Fatalf("reads report the nearest tag: %+v", got)
	}
	issue := s.issue("An issue")

	snapshot := func() (out []string) {
		for _, q := range []string{
			`SELECT folder_id || parent_id || name || revision || COALESCE(purpose, '') || COALESCE(tag, '') FROM folder WHERE parent_id IS NOT NULL ORDER BY folder_id`,
			`SELECT page_id || folder_id || name || revision || content || COALESCE(tag, '') FROM page ORDER BY page_id`,
			`SELECT version_id FROM version ORDER BY version_id`,
		} {
			s.sql(q, func(sc interface{ Scan(...any) error }) {
				var v string
				_ = sc.Scan(&v)
				out = append(out, v)
			})
		}
		return out
	}
	before := snapshot()
	fresh := uuid.NewV7().String()
	for what, c := range map[string]struct {
		tool string
		args args
	}{
		"create page inside":        {"kb_create_page", args{"folderId": secret, "name": "n", "pageId": fresh}},
		"create page deep inside":   {"kb_create_page", args{"folderId": sub, "name": "n", "markdown": "x"}},
		"create folder inside":      {"kb_create_folder", args{"parentId": secret, "name": "n"}},
		"update":                    {"kb_update_page", args{"pageId": inside, "markdown": "x", "baseContentRevision": 1}},
		"update tagged page":        {"kb_update_page", args{"pageId": locked, "markdown": "x", "baseContentRevision": 1}},
		"update a section":          {"kb_update_section", args{"pageId": inside, "section": "x", "markdown": "# x", "baseContentRevision": 1}},
		"update a tagged section":   {"kb_update_section", args{"pageId": locked, "section": "x", "markdown": "", "baseContentRevision": 1}},
		"update carved page":        {"kb_update_page", args{"pageId": carved, "markdown": "x", "baseContentRevision": 1}},
		"link into":                 {"kb_link_page", args{"pageId": inside, "issueKey": "BLD-1", "baseContentRevision": 1}},
		"rename page":               {"kb_rename_page", args{"pageId": inside, "name": "n"}},
		"rename folder":             {"kb_rename_folder", args{"folderId": secret, "name": "n"}},
		"rename subfolder":          {"kb_rename_folder", args{"folderId": sub, "name": "n"}},
		"rename over non-AI":        {"kb_rename_folder", args{"folderId": mixed, "name": "n"}},
		"purpose":                   {"kb_set_folder_purpose", args{"folderId": secret, "purpose": "p"}},
		"purpose over non-AI":       {"kb_set_folder_purpose", args{"folderId": mixed, "purpose": "p"}},
		"purpose of Home":           {"kb_set_folder_purpose", args{"folderId": s.home, "purpose": "p"}},
		"tag page":                  {"kb_set_ai_tag", args{"pageId": inside}},
		"tag tagged page":           {"kb_set_ai_tag", args{"pageId": locked}},
		"tag folder":                {"kb_set_ai_tag", args{"folderId": secret}},
		"tag over non-AI":           {"kb_set_ai_tag", args{"folderId": mixed}},
		"move page out":             {"kb_move_page", args{"pageId": inside, "folderId": open}},
		"move carved page out":      {"kb_move_page", args{"pageId": carved, "folderId": open}},
		"move page in":              {"kb_move_page", args{"pageId": outside, "folderId": secret}},
		"move page deep in":         {"kb_move_page", args{"pageId": outside, "folderId": sub}},
		"move non-AI page":          {"kb_move_page", args{"pageId": locked, "folderId": open}},
		"move folder out":           {"kb_move_folder", args{"folderId": sub, "parentId": open}},
		"move folder in":            {"kb_move_folder", args{"folderId": open, "parentId": secret}},
		"move non-AI folder":        {"kb_move_folder", args{"folderId": secret, "parentId": open}},
		"move over a non-AI page":   {"kb_move_folder", args{"folderId": mixed, "parentId": open}},
		"rename the tagged page":    {"kb_rename_page", args{"pageId": locked, "name": "n"}},
		"rename the tag's own home": {"kb_rename_folder", args{"folderId": deeper, "name": "n"}},
		"update deep AI page":       {"kb_update_page", args{"pageId": carvedPage, "markdown": "x", "baseContentRevision": 1}},
		"move deep AI page out":     {"kb_move_page", args{"pageId": carvedPage, "folderId": open}},
		"create in deep AI folder":  {"kb_create_page", args{"folderId": carvedDeep, "name": "n"}},
		"move into deep AI folder":  {"kb_move_page", args{"pageId": outside, "folderId": carvedDeep}},
		"move deep AI folder out":   {"kb_move_folder", args{"folderId": carvedDeep, "parentId": open}},
		"move parent of a folder":   {"kb_move_folder", args{"folderId": parent, "parentId": open}},
		"rename parent of a folder": {"kb_rename_folder", args{"folderId": parent, "name": "n"}},
		"purpose of such a parent":  {"kb_set_folder_purpose", args{"folderId": parent, "purpose": "p"}},
		"tag such a parent":         {"kb_set_ai_tag", args{"folderId": parent}},
	} {
		res := s.tool(c.tool, c.args)
		if got := structured[pipeline.Error](t, res); !res.IsError || got.Code != pipeline.CodeNonAI {
			t.Errorf("%s = %+v", what, res.StructuredContent)
		}
	}
	if !slices.Equal(snapshot(), before) {
		t.Fatal("a refused write changed something")
	}

	// Everything beside it stays writable.
	s.ok("kb_update_page", args{"pageId": outside, "markdown": "[spec](nucleus://page/Secret/Inside)", "baseContentRevision": 1})
	s.ok("kb_link_page", args{"pageId": outside, "targetPageId": inside, "baseContentRevision": 2})
	s.ok("kb_create_page", args{"folderId": mixed, "name": "beside"})
	s.ok("kb_create_folder", args{"parentId": s.home, "name": "New"})
	s.ok("kb_move_page", args{"pageId": outside, "folderId": mixed})
	// Reading is allowed.
	s.ok("kb_read_page", args{"pageId": inside})
	// Matrix: linking an issue to a Non-AI page.
	if got := s.ok("issue_link_page", args{"key": issue.str("key"), "pageId": inside}); got["linked"] != true ||
		got.str("linkId") == "" || got.str("tag") != "non_ai" {
		t.Errorf("link = %+v", got)
	}
	if got := s.ok("issue_unlink_page", args{"key": issue.str("key"), "pageId": inside}); got["removed"] != true {
		t.Errorf("unlink = %+v", got)
	}
	// The user is not held by the tag.
	s.user(kb.CmdRenamePage, args{"pageId": inside, "name": "Renamed by me"})
	// Without it, the agent writes again.
	s.tagByUser(kb.CmdRemoveTag, "folder", secret)
	s.ok("kb_rename_page", args{"pageId": inside, "name": "n"})
}

// Matrix: the AI tag is the agents' to set, and the only tag command they
// have.
func TestAITag(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "F")
	p := s.page(f, "P", "x")
	if got := s.ok("kb_set_ai_tag", args{"pageId": p}); got.str("tag") != "ai" || got.num("revision") != 2 || got.num("contentRevision") != 1 {
		t.Fatalf("tag = %+v", got)
	}
	// Again: nothing changes.
	if got := s.ok("kb_set_ai_tag", args{"pageId": p}); got.num("revision") != 2 {
		t.Errorf("again = %+v", got)
	}
	if got := s.ok("kb_set_ai_tag", args{"folderId": f}); got.str("tag") != "ai" {
		t.Errorf("folder = %+v", got)
	}
	if got := s.ok("kb_read_page", args{"pageId": p}); got.str("tag") != "ai" {
		t.Errorf("read = %+v", got)
	}
	s.refused(pipeline.CodeValidation, "kb_set_ai_tag", args{})
	s.refused(pipeline.CodeValidation, "kb_set_ai_tag", args{"pageId": p, "folderId": f})
	s.refused(pipeline.CodeNotFound, "kb_set_ai_tag", args{"pageId": uuid.NewV7().String()})

	dispatch := func(a access.Actor, name string) *pipeline.Error {
		payload, _ := json.Marshal(args{"orgId": s.org, "itemKind": "page", "itemId": p})
		_, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: payload, Actor: a})
		return pipeline.AsError(err)
	}
	if e := dispatch(rootActor(), kb.CmdSetAITag); e == nil || e.Code != pipeline.CodeForbidden {
		t.Errorf("user sets the AI tag = %v", e)
	}
	agent := access.AgentActor(org.RootUserID, "Vipin", "c")
	agent.Root = true
	for _, name := range []string{kb.CmdSetUserAITag, kb.CmdSetNonAITag, kb.CmdRemoveTag} {
		if e := dispatch(agent, name); e == nil || e.Code != pipeline.CodeForbidden {
			t.Errorf("agent %s = %v", name, e)
		}
	}
}

// A repeated create with the same entity id makes nothing new (AD-13).
func TestReplayedCreatesMakeNothingNew(t *testing.T) {
	s := newSpace(t)
	folder, page, issue := uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String()
	var first []result
	for i := range 2 {
		got := []result{
			s.ok("kb_create_folder", args{"parentId": s.home, "name": "F", "folderId": folder}),
			s.ok("kb_create_page", args{"folderId": folder, "name": "P", "markdown": "x", "pageId": page}),
			s.ok("issue_create", args{"projectId": s.project, "title": "I", "description": "d", "issueId": issue}),
		}
		if i == 0 {
			first = got
			continue
		}
		for k := range got {
			a, _ := json.Marshal(first[k])
			b, _ := json.Marshal(got[k])
			if string(a) != string(b) {
				t.Errorf("replay %d = %s, first %s", k, b, a)
			}
		}
	}
	var folders, pages, issueRows int
	s.sql(`SELECT (SELECT count(*) FROM folder WHERE parent_id IS NOT NULL), (SELECT count(*) FROM page), (SELECT count(*) FROM issue)`,
		func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&folders, &pages, &issueRows) })
	if folders != 1 || pages != 1 || issueRows != 1 || len(s.versions(page)) != 1 || len(s.versions(issue)) != 1 {
		t.Errorf("%d folders, %d pages, %d issues", folders, pages, issueRows)
	}
	if got := s.issue("next"); got.str("key") != "BLD-2" {
		t.Errorf("next key = %s", got.str("key"))
	}
	// The id of another item is refused.
	s.refused(pipeline.CodeConflict, "kb_create_page", args{"folderId": s.home, "name": "Q", "pageId": page})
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

func TestIssueTools(t *testing.T) {
	s := newSpace(t)
	spec := s.page(s.folder(s.home, "Specs"), "Spec", "x")
	got := s.ok("issue_create", args{"projectId": s.project, "title": " Build it ", "description": "One.\n\nTwo."})
	if got.str("key") != "BLD-1" || got.str("title") != "Build it" || got.str("status") != "Todo" || got.str("type") != "Task" {
		t.Fatalf("create = %+v", got)
	}
	id := got.str("issueId")
	before := blocks(s.tree(`SELECT description FROM issue WHERE issue_id = ?`, id))

	if got := s.ok("issue_set_title", args{"key": "bld-1", "title": "Ship it"}); got.str("title") != "Ship it" || got.num("revision") != 2 {
		t.Errorf("title = %+v", got)
	}
	if got := s.ok("issue_set_status", args{"key": "BLD-1", "status": "REVIEW"}); got.str("status") != "Review" {
		t.Errorf("status = %+v", got)
	}
	done := ""
	for _, st := range s.ok("issue_list", args{"projectId": s.project}).list("statuses") {
		if st.str("name") == "Done" {
			done = st.str("id")
		}
	}
	if got := s.ok("issue_set_status", args{"key": "BLD-1", "status": done}); got.str("status") != "Done" {
		t.Errorf("status by id = %+v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_set_status", args{"key": "BLD-1", "status": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 5 || v[4].str("id") != done {
		t.Errorf("valid = %+v", e.Details)
	}
	if got := s.ok("issue_set_type", args{"key": "BLD-1", "type": "bug"}); got.str("type") != "Bug" {
		t.Errorf("type = %+v", got)
	}
	e = s.refused(pipeline.CodeValidation, "issue_set_type", args{"key": "BLD-1", "type": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 3 {
		t.Errorf("valid types = %+v", e.Details)
	}
	if got := s.ok("issue_get", args{"key": "BLD-1"}); got.str("priority") != "none" {
		t.Errorf("default priority = %+v", got)
	}
	if got := s.ok("issue_set_priority", args{"key": "BLD-1", "priority": "urgent"}); got.str("priority") != "urgent" {
		t.Errorf("priority = %+v", got)
	}
	if got := s.ok("issue_create", args{"projectId": s.project, "title": "Ranked", "priority": "low"}); got.str("priority") != "low" {
		t.Errorf("create priority = %+v", got)
	}
	many := s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Ranked too", "priority": "medium"}}})
	if got := s.ok("issue_get", args{"key": many.list("issues")[0].str("key")}); got.str("priority") != "medium" {
		t.Errorf("bulk priority = %+v", got)
	}
	e = s.refused(pipeline.CodeValidation, "issue_create", args{"projectId": s.project, "title": "t", "type": "Nope"})
	if v := result(e.Details).list("valid"); len(v) != 3 {
		t.Errorf("valid types = %+v", e.Details)
	}

	updated := s.ok("issue_update_description", args{"key": "BLD-1", "description": "One.\n\nTwo, changed.\n", "baseContentRevision": 1})
	if updated.num("contentRevision") != 2 {
		t.Fatalf("description = %+v", updated)
	}
	after := blocks(s.tree(`SELECT description FROM issue WHERE issue_id = ?`, id))
	for blockID := range before {
		if _, ok := after[blockID]; !ok {
			t.Errorf("block %q lost its id", before[blockID])
		}
	}
	e = s.refused(pipeline.CodeStaleRevision, "issue_update_description", args{"key": "BLD-1", "description": "z", "baseContentRevision": 1})
	if e.Details["contentRevision"] != float64(2) || e.Details["markdown"] != "One.\n\nTwo, changed.\n" {
		t.Errorf("stale = %+v", e.Details)
	}

	linked := s.ok("issue_link_page", args{"key": "BLD-1", "pageId": spec})
	if again := s.ok("issue_link_page", args{"key": "BLD-1", "pageId": spec}); again.str("linkId") != linked.str("linkId") {
		t.Errorf("link again = %+v", again)
	}
	mention := s.page(s.home, "Mentions", "About [BLD-1].")
	read := s.ok("issue_get", args{"key": "BLD-1"})
	out, in := read.obj("linkedPages").list("outgoing"), read.obj("linkedPages").list("incoming")
	if len(out) != 1 || out[0].str("pageId") != spec || out[0].str("name") != "Spec" || out[0].str("path") != "Acme / Specs" ||
		out[0]["explicit"] != true || len(in) != 1 || in[0].str("pageId") != mention {
		t.Errorf("linked pages = %+v", read.obj("linkedPages"))
	}
	if read.str("description") != "One.\n\nTwo, changed.\n" || read.num("contentRevision") != 2 || read.str("status") != "Done" {
		t.Errorf("get = %+v", read)
	}
	s.ok("issue_unlink_page", args{"key": "BLD-1", "pageId": spec})
	if got := s.ok("issue_unlink_page", args{"key": "BLD-1", "pageId": spec}); got["removed"] != false {
		t.Errorf("unlink again = %+v", got)
	}
	// Every change to the issue's state was the agent's, and versioned.
	for _, v := range s.versions(id) {
		if v != "agent Vipin (claude-code)" {
			t.Errorf("version %q", v)
		}
	}
	if n := len(s.versions(id)); n != 7 {
		t.Errorf("%d versions: create, title, two statuses, type, priority, description", n)
	}
	for _, name := range []string{"issue_get", "issue_set_title"} {
		s.refused(pipeline.CodeNotFound, name, args{"key": "BLD-99", "title": "t"}.only(name))
	}
	s.refused(pipeline.CodeNotFound, "issue_link_page", args{"key": "BLD-1", "pageId": uuid.NewV7().String()})
	s.refused(pipeline.CodeNotFound, "issue_list", args{"projectId": uuid.NewV7().String()})
}

// only drops the title for a tool that takes none.
func (a args) only(tool string) args {
	out := args{}
	for k, v := range a {
		if k != "title" || tool == "issue_set_title" {
			out[k] = v
		}
	}
	return out
}

func TestLinkPage(t *testing.T) {
	s := newSpace(t)
	s.issue("I")
	target := s.page(s.home, "Target", "# Design\n\n## API\n\nx\n")
	api := s.ok("kb_read_page", args{"pageId": target}).list("sections")[1].str("id")
	p := s.page(s.home, "P", "Body.")
	before := blocks(s.pageTree(p))
	issueID := s.ok("issue_get", args{"key": "BLD-1"}).str("issueId")

	got := s.ok("kb_link_page", args{"pageId": p, "issueKey": "bld-1", "baseContentRevision": 1})
	if got.num("contentRevision") != 2 || got.str("blockId") == "" {
		t.Fatalf("link = %+v", got)
	}
	s.ok("kb_link_page", args{"pageId": p, "targetPageId": target, "baseContentRevision": 2})
	s.ok("kb_link_page", args{"pageId": p, "targetPageId": target, "section": "design > api", "baseContentRevision": 3})
	s.ok("kb_link_page", args{"pageId": p, "targetPageId": target, "section": api, "text": "the [API]\nsection", "baseContentRevision": 4})
	want := "Body.\n\n[BLD-1](nucleus://issue/" + issueID + ")\n\n[Target](nucleus://page/" + target + ")\n\n[API](nucleus://page/" +
		target + "#" + api + ")\n\n[the \\[API\\] section](nucleus://page/" + target + "#" + api + ")\n"
	if md := s.ok("kb_read_page", args{"pageId": p}).str("markdown"); md != want {
		t.Errorf("markdown = %q\nwant %q", md, want)
	}
	for blockID := range before {
		if _, ok := blocks(s.pageTree(p))[blockID]; !ok {
			t.Error("a block lost its id")
		}
	}
	if v := s.versions(p); v[len(v)-1] != "agent Vipin (claude-code)" {
		t.Errorf("versions = %q", v)
	}
	e := s.refused(pipeline.CodeStaleRevision, "kb_link_page", args{"pageId": p, "issueKey": "BLD-1", "baseContentRevision": 1})
	if e.Details["contentRevision"] != float64(5) || e.Details["markdown"] != want {
		t.Errorf("stale = %+v", e.Details)
	}
	for what, c := range map[string]struct {
		code pipeline.Code
		args args
	}{
		"no target":        {pipeline.CodeValidation, args{}},
		"two targets":      {pipeline.CodeValidation, args{"issueKey": "BLD-1", "targetPageId": target}},
		"section of issue": {pipeline.CodeValidation, args{"issueKey": "BLD-1", "section": "API"}},
		"unknown issue":    {pipeline.CodeNotFound, args{"issueKey": "BLD-9"}},
		"unknown page":     {pipeline.CodeNotFound, args{"targetPageId": uuid.NewV7().String()}},
		"unknown section":  {pipeline.CodeValidation, args{"targetPageId": target, "section": "Nope"}},
		"long text":        {pipeline.CodeValidation, args{"issueKey": "BLD-1", "text": strings.Repeat("a", 501)}},
	} {
		c.args["pageId"], c.args["baseContentRevision"] = p, 5
		res := s.tool("kb_link_page", c.args)
		if got := structured[pipeline.Error](t, res); !res.IsError || got.Code != c.code {
			t.Errorf("%s = %+v", what, res.StructuredContent)
		}
	}
}

func TestPagination(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "Many")
	long := strings.Repeat("n", 42)
	var folders, pages []string
	for i := range 120 {
		folders = append(folders, s.folder(f, fmt.Sprintf("%03d %s", i, long)))
	}
	for i := range 130 {
		pages = append(pages, s.page(f, fmt.Sprintf("%03d %s", i, long), fmt.Sprint("Page ", i, " ", strings.Repeat("w ", 600))))
	}
	walk := func(tool string, a args, budget int, collect func(result)) int {
		t.Helper()
		n := 0
		for {
			res := s.tool(tool, a)
			if res.IsError {
				t.Fatalf("%s = %+v", tool, res.StructuredContent)
			}
			// The budget bounds the entries; the page's own fields come on top.
			if size := len(res.Content[0].(*sdk.TextContent).Text); size > budget+4096 {
				t.Fatalf("%s page is %d bytes", tool, size)
			}
			got := structured[result](t, res)
			collect(got)
			n++
			if got.str("nextCursor") == "" || n > 100 {
				return n
			}
			a["cursor"] = got.str("nextCursor")
		}
	}
	var gotFolders, gotPages []string
	if n := walk("kb_list_folder", args{"folderId": f}, 32<<10, func(r result) {
		for _, x := range r.list("folders") {
			gotFolders = append(gotFolders, x.str("folderId"))
		}
		for _, x := range r.list("pages") {
			gotPages = append(gotPages, x.str("pageId"))
		}
	}); n < 2 || !slices.Equal(gotFolders, folders) || !slices.Equal(gotPages, pages) {
		t.Errorf("list: %d pages of results, %d folders, %d pages", n, len(gotFolders), len(gotPages))
	}
	gotPages = nil
	if n := walk("kb_read_folder", args{"folderId": f}, 64<<10, func(r result) {
		for _, x := range r.list("pages") {
			if !strings.HasPrefix(x.str("markdown"), "Page ") || x.num("contentRevision") != 1 {
				t.Fatalf("page = %+v", x)
			}
			gotPages = append(gotPages, x.str("pageId"))
		}
	}); n < 2 || !slices.Equal(gotPages, pages) {
		t.Errorf("read: %d pages of results, %d pages", n, len(gotPages))
	}
	// One page over the budget still comes, alone.
	big := s.folder(s.home, "Big")
	for _, name := range []string{"a", "b"} {
		s.page(big, name, strings.Repeat("w ", 60000))
	}
	var sizes []int
	walk("kb_read_folder", args{"folderId": big}, 128<<10, func(r result) { sizes = append(sizes, len(r.list("pages"))) })
	if !slices.Equal(sizes, []int{1, 1}) {
		t.Errorf("big pages = %v", sizes)
	}

	for i := range 3 {
		items := make([]args, 100)
		for k := range items {
			items[k] = args{"title": fmt.Sprintf("%d-%d %s", i, k, long)}
		}
		s.ok("issue_create_many", args{"projectId": s.project, "issues": items})
	}
	var numbers []string
	if n := walk("issue_list", args{"projectId": s.project}, 32<<10, func(r result) {
		if len(r.list("statuses")) != 5 || len(r.list("types")) != 3 || r.obj("project").str("keyPrefix") != "BLD" {
			t.Fatalf("project = %+v", r.obj("project"))
		}
		for _, x := range r.list("issues") {
			numbers = append(numbers, x.str("key"))
		}
	}); n < 3 || len(numbers) != 300 || numbers[0] != "BLD-300" || numbers[299] != "BLD-1" {
		t.Errorf("issues: %d pages of results, %d issues", n, len(numbers))
	}

	// Cursors are checked.
	cursor := s.ok("kb_list_folder", args{"folderId": f}).str("nextCursor")
	for what, c := range map[string]struct {
		tool string
		args args
	}{
		"nonsense":     {"kb_list_folder", args{"folderId": f, "cursor": "nonsense"}},
		"other folder": {"kb_list_folder", args{"folderId": big, "cursor": cursor}},
		"other tool":   {"issue_list", args{"projectId": s.project, "cursor": cursor}},
		"too long":     {"issue_list", args{"projectId": s.project, "cursor": strings.Repeat("a", 5000)}},
	} {
		res := s.tool(c.tool, c.args)
		if got := structured[pipeline.Error](t, res); !res.IsError || got.Code != pipeline.CodeValidation || got.Details["reason"] != "cursor" {
			t.Errorf("%s = %+v", what, res.StructuredContent)
		}
	}
}

func TestHTMLBlockMCPRoundTrip(t *testing.T) {
	s := newSpace(t)
	page := s.page(s.home, "HTML", "original")
	id := uuid.NewV7().String()
	source := strings.Repeat("x", 1500000) + "\n```\n"
	s.user(kb.CmdUpdatePageContent, args{"pageId": page, "baseContentRevision": 1, "content": args{"schemaVersion": 1, "content": []any{args{"type": "htmlBlock", "attrs": args{"id": id}, "content": []any{args{"type": "text", "text": source}}}}}})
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

// TestMCPIssueAttributes: assignee, labels and due date (BEN-40..42) through
// the tools, with the members and labels issue_list offers.
func TestMCPIssueAttributes(t *testing.T) {
	s := newSpace(t)
	member := uuid.NewV7().String()
	s.exec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, 'arjun', 'arjun', 'x', '2026-11-28T00:00:00.000000000Z')`, member)
	s.dispatch(org.CmdGrantRole, args{"orgId": s.org, "userId": member, "resourceKind": "project", "resourceId": s.project, "role": "editor"})
	for _, name := range []string{"UI", "Bug"} {
		s.dispatch(issues.CmdCreateLabel, args{"orgId": s.org, "projectId": s.project, "labelId": uuid.NewV7().String(), "name": name, "color": "sky"})
	}
	key := s.issue("Paint").str("key")
	l := s.ok("issue_list", args{"projectId": s.project})
	if m, _ := l["members"].([]any); len(m) != 1 || m[0] != "arjun" {
		t.Errorf("members = %v", l["members"])
	}
	if lb := l.list("labels"); len(lb) != 2 || lb[0].str("name") != "Bug" {
		t.Errorf("labels = %v", lb)
	}

	if got := s.ok("issue_set_assignee", args{"key": key, "assignee": "Arjun"}); got.str("assignee") != "arjun" {
		t.Errorf("assignee = %+v", got)
	}
	// Root is never a member.
	e := s.refused(pipeline.CodeValidation, "issue_set_assignee", args{"key": key, "assignee": "Vipin"})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "assignee" || len(v) != 1 || v[0] != "arjun" {
		t.Errorf("refusal = %+v", e.Details)
	}

	if got := s.ok("issue_change_labels", args{"key": key, "add": []string{"ui", "Bug"}}); fmt.Sprint(got["labels"]) != "[Bug UI]" {
		t.Errorf("labels = %+v", got)
	}
	e = s.refused(pipeline.CodeValidation, "issue_change_labels", args{"key": key, "add": []string{"Docs"}})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "label" || len(v) != 2 {
		t.Errorf("label refusal = %+v", e.Details)
	}
	if got := s.ok("issue_change_labels", args{"key": key, "remove": []string{"UI", "Gone"}}); fmt.Sprint(got["labels"]) != "[Bug]" {
		t.Errorf("labels after remove = %+v", got)
	}

	if got := s.ok("issue_set_due_date", args{"key": key, "dueDate": "2026-12-31"}); got.str("dueDate") != "2026-12-31" {
		t.Errorf("due = %+v", got)
	}
	for _, bad := range []string{"2026-02-30", "31/12/2026", "2026-12-31T10:00:00Z"} {
		if e := s.refused(pipeline.CodeValidation, "issue_set_due_date", args{"key": key, "dueDate": bad}); e.Details["reason"] != "due_date" {
			t.Errorf("%s: %+v", bad, e.Details)
		}
	}
	got := s.ok("issue_get", args{"key": key})
	if got.str("assignee") != "arjun" || fmt.Sprint(got["labels"]) != "[Bug]" || got.str("dueDate") != "2026-12-31" {
		t.Errorf("issue_get = %+v", got)
	}
	if got := s.ok("issue_set_assignee", args{"key": key, "assignee": ""}); got.str("assignee") != "" {
		t.Errorf("unassigned = %+v", got)
	}
	if got := s.ok("issue_set_due_date", args{"key": key, "dueDate": ""}); got.str("dueDate") != "" {
		t.Errorf("cleared = %+v", got)
	}
}

// TestMCPSubIssuesAndLinks: sub-issues and typed links (BEN-43, BEN-44)
// through the tools. Acceptance: issues an agent creates with a parent are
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

	// Trashing a parent needs the sub-issues choice.
	if e := s.refused(pipeline.CodeValidation, "issue_trash", args{"key": parent}); e.Details["reason"] != "sub_issues" {
		t.Errorf("trash = %+v", e.Details)
	}
	s.ok("issue_trash", args{"key": parent, "subIssues": "detach"})
	if got := s.ok("issue_get", args{"key": one.str("key")}); got["parent"] != nil {
		t.Errorf("detached = %+v", got)
	}
}

// TestMCPIssueListFilters: issue_list takes the list filters, sort and
// group (FR-47) by name, and its cursor keeps the order.
func TestMCPIssueListFilters(t *testing.T) {
	s := newSpace(t)
	s.dispatch(issues.CmdCreateLabel, args{"orgId": s.org, "projectId": s.project, "labelId": uuid.NewV7().String(), "name": "Bug", "color": "sky"})
	items := make([]args, 100)
	for k := range items {
		status := "Todo"
		if k%2 == 1 {
			status = "In progress"
		}
		items[k] = args{"title": fmt.Sprintf("login %03d", 99-k), "status": status}
	}
	s.ok("issue_create_many", args{"projectId": s.project, "issues": items})
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "Paint", "status": "Done"}, {"title": "login extra", "status": "Done"}}})
	s.ok("issue_change_labels", args{"key": "BLD-2", "add": []string{"bug"}})

	// Every login issue not done, by title ascending, across pages; counts by status.
	a := args{"projectId": s.project, "status": []string{"todo", "In progress"}, "text": "LOGIN", "sort": "title", "dir": "asc", "group": "status"}
	var titles []string
	pages := 0
	for {
		r := s.ok("issue_list", a)
		if pages == 0 {
			groups := r.list("groups")
			if len(groups) != 5 || groups[1].str("value") != "Todo" || groups[1].num("count") != 50 || groups[2].num("count") != 50 || groups[4].num("count") != 0 {
				t.Fatalf("groups = %v", groups)
			}
		}
		for _, x := range r.list("issues") {
			titles = append(titles, x.str("title"))
		}
		pages++
		if r.str("nextCursor") == "" || pages > 10 {
			break
		}
		a["cursor"] = r.str("nextCursor")
	}
	if len(titles) != 100 || pages < 2 || titles[0] != "login 000" || titles[99] != "login 099" || !slices.IsSorted(titles) {
		t.Fatalf("%d titles in %d pages: %v ... %v", len(titles), pages, titles[:2], titles[len(titles)-2:])
	}
	// The cursor belongs to its order.
	s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "cursor": a["cursor"]})

	if got := s.ok("issue_list", args{"projectId": s.project, "label": []string{"Bug"}}).list("issues"); len(got) != 1 || got[0].str("key") != "BLD-2" {
		t.Errorf("label Bug = %v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "status": []string{"Nope"}})
	if v, _ := e.Details["valid"].([]any); e.Details["reason"] != "status" || len(v) != 5 {
		t.Errorf("unknown status = %+v", e.Details)
	}
	// Due filters count from the caller's own date.
	s.ok("issue_set_due_date", args{"key": "BLD-2", "dueDate": "2030-01-10"})
	for today, n := range map[string]int{"2030-01-10": 1, "2030-01-11": 0, "2030-01-04": 1, "2030-01-03": 0} {
		if got := s.ok("issue_list", args{"projectId": s.project, "due": []string{"today", "week"}, "today": today}).list("issues"); len(got) != n {
			t.Errorf("today %s: %d issues, want %d", today, len(got), n)
		}
	}
	s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "today": "10/01/2030"})
}

// TestMCPCommentsAndCustomAttributes: an agent's comment shows as "User
// (Client)" in the timeline and bumps the issue once; custom attributes are
// defined, set and read back by name through the tools (BEN-46).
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

// An agent places an issue by key and reads the order back.
func TestIssueReorderTool(t *testing.T) {
	s := newSpace(t)
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "a"}, {"title": "b"}, {"title": "c"}}})
	order := func(want string) {
		t.Helper()
		var keys []string
		for _, i := range s.ok("issue_list", args{"projectId": s.project, "sort": "manual"}).list("issues") {
			keys = append(keys, i.str("key"))
		}
		if got := strings.Join(keys, " "); got != want {
			t.Fatalf("order = %s, want %s", got, want)
		}
	}
	order("BLD-3 BLD-2 BLD-1")
	s.ok("issue_reorder", args{"key": "BLD-3", "after": "BLD-1"})
	order("BLD-2 BLD-1 BLD-3")
	s.ok("issue_reorder", args{"key": "BLD-3", "after": "BLD-2", "before": "BLD-1"})
	order("BLD-2 BLD-3 BLD-1")
	if e := s.refused(pipeline.CodeValidation, "issue_reorder", args{"key": "BLD-3"}); e.Details["reason"] != "place" {
		t.Errorf("no place = %+v", e.Details)
	}
}
