package issues

import (
	"context"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetPriority -----------------------------------------------------

// SetPriority sets an issue's priority. It is a field command: last
// write wins (AD-12).
type SetPriority struct {
	orgCmd
	IssueID  string `json:"issueId"`
	Priority string `json:"priority"`
}

func (c *SetPriority) Action() string        { return CmdSetPriority }
func (c *SetPriority) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setPriority(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetPriority) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	to, err := namedPriority(c.Priority)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if to == i.Priority {
		return issueResult{i.ID}, nil
	}
	if err := p.SetPriority(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.RecordChange("priority", pipeline.TextValue(i.Priority), pipeline.TextValue(to))
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// namedPriority is the priority named ref, compared as sameName does;
// `validation` listing the valid ones otherwise.
func namedPriority(ref string) (string, error) {
	for _, v := range Priorities {
		if sameName(ref, v) {
			return v, nil
		}
	}
	return "", shared.Invalid("priority", "priority %q is not one of %s", ref, strings.Join(Priorities, ", ")).
		WithDetails(map[string]any{"reason": "priority", "valid": Priorities})
}
