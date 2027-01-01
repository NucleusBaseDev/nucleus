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

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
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
	// commands of FR-41.
	CmdSetAssignee  = "issues.SetAssignee"
	CmdChangeLabels = "issues.ChangeLabels"
	CmdSetDueDate   = "issues.SetDueDate"
	// CmdSetParent makes an issue a sub-issue of another issue of its
	// project, or a top-level issue again (FR-42).
	CmdSetParent = "issues.SetParent"
	// CmdClaimIssue and CmdReleaseIssue say who is working on an issue.
	CmdClaimIssue   = "issues.ClaimIssue"
	CmdReleaseIssue = "issues.ReleaseIssue"
	// CmdSetChoicesDone says that the choices in a description are final.
	CmdSetChoicesDone = "issues.SetChoicesDone"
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

// Issue priorities. The schema's CHECK allows exactly these.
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
	// WaitsForPerson says that an issue in this status waits for a person, who
	// finds it on Today. It is off until an admin turns it on.
	WaitsForPerson bool `json:"waitsForPerson"`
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
	// AssigneeDeactivated is filled by reads only: the assignee's account is
	// deactivated.
	AssigneeDeactivated bool `json:"assigneeDeactivated,omitempty"`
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
	// Claim says who is working on the issue, null when nobody claimed it.
	Claim *Claim `json:"claim"`
	// Criteria counts the description's acceptance criteria. It is left out
	// where nobody counted them, which doesn't say that there are none.
	Criteria *Criteria `json:"criteria,omitempty"`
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
	// ChoicesDone says who finished choosing in the description's choice
	// lists, nil for nobody.
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

// PortIssues is the pipeline.Tx.Port key of Port.
const PortIssues = "issues.file"

// Port is the issues module's storage on one org file, bound to one write
// transaction. Every read skips trashed rows unless it says otherwise.
//
// It only joins the interfaces of the topics, each defined beside its
// commands. Helpers take the one they need. A new topic doesn't extend Port:
// it defines its own interface and gets it from the transaction by
// PortIssues, as rankPort does.
type Port interface {
	ProjectPort
	CatalogPort
	IssueLookup
	CreatePort
	FieldPort
	ParentPort
	DescriptionPort
	MarkdownPort
	CommentPort
	AttributePort
	TrashPort
	RevisionPort
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found. Trashed rows, and rows under a trashed workspace, are not found.
type Store interface {
	OrderStore
	TodayStore
	DeactivatedStore
	CriteriaStore
	DoneStore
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
	// IssueTrashed is the trash unit that holds the project's issue with the
	// number, or "" when it isn't in the trash.
	IssueTrashed(ctx context.Context, orgID, projectID string, number int64) (unitID string, err error)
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
