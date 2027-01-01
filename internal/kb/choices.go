package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	pipeline.Register(CmdSetChoicesDone, access.RoleEditor, setChoicesDone)
}

// ---- kb.SetChoicesDone ------------------------------------------------------

// SetChoicesDone marks the choices in a page's choice lists as done, in place
// of an earlier mark, or takes the mark away. Whoever may tick an option may
// mark, users and agents alike. It leaves the content alone and makes no
// version: a restore never brings a mark back.
type SetChoicesDone struct {
	orgCmd
	PageID string `json:"pageId"`
	Done   bool   `json:"done"`
	// SeenRevision is the contentRevision whose choices the caller saw: marking
	// those of another one is refused. Left out, they are marked as they are.
	SeenRevision *int64 `json:"seenRevision,omitempty"`
}

func (c *SetChoicesDone) Action() string                  { return CmdSetChoicesDone }
func (c *SetChoicesDone) Target() access.Target           { return c.target(KindPage, c.PageID) }
func (c *SetChoicesDone) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }

func setChoicesDone(ctx context.Context, tx pipeline.Tx, a access.Actor, c *SetChoicesDone) (any, error) {
	if err := shared.CheckID("pageId", c.PageID); err != nil {
		return nil, err
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	content, rev, _, err := p.PageContent(ctx, pg.ID)
	if err != nil {
		return nil, err
	}
	if err := shared.CheckChoicesSeen(c.Done, c.SeenRevision, rev); err != nil {
		return nil, err
	}
	change, err := shared.MarkChoices(ctx, tx.Port(PortKB).(pipeline.ChoicesPort), pg.ID, content, c.Done,
		func(digest string) pipeline.ChoicesDone { return pipeline.NewChoicesDone(a, now(), digest) })
	if err != nil {
		return nil, err
	}
	if change.Changed() {
		change.Record(&c.FieldChanges)
		c.changed(KindPage, pg.ID)
	}
	return choicesResult{itemResult{KindPage, pg.ID}, change.To}, nil
}

// PageChoices is the result of kb.SetChoicesDone: the page's row and its mark,
// nil for none.
type PageChoices struct {
	PageWritten
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

type choicesResult struct {
	itemResult
	mark *pipeline.ChoicesDone
}

func (r choicesResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	pg, err := pageWritten(ctx, port(tx), r.id, nil)
	return PageChoices{PageWritten: pg, ChoicesDone: r.mark}, err
}
