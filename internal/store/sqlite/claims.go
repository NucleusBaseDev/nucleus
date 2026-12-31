package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// Claims of internal/issues: who is working on an issue.

var _ issues.ClaimPort = issuesSQL{}

// claimJSON is a row c of issue_claim as one JSON object, for readClaim.
const claimJSON = `json_object('user', c.user_id, 'name', c.user_name, 'kind', c.actor_kind, 'client', c.client,
	'agent', c.agent, 'place', c.place, 'claimed', c.claimed_at, 'written', c.last_write_at)`

// readClaim reads claimJSON; NULL is no claim.
func readClaim(raw sql.NullString) (*issues.Claim, error) {
	if !raw.Valid {
		return nil, nil
	}
	var row struct{ User, Name, Kind, Client, Agent, Place, Claimed, Written string }
	if err := json.Unmarshal([]byte(raw.String), &row); err != nil {
		return nil, fmt.Errorf("read claim: %w", err)
	}
	c := issues.Claim{UserID: row.User, User: row.Name, Kind: row.Kind, Client: row.Client, Agent: row.Agent, Place: row.Place}
	var err error
	if c.ClaimedAt, err = parseTime(row.Claimed); err != nil {
		return nil, err
	}
	if c.LastWriteAt, err = parseTime(row.Written); err != nil {
		return nil, err
	}
	return issues.ReadClaim(c), nil
}

func (p issuesSQL) Claim(ctx context.Context, issueID string) (*issues.Claim, error) {
	var raw sql.NullString
	err := p.q.QueryRowContext(ctx, `SELECT `+claimJSON+` FROM issue_claim c WHERE c.org_id = ? AND c.issue_id = ?`,
		p.orgID, issueID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return readClaim(raw)
}

func (p issuesSQL) SetClaim(ctx context.Context, issueID string, c issues.Claim) error {
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO issue_claim (org_id, issue_id, user_id, user_name, actor_kind, client, agent, place, claimed_at, last_write_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (issue_id) DO UPDATE SET user_id = excluded.user_id, user_name = excluded.user_name,
		    actor_kind = excluded.actor_kind, client = excluded.client, agent = excluded.agent, place = excluded.place,
		    claimed_at = excluded.claimed_at, last_write_at = excluded.last_write_at`,
		p.orgID, issueID, c.UserID, c.User, c.Kind, c.Client, c.Agent, c.Place, fmtTime(c.ClaimedAt), fmtTime(c.LastWriteAt))
	return err
}

func (p issuesSQL) ClearClaim(ctx context.Context, issueID string) error {
	_, err := p.q.ExecContext(ctx, `DELETE FROM issue_claim WHERE org_id = ? AND issue_id = ?`, p.orgID, issueID)
	return err
}

func (p issuesSQL) TouchClaim(ctx context.Context, issueID string, at time.Time) error {
	return p.exec(ctx, `UPDATE issue_claim SET last_write_at = ? WHERE org_id = ? AND issue_id = ?`, fmtTime(at), p.orgID, issueID)
}
