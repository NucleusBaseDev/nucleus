package kb_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// granted is a signed-in user holding role on one resource of the org.
func (e *env) granted(kind, resID string, role access.Role) access.Actor {
	return access.UserActor(id()).WithGrants([]access.Grant{{OrgID: e.org, Kind: kind, ID: resID, Role: role}}, sqlite.NewOrgStore(e.m).Ancestry())
}

func (e *env) trash(pageID string) {
	e.t.Helper()
	e.must(history.CmdTrashItem, map[string]any{"itemKind": "page", "itemId": pageID})
}

func (e *env) setTemplate(pageID string, on bool) kb.PageMeta {
	e.t.Helper()
	var m kb.PageMeta
	if err := json.Unmarshal(e.must(kb.CmdSetPageTemplate, map[string]any{"pageId": pageID, "isTemplate": on}), &m); err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) markdown(pageID string) kb.PageText {
	e.t.Helper()
	p, ok, err := e.r.PageMarkdown(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page %s: ok=%v err=%v", pageID, ok, err)
	}
	return p
}

func (e *env) templates(a access.Actor) []kb.Template {
	e.t.Helper()
	list, ok, err := e.r.Templates(context.Background(), a, e.org, e.ws)
	if err != nil || !ok {
		e.t.Fatalf("templates: ok=%v err=%v", ok, err)
	}
	return list
}

func TestSetPageTemplate(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Meeting notes")
	if m := e.setTemplate(p, true); !m.IsTemplate || m.Revision != 2 {
		t.Fatalf("marked = %+v", m)
	}
	if !e.readPage(p).IsTemplate {
		t.Fatal("page read does not say template")
	}
	for _, pg := range e.tree().Pages {
		if pg.ID == p && !pg.IsTemplate {
			t.Fatal("tree does not say template")
		}
	}
	// The same value again changes nothing.
	if m := e.setTemplate(p, true); m.Revision != 2 {
		t.Fatalf("no-op bumped: %+v", m)
	}
	if m := e.setTemplate(p, false); m.IsTemplate || m.Revision != 3 || m.ContentRevision != 1 {
		t.Fatalf("unmarked = %+v", m)
	}

	// Read-only: forbidden. No role in the org: not found.
	_, err := e.dispatchAs(id(), kb.CmdSetPageTemplate, map[string]any{"pageId": p, "isTemplate": true}, e.granted("org", e.org, access.RoleReadOnly))
	_ = code(t, err, pipeline.CodeForbidden)
	_, err = e.dispatchAs(id(), kb.CmdSetPageTemplate, map[string]any{"pageId": p, "isTemplate": true}, access.UserActor(id()))
	_ = code(t, err, pipeline.CodeNotFound)
	_, err = e.dispatchAs(id(), kb.CmdSetPageTemplate, map[string]any{"pageId": p, "isTemplate": true}, e.granted("org", e.org, access.RoleEditor))
	if err != nil {
		t.Fatalf("editor: %v", err)
	}
}

func TestListTemplates(t *testing.T) {
	e := newEnv(t)
	specs := e.folder(e.home, "Specs")
	inner := e.folder(specs, "Inner")
	a := e.page(inner, "B spec")
	b := e.page(e.home, "Weekly")
	c := e.page(specs, "a spec")
	e.page(e.home, "Plain")
	for _, p := range []string{a, b, c} {
		e.setTemplate(p, true)
	}
	got := e.templates(root)
	want := []kb.Template{
		{PageID: b, Name: "Weekly", FolderID: e.home, FolderPath: ""},
		{PageID: c, Name: "a spec", FolderID: specs, FolderPath: "Specs"},
		{PageID: a, Name: "B spec", FolderID: inner, FolderPath: "Specs/Inner"},
	}
	if len(got) != len(want) {
		t.Fatalf("templates = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("templates[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	// No KB access: not readable.
	if _, ok, _ := e.r.Templates(context.Background(), access.UserActor(id()), e.org, e.ws); ok {
		t.Fatal("a stranger listed templates")
	}
}

// checkSelfLink checks that the page's links to its own heading point into
// the page itself, not the template it was copied from, and that it has one.
func (e *env) checkSelfLink(pageID, headingID string) {
	e.t.Helper()
	raw := string(e.readPage(pageID).Content)
	var d struct {
		Content []struct {
			Type    string `json:"type"`
			Content []struct {
				Type  string         `json:"type"`
				Attrs map[string]any `json:"attrs"`
			} `json:"content"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		e.t.Fatal(err)
	}
	found := false
	for _, b := range d.Content {
		for _, n := range b.Content {
			if n.Type == "sectionLink" {
				found = true
				if n.Attrs["pageId"] != pageID || n.Attrs["blockId"] != headingID {
					e.t.Fatalf("self link = %v, want %s#%s", n.Attrs, pageID, headingID)
				}
			}
		}
	}
	if !found {
		e.t.Fatalf("no section link in %s", raw)
	}
}

// retro adds a template named Retro and an empty folder to use it in.
func (e *env) retro() (tpl, dest string) {
	e.t.Helper()
	tpl = id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": tpl, "folderId": e.home, "name": "Retro",
		"markdown": "## Went well\n\nSee [below](#Next%20steps).\n\n## Next steps\n\n- [ ] One\n"})
	e.setTemplate(tpl, true)
	return tpl, e.folder(e.home, "Retros")
}

func TestCreatePageFromTemplate(t *testing.T) {
	e := newEnv(t)
	tpl, dest := e.retro()
	before := e.readPage(tpl)

	// No name: the template's.
	created := id()
	var m kb.PageMeta
	if err := json.Unmarshal(e.must(kb.CmdCreatePage, map[string]any{"pageId": created, "folderId": dest, "templateId": tpl}), &m); err != nil {
		t.Fatal(err)
	}
	if m.Name != "Retro" || m.IsTemplate || m.Tag != kb.TagNone || m.FolderID != dest || m.ContentRevision != 1 {
		t.Fatalf("created = %+v", m)
	}
	src, cp := e.markdown(tpl), e.markdown(created)
	if src.Markdown == "" {
		t.Fatal("template has no content")
	}
	// The same headings, with new ids.
	if len(src.Sections) != 2 || len(cp.Sections) != 2 {
		t.Fatalf("sections %+v / %+v", src.Sections, cp.Sections)
	}
	for i := range src.Sections {
		if src.Sections[i].Text != cp.Sections[i].Text || src.Sections[i].ID == cp.Sections[i].ID {
			t.Fatalf("section %d: %+v vs %+v", i, src.Sections[i], cp.Sections[i])
		}
	}
	e.checkSelfLink(created, cp.Sections[1].ID)
	// The template is unchanged.
	after := e.readPage(tpl)
	if string(after.Content) != string(before.Content) || after.Revision != before.Revision || !after.IsTemplate {
		t.Fatal("the template changed")
	}
}

func TestCreateFromTemplateNamesAndRepeats(t *testing.T) {
	e := newEnv(t)
	tpl, dest := e.retro()
	created := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": created, "folderId": dest, "templateId": tpl})

	// A name given; and T8: the template's name taken in the folder.
	named := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": named, "folderId": dest, "name": "Retro 2", "templateId": tpl})
	if e.readPage(named).Name != "Retro 2" {
		t.Fatal("given name not used")
	}
	_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": dest, "templateId": tpl})
	reason(t, err, pipeline.CodeConflict, "name_taken")
	// The same create again returns the page, even once the template is
	// renamed, unmarked or trashed (AD-13).
	if _, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": created, "folderId": dest, "templateId": tpl}); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	e.must(kb.CmdRenamePage, map[string]any{"pageId": tpl, "name": "Retro renamed"})
	e.setTemplate(tpl, false)
	pages := len(e.tree().Pages)
	for _, step := range []string{"renamed and unmarked", "trashed"} {
		if step == "trashed" {
			e.trash(tpl)
			pages--
		}
		out, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": created, "folderId": dest, "templateId": tpl})
		var again kb.PageMeta
		if err != nil || json.Unmarshal(out, &again) != nil || again.ID != created || again.Name != "Retro" {
			t.Fatalf("repeat after the template was %s: %s %v", step, out, err)
		}
		if _, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": named, "folderId": dest, "name": "Retro 2", "templateId": tpl}); err != nil {
			t.Fatalf("named repeat after the template was %s: %v", step, err)
		}
		if got := len(e.tree().Pages); got != pages {
			t.Fatalf("pages = %d, want %d", got, pages)
		}
	}
}

func TestCreateFromTemplateRefusals(t *testing.T) {
	e := newEnv(t)
	plain := e.page(e.home, "Plain")
	tpl := e.page(e.home, "Tpl")
	e.setTemplate(tpl, true)
	gone := e.page(e.home, "Gone")
	e.setTemplate(gone, true)
	e.trash(gone)
	ws2, home2 := e.addWorkspace(true)
	_ = ws2
	create := func(a access.Actor, folder string, more map[string]any) error {
		p := map[string]any{"pageId": id(), "folderId": folder}
		for k, v := range more {
			p[k] = v
		}
		_, err := e.dispatchAs(id(), kb.CmdCreatePage, p, a)
		return err
	}
	pages := len(e.tree().Pages)

	reason(t, create(root, e.home, map[string]any{"templateId": plain}), pipeline.CodeValidation, "not_template")
	_ = code(t, create(root, e.home, map[string]any{"templateId": gone}), pipeline.CodeNotFound)
	reason(t, create(root, home2, map[string]any{"templateId": tpl}), pipeline.CodeValidation, "template_workspace")
	reason(t, create(root, e.home, map[string]any{"templateId": tpl, "markdown": "x"}), pipeline.CodeValidation, "template_content")
	reason(t, create(root, e.home, map[string]any{"templateId": tpl, "content": doc("x")}), pipeline.CodeValidation, "template_content")
	reason(t, create(root, e.home, map[string]any{"templateId": "nope"}), pipeline.CodeValidation, "templateId")
	// T7: an editor of another workspace cannot read the template: not found.
	other := e.granted("workspace", ws2, access.RoleEditor)
	_ = code(t, create(other, home2, map[string]any{"templateId": tpl}), pipeline.CodeNotFound)
	// An editor of this workspace can.
	if err := create(e.granted("workspace", e.ws, access.RoleEditor), e.home, map[string]any{"templateId": tpl, "name": "Mine"}); err != nil {
		t.Fatalf("editor: %v", err)
	}
	if got := len(e.tree().Pages); got != pages+1 {
		t.Fatalf("pages = %d, want %d: a refusal created one", got, pages+1)
	}
}

func TestTemplatesAndNonAI(t *testing.T) {
	e := guarded(t)
	secret := e.folder(e.home, "Secret")
	under := e.page(secret, "Under")
	tagged := e.page(e.home, "Tagged")
	open := e.page(e.home, "Open")
	for _, p := range []string{under, tagged, open} {
		e.setTemplate(p, true)
	}
	e.tag(kb.CmdSetNonAITag, "folder", secret)
	e.tag(kb.CmdSetNonAITag, "page", tagged)

	// Users see every template; agents only those outside Non-AI.
	if got := e.templates(root); len(got) != 3 {
		t.Fatalf("user templates = %+v", got)
	}
	if got := e.templates(agentActor()); len(got) != 1 || got[0].PageID != open {
		t.Fatalf("agent templates = %+v", got)
	}
	for _, tpl := range []string{under, tagged} {
		_, err := e.agent(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "templateId": tpl, "name": "Copy " + tpl[:8]})
		_ = code(t, err, pipeline.CodeNonAI)
		_, err = e.agent(kb.CmdSetPageTemplate, map[string]any{"pageId": tpl, "isTemplate": false})
		_ = code(t, err, pipeline.CodeNonAI)
	}
	if _, err := e.agent(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "templateId": open, "name": "Agent copy"}); err != nil {
		t.Fatalf("agent from an open template: %v", err)
	}
	if _, err := e.agent(kb.CmdSetPageTemplate, map[string]any{"pageId": open, "isTemplate": false}); err != nil {
		t.Fatalf("agent unmarks: %v", err)
	}
	// An agent that cannot read a Non-AI template gets not found, not non_ai.
	ws2, home2 := e.addWorkspace(true)
	outsider := access.AgentActor(id(), "outsider", "c").WithGrants(
		[]access.Grant{{OrgID: e.org, Kind: "workspace", ID: ws2, Role: access.RoleEditor}}, sqlite.NewOrgStore(e.m).Ancestry())
	for _, tpl := range []string{under, tagged} {
		_, err := e.dispatchAs(id(), kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": home2, "templateId": tpl, "name": "Peek"}, outsider)
		_ = code(t, err, pipeline.CodeNotFound)
	}
	// Users use Non-AI templates freely.
	e.must(kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "templateId": tagged, "name": "User copy"})
}
