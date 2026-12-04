package history_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// renamePages is a test-only command that renames several existing pages in
// one write, declaring every one before its handler runs (BEN-13).
const cmdRenamePages = "historytest.RenamePages"

type renamePages struct {
	OrgID   string   `json:"orgId"`
	PageIDs []string `json:"pageIds"`
	Suffix  string   `json:"suffix"`
	// Undeclared leaves the declaration out, as a command without one.
	Undeclared bool `json:"undeclared,omitempty"`

	pipeline.VersionInverse
	changed []pipeline.ItemRef
}

func (c *renamePages) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *renamePages) Target() access.Target {
	return access.Target{Kind: kb.KindPage, ID: c.PageIDs[0], OrgID: c.OrgID}
}
func (c *renamePages) Action() string                                  { return cmdRenamePages }
func (c *renamePages) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return c.changed, nil }
func (c *renamePages) MutatesItem() bool                               { return true }
func (c *renamePages) History() pipeline.HistoryPolicy                 { return pipeline.HistoryContent }
func (c *renamePages) Audit() string                                   { return "" }

func (c *renamePages) PreWriteItems(context.Context, pipeline.Tx) ([]pipeline.ItemRef, error) {
	if c.Undeclared {
		return nil, nil
	}
	out := make([]pipeline.ItemRef, len(c.PageIDs))
	for i, p := range c.PageIDs {
		out[i] = pipeline.ItemRef{Kind: kb.KindPage, ID: p}
	}
	return out, nil
}

func init() {
	pipeline.Register(cmdRenamePages, access.RoleEditor, func(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *renamePages) (any, error) {
		p := tx.Port(kb.PortKB).(kb.Port)
		for _, id := range c.PageIDs {
			pg, ok, err := p.PageMeta(ctx, id)
			if err != nil || !ok {
				return nil, err
			}
			name := pg.Name + c.Suffix
			if err := p.SetPageName(ctx, id, name, kb.FoldName(name)); err != nil {
				return nil, err
			}
			c.changed = append(c.changed, pipeline.ItemRef{Kind: kb.KindPage, ID: id})
		}
		return map[string]int{"renamed": len(c.changed)}, nil
	})
}

func kinds(vs []history.Version) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Kind
	}
	return out
}

func TestAgentWriteToSeveralItemsVersionsEach(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.page("A"), e.page("B"), e.page("C")
	// C's current state already has a version: it needs no pre_write.
	e.must(agent, kb.CmdRenamePage, map[string]any{"pageId": c, "name": "C1"})
	before := len(e.versions("page", c))

	cmd := id()
	if _, err := e.as(agent, cmd, cmdRenamePages, map[string]any{"pageIds": []string{a, b, c}, "suffix": "!"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a, b} {
		vs := e.versions("page", p)
		if len(vs) != 2 || vs[0].Kind != history.KindAgent || vs[1].Kind != history.KindPreWrite || vs[1].AuthorLabel != "Vipin" {
			t.Fatalf("page %s versions = %v", p, kinds(vs))
		}
		if e.preview("page", p, vs[1].ID).Attributes["name"] == e.preview("page", p, vs[0].ID).Attributes["name"] {
			t.Fatalf("page %s: pre_write holds the new name", p)
		}
	}
	if vs := e.versions("page", c); len(vs) != before+1 || vs[0].Kind != history.KindAgent {
		t.Fatalf("page C versions = %v (had %d)", kinds(vs), before)
	}
	// The undo restores the primary item's (the target's) pre-write
	// version, and only that item.
	inv := e.inverse(cmd)
	var payload struct {
		ItemKind  string `json:"itemKind"`
		ItemID    string `json:"itemId"`
		VersionID string `json:"versionId"`
	}
	if inv.Name != history.CmdRestoreVersion || json.Unmarshal(inv.Payload, &payload) != nil {
		t.Fatalf("inverse = %+v", inv)
	}
	if pre := e.versions("page", a)[1]; payload.ItemKind != "page" || payload.ItemID != a || payload.VersionID != pre.ID {
		t.Fatalf("inverse payload = %+v, want page %s version %s", payload, a, pre.ID)
	}
}

func TestUndeclaredItemsGetNoPreWrite(t *testing.T) {
	e := newEnv(t)
	a, b := e.page("A"), e.page("B")
	if _, err := e.as(agent, id(), cmdRenamePages, map[string]any{"pageIds": []string{a, b}, "suffix": "!", "undeclared": true}); err != nil {
		t.Fatal(err)
	}
	// The target is captured as before; the undeclared second page is
	// versioned after the write only.
	if vs := e.versions("page", a); len(vs) != 2 || vs[1].Kind != history.KindPreWrite {
		t.Fatalf("A = %v", kinds(vs))
	}
	if vs := e.versions("page", b); len(vs) != 1 || vs[0].Kind != history.KindAgent {
		t.Fatalf("B = %v", kinds(vs))
	}
}

// TestAgentFolderMoveAddsNoPageVersions: page snapshots store only the
// direct folder, so moving a folder leaves its pages' versioned state alone.
func TestAgentFolderMoveAddsNoPageVersions(t *testing.T) {
	e := newEnv(t)
	f, g := id(), id()
	e.must(root, kb.CmdCreateFolder, map[string]any{"folderId": f, "parentId": e.home, "name": "F"})
	e.must(root, kb.CmdCreateFolder, map[string]any{"folderId": g, "parentId": e.home, "name": "G"})
	p := id()
	e.must(root, kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": f, "name": "Inside"})
	e.must(agent, kb.CmdMoveFolder, map[string]any{"folderId": f, "parentId": g})
	if vs := e.versions("page", p); len(vs) != 0 {
		t.Fatalf("page versions after folder move = %v", kinds(vs))
	}
}
