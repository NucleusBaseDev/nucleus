package history_test

import (
	"context"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// lastChange is the only value the newest entry about the item tells.
func (e *env) lastChange(itemID string) pipeline.FieldChange {
	e.t.Helper()
	l, ok, err := e.r.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{}, "", 0)
	if err != nil || !ok {
		e.t.Fatalf("activity: %v %v", ok, err)
	}
	for _, x := range l.Entries {
		if x.ItemID == itemID {
			if len(x.Changes) != 1 {
				e.t.Fatalf("%s tells %+v", x.Command, x.Changes)
			}
			return x.Changes[0]
		}
	}
	e.t.Fatal("no entry")
	return pipeline.FieldChange{}
}

func (e *env) checkChange(itemID, field string, from, to pipeline.FieldValue) {
	e.t.Helper()
	c := e.lastChange(itemID)
	if c.Field != field || c.From == nil || *c.From != from || c.To == nil || *c.To != to {
		e.t.Errorf("told %s %+v > %+v, want %s %+v > %+v", c.Field, c.From, c.To, field, from, to)
	}
}

func TestValuesOfPagesAndFolders(t *testing.T) {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}}, nil)
	specs, notes, page := id(), id(), e.page("Plan")
	saved := e.save("page", page).Version
	e.must(root, kb.CmdCreateFolder, map[string]any{"folderId": specs, "parentId": e.home, "name": "Specs"})
	e.must(root, kb.CmdCreateFolder, map[string]any{"folderId": notes, "parentId": e.home, "name": "Notes"})
	name := func(s string) pipeline.FieldValue { return pipeline.FieldValue{Text: s} }
	folder := func(s, id string) pipeline.FieldValue { return pipeline.FieldValue{Text: s, ID: id, Kind: "folder"} }
	home := folder("Home", e.home)

	e.must(root, kb.CmdRenamePage, map[string]any{"pageId": page, "name": "Plans"})
	e.checkChange(page, "name", name("Plan"), name("Plans"))
	e.must(root, history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": page, "versionId": saved.ID, "baseRevision": e.revision("page", page)})
	e.checkChange(page, "name", name("Plans"), name("Plan"))
	e.must(root, kb.CmdRenameFolder, map[string]any{"folderId": notes, "name": "Old notes"})
	e.checkChange(notes, "name", name("Notes"), name("Old notes"))
	e.must(root, kb.CmdMoveFolder, map[string]any{"folderId": notes, "parentId": specs})
	e.checkChange(notes, "folder", home, folder("Specs", specs))
	e.must(root, kb.CmdMovePage, map[string]any{"pageId": page, "folderId": specs})
	e.checkChange(page, "folder", home, folder("Specs", specs))
	e.must(root, kb.CmdMovePage, map[string]any{"pageId": page, "folderId": e.home})

	// The folder's name goes with the folder.
	e.must(root, history.CmdTrashItem, map[string]any{"itemKind": "folder", "itemId": specs})
	e.checkChange(page, "folder", pipeline.FieldValue{Kind: "folder", Withheld: true}, home)
}

// An agent's work and a person's are told apart, though both are the same user.
func TestActivityByActorKind(t *testing.T) {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}}, nil)
	e.page("By hand")
	if _, err := e.as(agent, id(), kb.CmdCreatePage, map[string]any{"pageId": id(), "folderId": e.home, "name": "By an agent", "content": docOf("v0")}); err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]string{"user": "By hand", "agent": "By an agent"} {
		t.Run(kind, func(t *testing.T) {
			l, ok, err := e.r.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{ActorKind: kind, ItemKind: history.ItemPage}, "", 0)
			if err != nil || !ok || len(l.Entries) != 1 || l.Entries[0].ItemName != want {
				t.Fatalf("entries = %+v, %v, %v; want only %q", l.Entries, ok, err, want)
			}
		})
	}
}

func TestUnknownActorKindIsRefused(t *testing.T) {
	e := newEnv(t)
	_, _, err := e.r.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{ActorKind: "robot"}, "", 0)
	refusal(t, err, pipeline.CodeValidation, "actorKind must be user or agent", map[string]any{"reason": "actorKind"})
}
