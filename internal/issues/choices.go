package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	pipeline.Register(CmdSetChoicesDone, access.RoleEditor, setChoicesDone)
}

// ---- issues.SetChoicesDone --------------------------------------------------

// SetChoicesDone marks the choices in a description's choice lists as done, in
// place of an earlier mark, or takes the mark away, as kb.SetChoicesDone does
// for a page.
type SetChoicesDone struct {
	orgCmd
	IssueID string `json:"issueId"`
	Done    bool   `json:"done"`
	// SeenRevision is the contentRevision whose choices the caller saw: marking
	// those of another one is refused. Left out, they are marked as they are.
	SeenRevision *int64 `json:"seenRevision,omitempty"`
}

func (c *SetChoicesDone) Action() string                  { return CmdSetChoicesDone }
func (c *SetChoicesDone) Target() access.Target           { return c.target(KindIssue, c.IssueID) }
func (c *SetChoicesDone) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }

func setChoicesDone(ctx context.Context, tx pipeline.Tx, a access.Actor, c *SetChoicesDone) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	content, rev, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	if err := shared.CheckChoicesSeen(c.Done, c.SeenRevision, rev); err != nil {
		return nil, err
	}
	change, err := shared.MarkChoices(ctx, tx.Port(PortIssues).(pipeline.ChoicesPort), i.ID, content, c.Done,
		func(digest string) pipeline.ChoicesDone { return pipeline.NewChoicesDone(a, now(), digest) })
	if err != nil {
		return nil, err
	}
	if change.Changed() {
		change.Record(&c.FieldChanges)
		c.changed(KindIssue, i.ID)
	}
	return choicesResult{i.ID, change.To}, nil
}

// IssueChoices is the result of issues.SetChoicesDone: the issue's row and its
// mark, nil for none.
type IssueChoices struct {
	Issue
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

type choicesResult struct {
	id   string
	mark *pipeline.ChoicesDone
}

func (r choicesResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	i, err := liveIssue(ctx, port(tx), r.id)
	return IssueChoices{Issue: i, ChoicesDone: r.mark}, err
}
