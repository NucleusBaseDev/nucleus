package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The comment and timeline tools (FR-48).

// changesHelp explains an event's recorded values to agents.
const changesHelp = "changes gives each changed field's value before and after as {field, from, to}, as it read then: " +
	"from.text and to.text (key for a parent issue), null for no value; labels have added and removed instead, " +
	"and criteria is how many acceptance criteria were ticked. " +
	"withheld: true marks a value whose item you can't open or that is gone, cut: true a shortened one. " +
	"An event without changes recorded none, as older ones didn't."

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

	Changes []pipeline.FieldChange `json:"changes,omitempty"`
}

type timelineResult struct {
	Key        string          `json:"key"`
	Entries    []timelineEntry `json:"entries"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

func newTimelineEntry(x issues.TimelineEntry) (timelineEntry, error) {
	e := timelineEntry{Kind: x.Kind, ID: x.ID, At: x.At, Author: x.ActorLabel, ActorKind: x.ActorKind, Client: x.Client,
		Command: x.Command, Action: x.Action, Changed: x.ChangedFields, Changes: x.Changes, CanTrash: x.CanTrash}
	if x.Kind == issues.EntryComment {
		md, err := shared.ToMarkdown(x.Body)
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
	actor := c.token.Actor(c.client, c.agent)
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

func (a *adapter) addCommentTools(s *sdk.Server) {
	add(s, "issue_timeline", "Read an issue's timeline", "Read an issue's comments and activity in one stream, oldest "+
		"first: each entry is a comment (its Markdown and author, \"User (Client)\" for an agent) or an event (the "+
		"command, action, changed fields and changes). "+changesHelp+" Paginated by nextCursor.", reads,
		[]param{orgIDParam, keyParam, cursorParam,
			number("limit", "entries per page, at most 200; by default 50")}, a.timeline)
	add(s, "issue_comment_add", "Comment on an issue", "Add a comment, in Markdown, at the end of an issue's timeline. "+
		"Comments are never edited; give commentId to make a retry add nothing new.", adds,
		[]param{orgIDParam, keyParam, required(text("markdown", "the comment, Markdown")), text("commentId", "a UUIDv7 for the comment; by default a new one")},
		a.addComment)
	add(s, "issue_comment_trash", "Trash a comment", "Move a comment to the trash. Only its author or an Admin may "+
		"(forbidden otherwise).", changes, []param{orgIDParam, keyParam, required(text("commentId", "the comment's id, from issue_timeline"))},
		a.trashComment)
	add(s, "issue_comment_restore", "Restore a comment", "Bring a trashed comment back to its place in the timeline. "+
		"Only one your user trashed, as its author or an Admin (forbidden otherwise); a comment that is not in the trash is a conflict.", changes,
		[]param{orgIDParam, keyParam, required(text("commentId", "the comment's id, from issue_comment_trash"))}, a.restoreComment)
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
