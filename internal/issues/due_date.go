package issues

import (
	"context"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetDueDate ------------------------------------------------------

// SetDueDate sets an issue's due date, a calendar date YYYY-MM-DD with no
// time or zone, or clears it with "". It is a field command: last
// write wins (AD-12).
type SetDueDate struct {
	orgCmd
	IssueID string `json:"issueId"`
	DueDate string `json:"dueDate"`
}

func (c *SetDueDate) Action() string        { return CmdSetDueDate }
func (c *SetDueDate) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setDueDate(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetDueDate) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	date := strings.TrimSpace(c.DueDate)
	if date != "" && !ValidDate(date) {
		return nil, shared.Invalid("due_date", "dueDate %q is not a calendar date YYYY-MM-DD", c.DueDate)
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if date == i.DueDate {
		return issueResult{i.ID}, nil
	}
	if err := p.SetDueDate(ctx, i.ID, date); err != nil {
		return nil, err
	}
	c.RecordChange("dueDate", pipeline.TextValue(i.DueDate), pipeline.TextValue(date))
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// ValidDate reports whether s is a real calendar date written YYYY-MM-DD.
func ValidDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Format(time.DateOnly) == s
}
