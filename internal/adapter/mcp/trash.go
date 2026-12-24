package mcp

import (
	"context"
	"slices"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// The trash tools (FR-64, AD-28): an agent trashes what its user may trash
// and restores what its user trashed. Deleting permanently has no tool.
// Comments have their own pair, in comments.go.

type trashArgs struct {
	OrgID     string `json:"orgId"`
	PageID    string `json:"pageId"`
	FolderID  string `json:"folderId"`
	Key       string `json:"key"`
	SubIssues string `json:"subIssues"`
}

func (a *adapter) trash(ctx context.Context, c call, kind, id, subIssues, orgID string) (any, error) {
	payload := map[string]any{"orgId": orgID, "itemKind": kind, "itemId": id}
	if subIssues != "" {
		payload["subIssues"] = subIssues
	}
	var res history.Trashed
	if err := a.dispatch(ctx, c, history.CmdTrashItem, payload, &res); err != nil {
		return nil, err
	}
	return res, nil
}

// trashEntry is one trash unit: its root item, and where it returns to.
type trashEntry struct {
	TrashUnitID   string    `json:"trashUnitId"`
	ItemKind      string    `json:"itemKind"`
	ItemID        string    `json:"itemId"`
	Name          string    `json:"name"`
	Location      string    `json:"location"`
	ParentTrashed bool      `json:"parentTrashed,omitempty"`
	TrashedBy     string    `json:"trashedBy"`
	TrashedAt     time.Time `json:"trashedAt"`
}

func newTrashEntry(t history.TrashedItem) trashEntry {
	return trashEntry{TrashUnitID: t.UnitID, ItemKind: t.ItemKind, ItemID: t.ItemID, Name: t.Name, Location: t.Location,
		ParentTrashed: t.ParentTrashed, TrashedBy: t.ActorLabel, TrashedAt: t.TrashedAt}
}

type trashListing struct {
	Items      []trashEntry `json:"items"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

type trashListArgs struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	Cursor      string `json:"cursor"`
}

// trashCursor is the last unit returned.
type trashCursor struct {
	UnitID string    `json:"u"`
	At     time.Time `json:"a"`
}

// after is the index of the first unit past the cursor. When its unit has
// left the trash since (an agent restores between pages), the list goes on
// from the same time: a unit of that very time may repeat, and none is missed.
func (tc trashCursor) after(items []history.TrashedItem) int {
	if i := slices.IndexFunc(items, func(t history.TrashedItem) bool { return t.UnitID == tc.UnitID }); i >= 0 {
		return i + 1
	}
	if i := slices.IndexFunc(items, func(t history.TrashedItem) bool { return !t.TrashedAt.After(tc.At) }); i >= 0 {
		return i
	}
	return len(items)
}

func (a *adapter) listTrash(ctx context.Context, c call, in trashListArgs) (any, error) {
	items, err := a.history.WorkspaceTrash(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if in.Cursor != "" {
		var tc trashCursor
		if err := readCursor(in.Cursor, &tc); err != nil {
			return nil, err
		}
		items = items[tc.after(items):]
	}
	out := trashListing{Items: []trashEntry{}}
	room := budget{limit: listBudget}
	for i, t := range items {
		e := newTrashEntry(t)
		if !room.take(e) {
			last := items[i-1]
			out.NextCursor = encodeCursor(trashCursor{UnitID: last.UnitID, At: last.TrashedAt})
			break
		}
		out.Items = append(out.Items, e)
	}
	return out, nil
}

func (a *adapter) restoreTrashed(ctx context.Context, c call, in struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	TrashUnitID string `json:"trashUnitId"`
}) (any, error) {
	t, err := a.history.TrashedItem(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID, in.TrashUnitID)
	if err != nil {
		return nil, err
	}
	var res history.TrashedItem
	if err := a.dispatch(ctx, c, history.CmdRestoreWorkspaceItem, map[string]any{"orgId": in.OrgID, "workspaceId": in.WorkspaceID,
		"itemKind": t.ItemKind, "itemId": t.ItemID, "trashUnitId": t.UnitID}, &res); err != nil {
		return nil, err
	}
	return restored{ItemKind: res.ItemKind, ItemID: res.ItemID, Name: res.Name, Location: res.Location}, nil
}

type restored struct {
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

func (a *adapter) addTrashTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	wsID := required(text("workspaceId", "workspace id, from org_list"))

	trashNote := " An Editor may trash only what they created, an Admin anything (forbidden otherwise). Undo it with " +
		"trash_restore and the returned trashUnitId."
	add(s, "kb_trash_page", "Move a page to the trash", "Move a page to the trash."+trashNote, changes,
		[]param{orgID, required(text("pageId", "page id"))},
		func(ctx context.Context, c call, in trashArgs) (any, error) {
			return a.trash(ctx, c, kb.KindPage, in.PageID, "", in.OrgID)
		})
	add(s, "kb_trash_folder", "Move a folder to the trash", "Move a folder, with its folders and pages, to the trash as "+
		"one unit. Home cannot be trashed, nor a folder holding anything under the Non-AI tag."+trashNote, changes,
		[]param{orgID, required(text("folderId", "folder id"))},
		func(ctx context.Context, c call, in trashArgs) (any, error) {
			return a.trash(ctx, c, kb.KindFolder, in.FolderID, "", in.OrgID)
		})
	add(s, "issue_trash", "Move an issue to the trash", "Move an issue to the trash. An issue with sub-issues needs "+
		"subIssues: trash (they go too) or detach (they stay, without a parent)."+trashNote, changes,
		[]param{orgID, required(text("key", "issue key, such as BLD-3")),
			enum("subIssues", "trash or detach, for an issue with sub-issues", []string{"trash", "detach"})},
		func(ctx context.Context, c call, in trashArgs) (any, error) {
			v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
			if err != nil {
				return nil, err
			}
			return a.trash(ctx, c, history.ItemIssue, v.Issue.ID, in.SubIssues, in.OrgID)
		})

	add(s, "trash_list", "List what you can restore", "List the pages, folders and issues your user moved to a "+
		"workspace's trash, here or in the web app, newest first, each with its trashUnitId and the location it returns "+
		"to. Paginated by nextCursor.", reads,
		[]param{orgID, wsID, text("cursor", "nextCursor of the previous page; omit for the first page")}, a.listTrash)
	add(s, "trash_restore", "Restore from the trash", "Bring back a page, folder or issue that your user trashed, with "+
		"everything trashed with it. It returns to its folder, or to Home when that was deleted. A conflict: "+
		"parent_trashed (restore the parent first) or name_taken. Nothing can be deleted permanently here: a person does "+
		"that in the web app.", changes,
		[]param{orgID, wsID, required(text("trashUnitId", "from trash_list, or the result of a trash tool"))}, a.restoreTrashed)
}
