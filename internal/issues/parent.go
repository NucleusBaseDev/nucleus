package issues

import (
	"context"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// MaxDepth bounds the ancestor walk of the cycle check: a chain longer than
// any real hierarchy, so stored data with a loop can never hang a write.
const MaxDepth = 10000

// ParentPort is the storage of the tree of issues.
type ParentPort interface {
	IssueLookup
	KeyLookup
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
}

// ---- issues.SetParent -------------------------------------------------------

// SetParent makes an issue a sub-issue of another issue of its project, or
// a top-level issue again when both fields are empty (FR-42). It is
// a field command: last write wins (AD-12). A parent in another project is
// refused `validation` parent_project; the issue itself or one of its
// descendants `validation` cycle.
type SetParent struct {
	orgCmd
	IssueID  string `json:"issueId"`
	ParentID string `json:"parentId,omitempty"`
	// Parent names the parent by key (PREFIX-N) or id, instead of ParentID.
	Parent string `json:"parent,omitempty"`
}

func (c *SetParent) Action() string        { return CmdSetParent }
func (c *SetParent) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setParent(ctx context.Context, tx pipeline.Tx, a access.Actor, c *SetParent) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if c.ParentID != "" && c.Parent != "" {
		return nil, shared.Invalid("parent", "give parent or parentId, not both")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	var to *pipeline.FieldValue
	toID := ""
	if ref := strings.TrimSpace(c.ParentID + c.Parent); ref != "" {
		parent, err := parentIssue(ctx, p, a, c.OrgID, i.ProjectID, ref)
		if err != nil {
			return nil, err
		}
		if err := noCycle(ctx, p, i.ID, parent.ID); err != nil {
			return nil, err
		}
		to, toID = issueValue(parent), parent.ID
	}
	if toID == i.ParentID {
		return issueResult{i.ID}, nil
	}
	from, err := parentValue(ctx, p, i.ParentID)
	if err != nil {
		return nil, err
	}
	if err := p.SetParent(ctx, i.ID, toID); err != nil {
		return nil, err
	}
	c.RecordChange("parent", from, to)
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// issueValue is the issue as a recorded value of a field that names it.
func issueValue(i Issue) *pipeline.FieldValue {
	return &pipeline.FieldValue{Text: i.Title, Key: i.Key, ID: i.ID, Kind: KindIssue}
}

// parentValue is an issue's parent as a recorded value, nil for none. A parent
// in the trash has no title to read, so its value stays withheld.
func parentValue(ctx context.Context, p IssueLookup, id string) (*pipeline.FieldValue, error) {
	if id == "" {
		return nil, nil
	}
	parent, ok, err := p.Issue(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pipeline.FieldValue{Kind: KindIssue, Withheld: true}, nil
	}
	return issueValue(parent), nil
}

// parentIssue resolves a parent named by key or id: a live issue the actor
// can read (else `not_found`), in the project (else `validation`
// parent_project).
func parentIssue(ctx context.Context, p ParentPort, a access.Actor, orgID, projectID, ref string) (Issue, error) {
	id := ref
	if !shared.IsUUIDv7(ref) {
		found, ok, err := p.IssueIDByKey(ctx, strings.ToUpper(ref))
		if err != nil {
			return Issue{}, err
		}
		if !ok {
			return Issue{}, pipeline.Errorf(pipeline.CodeNotFound, "parent issue %s not found", ref).
				WithDetails(map[string]any{"reason": "parent"})
		}
		id = found
	}
	parent, ok, err := p.Issue(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	if !ok || !access.CanRead(a, access.Target{Kind: KindIssue, ID: id, OrgID: orgID}) {
		return Issue{}, shared.NotFound("parent issue").
			WithDetails(map[string]any{"reason": "parent"})
	}
	if parent.ProjectID != projectID {
		return Issue{}, shared.Invalid("parent_project", "the parent must be an issue of the same project")
	}
	return parent, nil
}

// noCycle refuses a parent that is the issue itself or one of its
// descendants: walking up from the parent must never meet the issue.
func noCycle(ctx context.Context, p ParentPort, issueID, parentID string) error {
	at := parentID
	for n := 0; at != "" && n < MaxDepth; n++ {
		if at == issueID {
			return shared.Invalid("cycle", "an issue cannot be its own parent or the parent of one of its ancestors")
		}
		next, ok, err := p.ParentOf(ctx, at)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		at = next
	}
	if at != "" {
		return shared.Invalid("cycle", "the parent's chain of parents is too deep")
	}
	return nil
}
