package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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
	checkInheritedTag(t, s, secret, inner, hidden)
	checkFolderRefusals(t, s, adrs)
}

// checkInheritedTag: what is under a Non-AI folder reads as Non-AI.
func checkInheritedTag(t *testing.T, s *space, secret, inner, hidden string) {
	t.Helper()
	l := s.ok("kb_list_folder", args{"folderId": secret})
	if l.obj("folder").str("tag") != "non_ai" || l.list("folders")[0].str("folderId") != inner ||
		l.list("folders")[0].str("tag") != "non_ai" || l.list("pages")[0].str("tag") != "non_ai" {
		t.Errorf("secret = %+v", l)
	}
	if got := s.ok("kb_read_page", args{"pageId": hidden}); got.str("tag") != "non_ai" {
		t.Errorf("hidden = %+v", got)
	}
}

// checkFolderRefusals clears the purpose of a folder, then gives bad ones and
// names no folder, or two.
func checkFolderRefusals(t *testing.T, s *space, adrs string) {
	t.Helper()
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
	var gotFolders, gotPages []string
	if n := s.walk("kb_list_folder", args{"folderId": f}, 32<<10, func(r result) {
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
	if n := s.walk("kb_read_folder", args{"folderId": f}, 64<<10, func(r result) {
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
	s.walk("kb_read_folder", args{"folderId": big}, 128<<10, func(r result) { sizes = append(sizes, len(r.list("pages"))) })
	if !slices.Equal(sizes, []int{1, 1}) {
		t.Errorf("big pages = %v", sizes)
	}

	checkIssuePages(t, s)

	checkPageCursors(t, s, f, big)
}

// walk reads every page of a list, each within the budget, and returns how
// many there were.
func (s *space) walk(tool string, a args, budget int, collect func(result)) int {
	s.t.Helper()
	n := 0
	for {
		res := s.tool(tool, a)
		if res.IsError {
			s.t.Fatalf("%s = %+v", tool, res.StructuredContent)
		}
		// The budget bounds the entries; the page's own fields come on top.
		if size := len(res.Content[0].(*sdk.TextContent).Text); size > budget+4096 {
			s.t.Fatalf("%s page is %d bytes", tool, size)
		}
		got := structured[result](s.t, res)
		collect(got)
		n++
		if got.str("nextCursor") == "" || n > 100 {
			return n
		}
		a["cursor"] = got.str("nextCursor")
	}
}

// checkIssuePages reads 300 issues, newest first, over several pages.
func checkIssuePages(t *testing.T, s *space) {
	t.Helper()
	for i := range 3 {
		items := make([]args, 100)
		for k := range items {
			items[k] = args{"title": fmt.Sprintf("%d-%d %s", i, k, strings.Repeat("n", 42))}
		}
		s.ok("issue_create_many", args{"projectId": s.project, "issues": items})
	}
	var numbers []string
	if n := s.walk("issue_list", args{"projectId": s.project}, 32<<10, func(r result) {
		if len(r.list("statuses")) != 5 || len(r.list("types")) != 3 || r.obj("project").str("keyPrefix") != "BLD" {
			t.Fatalf("project = %+v", r.obj("project"))
		}
		for _, x := range r.list("issues") {
			numbers = append(numbers, x.str("key"))
		}
	}); n < 3 || len(numbers) != 300 || numbers[0] != "BLD-300" || numbers[299] != "BLD-1" {
		t.Errorf("issues: %d pages of results, %d issues", n, len(numbers))
	}
}

// checkPageCursors: a cursor works only for the tool and folder it is from.
func checkPageCursors(t *testing.T, s *space, folder, other string) {
	t.Helper()
	cursor := s.ok("kb_list_folder", args{"folderId": folder}).str("nextCursor")
	for what, c := range map[string]struct {
		tool string
		args args
	}{
		"nonsense":     {"kb_list_folder", args{"folderId": folder, "cursor": "nonsense"}},
		"other folder": {"kb_list_folder", args{"folderId": other, "cursor": cursor}},
		"other tool":   {"issue_list", args{"projectId": s.project, "cursor": cursor}},
		"too long":     {"issue_list", args{"projectId": s.project, "cursor": strings.Repeat("a", 5000)}},
	} {
		res := s.tool(c.tool, c.args)
		if got := structured[pipeline.Error](t, res); !res.IsError || got.Code != pipeline.CodeValidation || got.Details["reason"] != "cursor" {
			t.Errorf("%s = %+v", what, res.StructuredContent)
		}
	}
}
