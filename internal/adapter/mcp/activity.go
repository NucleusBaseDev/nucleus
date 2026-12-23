package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Workspace activity (BEN-25), trash (BEN-26) and skills (BEN-27).

type activityArgs struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	ActorID     string `json:"actorId"`
	Client      string `json:"client"`
	Action      string `json:"action"`
	ItemKind    string `json:"itemKind"`
	ProjectID   string `json:"projectId"`
	FolderID    string `json:"folderId"`
	Since       string `json:"since"`
	Until       string `json:"until"`
	Cursor      string `json:"cursor"`
	Limit       int    `json:"limit"`
}

func parseWhen(name, s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, badArguments("%s must be an RFC 3339 time, such as 2026-12-10T09:00:00Z", name)
	}
	return t.UTC(), nil
}

func (a *adapter) listActivity(ctx context.Context, c call, in activityArgs) (any, error) {
	since, err := parseWhen("since", in.Since)
	if err != nil {
		return nil, err
	}
	until, err := parseWhen("until", in.Until)
	if err != nil {
		return nil, err
	}
	f := history.ActivityFilter{ActorID: in.ActorID, Client: in.Client, Action: in.Action, ItemKind: in.ItemKind,
		ProjectID: in.ProjectID, FolderID: in.FolderID, Since: since, Until: until}
	l, ok, err := a.history.Activity(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID, f, in.Cursor, in.Limit)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound("workspace")
	}
	return l, nil
}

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

type skillArgs struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	PageID      string `json:"pageId"`
}

func (a *adapter) addActivityTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	wsID := required(text("workspaceId", "workspace id, from org_list"))

	add(s, "activity_list", "List workspace activity", "List what people and agents created, updated and trashed in a "+
		"workspace (pages, folders and issues), newest first. Each entry names the actor (an agent as \"User (Client)\"), "+
		"the action, the item and its changed fields, and the version it wrote: versionExpired when that version was "+
		"pruned. Only items you can read are listed. Filter by actorId, client, action (create, update, trash), itemKind "+
		"(page, folder, issue), projectId, folderId (that folder and everything in it), and since and until (RFC 3339). "+
		"Paginated by nextCursor.", reads,
		[]param{orgID, wsID, text("actorId", "user id of the actor"), text("client", "agent client name, such as Claude Code"),
			enum("action", "create, update or trash", []string{history.ActionCreate, history.ActionUpdate, history.ActionTrash}),
			enum("itemKind", "page, folder or issue", []string{history.ItemPage, history.ItemFolder, history.ItemIssue}),
			text("projectId", "project id"), text("folderId", "folder id"),
			text("since", "only entries at or after this RFC 3339 time"), text("until", "only entries before this RFC 3339 time"),
			text("cursor", "nextCursor of the previous page; omit for the first page"),
			number("limit", "entries per page, at most 100; by default 50")},
		a.listActivity)

	trashNote := " Needs the Admin role. It disappears from every list, and reading it returns trashed. You cannot restore " +
		"it or delete it permanently: a person does that in the web app."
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

	add(s, "skill_list", "List skills", "List a workspace's skills: the pages under the Skills folder in its Home, at any "+
		"depth, as reusable prompts and templates. Each has its name, its path below Skills, page id and revision. A "+
		"workspace without a Skills folder has none.", reads, []param{orgID, wsID},
		func(ctx context.Context, c call, in skillArgs) (any, error) {
			list, ok, err := a.kb.Skills(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, shared.NotFound("workspace")
			}
			return map[string]any{"skills": list}, nil
		})
	add(s, "skill_get", "Read a skill", "Read one skill as Markdown, by its name (or Path/Name below Skills, ignoring "+
		"case) or its page id.", reads,
		[]param{orgID, wsID, text("name", "the skill's name, or its path below Skills"), text("pageId", "the skill's page id")},
		func(ctx context.Context, c call, in skillArgs) (any, error) {
			if (in.Name == "") == (in.PageID == "") {
				return nil, badArguments("give name or pageId")
			}
			sk, ok, err := a.kb.Skill(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID, in.Name, in.PageID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, pipeline.Errorf(pipeline.CodeNotFound, "skill not found")
			}
			return sk, nil
		})
}
