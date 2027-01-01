package kb_test

import (
	"context"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// recorded is an env whose dispatcher also writes the activity.
func recorded(t *testing.T) *env {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{
		Guards:  []pipeline.Guard{kb.NonAIGuard{}},
		Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
	}, nil)
	return e
}

// vera is a user who may do everything, in the web app.
func vera() access.Actor {
	a := access.RootActor(org.RootUserID)
	a.Name = "vera"
	return a
}

func (e *env) by(a access.Actor, name string, payload map[string]any) {
	e.t.Helper()
	if _, err := e.dispatchAs(id(), name, payload, a); err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
}

func (e *env) note(pageID string) *kb.AINote {
	e.t.Helper()
	p, ok, err := e.r.PageView(context.Background(), root, e.org, pageID)
	if err != nil || !ok {
		e.t.Fatalf("page: ok=%v err=%v", ok, err)
	}
	return p.AI
}

// taggedBy is who the note of an AI page names.
func (e *env) taggedBy(pageID string) string {
	e.t.Helper()
	n := e.note(pageID)
	if n == nil {
		e.t.Fatal("no note on an AI page")
	}
	return n.TaggedBy
}

func item(kind, itemID string) map[string]any {
	return map[string]any{"itemKind": kind, "itemId": itemID}
}

func TestAINoteNamesWhoSetTheTag(t *testing.T) {
	e := recorded(t)
	outer := e.folder(e.home, "Outer")
	inner := e.folder(outer, "Inner")
	p := e.page(inner, "P")
	if n := e.note(p); n != nil {
		t.Fatalf("untagged = %+v", n)
	}

	// From a folder above, then a nearer one, then the page itself.
	e.by(vera(), kb.CmdSetUserAITag, item("folder", outer))
	if got := e.taggedBy(p); got != "vera" {
		t.Errorf("from the outer folder = %q", got)
	}
	e.by(agentActor(), kb.CmdSetAITag, item("folder", inner))
	if got := e.taggedBy(p); got != "root (c)" {
		t.Errorf("from the inner folder = %q", got)
	}
	e.by(vera(), kb.CmdSetUserAITag, item("page", p))
	if got := e.taggedBy(p); got != "vera" {
		t.Errorf("own tag = %q", got)
	}

	// Removed and set again: the last one counts. Setting a tag that is there
	// changes nothing.
	e.by(vera(), kb.CmdRemoveTag, item("page", p))
	e.by(agentActor(), kb.CmdSetAITag, item("page", p))
	e.by(vera(), kb.CmdSetUserAITag, item("page", p))
	if got := e.taggedBy(p); got != "root (c)" {
		t.Errorf("set again = %q", got)
	}

	// The nearest tag is Non-AI: no note, whatever the folders above say.
	e.by(vera(), kb.CmdRemoveTag, item("page", p))
	e.by(vera(), kb.CmdSetNonAITag, item("page", p))
	if n := e.note(p); n != nil {
		t.Errorf("Non-AI = %+v", n)
	}
}

func TestAINoteLeavesOutWhatItCannotTell(t *testing.T) {
	e := recorded(t)
	p := e.page(e.home, "P")
	record := e.d
	// A tag set without an activity row, as in old data.
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, nil)
	e.by(vera(), kb.CmdSetUserAITag, item("page", p))
	if n := e.note(p); n == nil || n.TaggedBy != "" || n.LastEditAt != nil {
		t.Errorf("without activity = %+v", n)
	}
	// Then the newest row is about an earlier tag, and names the wrong person.
	e.d = record
	e.by(vera(), kb.CmdRemoveTag, item("page", p))
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, nil)
	e.by(agentActor(), kb.CmdSetAITag, item("page", p))
	if got := e.taggedBy(p); got != "" {
		t.Errorf("after a removal = %q", got)
	}
}

func TestAINoteLastEditIsAnAgentsContentWrite(t *testing.T) {
	e := recorded(t)
	folder := e.folder(e.home, "F")
	p := e.page(folder, "P")
	e.by(vera(), kb.CmdSetUserAITag, item("folder", folder))
	lastEdit := func() time.Time {
		t.Helper()
		if at := e.note(p).LastEditAt; at != nil {
			return *at
		}
		return time.Time{}
	}
	write := func(a access.Actor, markdown string) {
		t.Helper()
		e.by(a, kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": e.readPage(p).ContentRevision, "markdown": markdown})
	}

	write(vera(), "By a user")
	e.by(agentActor(), kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed"})
	e.by(agentActor(), kb.CmdMovePage, map[string]any{"pageId": p, "folderId": e.home})
	e.by(agentActor(), kb.CmdSetAITag, item("page", p))
	if at := lastEdit(); !at.IsZero() {
		t.Errorf("before an agent's write = %v", at)
	}

	write(agentActor(), "By an agent")
	first := lastEdit()
	if want := e.readPage(p).UpdatedAt; first.IsZero() || first.Sub(want).Abs() > time.Second {
		t.Errorf("agent's write = %v, page updated %v", first, want)
	}
	write(vera(), "By a user again")
	e.by(agentActor(), kb.CmdRenamePage, map[string]any{"pageId": p, "name": "Renamed again"})
	if at := lastEdit(); !at.Equal(first) {
		t.Errorf("after a user's write and a rename = %v, want %v", at, first)
	}
	write(agentActor(), "By an agent again")
	if at := lastEdit(); !at.After(first) {
		t.Errorf("second write = %v, first %v", at, first)
	}
}

// An agent's new page has no tag of its own, but its content is the agent's.
func TestAINoteOfAPageAnAgentCreated(t *testing.T) {
	e := recorded(t)
	folder := e.folder(e.home, "F")
	e.by(vera(), kb.CmdSetUserAITag, item("folder", folder))
	in, out := id(), id()
	e.by(agentActor(), kb.CmdCreatePage, map[string]any{"pageId": in, "folderId": folder, "name": "In", "markdown": "Text"})
	e.by(agentActor(), kb.CmdCreatePage, map[string]any{"pageId": out, "folderId": e.home, "name": "Out", "markdown": "Text"})
	if n := e.note(in); n == nil || n.TaggedBy != "vera" || n.LastEditAt == nil {
		t.Errorf("in an AI folder = %+v", n)
	}
	if n := e.note(out); n != nil {
		t.Errorf("outside = %+v", n)
	}
}

// The note says nothing the reader's activity feed doesn't, and nothing at all
// to someone who can't read the page.
func TestAINoteFollowsThePagesRights(t *testing.T) {
	e := recorded(t)
	folder := e.folder(e.home, "F")
	p := e.page(folder, "P")
	e.by(agentActor(), kb.CmdSetAITag, item("folder", folder))
	ctx := context.Background()
	ws2, _ := e.addWorkspace(true)
	grant := func(kind, resource string) access.Actor {
		return access.UserActor(id()).WithGrants(
			[]access.Grant{{OrgID: e.org, Kind: kind, ID: resource, Role: access.RoleReadOnly}}, sqlite.NewOrgStore(e.m).Ancestry())
	}

	reader := grant("workspace", e.ws)
	v, ok, err := e.r.PageView(ctx, reader, e.org, p)
	if err != nil || !ok || v.AI == nil {
		t.Fatalf("reader: %+v ok=%v err=%v", v.AI, ok, err)
	}
	feed, ok, err := history.NewReader(sqlite.NewHistoryStore(e.m)).Activity(ctx, reader, e.org, e.ws, history.ActivityFilter{ItemKind: "folder"}, "", 1)
	if err != nil || !ok || len(feed.Entries) != 1 || feed.Entries[0].ActorLabel != v.AI.TaggedBy {
		t.Errorf("feed = %+v ok=%v err=%v, note names %q", feed.Entries, ok, err, v.AI.TaggedBy)
	}
	if v, ok, err := e.r.PageView(ctx, grant("workspace", ws2), e.org, p); ok || err != nil || v.AI != nil {
		t.Errorf("outsider: %+v ok=%v err=%v", v, ok, err)
	}
}
