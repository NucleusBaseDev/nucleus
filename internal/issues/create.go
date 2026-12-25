package issues

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// CreatePort is what creating an issue needs beside its project's lists.
type CreatePort interface {
	MemberLookup
	// SoloMode reports the organization mode within the issue transaction.
	SoloMode(ctx context.Context) (bool, error)
	UserTimeZone(ctx context.Context, userID string) (string, error)
	// IssueIDUsed reports whether any issue row, trashed included, has the id.
	IssueIDUsed(ctx context.Context, id string) (bool, error)
	// TakeNumber returns the project's next issue number and advances the
	// counter, so the number is never handed out again.
	TakeNumber(ctx context.Context, projectID string) (int64, error)
	// InsertIssue stores revision 0 and content_revision 0: the pipeline's
	// bump makes the first stored revision 1.
	InsertIssue(ctx context.Context, i Issue, description json.RawMessage) error
}

// ---- issues.CreateIssue -----------------------------------------------------

// CreateIssue creates an issue in a project with the next number and an
// optional description, as a tree or as Markdown (an empty one otherwise).
// It is idempotent by IssueID (AD-13): the same issue comes back with its
// key, and no second number is taken.
type CreateIssue struct {
	orgCmd
	IssueID   string `json:"issueId"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	StatusID  string `json:"statusId,omitempty"`
	TypeID    string `json:"typeId,omitempty"`
	// Status and Type name the status and type by name or id, instead of
	// StatusID and TypeID.
	Status      string          `json:"status,omitempty"`
	Type        string          `json:"type,omitempty"`
	Priority    string          `json:"priority,omitempty"` // "none" when empty
	Description json.RawMessage `json:"description,omitempty"`
	// Markdown is the description as Markdown, instead of Description.
	Markdown *string `json:"markdown,omitempty"`
	// Parent makes the new issue a sub-issue of an issue of the project,
	// named by key or id (FR-42), checked as issues.SetParent checks it.
	Parent string `json:"parent,omitempty"`
	// Today creates an issue assigned to the actor and due on their current calendar date.
	Today bool `json:"today,omitempty"`

	json shared.PreparedJSON
}

// Precompute validates a JSON description before the write transaction,
// so a slow parse holds no write lock.
func (c *CreateIssue) Precompute(ctx context.Context) {
	if c.Markdown == nil {
		c.json.Prepare(ctx, c.Description)
	}
}

func (c *CreateIssue) Action() string        { return CmdCreateIssue }
func (c *CreateIssue) Target() access.Target { return c.target(KindProject, c.ProjectID) }

// ChangesContent: a created issue's description is new, so it starts at
// content_revision 1.
func (c *CreateIssue) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func createIssue(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateIssue) (any, error) {
	title, err := c.check()
	if err != nil {
		return nil, err
	}
	p := port(tx)
	if i, exists, err := p.Issue(ctx, c.IssueID); err != nil {
		return nil, err
	} else if exists && i.ProjectID == c.ProjectID {
		return issueResult{i.ID}, nil
	}
	priority, description, err := c.fields()
	if err != nil {
		return nil, err
	}
	if used, err := p.IssueIDUsed(ctx, c.IssueID); err != nil {
		return nil, err
	} else if used {
		return nil, shared.IDTaken()
	}
	pr, err := liveProject(ctx, p, c.ProjectID)
	if err != nil {
		return nil, err
	}
	status, typeID, err := c.statusAndType(ctx, p, pr.ID)
	if err != nil {
		return nil, err
	}
	parentID, err := c.parentID(ctx, p, a, pr.ID)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if c.Markdown != nil {
		if description, err = fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, c.IssueID, nil, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	number, err := p.TakeNumber(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	t := now()
	i := Issue{
		ID: c.IssueID, ProjectID: pr.ID, Number: number, Title: title, StatusID: status.ID, TypeID: typeID,
		Priority: priority, ParentID: parentID, CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	if status.Category == CategoryDone {
		i.DoneAt = &t
	}
	if i.AssigneeID, i.DueDate, err = c.assign(ctx, p, a, t); err != nil {
		return nil, err
	}
	if err := checkContent(ctx, p, a, c.OrgID, i.ID, nil, description); err != nil {
		return nil, err
	}
	if err := insertOnTop(ctx, tx, i, description); err != nil {
		return nil, err
	}
	// The project's row changed too: its counter moved on.
	c.changed(KindIssue, i.ID)
	c.changed(KindProject, pr.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindIssue, ID: i.ID}, description)
	return contentResult{i.ID, &c.ContentWrites, warnings}, nil
}

// check refuses bad ids and returns the cleaned title: all that a repeated
// create is held to.
func (c *CreateIssue) check() (title string, err error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return "", err
	}
	if err := shared.CheckID("projectId", c.ProjectID); err != nil {
		return "", err
	}
	return cleanText(c.Title, MaxTitleLen, "title")
}

// fields checks what needs no storage, and returns the priority and the
// description given as a tree (the empty one without it).
func (c *CreateIssue) fields() (priority string, description json.RawMessage, err error) {
	switch {
	case c.StatusID != "" && c.Status != "":
		return "", nil, shared.Invalid("status", "give status or statusId, not both")
	case c.TypeID != "" && c.Type != "":
		return "", nil, shared.Invalid("type", "give type or typeId, not both")
	}
	priority = PriorityNone
	if c.Priority != "" {
		if priority, err = namedPriority(c.Priority); err != nil {
			return "", nil, err
		}
	}
	if shared.Absent(c.Description) {
		return priority, emptyDoc, nil
	}
	if c.Markdown != nil {
		return "", nil, bothDescriptions()
	}
	description, err = c.json.Canonical(c.Description)
	return priority, description, err
}

// statusAndType finds the new issue's status and type id in the project's
// lists, or their defaults.
func (c *CreateIssue) statusAndType(ctx context.Context, p CatalogLists, projectID string) (status Status, typeID string, err error) {
	statuses, err := p.Statuses(ctx, projectID)
	if err != nil {
		return Status{}, "", err
	}
	types, err := p.Types(ctx, projectID)
	if err != nil {
		return Status{}, "", err
	}
	if c.Status != "" {
		status, err = namedStatus(statuses, c.Status)
	} else {
		status, err = pickStatus(statuses, c.StatusID)
	}
	if err != nil {
		return Status{}, "", err
	}
	if c.Type != "" {
		typeID, err = namedType(types, c.Type)
	} else {
		typeID, err = pickType(types, c.TypeID)
	}
	return status, typeID, err
}

// parentID is the id of the parent the command names, "" for none.
func (c *CreateIssue) parentID(ctx context.Context, p ParentPort, a access.Actor, projectID string) (string, error) {
	ref := strings.TrimSpace(c.Parent)
	if ref == "" {
		return "", nil
	}
	parent, err := parentIssue(ctx, p, a, c.OrgID, projectID, ref)
	return parent.ID, err
}

// assign gives the new issue to its creator in solo mode, and when it is
// created for today, which also makes it due on the creator's date at t.
func (c *CreateIssue) assign(ctx context.Context, p CreatePort, a access.Actor, t time.Time) (assigneeID, dueDate string, err error) {
	solo, err := p.SoloMode(ctx)
	if err != nil {
		return "", "", err
	}
	// The creator is eligible only if they are a current project member.
	// This includes an agent's token owner, and excludes root.
	if (solo || c.Today) && !a.Root {
		members, err := p.ProjectMembers(ctx, c.ProjectID)
		if err != nil {
			return "", "", err
		}
		if slices.ContainsFunc(members, func(m Member) bool { return m.UserID == a.UserID }) {
			assigneeID = a.UserID
		}
	}
	if !c.Today {
		return assigneeID, "", nil
	}
	if assigneeID == "" {
		return "", "", shared.Invalid("assignee", "creator is not a project member")
	}
	zone, err := p.UserTimeZone(ctx, a.UserID)
	if err != nil {
		return "", "", err
	}
	dueDate, err = calendarDate(t, zone)
	return assigneeID, dueDate, err
}
