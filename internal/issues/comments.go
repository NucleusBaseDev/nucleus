package issues

import (
	"context"
	"encoding/json"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Comments (FR-48, AD-32): an issue's comments are append-only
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

// CommentPort is the storage of comments.
type CommentPort interface {
	IssueLookup
	// Comment reads a live comment (not trashed).
	Comment(ctx context.Context, id string) (Comment, bool, error)
	// CommentIDUsed reports whether any comment row, trashed included, has the id.
	CommentIDUsed(ctx context.Context, id string) (bool, error)
	InsertComment(ctx context.Context, c Comment) error
	// TrashComment inserts the trash unit (root kind comment, original
	// parent the issue) and stamps the comment with it.
	TrashComment(ctx context.Context, id, issueID string, u CommentTrash) error
	// AnyComment is a comment, live or in the trash (TrashUnitID set).
	AnyComment(ctx context.Context, id string) (Comment, bool, error)
	// RestoreComment takes the comment out of its trash unit and deletes the unit.
	RestoreComment(ctx context.Context, id, unitID string) error
	// PurgeComment deletes the trashed comment and its trash unit.
	PurgeComment(ctx context.Context, id, unitID string) error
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

	json shared.PreparedJSON
}

func (c *AddComment) Action() string { return CmdAddComment }

// Precompute validates a JSON comment before the write transaction.
func (c *AddComment) Precompute(ctx context.Context) {
	if c.Markdown != nil || shared.Absent(c.Content) {
		return
	}
	c.json.Done = true
	release, err := doc.AcquireValidation(ctx, len(c.Content))
	if err != nil {
		c.json.Err = err
		return
	}
	defer release()
	c.json.Tree, c.json.Err = commentTree(c.Content)
}

func (c *AddComment) NeedsPreparation() bool { return c.Markdown != nil }
func (c *AddComment) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

// commentTree is shared.CanonicalContent with the comment's size cap.
func commentTree(raw json.RawMessage) (json.RawMessage, error) {
	b, err := shared.CanonicalContent(raw, shared.MaxContentBytes)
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
	body, err := c.body(ctx, p, a, i)
	if err != nil {
		return nil, err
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

// body is the comment's canonical tree, from Content or Markdown.
func (c *AddComment) body(ctx context.Context, p interface {
	ProjectLookup
	MarkdownPort
}, a access.Actor, i Issue) (json.RawMessage, error) {
	if c.Markdown == nil {
		if !c.json.Done {
			c.Precompute(ctx)
		}
		return c.json.Tree, c.json.Err
	}
	pr, err := liveProject(ctx, p, i.ProjectID)
	if err != nil {
		return nil, err
	}
	var warnings []string
	body, err := fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, i.ID, nil, *c.Markdown, &warnings)
	if err != nil {
		return nil, err
	}
	return capComment(body)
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
func issueRevision(ctx context.Context, p CommentPort, commentID, issueID string) (int64, error) {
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
func trashedComment(ctx context.Context, p CommentPort, a access.Actor, orgID, issueID, commentID string) (Comment, error) {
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
