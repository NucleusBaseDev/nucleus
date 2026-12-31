package kb_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// The tests in this file give a command everything wrong at once and put one
// thing right at a time, so they pin which refusal a client gets first.

// step is the refusal expected now, and what to change in the payload to get
// past it. A nil value is sent as null, which reads as left out.
type step struct {
	code    pipeline.Code
	reason  string
	message string
	fix     map[string]any
}

// refusals runs the steps and returns the result of the payload that is right
// at last.
func (e *env) refusals(t *testing.T, cmd string, payload map[string]any, steps []step) json.RawMessage {
	t.Helper()
	for k, s := range steps {
		_, err := e.dispatch(cmd, payload)
		refused(t, k, err, s)
		maps.Copy(payload, s.fix)
	}
	return e.must(cmd, payload)
}

func refused(t *testing.T, k int, err error, s step) {
	t.Helper()
	pe := pipeline.AsError(err)
	if pe == nil {
		t.Fatalf("step %d: accepted, want %q", k, s.message)
	}
	got, _ := pe.Details["reason"].(string)
	if pe.Code != s.code || got != s.reason || pe.Message != s.message {
		t.Fatalf("step %d: %s, %q, %q; want %s, %q, %q", k, pe.Code, got, pe.Message, s.code, s.reason, s.message)
	}
}

// bigHTML is a tree whose one HTML block is over the size limit.
func bigHTML() map[string]any {
	d := doc("x")
	d["content"] = []any{map[string]any{"type": "htmlBlock",
		"attrs":   map[string]any{"id": id()},
		"content": []any{map[string]any{"type": "text", "text": strings.Repeat("a", 600<<10)}}}}
	return d
}

func bigHTMLMarkdown() string { return ":::html\n" + strings.Repeat("a", 600<<10) + "\n:::" }

var (
	badTree      = map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "nope"}}}
	deepMarkdown = strings.Repeat("(", 300)
)

const deepMarkdownMessage = "markdown: nested deeper than 64 levels"

func decodePage(t *testing.T, raw json.RawMessage) kb.PageWritten {
	t.Helper()
	var p kb.PageWritten
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func decodeFolder(t *testing.T, raw json.RawMessage) kb.FolderWritten {
	t.Helper()
	var f kb.FolderWritten
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCreateFolderRefusalOrder(t *testing.T) {
	e := newEnv(t)
	page := e.page(e.home, "Page")
	e.folder(e.home, "Specs")
	good := id()
	raw := e.refusals(t, kb.CmdCreateFolder, map[string]any{"folderId": "x", "parentId": "x", "name": " "}, []step{
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": page}},
		{"validation", "parentId", "parentId must be a lowercase UUIDv7", map[string]any{"parentId": id()}},
		{"validation", "name_empty", "name is empty", map[string]any{"name": "SPECS"}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"folderId": good}},
		{"not_found", "", "folder not found", map[string]any{"parentId": e.home}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": " Plans "}},
	})
	if f := decodeFolder(t, raw); f.ID != good || f.Name != "Plans" || *f.ParentID != e.home || f.Revision != 1 {
		t.Fatalf("created = %+v", f)
	}
}

func TestRenameFolderRefusalOrder(t *testing.T) {
	e := newEnv(t)
	e.folder(e.home, "Specs")
	f := e.folder(e.home, "Plans")
	raw := e.refusals(t, kb.CmdRenameFolder, map[string]any{"folderId": "x", "name": " "}, []step{
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": id()}},
		{"validation", "name_empty", "name is empty", map[string]any{"name": "specs"}},
		{"not_found", "", "folder not found", map[string]any{"folderId": e.home}},
		{"conflict", "home", "Home cannot be renamed", map[string]any{"folderId": f}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": " Plans "}},
	})
	// Its own name again changes nothing.
	if got := decodeFolder(t, raw); got.Name != "Plans" || got.Revision != 1 {
		t.Fatalf("renamed = %+v", got)
	}
	// Home is refused even under its own name.
	_, err := e.dispatch(kb.CmdRenameFolder, map[string]any{"folderId": e.home, "name": e.folderRow(e.home).Name})
	reason(t, err, pipeline.CodeConflict, "home")
}

func TestMoveFolderRefusalOrder(t *testing.T) {
	e := newEnv(t)
	_, home2 := e.addWorkspace(true)
	f := e.folder(e.home, "F")
	inside := e.folder(f, "Inside")
	e.folder(inside, "f")
	dest := e.folder(e.home, "Dest")
	e.folder(dest, "f")
	free := e.folder(e.home, "Free")
	raw := e.refusals(t, kb.CmdMoveFolder, map[string]any{"folderId": "x", "parentId": "x"}, []step{
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": id()}},
		{"validation", "parentId", "parentId must be a lowercase UUIDv7", map[string]any{"parentId": home2}},
		{"not_found", "", "folder not found", map[string]any{"folderId": e.home}},
		{"conflict", "home", "Home cannot move", map[string]any{"folderId": f}},
		{"validation", "other_kb", "folders move only within their knowledge base", map[string]any{"parentId": inside}},
		{"conflict", "cycle", "a folder cannot move into itself or a folder inside it", map[string]any{"parentId": dest}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"parentId": free}},
	})
	if got := decodeFolder(t, raw); *got.ParentID != free || got.Revision != 2 {
		t.Fatalf("moved = %+v", got)
	}
	// Where it already is: nothing changes.
	if got := decodeFolder(t, e.must(kb.CmdMoveFolder, map[string]any{"folderId": f, "parentId": free})); got.Revision != 2 {
		t.Fatalf("moved again = %+v", got)
	}
}

func TestCreatePageRefusalOrder(t *testing.T) {
	e := newEnv(t)
	folder := e.folder(e.home, "Folder")
	e.page(e.home, "Notes")
	good := id()
	raw := e.refusals(t, kb.CmdCreatePage, map[string]any{
		"pageId": "x", "folderId": "x", "name": " ", "content": badTree, "markdown": deepMarkdown, "templateId": "x",
	}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": folder}},
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": id()}},
		{"validation", "templateId", "templateId must be a lowercase UUIDv7", map[string]any{"templateId": ""}},
		{"validation", "name_empty", "name is empty", map[string]any{"name": "NOTES"}},
		{"validation", "content", "give content or markdown, not both", map[string]any{"markdown": nil}},
		{"validation", "content", `content: unknown type "nope"`, map[string]any{"content": bigHTML()}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"pageId": good}},
		{"not_found", "", "folder not found", map[string]any{"folderId": e.home}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": " Plan "}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"content": doc("Blue")}},
	})
	if p := decodePage(t, raw); p.ID != good || p.Name != "Plan" || p.Revision != 1 || p.ContentRevision != 1 {
		t.Fatalf("created = %+v", p)
	}
}

// Markdown is converted only once the page's place and name are settled.
func TestCreatePageFromMarkdownRefusalOrder(t *testing.T) {
	e := newEnv(t)
	folder := e.folder(e.home, "Folder")
	e.page(e.home, "Notes")
	raw := e.refusals(t, kb.CmdCreatePage, map[string]any{
		"pageId": folder, "folderId": id(), "name": "Notes", "markdown": deepMarkdown,
	}, []step{
		{"conflict", "id_taken", "the id names another item", map[string]any{"pageId": id()}},
		{"not_found", "", "folder not found", map[string]any{"folderId": e.home}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": "Plan"}},
		{"validation", "markdown", deepMarkdownMessage, map[string]any{"markdown": bigHTMLMarkdown()}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"markdown": "[a](nucleus://page/Nowhere)"}},
	})
	if p := decodePage(t, raw); !reflect.DeepEqual(p.Warnings, []string{"unresolved_link:nucleus://page/Nowhere"}) {
		t.Fatalf("warnings = %v", p.Warnings)
	}
}

// A create repeated by another command answers with the page as it is, before
// its folder or its Markdown is looked at; bad content is still refused.
func TestCreatePageAgainSkipsTheLaterChecks(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Plan")
	again := map[string]any{"pageId": p, "folderId": e.home, "name": "Plan", "markdown": deepMarkdown}
	if got := decodePage(t, e.must(kb.CmdCreatePage, again)); got.Revision != 1 || got.ContentRevision != 1 {
		t.Fatalf("again = %+v", got)
	}
	_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "Plan", "content": badTree})
	reason(t, err, pipeline.CodeValidation, "content")
}

func TestCreateFromTemplateRefusalOrder(t *testing.T) {
	e := newEnv(t)
	_, home2 := e.addWorkspace(true)
	folder := e.folder(e.home, "Folder")
	plain := e.page(folder, "Plain")
	tpl := e.page(e.home, "Retro")
	e.setTemplate(tpl, true)
	good := id()
	raw := e.refusals(t, kb.CmdCreatePage, map[string]any{
		"pageId": folder, "folderId": id(), "name": "a/b", "templateId": "x", "content": badTree, "markdown": "a",
	}, []step{
		{"validation", "templateId", "templateId must be a lowercase UUIDv7", map[string]any{"templateId": id()}},
		{"validation", "template_content", "give templateId, or content or markdown, not both", map[string]any{"content": nil, "markdown": nil}},
		{"validation", "name_slash", "name contains /", map[string]any{"name": ""}},
		{"not_found", "", "page not found", map[string]any{"templateId": plain}},
		{"validation", "not_template", "the page is not a template", map[string]any{"templateId": tpl}},
		{"not_found", "", "folder not found", map[string]any{"folderId": home2}},
		{"validation", "template_workspace", "templates are used only in their own workspace", map[string]any{"folderId": e.home}},
		{"conflict", "id_taken", "the id names another item", map[string]any{"pageId": good}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": " Retro 2 "}},
	})
	if p := decodePage(t, raw); p.ID != good || p.Name != "Retro 2" || p.IsTemplate || p.ContentRevision != 1 {
		t.Fatalf("created = %+v", p)
	}
}

func TestPageFieldRefusalOrder(t *testing.T) {
	e := newEnv(t)
	_, home2 := e.addWorkspace(true)
	dest := e.folder(e.home, "Dest")
	free := e.folder(e.home, "Free")
	e.page(dest, "plan")
	e.page(e.home, "Notes")
	p := e.page(e.home, "Plan")
	e.refusals(t, kb.CmdRenamePage, map[string]any{"pageId": "x", "name": " "}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": id()}},
		{"validation", "name_empty", "name is empty", map[string]any{"name": "NOTES"}},
		{"not_found", "", "page not found", map[string]any{"pageId": p}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"name": "Plan"}},
	})
	raw := e.refusals(t, kb.CmdMovePage, map[string]any{"pageId": "x", "folderId": "x"}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": id()}},
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": home2}},
		{"not_found", "", "page not found", map[string]any{"pageId": p}},
		{"validation", "other_kb", "pages move only within their knowledge base", map[string]any{"folderId": dest}},
		{"conflict", "name_taken", "the name is already used here", map[string]any{"folderId": free}},
	})
	if got := decodePage(t, raw); got.FolderID != free || got.Revision != 2 {
		t.Fatalf("moved = %+v", got)
	}
	e.refusals(t, kb.CmdSetPageTemplate, map[string]any{"pageId": "x", "isTemplate": true}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": id()}},
		{"not_found", "", "page not found", map[string]any{"pageId": p}},
	})
}

func TestUpdatePageRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Plan")
	raw := e.refusals(t, kb.CmdUpdatePageContent, map[string]any{
		"pageId": "x", "baseContentRevision": 9, "content": badTree, "markdown": deepMarkdown,
	}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": id()}},
		{"not_found", "", "page not found", map[string]any{"pageId": p}},
		{"stale_revision", "", "page content is at revision 1, not 9", map[string]any{"baseContentRevision": 1}},
		{"validation", "content", "give content or markdown, not both", map[string]any{"content": nil, "markdown": nil}},
		{"validation", "content", "content is required", map[string]any{"content": badTree}},
		{"validation", "content", `content: unknown type "nope"`, map[string]any{"content": bigHTML()}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"content": nil, "markdown": deepMarkdown}},
		{"validation", "markdown", deepMarkdownMessage, map[string]any{"markdown": bigHTMLMarkdown()}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"markdown": "[a](nucleus://page/Nowhere)"}},
	})
	if got := decodePage(t, raw); got.ContentRevision != 2 || !reflect.DeepEqual(got.Warnings, []string{"unresolved_link:nucleus://page/Nowhere"}) {
		t.Fatalf("updated = %+v", got)
	}
	// The same Markdown again writes nothing, and still warns.
	raw = e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 2, "markdown": "[a](nucleus://page/Nowhere)"})
	if got := decodePage(t, raw); got.Revision != 2 || got.ContentRevision != 2 || len(got.Warnings) != 1 {
		t.Fatalf("again = %+v", got)
	}
}

func TestUpdateSectionRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "Plan", "markdown": "## One\n\na\n\n## Two\n\nb\n\n## Two\n\nc"})
	raw := e.refusals(t, kb.CmdUpdatePageSection, map[string]any{
		"pageId": "x", "baseContentRevision": 9, "section": " ", "after": "Nowhere", "markdown": "no heading",
	}, []step{
		{"validation", "pageId", "pageId must be a lowercase UUIDv7", map[string]any{"pageId": id()}},
		{"not_found", "", "page not found", map[string]any{"pageId": p, "section": "One"}},
		{"stale_revision", "", "page content is at revision 1, not 9", map[string]any{"baseContentRevision": 1, "section": " "}},
		{"validation", "section", "section is required", map[string]any{"section": "One"}},
		{"validation", "section_exists", "the section already exists: give after only for a new section", map[string]any{"after": ""}},
		{"validation", "section_heading", "markdown: a section's Markdown must start with its heading", map[string]any{"markdown": "## One\n\n" + bigHTMLMarkdown()}},
		{"too_large", "html_block", "an HTML block is over 524288 bytes", map[string]any{"markdown": "## One\n\nnew"}},
	})
	if got := decodePage(t, raw); got.ContentRevision != 2 {
		t.Fatalf("updated = %+v", got)
	}
	update := func(section, after, md string) (json.RawMessage, error) {
		return e.dispatch(kb.CmdUpdatePageSection, map[string]any{"pageId": p, "baseContentRevision": 2, "section": section, "after": after, "markdown": md})
	}
	for _, c := range []struct{ name, section, after, md, reason string }{
		{"missing without after", "Three", "", "## Three", "section_missing"},
		{"missing with nothing to add", "Three", "One", " ", "section_missing"},
		{"after names nothing", "Three", "Nowhere", "## Three", "section_missing"},
		{"ambiguous", "Two", "", "## Two", "section_ambiguous"},
		{"ambiguous with after", "Two", "One", "## Two", "section_ambiguous"},
		{"new without a heading", "Three", "One", "text", "section_heading"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := update(c.section, c.after, c.md)
			reason(t, err, pipeline.CodeValidation, c.reason)
		})
	}
	// The same section again writes nothing.
	raw, err := update("One", "", "## One\n\nnew")
	if err != nil || decodePage(t, raw).Revision != 2 {
		t.Fatalf("again = %s, %v", raw, err)
	}
	// A new one goes where After says.
	if _, err := update("Three", "One", "## Three"); err != nil {
		t.Fatal(err)
	}
	if got := e.markdown(p).Markdown; got != "## One\n\nnew\n\n## Three\n\n## Two\n\nb\n\n## Two\n\nc\n" {
		t.Fatalf("page = %q", got)
	}
}

// A refused stale write carries the latest content in the form its caller
// reads: the tree, the page's Markdown, or the one section's.
func TestStaleDetails(t *testing.T) {
	e := newEnv(t)
	p := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "Plan", "markdown": "## One\n\na\n\n## Two\n\nb"})
	stored := e.readPage(p).Content
	for _, c := range []struct {
		name, cmd string
		payload   map[string]any
		want      map[string]any
	}{
		{"tree", kb.CmdUpdatePageContent, map[string]any{"content": doc("x")},
			map[string]any{"contentRevision": int64(1), "content": stored}},
		{"markdown", kb.CmdUpdatePageContent, map[string]any{"markdown": "x"},
			map[string]any{"contentRevision": int64(1), "markdown": "## One\n\na\n\n## Two\n\nb\n"}},
		{"unchanged markdown", kb.CmdUpdatePageContent, map[string]any{"markdown": "## One\n\na\n\n## Two\n\nb\n"},
			map[string]any{"contentRevision": int64(1), "markdown": "## One\n\na\n\n## Two\n\nb\n"}},
		{"both", kb.CmdUpdatePageContent, map[string]any{"markdown": "x", "content": stored},
			map[string]any{"contentRevision": int64(1), "markdown": "## One\n\na\n\n## Two\n\nb\n"}},
		{"bad tree", kb.CmdUpdatePageContent, map[string]any{"content": badTree},
			map[string]any{"contentRevision": int64(1), "content": stored}},
		{"link", kb.CmdLinkPage, map[string]any{"targetPageId": p},
			map[string]any{"contentRevision": int64(1), "markdown": "## One\n\na\n\n## Two\n\nb\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.payload["pageId"], c.payload["baseContentRevision"] = p, 7
			_, err := e.dispatch(c.cmd, c.payload)
			if pe := code(t, err, pipeline.CodeStaleRevision); !reflect.DeepEqual(pe.Details, c.want) {
				t.Fatalf("details = %v, want %v", pe.Details, c.want)
			}
		})
	}
	_, err := e.dispatch(kb.CmdUpdatePageSection, map[string]any{"pageId": p, "baseContentRevision": 7, "section": "Two", "markdown": "## Two"})
	pe := code(t, err, pipeline.CodeStaleRevision)
	if md, _ := pe.Details["markdown"].(string); md != "## Two\n\nb\n" || pe.Details["contentRevision"] != int64(1) || pe.Details["content"] != nil {
		t.Fatalf("section details = %v", pe.Details)
	}
}

// An HTML block over the limit that is already in the page may stay.
func TestUnchangedOversizeBlockMayStay(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Plan")
	tree := bigHTML()
	raw, _ := json.Marshal(tree)
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(e.org))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Port(kb.PortKB).(kb.Port).SetPageContent(context.Background(), p, raw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tree["content"] = append(tree["content"].([]any), doc("more")["content"].([]any)...)
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": tree})
	e.must(kb.CmdLinkPage, map[string]any{"pageId": p, "baseContentRevision": 2, "targetPageId": p})
	e.must(kb.CmdUpdatePageSection, map[string]any{"pageId": p, "baseContentRevision": 3, "section": "New", "after": "end", "markdown": "## New"})
	// Changed, it is refused.
	html := tree["content"].([]any)[0].(map[string]any)
	html["content"] = []any{map[string]any{"type": "text", "text": strings.Repeat("b", 600<<10)}}
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 4, "content": tree})
	reason(t, err, pipeline.CodeTooLarge, "html_block")
}

func TestLinkPageRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p, target := e.page(e.home, "Plan"), id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": target, "folderId": e.home, "name": "Target", "markdown": "## One\n\na"})
	raw := e.refusals(t, kb.CmdLinkPage, map[string]any{
		"pageId": p, "baseContentRevision": 1, "targetPageId": "x", "issueKey": "BLD-1", "section": "Nope", "text": strings.Repeat("x", kb.MaxLinkTextLen+1),
	}, []step{
		{"validation", "target", "give one target: a page or an issue key", map[string]any{"targetPageId": ""}},
		{"validation", "target", "a section needs its target page", map[string]any{"section": ""}},
		{"validation", "text_long", "the link text is over 500 characters", map[string]any{"text": ""}},
		{"not_found", "", "issue not found", map[string]any{"issueKey": "", "targetPageId": "x", "section": "Nope"}},
		{"validation", "targetPageId", "targetPageId must be a lowercase UUIDv7", map[string]any{"targetPageId": id()}},
		{"not_found", "", "page not found", map[string]any{"targetPageId": target}},
		{"validation", "section_missing", "no heading matches the section", map[string]any{"section": "One"}},
	})
	var got kb.PageLinked
	if err := json.Unmarshal(raw, &got); err != nil || got.BlockID == "" || got.ContentRevision != 2 || len(got.LinksChanged) == 0 {
		t.Fatalf("linked = %+v, %v", got, err)
	}
	if md := e.markdown(p).Markdown; !strings.HasPrefix(md, "[One](nucleus://page/") {
		t.Fatalf("page = %q", md)
	}
}

func TestFolderPurposeRefusalOrder(t *testing.T) {
	e := newEnv(t)
	f := e.folder(e.home, "Specs")
	raw := e.refusals(t, kb.CmdSetFolderPurpose, map[string]any{"folderId": "x", "purpose": strings.Repeat("\u00e9\n", kb.MaxPurposeLen)}, []step{
		{"validation", "folderId", "folderId must be a lowercase UUIDv7", map[string]any{"folderId": id()}},
		{"validation", "purpose_long", "purpose is over 500 characters", map[string]any{"purpose": "a\nb"}},
		{"validation", "purpose_control", "purpose is one line, without control characters", map[string]any{"purpose": " What we build "}},
		{"not_found", "", "folder not found", map[string]any{"folderId": f}},
	})
	if got := decodeFolder(t, raw); got.Purpose != "What we build" || got.Revision != 2 {
		t.Fatalf("purpose = %+v", got)
	}
	if got := decodeFolder(t, e.must(kb.CmdSetFolderPurpose, map[string]any{"folderId": f, "purpose": "What we build "})); got.Revision != 2 {
		t.Fatalf("again = %+v", got)
	}
	if got := decodeFolder(t, e.must(kb.CmdSetFolderPurpose, map[string]any{"folderId": f, "purpose": "\u200b"})); got.Purpose != "" || got.Revision != 3 {
		t.Fatalf("cleared = %+v", got)
	}
}

func TestTagRefusalOrder(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Plan")
	e.tag(kb.CmdSetUserAITag, "page", p)
	raw := e.refusals(t, kb.CmdSetNonAITag, map[string]any{"itemKind": "issue", "itemId": "x"}, []step{
		{"validation", "itemKind", "itemKind must be folder or page", map[string]any{"itemKind": "folder"}},
		{"validation", "itemId", "itemId must be a lowercase UUIDv7", map[string]any{"itemId": p}},
		{"not_found", "", "folder not found", map[string]any{"itemId": e.home}},
		{"conflict", "home", "Home takes no tag", map[string]any{"itemKind": "page"}},
		{"not_found", "", "page not found", map[string]any{"itemId": p}},
		{"conflict", "tagged", "the item already has a tag, which only an Admin removes", map[string]any{"itemId": e.page(e.home, "Notes")}},
	})
	if got := decodePage(t, raw); got.Tag != kb.TagNonAI || got.EffectiveTag != kb.TagNonAI || got.Revision != 2 {
		t.Fatalf("tagged = %+v", got)
	}
	// The tag it has, or removing none, changes nothing.
	if got := decodePage(t, e.must(kb.CmdSetUserAITag, map[string]any{"itemKind": "page", "itemId": p})); got.Revision != 2 {
		t.Fatalf("tagged again = %+v", got)
	}
}

// The Non-AI tag is what an agent hears about first, whatever else is wrong.
func TestNonAIComesBeforeTheOtherRefusals(t *testing.T) {
	e := guarded(t)
	secret := e.folder(e.home, "Secret")
	p := e.page(secret, "Plan")
	e.tag(kb.CmdSetNonAITag, "folder", secret)
	for name, payload := range map[string]map[string]any{
		kb.CmdCreateFolder:      {"folderId": "x", "parentId": secret, "name": ""},
		kb.CmdCreatePage:        {"pageId": "x", "folderId": secret, "name": "", "templateId": "x"},
		kb.CmdRenamePage:        {"pageId": p, "name": ""},
		kb.CmdUpdatePageContent: {"pageId": p, "baseContentRevision": 9},
		kb.CmdUpdatePageSection: {"pageId": p, "baseContentRevision": 9, "section": ""},
		kb.CmdLinkPage:          {"pageId": p, "baseContentRevision": 9},
		kb.CmdSetFolderPurpose:  {"folderId": secret, "purpose": "a\nb"},
		kb.CmdSetPageTemplate:   {"pageId": p, "isTemplate": true},
		kb.CmdSetChoicesDone:    {"pageId": p, "done": true},
		kb.CmdSetAITag:          {"itemKind": "page", "itemId": p},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.agent(name, payload)
			refused(t, 0, err, step{"non_ai", "", "the Non-AI tag keeps agents from changing this", nil})
		})
	}
}

func TestTrashRefusalOrder(t *testing.T) {
	e := newEnv(t)
	editor := e.granted("org", e.org, access.RoleEditor)
	rootFolder := e.folder(e.home, "Root's")
	rootPage := e.page(e.home, "Root's")
	mine := id()
	if _, err := e.dispatchAs(id(), kb.CmdCreateFolder, map[string]any{"folderId": mine, "parentId": e.home, "name": "Mine"}, editor); err != nil {
		t.Fatal(err)
	}
	inside := e.page(mine, "Inside")
	agent := access.AgentActor(editor.UserID, "ed", "c").WithGrants(
		[]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, sqlite.NewOrgStore(e.m).Ancestry())
	trash := func(a access.Actor, kind, itemID string) error {
		_, err := e.dispatchAs(id(), history.CmdTrashItem, map[string]any{"itemKind": kind, "itemId": itemID}, a)
		return err
	}
	refused(t, 0, trash(editor, "folder", e.home), step{"validation", "home", "Home cannot be trashed", nil})
	refused(t, 1, trash(editor, "folder", rootFolder), step{"forbidden", "created_by", "only the folder's creator or an Admin may move it to the trash", nil})
	refused(t, 2, trash(editor, "page", rootPage), step{"forbidden", "created_by", "only the page's creator or an Admin may move it to the trash", nil})
	// Who created what is inside comes before a Non-AI tag inside.
	e.tag(kb.CmdSetNonAITag, "page", inside)
	err := trash(agent, "folder", mine)
	refused(t, 3, err, step{"forbidden", "created_by",
		"1 of the folders and pages inside were created by someone else: only an Admin may trash them with it", nil})
	if n := pipeline.AsError(err).Details["count"]; n != 1 {
		t.Fatalf("count = %v", n)
	}
	refused(t, 4, trash(agentActor(), "folder", mine), step{"non_ai", "", "the Non-AI tag keeps agents from changing this", nil})
	var unit history.Trashed
	if err := json.Unmarshal(e.must(history.CmdTrashItem, map[string]any{"itemKind": "folder", "itemId": mine}), &unit); err != nil {
		t.Fatal(err)
	}
	// A page inside names the folder's trash unit: that is what brings it back.
	_, _, err = e.r.Page(context.Background(), root, e.org, inside)
	pe := pipeline.AsError(err)
	if pe == nil || pe.Code != pipeline.CodeTrashed || pe.Details["workspaceId"] != e.ws || pe.Details["trashUnitId"] != unit.TrashUnitID {
		t.Fatalf("inside = %+v, want unit %s", pe, unit.TrashUnitID)
	}
	// Without access, the same page is only missing.
	if _, ok, err := e.r.Page(context.Background(), access.UserActor(id()), e.org, inside); ok || err != nil {
		t.Fatalf("a stranger got %v, %v", ok, err)
	}
}

func (e *env) skills() []kb.Skill {
	e.t.Helper()
	got, ok, err := e.r.Skills(context.Background(), root, e.org, e.ws)
	if err != nil || !ok {
		e.t.Fatalf("skills: %v %v", ok, err)
	}
	return got
}

func TestSkillsList(t *testing.T) {
	e := newEnv(t)
	other := e.folder(e.home, "Other")
	e.page(e.folder(other, "Skills"), "Not a skill")
	if got := e.skills(); got == nil || len(got) != 0 {
		t.Fatalf("without the folder = %+v", got)
	}
	skills := e.folder(e.home, "SKILLS")
	deep := e.folder(e.folder(skills, "b"), "Deep")
	team := e.folder(skills, "A")
	hidden := e.folder(skills, "Hidden")
	lifted := e.folder(hidden, "Lifted")
	e.page(deep, "Ship")
	e.page(team, "ship")
	e.page(skills, "Zed")
	e.page(skills, "alpha")
	e.page(hidden, "Secret")
	e.page(lifted, "Still secret")
	e.tag(kb.CmdSetNonAITag, "page", e.page(team, "Tagged"))
	e.tag(kb.CmdSetNonAITag, "folder", hidden)
	// A nearer AI tag does not lift the Non-AI one above it.
	e.tag(kb.CmdSetUserAITag, "folder", lifted)
	names := []string{}
	for _, s := range e.skills() {
		names = append(names, s.Path+"|"+s.Name)
	}
	if want := []string{"|alpha", "|Zed", "A|ship", "b/Deep|Ship"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("skills = %q, want %q", names, want)
	}
	// A tagged Skills folder has none.
	e.tag(kb.CmdSetNonAITag, "folder", skills)
	if got := e.skills(); len(got) != 0 {
		t.Fatalf("tagged = %+v", got)
	}
	if _, ok, err := e.r.Skills(context.Background(), access.UserActor(id()), e.org, e.ws); ok || err != nil {
		t.Fatalf("a stranger listed skills: %v %v", ok, err)
	}
}

func TestSkillByNameOrPage(t *testing.T) {
	e := newEnv(t)
	skills := e.folder(e.home, "Skills")
	e.page(e.folder(e.folder(skills, "b"), "Deep"), "Ship")
	e.page(e.folder(skills, "A"), "ship")
	top := e.page(skills, "Zed")
	e.tag(kb.CmdSetNonAITag, "page", e.page(skills, "Secret"))
	skill := func(name, pageID string) (kb.SkillText, bool, error) {
		return e.r.Skill(context.Background(), root, e.org, e.ws, name, pageID)
	}
	if s, ok, err := skill(" b/deep/SHIP ", ""); !ok || err != nil || s.Path != "b/Deep" || s.Revision != 1 || s.ContentRevision != 1 {
		t.Fatalf("by path = %+v %v %v", s, ok, err)
	}
	if s, ok, err := skill("ship", top); !ok || err != nil || s.Name != "Zed" {
		t.Fatalf("by id = %+v %v %v", s, ok, err)
	}
	if _, ok, err := skill("Secret", ""); ok || err != nil {
		t.Fatalf("hidden = %v %v", ok, err)
	}
	_, _, err := skill("ship", "")
	refused(t, 0, err, step{"validation", "ambiguous", `more than one skill is named "ship": give its path or page id`, nil})
	if got := pipeline.AsError(err).Details["candidates"]; !reflect.DeepEqual(got, []string{"A/ship", "b/Deep/Ship"}) {
		t.Fatalf("candidates = %v", got)
	}
}
