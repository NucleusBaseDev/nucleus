package issues

import (
	"context"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ProjectLookup reads a live project (its workspace live too).
type ProjectLookup interface {
	Project(ctx context.Context, id string) (Project, bool, error)
}

func liveProject(ctx context.Context, p ProjectLookup, id string) (Project, error) {
	pr, ok, err := p.Project(ctx, id)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, shared.NotFound(KindProject)
	}
	return pr, nil
}

// ProjectPort is the storage of project rows.
type ProjectPort interface {
	ProjectLookup
	// WorkspaceLive reports whether the workspace exists and is not trashed.
	WorkspaceLive(ctx context.Context, workspaceID string) (bool, error)
	// ProjectIDUsed reports whether any project row, trashed included, has the id.
	ProjectIDUsed(ctx context.Context, id string) (bool, error)
	// PrefixTaken reports whether any project of the org, trashed included,
	// has the prefix.
	PrefixTaken(ctx context.Context, prefix string) (bool, error)
	// InsertProject stores the project at revision 0 with next_number 1, and
	// its statuses and types. A prefix clash on the unique index is
	// `conflict` prefix_taken.
	InsertProject(ctx context.Context, p Project, statuses []Status, types []IssueType) error
}

// DefaultStatuses and DefaultTypes are what every new project gets.
var (
	DefaultStatuses = []struct{ Name, Category string }{
		{"Backlog", CategoryBacklog},
		{"Todo", CategoryUnstarted},
		{"In progress", CategoryStarted},
		{"Review", CategoryStarted},
		{"Done", CategoryDone},
	}
	DefaultTypes = []string{"Task", "Bug", "Feature"}
)

// rank is the i-th default fractional-index rank (AD-12).
func rank(i int) string { return fmt.Sprintf("a%d", i) }

// rankKey is the stored order of the i-th status or type: fixed width, so
// it sorts as text. (rank, the older form, still names derived ids.)
func rankKey(i int) string { return fmt.Sprintf("r%04d", i) }

// ---- issues.CreateProject ---------------------------------------------------

// CreateProject creates a project in a workspace with an immutable key
// prefix, unique in the org, plus the default statuses and types. It is
// idempotent by ProjectID (AD-13).
type CreateProject struct {
	orgCmd
	ProjectID   string `json:"projectId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	KeyPrefix   string `json:"keyPrefix"`
}

func (c *CreateProject) Action() string        { return CmdCreateProject }
func (c *CreateProject) Target() access.Target { return c.target("workspace", c.WorkspaceID) }

// ProjectResult is issues.CreateProject's result: the project with its
// statuses and types.
type ProjectResult struct {
	Project
	Statuses []Status    `json:"statuses"`
	Types    []IssueType `json:"types"`
	Labels   []Label     `json:"labels"`
}

type projectResult struct{ id string }

func (r projectResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	p := port(tx)
	pr, err := liveProject(ctx, p, r.id)
	if err != nil {
		return nil, err
	}
	st, err := p.Statuses(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	ty, err := p.Types(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	lb, err := p.Labels(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	return ProjectResult{Project: pr, Statuses: st, Types: ty, Labels: lb}, nil
}

func createProject(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateProject) (any, error) {
	if err := shared.CheckID("projectId", c.ProjectID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("workspaceId", c.WorkspaceID); err != nil {
		return nil, err
	}
	name, err := cleanText(c.Name, MaxProjectNameLen, "name")
	if err != nil {
		return nil, err
	}
	if !ValidPrefix(c.KeyPrefix) {
		return nil, shared.Invalid("prefix_invalid", "keyPrefix must be 2–10 characters of A–Z and 0–9, starting with a letter")
	}
	p := port(tx)
	if pr, exists, err := p.Project(ctx, c.ProjectID); err != nil {
		return nil, err
	} else if exists && pr.WorkspaceID == c.WorkspaceID && pr.KeyPrefix == c.KeyPrefix && pr.Name == name {
		return projectResult{pr.ID}, nil
	}
	if used, err := p.ProjectIDUsed(ctx, c.ProjectID); err != nil {
		return nil, err
	} else if used {
		return nil, shared.IDTaken()
	}
	if live, err := p.WorkspaceLive(ctx, c.WorkspaceID); err != nil {
		return nil, err
	} else if !live {
		return nil, shared.NotFound("workspace")
	}
	if taken, err := p.PrefixTaken(ctx, c.KeyPrefix); err != nil {
		return nil, err
	} else if taken {
		return nil, shared.Conflict("prefix_taken", "the key prefix %s is already used in this organization", c.KeyPrefix)
	}
	t := now()
	pr := Project{
		ID: c.ProjectID, WorkspaceID: c.WorkspaceID, Name: name, KeyPrefix: c.KeyPrefix,
		CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	statuses, types, err := fromTemplates(ctx, tx, pr)
	if err != nil {
		return nil, err
	}
	if err := p.InsertProject(ctx, pr, statuses, types); err != nil {
		return nil, err
	}
	c.changed(KindProject, pr.ID)
	return projectResult{pr.ID}, nil
}

// fromTemplates is a new project's statuses and types. The project copies
// the templates in effect for its workspace and owns the copies (FR-16): a
// later template change leaves it alone.
func fromTemplates(ctx context.Context, tx pipeline.Tx, pr Project) ([]Status, []IssueType, error) {
	at := settings.Scope{OrgID: tx.File().OrgID, WorkspaceID: pr.WorkspaceID}
	st, err := settings.ResolveTx(ctx, tx, settings.KeyStatusTemplate, at)
	if err != nil {
		return nil, nil, err
	}
	tt, err := settings.ResolveTx(ctx, tx, settings.KeyTypeTemplate, at)
	if err != nil {
		return nil, nil, err
	}
	stTemplate, err := settings.DecodeStatusTemplate(st.Value)
	if err != nil {
		return nil, nil, err
	}
	ttTemplate, err := settings.DecodeTypeTemplate(tt.Value)
	if err != nil {
		return nil, nil, err
	}
	statuses := make([]Status, len(stTemplate))
	for i, s := range stTemplate {
		statuses[i] = Status{ID: derivedID(pr.ID, "status/"+rank(i)), ProjectID: pr.ID, Name: s.Name, Category: s.Category, Rank: rankKey(i)}
	}
	types := make([]IssueType, len(ttTemplate))
	for i, n := range ttTemplate {
		types[i] = IssueType{ID: derivedID(pr.ID, "type/"+rank(i)), ProjectID: pr.ID, Name: n.Name, Rank: rankKey(i)}
	}
	return statuses, types, nil
}
