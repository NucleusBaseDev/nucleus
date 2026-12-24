package issues

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Comments (FR-48, AD-32; BEN-46): an issue's comments are append-only
// document trees. A comment is never edited; its author or an Admin of the
// issue trashes it as a single-item trash unit (AD-28). Adding or trashing
// one bumps the issue's revision and writes one activity row about the
// issue (changed field "comments"), never a version: comments are not part
// of the issue's versioned state.

const (
	CmdAddComment     = "issues.AddComment"
	CmdTrashComment   = "issues.TrashComment"
	CmdRestoreComment = "issues.RestoreComment"
	CmdPurgeComment   = "issues.PurgeComment"
)

// KindComment is the trash unit root kind of a trashed comment.
const KindComment = "comment"

// MaxCommentBytes caps a comment's canonical tree.
const MaxCommentBytes = 256 << 10

func init() {
	// AD-4: commenting is an Editor action. Trashing is allowed to the
	// comment's author or an Admin on the issue (admin_or_owner): the
	// pipeline checks Editor, the handler the rest.
	pipeline.Register(CmdAddComment, access.RoleEditor, addComment)
	pipeline.Register(CmdTrashComment, access.RoleEditor, trashComment)
	// Restoring and permanently deleting a trashed comment follow the trash
	// rule (AD-28: the unit's restore is the trash's own rule). An agent
	// restores only a comment its user trashed, and never deletes one.
	pipeline.Register(CmdRestoreComment, access.RoleEditor, restoreComment)
	pipeline.Register(CmdPurgeComment, access.RoleEditor, purgeComment)
}

// Comment is one stored comment.
type Comment struct {
	ID         string
	IssueID    string
	Body       json.RawMessage
	CreatedBy  string
	ActorLabel string
	ActorKind  string
	Client     string
	CreatedAt  time.Time
	// TrashUnitID is set while the comment is in the trash.
	TrashUnitID string
}

// CommentTrash is the trash unit a trashed comment goes into.
type CommentTrash struct {
	UnitID     string
	TrashedBy  string
	ActorLabel string
	Client     string
	At         time.Time
}

// commentCmd is a comment command: it targets the issue and changes it (its
// revision), with no version.
type commentCmd struct {
	orgCmd
	IssueID string `json:"issueId"`
}

func (c *commentCmd) Target() access.Target           { return c.target(KindIssue, c.IssueID) }
func (c *commentCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }

// ActivityFields: the issue's activity row names its comments.
func (c *commentCmd) ActivityFields() []string { return []string{"comments"} }

// ---- issues.AddComment ------------------------------------------------------

// AddComment adds a comment to an issue, as a tree (Content) or as Markdown.
// It is idempotent by CommentID (AD-13).
type AddComment struct {
	commentCmd
	CommentID string          `json:"commentId"`
	Content   json.RawMessage `json:"content,omitempty"`
	Markdown  *string         `json:"markdown,omitempty"`

	json preparedJSON
}

func (c *AddComment) Action() string { return CmdAddComment }

// Precompute validates a JSON comment before the write transaction.
func (c *AddComment) Precompute() {
	if c.Markdown == nil && !shared.Absent(c.Content) {
		c.json.b, c.json.err = commentTree(c.Content)
		c.json.done = true
	}
}

func (c *AddComment) NeedsPreparation() bool { return c.Markdown != nil }
func (c *AddComment) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

// commentTree is shared.CanonicalContent with the comment's size cap.
func commentTree(raw json.RawMessage) (json.RawMessage, error) {
	b, err := shared.CanonicalContent(raw, MaxContentBytes)
	if err != nil {
		return nil, err
	}
	return capComment(b)
}

func capComment(b json.RawMessage) (json.RawMessage, error) {
	if len(b) > MaxCommentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "comment is over %d bytes", MaxCommentBytes)
	}
	return b, nil
}

// emptyTree reports whether a canonical tree has no blocks.
func emptyTree(b json.RawMessage) bool {
	d, err := doc.ParseJSON(b)
	return err == nil && len(d.Content) == 0
}

func addComment(ctx context.Context, tx pipeline.Tx, a access.Actor, c *AddComment) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("commentId", c.CommentID); err != nil {
		return nil, err
	}
	switch {
	case c.Markdown != nil && !shared.Absent(c.Content):
		return nil, shared.Invalid("comment", "give content or markdown, not both")
	case c.Markdown == nil && shared.Absent(c.Content):
		return nil, shared.Invalid("comment", "content or markdown is required")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	// A retry (the same id, issue and author) returns the earlier result,
	// even once the comment was trashed.
	if old, ok, err := p.AnyComment(ctx, c.CommentID); err != nil {
		return nil, err
	} else if ok && old.IssueID == i.ID && old.CreatedBy == a.UserID {
		return commentResult{commentEntry(old, a, c.OrgID)}, nil
	}
	if used, err := p.CommentIDUsed(ctx, c.CommentID); err != nil {
		return nil, err
	} else if used {
		return nil, shared.IDTaken()
	}
	var body json.RawMessage
	if c.Markdown != nil {
		pr, err := liveProject(ctx, p, i.ProjectID)
		if err != nil {
			return nil, err
		}
		var warnings []string
		if body, err = fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, i.ID, nil, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
		if body, err = capComment(body); err != nil {
			return nil, err
		}
	} else {
		if !c.json.done {
			c.Precompute()
		}
		if body, err = c.json.b, c.json.err; err != nil {
			return nil, err
		}
	}
	if emptyTree(body) {
		return nil, shared.Invalid("comment", "the comment is empty")
	}
	kind := "user"
	if a.Kind == access.KindAgent {
		kind = "agent"
	}
	cm := Comment{
		ID: c.CommentID, IssueID: i.ID, Body: body, CreatedBy: a.UserID, ActorLabel: a.Label(),
		ActorKind: kind, Client: a.Client, CreatedAt: now(),
	}
	if err := checkContent(ctx, p, a, c.OrgID, i.ID, nil, body); err != nil {
		return nil, err
	}
	if err := p.InsertComment(ctx, cm); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return commentResult{commentEntry(cm, a, c.OrgID)}, nil
}

// CommentAdded is issues.AddComment's result: the comment as the timeline
// shows it, and the issue's revision after the write.
type CommentAdded struct {
	TimelineEntry
	IssueRevision int64 `json:"issueRevision"`
}

type commentResult struct{ entry TimelineEntry }

func (r commentResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	rev, err := issueRevision(ctx, port(tx), r.entry.ID, "")
	return CommentAdded{TimelineEntry: r.entry, IssueRevision: rev}, err
}

// issueRevision is the comment's issue's revision (or the issue's, by id).
func issueRevision(ctx context.Context, p Port, commentID, issueID string) (int64, error) {
	if issueID == "" {
		cm, ok, err := p.AnyComment(ctx, commentID)
		if err != nil || !ok {
			return 0, err
		}
		issueID = cm.IssueID
	}
	i, err := liveIssue(ctx, p, issueID)
	return i.Revision, err
}

// ---- issues.TrashComment ----------------------------------------------------

// TrashComment moves a comment to the trash as a single-item unit: only its
// author or an Admin on the issue may (AD-4 admin_or_owner). A trashed
// comment leaves the timeline.
type TrashComment struct {
	commentCmd
	CommentID string `json:"commentId"`
}

func (c *TrashComment) Action() string { return CmdTrashComment }

// CommentTrashed is issues.TrashComment's result, with the issue's revision
// after the write.
type CommentTrashed struct {
	CommentID     string `json:"commentId"`
	IssueID       string `json:"issueId"`
	TrashUnitID   string `json:"trashUnitId"`
	IssueRevision int64  `json:"issueRevision"`
}

type trashedResult struct{ CommentTrashed }

func (r trashedResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	rev, err := issueRevision(ctx, port(tx), "", r.IssueID)
	r.CommentTrashed.IssueRevision = rev
	return r.CommentTrashed, err
}

func trashComment(ctx context.Context, tx pipeline.Tx, a access.Actor, c *TrashComment) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("commentId", c.CommentID); err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	cm, ok, err := p.Comment(ctx, c.CommentID)
	if err != nil {
		return nil, err
	}
	if !ok || cm.IssueID != i.ID {
		return nil, shared.NotFound(KindComment)
	}
	if !canTrashComment(a, c.OrgID, cm) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "only the comment's author or an Admin may trash it").
			WithDetails(map[string]any{"reason": "comment_author"})
	}
	unit := CommentTrash{UnitID: uuid.NewV7().String(), TrashedBy: a.UserID,
		ActorLabel: a.Label(), Client: a.Client, At: now()}
	if err := p.TrashComment(ctx, cm.ID, i.ID, unit); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return trashedResult{CommentTrashed{CommentID: cm.ID, IssueID: i.ID, TrashUnitID: unit.UnitID}}, nil
}

// ---- issues.RestoreComment, issues.PurgeComment ------------------------------

// RestoreComment brings a trashed comment back to its place in the
// timeline; PurgeComment deletes it for good. Both follow the trash rule:
// the comment's author or an Admin on the issue. An agent restores only what
// its user trashed.
type RestoreComment struct {
	commentCmd
	CommentID string `json:"commentId"`
}

func (c *RestoreComment) Action() string { return CmdRestoreComment }

type PurgeComment struct {
	commentCmd
	CommentID string `json:"commentId"`
}

func (c *PurgeComment) Action() string { return CmdPurgeComment }

// A permanent delete changes nothing a reader sees: the comment was already
// out of the timeline. Only a signed-in user runs it (as history.PurgeItem).
func (c *PurgeComment) MutatesItem() bool        { return false }
func (c *PurgeComment) ActivityFields() []string { return nil }
func (c *PurgeComment) UserOnly()                {}

// CommentRestored is issues.RestoreComment's result: the comment as the
// timeline shows it, and the issue's revision after the write.
type CommentRestored = CommentAdded

// CommentPurged is issues.PurgeComment's result.
type CommentPurged struct {
	CommentID string `json:"commentId"`
	IssueID   string `json:"issueId"`
}

// trashedComment finds the issue's comment in the trash and checks the
// trash rule.
func trashedComment(ctx context.Context, p Port, a access.Actor, orgID, issueID, commentID string) (Comment, error) {
	if err := shared.CheckID("issueId", issueID); err != nil {
		return Comment{}, err
	}
	if err := shared.CheckID("commentId", commentID); err != nil {
		return Comment{}, err
	}
	i, err := liveIssue(ctx, p, issueID)
	if err != nil {
		return Comment{}, err
	}
	cm, ok, err := p.AnyComment(ctx, commentID)
	if err != nil {
		return Comment{}, err
	}
	if !ok || cm.IssueID != i.ID {
		return Comment{}, shared.NotFound(KindComment)
	}
	if !canTrashComment(a, orgID, cm) {
		return Comment{}, pipeline.Errorf(pipeline.CodeForbidden, "only the comment's author or an Admin may restore or delete it").
			WithDetails(map[string]any{"reason": "comment_author"})
	}
	if cm.TrashUnitID == "" {
		return Comment{}, shared.Conflict("not_trashed", "the comment is not in the trash")
	}
	return cm, nil
}

// commentTrasher reads who moved a comment to the trash.
type commentTrasher interface {
	CommentTrashedBy(ctx context.Context, unitID string) (string, error)
}

// mayRestoreComment refuses an agent a comment that someone else trashed,
// whatever its user's role.
func mayRestoreComment(ctx context.Context, tx pipeline.Tx, a access.Actor, cm Comment) error {
	if a.Kind != access.KindAgent {
		return nil
	}
	by, err := tx.Port(PortIssues).(commentTrasher).CommentTrashedBy(ctx, cm.TrashUnitID)
	if err != nil {
		return err
	}
	if by != a.UserID {
		return pipeline.Errorf(pipeline.CodeForbidden, "an agent may restore only a comment its user moved to the trash").
			WithDetails(map[string]any{"reason": "trashed_by"})
	}
	return nil
}

func restoreComment(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RestoreComment) (any, error) {
	p := port(tx)
	cm, err := trashedComment(ctx, p, a, c.OrgID, c.IssueID, c.CommentID)
	if err != nil {
		return nil, err
	}
	if err := mayRestoreComment(ctx, tx, a, cm); err != nil {
		return nil, err
	}
	if err := p.RestoreComment(ctx, cm.ID, cm.TrashUnitID); err != nil {
		return nil, err
	}
	cm.TrashUnitID = ""
	c.changed(KindIssue, cm.IssueID)
	return commentResult{commentEntry(cm, a, c.OrgID)}, nil
}

func purgeComment(ctx context.Context, tx pipeline.Tx, a access.Actor, c *PurgeComment) (any, error) {
	p := port(tx)
	cm, err := trashedComment(ctx, p, a, c.OrgID, c.IssueID, c.CommentID)
	if err != nil {
		return nil, err
	}
	if err := p.PurgeComment(ctx, cm.ID, cm.TrashUnitID); err != nil {
		return nil, err
	}
	return CommentPurged{CommentID: cm.ID, IssueID: cm.IssueID}, nil
}

// canTrashComment: the comment's author, or an Admin on its issue.
func canTrashComment(a access.Actor, orgID string, cm Comment) bool {
	return access.AdminOrOwner(a, access.Target{Kind: KindIssue, ID: cm.IssueID, OrgID: orgID}, cm.CreatedBy)
}

// ---- the timeline -----------------------------------------------------------

// Timeline entry kinds.
const (
	EntryComment = "comment"
	EntryEvent   = "event"
)

// TimelineEntry is one entry of an issue's timeline: a comment, or an
// activity row about the issue (an event).
type TimelineEntry struct {
	Kind       string    `json:"kind"`
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	ActorID    string    `json:"actorId"`
	ActorLabel string    `json:"actorLabel"`
	ActorKind  string    `json:"actorKind"`
	Client     string    `json:"client,omitempty"`
	// A comment's tree, and whether the reader may trash it.
	Body     json.RawMessage `json:"body,omitempty"`
	CanTrash bool            `json:"canTrash,omitempty"`
	// An event's command, action and changed fields.
	Command       string   `json:"command,omitempty"`
	Action        string   `json:"action,omitempty"`
	ChangedFields []string `json:"changedFields,omitempty"`
}

func commentEntry(cm Comment, a access.Actor, orgID string) TimelineEntry {
	return TimelineEntry{
		Kind: EntryComment, ID: cm.ID, At: cm.CreatedAt, ActorID: cm.CreatedBy, ActorLabel: cm.ActorLabel,
		ActorKind: cm.ActorKind, Client: cm.Client, Body: cm.Body, CanTrash: canTrashComment(a, orgID, cm),
	}
}

// TimelineCursor is the position after the last entry returned, in the
// list's order (Newest: newest first).
type TimelineCursor struct {
	At     time.Time `json:"a"`
	ID     string    `json:"i"`
	Newest bool      `json:"n,omitempty"`
}

// TimelineEvent is an activity row about the issue, as the event source
// reads it.
type TimelineEvent struct {
	ID            string
	At            time.Time
	ActorID       string
	ActorLabel    string
	ActorKind     string
	Client        string
	Command       string
	Action        string
	ChangedFields []string
}

// EventSource reads the issue's activity after the position, in the
// timeline's order, at most limit, without TimelineHiddenCommands; false when
// the viewer may not read it. The adapters give history's item activity
// reader, which applies the activity access rule (issues does not import
// history).
type EventSource func(ctx context.Context, after *TimelineCursor, newest bool, limit int) ([]TimelineEvent, bool, error)

// TimelineHiddenCommands are the commands whose activity rows are not
// events: the comments themselves show.
var TimelineHiddenCommands = []string{CmdAddComment, CmdTrashComment, CmdRestoreComment}

// Timeline is one page of an issue's timeline, oldest first (newest first
// when asked).
type Timeline struct {
	IssueID    string          `json:"issueId"`
	Entries    []TimelineEntry `json:"entries"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

// Page sizes of the timeline.
const (
	DefaultTimelineLimit = 50
	MaxTimelineLimit     = 200
)

func encodeTimelineCursor(c TimelineCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeTimelineCursor(s string) (*TimelineCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, badCursor()
	}
	var c TimelineCursor
	if json.Unmarshal(b, &c) != nil || !shared.IsUUIDv7(c.ID) || c.At.IsZero() {
		return nil, badCursor()
	}
	return &c, nil
}

// Timeline lists an issue's live comments merged with its activity events
// (from events), oldest first (newest first when newest is set, for a view
// that opens at the end and loads older entries on request),
// cursor-paginated; false when the issue is not readable.
func (r *Reader) Timeline(ctx context.Context, a access.Actor, orgID, issueID, cursor string, limit int, newest bool, events EventSource) (Timeline, bool, error) {
	after, err := decodeTimelineCursor(cursor)
	if err != nil {
		return Timeline{}, false, err
	}
	if after != nil && after.Newest != newest {
		return Timeline{}, false, badCursor()
	}
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(issueID) ||
		!access.CanRead(a, access.Target{Kind: KindIssue, ID: issueID, OrgID: orgID}) {
		return Timeline{}, false, nil
	}
	if _, ok, err := r.store.IssueByID(ctx, orgID, issueID); err != nil || !ok {
		return Timeline{}, false, err
	}
	if limit <= 0 {
		limit = DefaultTimelineLimit
	}
	limit = min(limit, MaxTimelineLimit)
	comments, err := r.store.Comments(ctx, orgID, issueID, after, newest, limit+1)
	if err != nil {
		return Timeline{}, false, err
	}
	evs, ok, err := events(ctx, after, newest, limit+1)
	if err != nil || !ok {
		return Timeline{}, false, err
	}
	entries := make([]TimelineEntry, 0, len(comments)+len(evs))
	for _, cm := range comments {
		entries = append(entries, commentEntry(cm, a, orgID))
	}
	for _, e := range evs {
		fields := e.ChangedFields
		if fields == nil {
			fields = []string{}
		}
		entries = append(entries, TimelineEntry{
			Kind: EntryEvent, ID: e.ID, At: e.At, ActorID: e.ActorID, ActorLabel: e.ActorLabel,
			ActorKind: e.ActorKind, Client: e.Client, Command: e.Command, Action: e.Action, ChangedFields: fields,
		})
	}
	slices.SortFunc(entries, func(x, y TimelineEntry) int {
		c := x.At.Compare(y.At)
		if c == 0 {
			c = strings.Compare(x.ID, y.ID)
		}
		if newest {
			c = -c
		}
		return c
	})
	out := Timeline{IssueID: issueID, Entries: entries}
	if len(entries) > limit {
		out.Entries = entries[:limit]
		last := entries[limit-1]
		out.NextCursor = encodeTimelineCursor(TimelineCursor{At: last.At, ID: last.ID, Newest: newest})
	}
	return out, true, nil
}

// CommentMarkdown is a comment's tree as canonical Markdown (AD-8).
func CommentMarkdown(body json.RawMessage) (string, error) { return shared.ToMarkdown(body) }
