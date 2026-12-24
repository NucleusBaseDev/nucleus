// Package issues owns projects and their issues (CAP-10, CAP-11 basics):
// projects with an immutable key prefix and their default statuses and
// types, and issues with a PREFIX-N key, a status, a type and a
// description tree.
//
// Every write is a command registered in init and run by pipeline.Dispatch;
// revision bumps and the strict description check run as the pipeline's
// revision steps for the "project" and "issue" kinds (AD-10). Storage is
// reached only through the ports below, implemented in store/sqlite. Reads
// go through Reader, which authorizes with access. The module never imports
// org or kb: the workspace is read through these ports.
package issues

import (
	"context"
	"encoding/json"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/files"
)

// Command names (AD-18 `/api/v1/cmd/<module>.<Command>`).
const (
	CmdCreateProject     = "issues.CreateProject"
	CmdCreateIssue       = "issues.CreateIssue"
	CmdCreateIssues      = "issues.CreateIssues"
	CmdSetStatus         = "issues.SetStatus"
	CmdSetType           = "issues.SetType"
	CmdSetPriority       = "issues.SetPriority"
	CmdSetTitle          = "issues.SetTitle"
	CmdUpdateDescription = "issues.UpdateDescription"
	// CmdSetAssignee, CmdChangeLabels and CmdSetDueDate are the field
	// commands of FR-41 (BEN-40, BEN-41, BEN-42).
	CmdSetAssignee  = "issues.SetAssignee"
	CmdChangeLabels = "issues.ChangeLabels"
	CmdSetDueDate   = "issues.SetDueDate"
	// CmdSetParent makes an issue a sub-issue of another issue of its
	// project, or a top-level issue again (FR-42, BEN-43).
	CmdSetParent = "issues.SetParent"
	// CmdUpdateDescriptionSection and CmdCheckCriteria edit one section of a
	// description, and tick task items, without resending the rest.
	CmdUpdateDescriptionSection = "issues.UpdateDescriptionSection"
	CmdCheckCriteria            = "issues.CheckCriteria"
)

// Item kinds (pipeline.ItemRef.Kind, access.Target.Kind).
const (
	KindProject = "project"
	KindIssue   = "issue"
)

// Status categories, in display order.
const (
	CategoryBacklog   = "backlog"
	CategoryUnstarted = "unstarted"
	CategoryStarted   = "started"
	CategoryDone      = "done"
)

// Categories lists the status categories in display order.
var Categories = []string{CategoryBacklog, CategoryUnstarted, CategoryStarted, CategoryDone}

// Issue priorities (BEN-20). The schema's CHECK allows exactly these.
const (
	PriorityNone   = "none"
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
	PriorityUrgent = "urgent"
)

// Priorities lists the priorities from lowest to highest.
var Priorities = []string{PriorityNone, PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent}

// Limits.
const (
	MaxProjectNameLen = 200
	MaxTitleLen       = 50
	// MaxContentBytes caps an issue description's canonical tree.
	MaxContentBytes = 2 << 20
	// MaxBatch is the most issues one CreateIssues makes.
	MaxBatch = 100
	// MaxClientIDLen caps a bulk item's client id, in characters.
	MaxClientIDLen = 200
)

// Project is a project row. KeyPrefix never changes after creation, and
// NextNumber only ever grows (AD-13).
type Project struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Name        string    `json:"name"`
	KeyPrefix   string    `json:"keyPrefix"`
	NextNumber  int64     `json:"-"`
	Revision    int64     `json:"revision"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	// OpenCount is the number of issues not in a done-category status (reads only).
	OpenCount int64 `json:"openCount"`
}

// Status is one of a project's statuses.
type Status struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Rank      string `json:"rank"`
}

// IssueType is one of a project's issue types.
type IssueType struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Rank      string `json:"rank"`
}

// Issue is an issue row without its description. Key is PREFIX-N, display
// only: the id is the identity (AD-13).
type Issue struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Number    int64  `json:"number"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	StatusID  string `json:"statusId"`
	TypeID    string `json:"typeId"`
	Priority  string `json:"priority"`
	// AssigneeID is a user id, "" when unassigned. AssigneeName is filled by
	// reads only: the assignee's username, even after they left the project.
	AssigneeID   string `json:"assigneeId"`
	AssigneeName string `json:"assigneeName,omitempty"`
	// LabelIDs are the project labels the issue carries, by label name.
	LabelIDs []string `json:"labelIds"`
	// DueDate is a calendar date, YYYY-MM-DD, "" when none.
	DueDate string `json:"dueDate"`
	// Rank is the issue's place in the project's order by hand, compared as
	// text (AD-12, issues.Reorder).
	Rank string `json:"rank"`
	// ParentID is the issue's parent, another issue of its project; "" for
	// a top-level issue (FR-42).
	ParentID string `json:"parentId"`
	// Custom holds the issue's custom attribute values by attribute name
	// (FR-49): a string, or a number for a number attribute; a user
	// attribute holds the user id. CustomByID is the same by attribute id.
	Custom          map[string]any             `json:"custom"`
	CustomByID      map[string]json.RawMessage `json:"-"`
	Revision        int64                      `json:"revision"`
	ContentRevision int64                      `json:"contentRevision"`
	CreatedBy       string                     `json:"createdBy"`
	CreatedAt       time.Time                  `json:"createdAt"`
	UpdatedAt       time.Time                  `json:"updatedAt"`
	StatusChangedAt *time.Time                 `json:"statusChangedAt"`
	DoneAt          *time.Time                 `json:"doneAt"`
}

// Member is a user who may be assigned a project's issues: someone holding a
// role on its organization, its workspace or the project itself; never root
// and never a deactivated account.
type Member struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
}

// IssueSummary is an issue as a parent or sub-issue list shows it.
type IssueSummary struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	StatusID string `json:"statusId"`
}

// Summary is the issue's IssueSummary.
func (i Issue) Summary() IssueSummary {
	return IssueSummary{ID: i.ID, Key: i.Key, Title: i.Title, StatusID: i.StatusID}
}

// IssueDetail is an issue with its description: a canonical internal/doc
// tree.
type IssueDetail struct {
	Issue
	Description json.RawMessage `json:"description"`
}

// PortIssues is the pipeline.Tx.Port key of Port.
const PortIssues = "issues.file"

// Port is the issues module's storage on one org file, bound to one write
// transaction. Every read skips trashed rows unless it says otherwise.
type Port interface {
	// SoloMode reports the organization mode within the issue transaction.
	SoloMode(ctx context.Context) (bool, error)
	UserTimeZone(ctx context.Context, userID string) (string, error)
	// WorkspaceLive reports whether the workspace exists and is not trashed.
	WorkspaceLive(ctx context.Context, workspaceID string) (bool, error)
	// Project reads a live project (its workspace live too).
	Project(ctx context.Context, id string) (Project, bool, error)
	// ProjectIDUsed reports whether any project row, trashed included, has the id.
	ProjectIDUsed(ctx context.Context, id string) (bool, error)
	// PrefixTaken reports whether any project of the org, trashed included,
	// has the prefix.
	PrefixTaken(ctx context.Context, prefix string) (bool, error)
	// InsertProject stores the project at revision 0 with next_number 1, and
	// its statuses and types. A prefix clash on the unique index is
	// `conflict` prefix_taken.
	InsertProject(ctx context.Context, p Project, statuses []Status, types []IssueType) error
	Statuses(ctx context.Context, projectID string) ([]Status, error)
	Types(ctx context.Context, projectID string) ([]IssueType, error)
	// Labels lists the project's labels by name.
	Labels(ctx context.Context, projectID string) ([]Label, error)
	InsertStatus(ctx context.Context, s Status) error
	InsertType(ctx context.Context, t IssueType) error
	InsertLabel(ctx context.Context, l Label, by string, at time.Time) error
	// CatalogIDUsed reports whether any status, type or label row (by kind)
	// has the id, in any project.
	CatalogIDUsed(ctx context.Context, kind, id string) (bool, error)
	RenameCatalog(ctx context.Context, kind, id, name string) error
	// SetCatalogOrder stores the order of the given status or type ids.
	SetCatalogOrder(ctx context.Context, kind string, ids []string) error
	// CatalogUseCount counts the issues, trashed ones included, using the
	// status or type.
	CatalogUseCount(ctx context.Context, kind, id string) (int, error)
	DeleteCatalog(ctx context.Context, kind, id string) error
	// TakeNumber returns the project's next issue number and advances the
	// counter, so the number is never handed out again.
	TakeNumber(ctx context.Context, projectID string) (int64, error)
	// Issue reads a live issue (its project live too).
	Issue(ctx context.Context, id string) (Issue, bool, error)
	// IssueIDUsed reports whether any issue row, trashed included, has the id.
	IssueIDUsed(ctx context.Context, id string) (bool, error)
	// InsertIssue stores revision 0 and content_revision 0: the pipeline's
	// bump makes the first stored revision 1.
	InsertIssue(ctx context.Context, i Issue, description json.RawMessage) error
	Description(ctx context.Context, id string) (json.RawMessage, int64, bool, error)
	SetTitle(ctx context.Context, id, title string) error
	// SetStatus sets the status; statusChangedAt and doneAt are stored as
	// given (nil clears them).
	SetStatus(ctx context.Context, id, statusID string, statusChangedAt, doneAt *time.Time) error
	SetType(ctx context.Context, id, typeID string) error
	SetPriority(ctx context.Context, id, priority string) error
	// SetAssignee stores the assignee's user id ("" clears it).
	SetAssignee(ctx context.Context, id, userID string) error
	// SetLabels adds and removes label ids on the issue.
	SetLabels(ctx context.Context, id string, add, remove []string) error
	// SetDueDate stores a YYYY-MM-DD date ("" clears it).
	SetDueDate(ctx context.Context, id, date string) error
	// ProjectMembers lists the live project's members by username (a read
	// of instance.db).
	ProjectMembers(ctx context.Context, projectID string) ([]Member, error)
	// SetParent stores the issue's parent id ("" clears it).
	SetParent(ctx context.Context, id, parentID string) error
	// ParentOf reads an issue's parent id, trashed rows included ("" for
	// none); false when the issue has no row.
	ParentOf(ctx context.Context, id string) (string, bool, error)
	// LiveChildren lists the issue's live sub-issues by number.
	LiveChildren(ctx context.Context, id string) ([]Issue, error)
	// Descendants lists the issue's live sub-issues at every depth, parents
	// before their children.
	Descendants(ctx context.Context, id string) ([]Issue, error)
	SetDescription(ctx context.Context, id string, content json.RawMessage) error
	// IssueIDByKey finds the live issue with the PREFIX-N key.
	IssueIDByKey(ctx context.Context, key string) (string, bool, error)
	// StampTrash sets trash_unit_id on the issue.
	StampTrash(ctx context.Context, id, unitID string) error
	// StampProjectTrash sets trash_unit_id on the live project; its issues
	// are hidden through the project (BEN-39).
	StampProjectTrash(ctx context.Context, id, unitID string) error
	// PageIDByPath finds the live page at a slash-separated path of names:
	// from the workspace's Home, or starting with a workspace's name.
	PageIDByPath(ctx context.Context, workspaceID, path string) (string, bool, error)
	// SectionPageContent reads a live page, its workspace live with the KB
	// enabled, for a section link by heading.
	SectionPageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error)
	// RefPort reads uploaded files and what refers to them, for the
	// write-time file reference check and Markdown attachments (AD-20).
	files.RefPort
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
	// AttributeDefs lists every custom attribute definition of the org, in
	// creation order.
	AttributeDefs(ctx context.Context) ([]AttributeDef, error)
	// AttributeIDUsed reports whether any definition ever had the id.
	AttributeIDUsed(ctx context.Context, id string) (bool, error)
	InsertAttributeDef(ctx context.Context, d AttributeDef) error
	RenameAttributeDef(ctx context.Context, id, name string) error
	// SetAttributeDefOptions stores a select attribute's options and
	// deletes the values no longer among them.
	SetAttributeDefOptions(ctx context.Context, id string, options []string) error
	// DeleteAttributeDef deletes the definition and every value of it.
	DeleteAttributeDef(ctx context.Context, id string) error
	// SetIssueAttribute stores an issue's value of an attribute (nil
	// deletes it).
	SetIssueAttribute(ctx context.Context, issueID, attrID string, value json.RawMessage) error
	// Bump increments revision (and content_revision when content is true)
	// and sets updated_at.
	Bump(ctx context.Context, kind, id string, content bool, at time.Time) error
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found. Trashed rows, and rows under a trashed workspace, are not found.
type Store interface {
	// Workspaces lists live workspaces of the organization.
	Workspaces(ctx context.Context, orgID string) ([]TodayWorkspace, error)
	// DoneToday counts the actor's live issues completed within the local day.
	DoneToday(ctx context.Context, orgID, projectID, userID string, start, end time.Time) (int, error)
	// Projects lists the workspace's projects in creation order (created_at,
	// then id), after the project `after` ("" for the start), at most limit.
	Projects(ctx context.Context, orgID, workspaceID, after string, limit int) ([]Project, error)
	// WorkspaceLive reports whether the workspace exists and is not trashed.
	WorkspaceLive(ctx context.Context, orgID, workspaceID string) (bool, error)
	Project(ctx context.Context, orgID, projectID string) (Project, bool, error)
	ProjectByPrefix(ctx context.Context, orgID, prefix string) (Project, bool, error)
	Statuses(ctx context.Context, orgID, projectID string) ([]Status, error)
	Types(ctx context.Context, orgID, projectID string) ([]IssueType, error)
	Labels(ctx context.Context, orgID, projectID string) ([]Label, error)
	// Issues lists the project's issues that pass the filter, in its sort
	// order (ties by number descending), after the filter's After issue, at
	// most limit.
	// Issues also returns each issue's sort key (an int64 or a string), for
	// the cursor that continues after it.
	Issues(ctx context.Context, orgID, projectID string, f IssueFilter, limit int) ([]Issue, []any, error)
	// IssueGroups counts the issues that pass the filter (After ignored) per
	// value of the group field (GroupStatus .. GroupLabel): "" for no
	// assignee or no label; an issue counts once for each of its labels.
	IssueGroups(ctx context.Context, orgID, projectID string, f IssueFilter, group string) (map[string]int, error)
	// IssueTrashed reports whether the project's issue with the number is
	// in the trash.
	IssueTrashed(ctx context.Context, orgID, projectID string, number int64) (bool, error)
	// IssueByNumber reads one issue with its description.
	IssueByNumber(ctx context.Context, orgID, projectID string, number int64) (IssueDetail, bool, error)
	// ProjectMembers lists the members of the project (in the workspace) by
	// username: see Member.
	ProjectMembers(ctx context.Context, orgID, workspaceID, projectID string) ([]Member, error)
	// Usernames maps user ids to usernames, deactivated accounts included.
	Usernames(ctx context.Context, ids []string) (map[string]string, error)
	// IssueByID reads one live issue without its description.
	IssueByID(ctx context.Context, orgID, issueID string) (Issue, bool, error)
	// IssueSummaries reads the live issues among ids, by id.
	IssueSummaries(ctx context.Context, orgID string, ids []string) ([]IssueSummary, error)
	// SubIssues lists the issue's live sub-issues by number.
	SubIssues(ctx context.Context, orgID, issueID string) ([]Issue, error)
	// AttributeDefs lists every custom attribute definition of the org, in
	// creation order.
	AttributeDefs(ctx context.Context, orgID string) ([]AttributeDef, error)
	// Timeline lists the issue's live comments and its activity rows (the
	// comment commands' own excepted) ordered by (at, id), descending when
	// Comments lists the issue's live comments by (created_at, id) after the
	// position, ascending (descending when newest), at most limit.
	Comments(ctx context.Context, orgID, issueID string, after *TimelineCursor, newest bool, limit int) ([]Comment, error)
}
