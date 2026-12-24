package mcp_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Matrix: the Non-AI guard, and moving across it.
func TestNonAIGuard(t *testing.T) {
	s := newSpace(t)
	g := newGuarded(s)
	issue := s.issue("An issue")
	before := s.kbState()
	for what, c := range g.refusedWrites() {
		res := s.tool(c.tool, c.args)
		if got := structured[pipeline.Error](t, res); !res.IsError || got.Code != pipeline.CodeNonAI {
			t.Errorf("%s = %+v", what, res.StructuredContent)
		}
	}
	if !slices.Equal(s.kbState(), before) {
		t.Fatal("a refused write changed something")
	}

	// Everything beside it stays writable.
	s.ok("kb_update_page", args{"pageId": g.outside, "markdown": "[spec](nucleus://page/Secret/Inside)", "baseContentRevision": 1})
	s.ok("kb_link_page", args{"pageId": g.outside, "targetPageId": g.inside, "baseContentRevision": 2})
	s.ok("kb_create_page", args{"folderId": g.mixed, "name": "beside"})
	s.ok("kb_create_folder", args{"parentId": s.home, "name": "New"})
	s.ok("kb_move_page", args{"pageId": g.outside, "folderId": g.mixed})
	// Reading is allowed.
	s.ok("kb_read_page", args{"pageId": g.inside})
	// Matrix: linking an issue to a Non-AI page.
	if got := s.ok("issue_link_page", args{"key": issue.str("key"), "pageId": g.inside}); got["linked"] != true ||
		got.str("linkId") == "" || got.str("tag") != "non_ai" {
		t.Errorf("link = %+v", got)
	}
	if got := s.ok("issue_unlink_page", args{"key": issue.str("key"), "pageId": g.inside}); got["removed"] != true {
		t.Errorf("unlink = %+v", got)
	}
	// The user is not held by the tag.
	s.user(kb.CmdRenamePage, args{"pageId": g.inside, "name": "Renamed by me"})
	// Without it, the agent writes again.
	s.tagByUser(kb.CmdRemoveTag, "folder", g.secret)
	s.ok("kb_rename_page", args{"pageId": g.inside, "name": "n"})
}

// guarded is a knowledge base with content the Non-AI tag keeps agents out of,
// by the ids of its folders and pages.
type guarded struct {
	home, secret, inside, sub, open, outside, mixed, deeper, locked    string
	carved, carvedFolder, carvedDeep, carvedPage, parent, lockedFolder string
}

func newGuarded(s *space) guarded {
	s.t.Helper()
	g := guarded{home: s.home}
	g.secret = s.folder(s.home, "Secret")
	g.inside = s.page(g.secret, "Inside", "keep")
	g.sub = s.folder(g.secret, "Sub")
	g.open = s.folder(s.home, "Open")
	g.outside = s.page(g.open, "Outside", "free")
	// A folder holding a Non-AI page deeper down.
	g.mixed = s.folder(s.home, "Mixed")
	g.deeper = s.folder(g.mixed, "Deeper")
	g.locked = s.page(g.deeper, "Locked", "keep")
	// An AI page and an AI folder the user marked inside the Non-AI folder:
	// they keep agents out all the same, at any depth.
	g.carved = s.page(g.secret, "Carved", "keep")
	g.carvedFolder = s.folder(g.secret, "Carved folder")
	g.carvedDeep = s.folder(g.carvedFolder, "Deep")
	g.carvedPage = s.page(g.carvedDeep, "Deep page", "keep")
	// A folder whose only Non-AI descendant is a folder.
	g.parent = s.folder(s.home, "Parent")
	g.lockedFolder = s.folder(g.parent, "Locked folder")
	s.tagByUser(kb.CmdSetNonAITag, "folder", g.secret)
	s.tagByUser(kb.CmdSetNonAITag, "page", g.locked)
	s.tagByUser(kb.CmdSetNonAITag, "folder", g.lockedFolder)
	s.tagByUser(kb.CmdSetUserAITag, "page", g.carved)
	s.tagByUser(kb.CmdSetUserAITag, "folder", g.carvedFolder)
	if got := s.ok("kb_read_page", args{"pageId": g.carvedPage}); got.str("tag") != "ai" {
		s.t.Fatalf("reads report the nearest tag: %+v", got)
	}
	return g
}

// kbState is every folder, page and version, to see that nothing changed.
func (s *space) kbState() (out []string) {
	s.t.Helper()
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

type toolCall struct {
	tool string
	args args
}

// refusedWrites are the writes the tag refuses, by what they try.
func (g guarded) refusedWrites() map[string]toolCall {
	return map[string]toolCall{
		"create page inside":        {"kb_create_page", args{"folderId": g.secret, "name": "n", "pageId": uuid.NewV7().String()}},
		"create page deep inside":   {"kb_create_page", args{"folderId": g.sub, "name": "n", "markdown": "x"}},
		"create folder inside":      {"kb_create_folder", args{"parentId": g.secret, "name": "n"}},
		"update":                    {"kb_update_page", args{"pageId": g.inside, "markdown": "x", "baseContentRevision": 1}},
		"update tagged page":        {"kb_update_page", args{"pageId": g.locked, "markdown": "x", "baseContentRevision": 1}},
		"update a section":          {"kb_update_section", args{"pageId": g.inside, "section": "x", "markdown": "# x", "baseContentRevision": 1}},
		"update a tagged section":   {"kb_update_section", args{"pageId": g.locked, "section": "x", "markdown": "", "baseContentRevision": 1}},
		"update carved page":        {"kb_update_page", args{"pageId": g.carved, "markdown": "x", "baseContentRevision": 1}},
		"link into":                 {"kb_link_page", args{"pageId": g.inside, "issueKey": "BLD-1", "baseContentRevision": 1}},
		"rename page":               {"kb_rename_page", args{"pageId": g.inside, "name": "n"}},
		"rename folder":             {"kb_rename_folder", args{"folderId": g.secret, "name": "n"}},
		"rename subfolder":          {"kb_rename_folder", args{"folderId": g.sub, "name": "n"}},
		"rename over non-AI":        {"kb_rename_folder", args{"folderId": g.mixed, "name": "n"}},
		"purpose":                   {"kb_set_folder_purpose", args{"folderId": g.secret, "purpose": "p"}},
		"purpose over non-AI":       {"kb_set_folder_purpose", args{"folderId": g.mixed, "purpose": "p"}},
		"purpose of Home":           {"kb_set_folder_purpose", args{"folderId": g.home, "purpose": "p"}},
		"tag page":                  {"kb_set_ai_tag", args{"pageId": g.inside}},
		"tag tagged page":           {"kb_set_ai_tag", args{"pageId": g.locked}},
		"tag folder":                {"kb_set_ai_tag", args{"folderId": g.secret}},
		"tag over non-AI":           {"kb_set_ai_tag", args{"folderId": g.mixed}},
		"move page out":             {"kb_move_page", args{"pageId": g.inside, "folderId": g.open}},
		"move carved page out":      {"kb_move_page", args{"pageId": g.carved, "folderId": g.open}},
		"move page in":              {"kb_move_page", args{"pageId": g.outside, "folderId": g.secret}},
		"move page deep in":         {"kb_move_page", args{"pageId": g.outside, "folderId": g.sub}},
		"move non-AI page":          {"kb_move_page", args{"pageId": g.locked, "folderId": g.open}},
		"move folder out":           {"kb_move_folder", args{"folderId": g.sub, "parentId": g.open}},
		"move folder in":            {"kb_move_folder", args{"folderId": g.open, "parentId": g.secret}},
		"move non-AI folder":        {"kb_move_folder", args{"folderId": g.secret, "parentId": g.open}},
		"move over a non-AI page":   {"kb_move_folder", args{"folderId": g.mixed, "parentId": g.open}},
		"rename the tagged page":    {"kb_rename_page", args{"pageId": g.locked, "name": "n"}},
		"rename the tag's own home": {"kb_rename_folder", args{"folderId": g.deeper, "name": "n"}},
		"update deep AI page":       {"kb_update_page", args{"pageId": g.carvedPage, "markdown": "x", "baseContentRevision": 1}},
		"move deep AI page out":     {"kb_move_page", args{"pageId": g.carvedPage, "folderId": g.open}},
		"create in deep AI folder":  {"kb_create_page", args{"folderId": g.carvedDeep, "name": "n"}},
		"move into deep AI folder":  {"kb_move_page", args{"pageId": g.outside, "folderId": g.carvedDeep}},
		"move deep AI folder out":   {"kb_move_folder", args{"folderId": g.carvedDeep, "parentId": g.open}},
		"move parent of a folder":   {"kb_move_folder", args{"folderId": g.parent, "parentId": g.open}},
		"rename parent of a folder": {"kb_rename_folder", args{"folderId": g.parent, "name": "n"}},
		"purpose of such a parent":  {"kb_set_folder_purpose", args{"folderId": g.parent, "purpose": "p"}},
		"tag such a parent":         {"kb_set_ai_tag", args{"folderId": g.parent}},
	}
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
