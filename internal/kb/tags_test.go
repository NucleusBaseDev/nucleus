package kb_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// agentActor is root acting through a token.
func agentActor() access.Actor {
	a := access.AgentActor(org.RootUserID, "root", "c")
	a.Root = true
	return a
}

// guarded is an env whose dispatcher runs the Non-AI guard and versions, as
// the server's does.
func guarded(t *testing.T) *env {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{
		Guards:  []pipeline.Guard{kb.NonAIGuard{}},
		Auditor: sqlite.AuditHook{}, Versions: history.Versions{},
	}, nil)
	return e
}

func (e *env) agent(name string, payload map[string]any) (json.RawMessage, error) {
	return e.dispatchAs(id(), name, payload, agentActor())
}

func (e *env) tag(command, kind, itemID string) kb.Tag {
	e.t.Helper()
	var r struct {
		Tag          kb.Tag `json:"tag"`
		EffectiveTag kb.Tag `json:"effectiveTag"`
	}
	if err := json.Unmarshal(e.must(command, map[string]any{"itemKind": kind, "itemId": itemID}), &r); err != nil {
		e.t.Fatal(err)
	}
	return r.Tag
}

func (e *env) effective(pageID string) kb.Tag {
	e.t.Helper()
	p, ok, err := e.r.PageMarkdown(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page: %v %v", ok, err)
	}
	return p.EffectiveTag
}

func TestNearestTagWins(t *testing.T) {
	e := guarded(t)
	a := e.folder(e.home, "A")
	b := e.folder(a, "B")
	c := e.folder(b, "C")
	p := e.page(c, "P")
	direct := e.page(a, "Direct")
	if got := e.effective(p); got != kb.TagNone {
		t.Fatalf("untagged = %q", got)
	}
	e.tag(kb.CmdSetNonAITag, "folder", a)
	if got := e.effective(p); got != kb.TagNonAI {
		t.Fatalf("inherited = %q", got)
	}
	// The user marks a folder inside AI: reads report the nearest tag, but
	// the Non-AI folder above still keeps agents out, at any depth.
	e.tag(kb.CmdSetUserAITag, "folder", b)
	if got := e.effective(p); got != kb.TagAI {
		t.Fatalf("nearest = %q", got)
	}
	open := e.folder(e.home, "Open")
	outside := e.page(open, "Outside")
	for name, payload := range map[string]map[string]any{
		kb.CmdRenamePage:   {"pageId": p, "name": "Two levels in"},
		kb.CmdRenameFolder: {"folderId": c, "name": "C2"},
		kb.CmdCreatePage:   {"pageId": id(), "folderId": c, "name": "New"},
		kb.CmdMovePage:     {"pageId": p, "folderId": open},
		kb.CmdMoveFolder:   {"folderId": c, "parentId": open},
	} {
		_, err := e.agent(name, payload)
		_ = code(t, err, pipeline.CodeNonAI)
	}
	// Nor does anything move in, however deep.
	_, err := e.agent(kb.CmdMovePage, map[string]any{"pageId": outside, "folderId": c})
	_ = code(t, err, pipeline.CodeNonAI)
	_, err = e.agent(kb.CmdMoveFolder, map[string]any{"folderId": open, "parentId": c})
	_ = code(t, err, pipeline.CodeNonAI)
	_, err = e.agent(kb.CmdRenamePage, map[string]any{"pageId": direct, "name": "x"})
	_ = code(t, err, pipeline.CodeNonAI)
}

// Home takes no tag: no screen shows it.
func TestHomeTakesNoTag(t *testing.T) {
	e := guarded(t)
	payload := func() map[string]any { return map[string]any{"itemKind": "folder", "itemId": e.home} }
	_, err := e.agent(kb.CmdSetAITag, payload())
	reason(t, err, pipeline.CodeConflict, "home")
	for _, name := range []string{kb.CmdSetUserAITag, kb.CmdSetNonAITag} {
		_, err = e.dispatch(name, payload())
		reason(t, err, pipeline.CodeConflict, "home")
	}
	if p := e.page(e.home, "P"); e.effective(p) != kb.TagNone {
		t.Errorf("Home was tagged")
	}
}

func TestTagCommands(t *testing.T) {
	e := guarded(t)
	f := e.folder(e.home, "F")
	p := e.page(f, "P")
	for _, kind := range []struct{ kind, id string }{{"folder", f}, {"page", p}} {
		if got := e.tag(kb.CmdSetNonAITag, kind.kind, kind.id); got != kb.TagNonAI {
			t.Fatalf("%s = %q", kind.kind, got)
		}
		// Replacing a tag removes it, which is RemoveTag's job.
		_, err := e.dispatch(kb.CmdSetUserAITag, map[string]any{"itemKind": kind.kind, "itemId": kind.id})
		reason(t, err, pipeline.CodeConflict, "tagged")
		if got := e.tag(kb.CmdRemoveTag, kind.kind, kind.id); got != kb.TagNone {
			t.Fatalf("removed = %q", got)
		}
		if got := e.tag(kb.CmdRemoveTag, kind.kind, kind.id); got != kb.TagNone {
			t.Fatalf("removed twice = %q", got)
		}
		e.tag(kb.CmdSetUserAITag, kind.kind, kind.id)
		_, err = e.dispatch(kb.CmdSetNonAITag, map[string]any{"itemKind": kind.kind, "itemId": kind.id})
		reason(t, err, pipeline.CodeConflict, "tagged")
	}
	_, err := e.dispatch(kb.CmdSetNonAITag, map[string]any{"itemKind": "issue", "itemId": p})
	reason(t, err, pipeline.CodeValidation, "itemKind")
	_, err = e.dispatch(kb.CmdSetNonAITag, map[string]any{"itemKind": "page", "itemId": f})
	_ = code(t, err, pipeline.CodeNotFound)

	// Roles (AD-4) and actor kinds (AD-14).
	for name, role := range map[string]access.Role{
		kb.CmdSetAITag: access.RoleEditor, kb.CmdSetUserAITag: access.RoleEditor, kb.CmdSetNonAITag: access.RoleEditor,
		kb.CmdRemoveTag: access.RoleAdmin, kb.CmdSetFolderPurpose: access.RoleEditor, kb.CmdLinkPage: access.RoleEditor,
	} {
		if r, ok := pipeline.Lookup(name); !ok || r.MinRole != role {
			t.Errorf("%s = %+v", name, r)
		}
	}
	q := e.page(e.home, "Q")
	_, err = e.dispatch(kb.CmdSetAITag, map[string]any{"itemKind": "page", "itemId": q})
	_ = code(t, err, pipeline.CodeForbidden)
	for _, name := range []string{kb.CmdSetUserAITag, kb.CmdSetNonAITag, kb.CmdRemoveTag} {
		_, err = e.agent(name, map[string]any{"itemKind": "page", "itemId": q})
		_ = code(t, err, pipeline.CodeForbidden)
	}
	if got := e.effective(q); got != kb.TagNone {
		t.Errorf("q = %q", got)
	}
}

// The guard judges by the target, so history's commands on a Non-AI page are
// refused to agents too.
func TestNonAIGuardCoversVersions(t *testing.T) {
	e := guarded(t)
	p := e.page(e.home, "P")
	e.tag(kb.CmdSetNonAITag, "page", p)
	for name, payload := range map[string]map[string]any{
		history.CmdSaveVersion:    {"itemKind": "page", "itemId": p},
		history.CmdKeepAsVersion:  {"itemKind": "page", "itemId": p, "baseContentRevision": 1, "content": doc("x")},
		history.CmdRestoreVersion: {"itemKind": "page", "itemId": p, "versionId": id(), "baseRevision": 2},
	} {
		_, err := e.agent(name, payload)
		_ = code(t, err, pipeline.CodeNonAI)
		if name == history.CmdSaveVersion {
			e.must(name, payload)
		}
	}
}

func TestMarkdownContent(t *testing.T) {
	e := guarded(t)
	p := id()
	_, err := e.dispatch(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "P", "markdown": "a", "content": doc("a")})
	reason(t, err, pipeline.CodeValidation, "content")
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "name": "P", "markdown": "# A\n\nb"})
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "markdown": "a", "content": doc("a")})
	reason(t, err, pipeline.CodeValidation, "content")
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "markdown": strings.Repeat("(", 300)})
	reason(t, err, pipeline.CodeValidation, "markdown")
	// A tree write still gets the tree in a stale answer.
	_, err = e.dispatch(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 9, "content": doc("z")})
	if pe := code(t, err, pipeline.CodeStaleRevision); pe.Details["content"] == nil || pe.Details["markdown"] != nil {
		t.Errorf("tree stale = %+v", pe.Details)
	}
	// A disabled or foreign target resolves to nothing: the link stays.
	other, _, otherHome := e.newOrg("Other")
	theirs := id()
	if _, err := e.dispatch(kb.CmdCreatePage, map[string]any{"orgId": other, "pageId": theirs, "folderId": otherHome, "name": "Theirs"}); err != nil {
		t.Fatal(err)
	}
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "markdown": "[t](nucleus://page/Theirs)"})
	got, _, _ := e.r.PageMarkdown(context.Background(), root, e.org, p)
	if got.Markdown != "[t](nucleus://page/Theirs)\n" {
		t.Errorf("markdown = %q", got.Markdown)
	}
	_, err = e.dispatch(kb.CmdLinkPage, map[string]any{"pageId": p, "baseContentRevision": 2, "targetPageId": theirs})
	_ = code(t, err, pipeline.CodeNotFound)
}
