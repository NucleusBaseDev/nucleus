package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The comment, timeline and custom attribute tools (FR-48, FR-49; BEN-46).

// attributeEntry is a custom attribute as the tools name it.
type attributeEntry struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Level   string   `json:"level"`
	Options []string `json:"options,omitempty"`
}

func attributeEntries(defs []issues.AttributeDef) []attributeEntry {
	out := []attributeEntry{}
	for _, d := range defs {
		e := attributeEntry{ID: d.ID, Name: d.Name, Type: d.Type, Level: d.Level}
		if d.Type == issues.AttrTypeSelect {
			e.Options = d.Options
		}
		out = append(out, e)
	}
	return out
}

// nameCustom renders an issue's custom values by attribute name, with a
// user attribute's value as the username.
func nameCustom(e *issueEntry, i issues.Issue, defs []issues.AttributeDef, members []issues.Member) {
	e.Custom = map[string]any{}
	users := map[string]bool{}
	for _, d := range defs {
		if d.Type == issues.AttrTypeUser {
			users[d.Name] = true
		}
	}
	for name, v := range i.Custom {
		if id, ok := v.(string); ok && users[name] {
			for _, m := range members {
				if m.UserID == id {
					v = m.Username
				}
			}
		}
		e.Custom[name] = v
	}
}

type timelineEntry struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Author    string    `json:"author"`
	ActorKind string    `json:"actorKind"`
	Client    string    `json:"client,omitempty"`
	Markdown  string    `json:"markdown,omitempty"`
	Command   string    `json:"command,omitempty"`
	Action    string    `json:"action,omitempty"`
	Changed   []string  `json:"changedFields,omitempty"`
	CanTrash  bool      `json:"canTrash,omitempty"`
}

type timelineResult struct {
	Key        string          `json:"key"`
	Entries    []timelineEntry `json:"entries"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

func newTimelineEntry(x issues.TimelineEntry) (timelineEntry, error) {
	e := timelineEntry{Kind: x.Kind, ID: x.ID, At: x.At, Author: x.ActorLabel, ActorKind: x.ActorKind, Client: x.Client,
		Command: x.Command, Action: x.Action, Changed: x.ChangedFields, CanTrash: x.CanTrash}
	if x.Kind == issues.EntryComment {
		md, err := issues.CommentMarkdown(x.Body)
		if err != nil {
			return e, err
		}
		e.Markdown = md
	}
	return e, nil
}

func (a *adapter) timeline(ctx context.Context, c call, in struct {
	OrgID  string `json:"orgId"`
	Key    string `json:"key"`
	Cursor string `json:"cursor"`
	Limit  int    `json:"limit"`
}) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	actor := c.token.Actor(c.client)
	tl, ok, err := a.issues.Timeline(ctx, actor, in.OrgID, v.Issue.ID, in.Cursor, in.Limit, false,
		issueEvents(a.history.ItemEvents(actor, in.OrgID, history.ItemIssue, v.Issue.ID, issues.TimelineHiddenCommands)))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	out := timelineResult{Key: v.Issue.Key, Entries: []timelineEntry{}, NextCursor: tl.NextCursor}
	for _, x := range tl.Entries {
		e, err := newTimelineEntry(x)
		if err != nil {
			return nil, err
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

func (a *adapter) addComment(ctx context.Context, c call, in struct {
	OrgID     string `json:"orgId"`
	Key       string `json:"key"`
	Markdown  string `json:"markdown"`
	CommentID string `json:"commentId"`
}) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	var res issues.CommentAdded
	if err := a.dispatch(ctx, c, issues.CmdAddComment, map[string]any{"orgId": in.OrgID, "issueId": v.Issue.ID,
		"commentId": entityID(in.CommentID), "markdown": in.Markdown}, &res); err != nil {
		return nil, err
	}
	return newTimelineEntry(res.TimelineEntry)
}

type commentTrashed struct {
	Key       string `json:"key"`
	CommentID string `json:"commentId"`
	Trashed   bool   `json:"trashed"`
}

func (a *adapter) trashComment(ctx context.Context, c call, in struct {
	OrgID     string `json:"orgId"`
	Key       string `json:"key"`
	CommentID string `json:"commentId"`
}) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	var res issues.CommentTrashed
	if err := a.dispatch(ctx, c, issues.CmdTrashComment, map[string]any{"orgId": in.OrgID, "issueId": v.Issue.ID,
		"commentId": in.CommentID}, &res); err != nil {
		return nil, err
	}
	return commentTrashed{Key: v.Issue.Key, CommentID: res.CommentID, Trashed: true}, nil
}

// restoreComment brings a trashed comment back (issues.RestoreComment): the
// trash rule applies, and the comment must be one its user trashed.
func (a *adapter) restoreComment(ctx context.Context, c call, in struct {
	OrgID     string `json:"orgId"`
	Key       string `json:"key"`
	CommentID string `json:"commentId"`
}) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	var res issues.CommentRestored
	if err := a.dispatch(ctx, c, issues.CmdRestoreComment, map[string]any{"orgId": in.OrgID, "issueId": v.Issue.ID,
		"commentId": in.CommentID}, &res); err != nil {
		return nil, err
	}
	return newTimelineEntry(res.TimelineEntry)
}

type attributeListing struct {
	Attributes []attributeEntry `json:"attributes"`
	Used       int              `json:"used"`
	Limit      int              `json:"limit"`
}

type levelArgs struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
}

func (a *adapter) listAttributes(ctx context.Context, c call, in levelArgs) (any, error) {
	l, ok, err := a.issues.Attributes(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound("level")
	}
	return attributeListing{Attributes: attributeEntries(l.Attributes), Used: l.Used, Limit: l.Limit}, nil
}

// attributeCommand dispatches a definition command at the level and renders
// the definition.
func (a *adapter) attributeCommand(ctx context.Context, c call, name string, in levelArgs, payload map[string]any) (any, error) {
	payload["orgId"] = in.OrgID
	if in.WorkspaceID != "" {
		payload["workspaceId"] = in.WorkspaceID
	}
	if name == issues.CmdDeleteAttribute {
		var res issues.AttributeDeleted
		if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
			return nil, err
		}
		return map[string]any{"id": res.ID, "deleted": true}, nil
	}
	var res issues.AttributeDef
	if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
		return nil, err
	}
	return attributeEntries([]issues.AttributeDef{res})[0], nil
}

func (a *adapter) addCommentTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	key := required(text("key", "issue key, such as BLD-3"))
	workspaceID := text("workspaceId", "workspace id, from org_list, for a workspace's attributes; omit for the organization's")
	attributeID := required(text("attributeId", "attribute id, from attribute_list"))
	options := param{name: "options", schema: map[string]any{"type": "array", "items": map[string]any{"type": "string"},
		"description": "a select attribute's options: 1 to 50 names of at most 30 characters"}}

	add(s, "issue_timeline", "Read an issue's timeline", "Read an issue's comments and activity in one stream, oldest "+
		"first: each entry is a comment (its Markdown and author, \"User (Client)\" for an agent) or an event (the "+
		"command, action and changed fields). Paginated by nextCursor.", reads,
		[]param{orgID, key, text("cursor", "nextCursor of the previous page; omit for the first page"),
			number("limit", "entries per page, at most 200; by default 50")}, a.timeline)
	add(s, "issue_comment_add", "Comment on an issue", "Add a comment, in Markdown, at the end of an issue's timeline. "+
		"Comments are never edited; give commentId to make a retry add nothing new.", adds,
		[]param{orgID, key, required(text("markdown", "the comment, Markdown")), text("commentId", "a UUIDv7 for the comment; by default a new one")},
		a.addComment)
	add(s, "issue_comment_trash", "Trash a comment", "Move a comment to the trash. Only its author or an Admin may "+
		"(forbidden otherwise).", changes, []param{orgID, key, required(text("commentId", "the comment's id, from issue_timeline"))},
		a.trashComment)
	add(s, "issue_comment_restore", "Restore a comment", "Bring a trashed comment back to its place in the timeline. "+
		"Only one your user trashed, as its author or an Admin (forbidden otherwise); a comment that is not in the trash is a conflict.", changes,
		[]param{orgID, key, required(text("commentId", "the comment's id, from issue_comment_trash"))}, a.restoreComment)
	add(s, "issue_set_attribute", "Set a custom attribute", "Set an issue's value of a custom attribute (issue_get lists "+
		"the ones that apply), by name or id; an empty value clears it. The value must fit the type: text (at most 500 "+
		"characters), a number written as a plain decimal string (\"8\", \"-2.5\", \"1e3\"), one of a select attribute's options, a date YYYY-MM-DD, or a project member's username "+
		"(attribute_value otherwise). The last write wins.", changes,
		[]param{orgID, key, required(text("attribute", "attribute name or id")), required(text("value", "the value, always a string (numbers too: \"8\"); empty to clear"))},
		func(ctx context.Context, c call, in struct {
			OrgID     string `json:"orgId"`
			Key       string `json:"key"`
			Attribute string `json:"attribute"`
			Value     string `json:"value"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetAttribute, keyArgs{in.OrgID, in.Key},
				map[string]any{"attribute": in.Attribute, "value": in.Value})
		})
	add(s, "attribute_list", "List custom attributes", "List the custom issue attributes of the organization, or of a "+
		"workspace with the organization's it inherits, and how many of the 20 a project may have are used.", reads,
		[]param{orgID, workspaceID}, a.listAttributes)
	add(s, "attribute_define", "Define a custom attribute", "Define a custom issue attribute for every project of the "+
		"organization, or of one workspace (Admin there). Names are 1-30 characters, unique among the attributes that "+
		"apply (name_taken); at most 20 apply to a project (conflict limit).", adds,
		[]param{orgID, workspaceID, required(text("name", "attribute name")),
			required(enum("type", "text, number, select, date or user", issues.AttributeTypes)), options,
			text("attributeId", "a UUIDv7 for the attribute; by default a new one")},
		func(ctx context.Context, c call, in struct {
			levelArgs
			Name        string   `json:"name"`
			Type        string   `json:"type"`
			Options     []string `json:"options"`
			AttributeID string   `json:"attributeId"`
		}) (any, error) {
			return a.attributeCommand(ctx, c, issues.CmdDefineAttribute, in.levelArgs, map[string]any{
				"attributeId": entityID(in.AttributeID), "name": in.Name, "type": in.Type, "options": in.Options})
		})
	add(s, "attribute_rename", "Rename a custom attribute", "Rename a custom attribute of the organization or a workspace.",
		changes, []param{orgID, workspaceID, attributeID, required(text("name", "new name"))},
		func(ctx context.Context, c call, in struct {
			levelArgs
			AttributeID string `json:"attributeId"`
			Name        string `json:"name"`
		}) (any, error) {
			return a.attributeCommand(ctx, c, issues.CmdRenameAttribute, in.levelArgs, map[string]any{
				"attributeId": in.AttributeID, "name": in.Name})
		})
	add(s, "attribute_set_options", "Set a select attribute's options", "Replace a select attribute's options. Issues "+
		"holding an option no longer listed lose that value.", changes,
		[]param{orgID, workspaceID, attributeID, required(options)},
		func(ctx context.Context, c call, in struct {
			levelArgs
			AttributeID string   `json:"attributeId"`
			Options     []string `json:"options"`
		}) (any, error) {
			return a.attributeCommand(ctx, c, issues.CmdSetAttributeOptions, in.levelArgs, map[string]any{
				"attributeId": in.AttributeID, "options": in.Options})
		})
	add(s, "attribute_delete", "Delete a custom attribute", "Delete a custom attribute and its value on every issue.",
		changes, []param{orgID, workspaceID, attributeID},
		func(ctx context.Context, c call, in struct {
			levelArgs
			AttributeID string `json:"attributeId"`
		}) (any, error) {
			return a.attributeCommand(ctx, c, issues.CmdDeleteAttribute, in.levelArgs, map[string]any{"attributeId": in.AttributeID})
		})
}

// issueEvents reads an issue's activity for its timeline through history's
// item activity reader, which applies the activity access rule.
func issueEvents(page history.ItemEventPage) issues.EventSource {
	return func(ctx context.Context, after *issues.TimelineCursor, newest bool, limit int) ([]issues.TimelineEvent, bool, error) {
		var pos *history.ItemPosition
		if after != nil {
			pos = &history.ItemPosition{At: after.At, ID: after.ID}
		}
		evs, ok, err := page(ctx, pos, newest, limit)
		out := make([]issues.TimelineEvent, len(evs))
		for k, e := range evs {
			out[k] = issues.TimelineEvent(e)
		}
		return out, ok, err
	}
}
