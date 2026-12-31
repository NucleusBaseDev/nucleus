package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetTitle --------------------------------------------------------

// SetTitle is a field command: last write wins (AD-12).
type SetTitle struct {
	orgCmd
	IssueID string `json:"issueId"`
	Title   string `json:"title"`
}

func (c *SetTitle) Action() string        { return CmdSetTitle }
func (c *SetTitle) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setTitle(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetTitle) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	title, err := cleanText(c.Title, MaxTitleLen, "title")
	if err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if i.Title == title {
		return issueResult{i.ID}, nil
	}
	if err := p.SetTitle(ctx, i.ID, title); err != nil {
		return nil, err
	}
	c.RecordChange("title", pipeline.TextValue(i.Title), pipeline.TextValue(title))
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}
