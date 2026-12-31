package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Who finished choosing in a page's or an issue's choice lists.

var (
	_ pipeline.ChoicesPort = kbSQL{}
	_ pipeline.ChoicesPort = issuesSQL{}
)

func choicesDone(ctx context.Context, q Querier, orgID, kind, id string) (*pipeline.ChoicesDone, error) {
	var m pipeline.ChoicesDone
	var at string
	err := q.QueryRowContext(ctx, `
		SELECT user_id, user_name, actor_kind, client, agent, digest, marked_at
		  FROM choices_done WHERE org_id = ? AND item_kind = ? AND item_id = ?`, orgID, kind, id).
		Scan(&m.UserID, &m.User, &m.Kind, &m.Client, &m.Agent, &m.Digest, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if m.At, err = parseTime(at); err != nil {
		return nil, err
	}
	m = m.Named()
	return &m, nil
}

func setChoicesDone(ctx context.Context, q Querier, orgID, kind, id string, m pipeline.ChoicesDone) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO choices_done (org_id, item_kind, item_id, user_id, user_name, actor_kind, client, agent, digest, marked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_kind, item_id) DO UPDATE SET user_id = excluded.user_id, user_name = excluded.user_name,
		    actor_kind = excluded.actor_kind, client = excluded.client, agent = excluded.agent, digest = excluded.digest,
		    marked_at = excluded.marked_at`,
		orgID, kind, id, m.UserID, m.User, m.Kind, m.Client, m.Agent, m.Digest, fmtTime(m.At))
	return err
}

func clearChoicesDone(ctx context.Context, q Querier, orgID, kind, id string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM choices_done WHERE org_id = ? AND item_kind = ? AND item_id = ?`, orgID, kind, id)
	return err
}

func (p kbSQL) ChoicesDone(ctx context.Context, pageID string) (*pipeline.ChoicesDone, error) {
	return choicesDone(ctx, p.q, p.orgID, kb.KindPage, pageID)
}

func (p kbSQL) SetChoicesDone(ctx context.Context, pageID string, m pipeline.ChoicesDone) error {
	return setChoicesDone(ctx, p.q, p.orgID, kb.KindPage, pageID, m)
}

func (p kbSQL) ClearChoicesDone(ctx context.Context, pageID string) error {
	return clearChoicesDone(ctx, p.q, p.orgID, kb.KindPage, pageID)
}

func (p issuesSQL) ChoicesDone(ctx context.Context, issueID string) (*pipeline.ChoicesDone, error) {
	return choicesDone(ctx, p.q, p.orgID, issues.KindIssue, issueID)
}

func (p issuesSQL) SetChoicesDone(ctx context.Context, issueID string, m pipeline.ChoicesDone) error {
	return setChoicesDone(ctx, p.q, p.orgID, issues.KindIssue, issueID, m)
}

func (p issuesSQL) ClearChoicesDone(ctx context.Context, issueID string) error {
	return clearChoicesDone(ctx, p.q, p.orgID, issues.KindIssue, issueID)
}
