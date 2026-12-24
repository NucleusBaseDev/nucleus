package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// issues.RankPort: the order people give a project's issues by hand. Trashed
// issues are part of it.

var _ issues.RankPort = issuesSQL{}

func (p issuesSQL) TopRank(ctx context.Context, projectID string) (string, error) {
	var rank string
	err := p.q.QueryRowContext(ctx,
		`SELECT COALESCE(MIN(rank), '') FROM issue WHERE org_id = ? AND project_id = ?`, p.orgID, projectID).Scan(&rank)
	return rank, err
}

func (p issuesSQL) Place(ctx context.Context, projectID, id string) (issues.Place, bool, error) {
	return scanPlace(p.q.QueryRowContext(ctx,
		`SELECT issue_id, rank, number FROM issue WHERE org_id = ? AND project_id = ? AND issue_id = ?`, p.orgID, projectID, id))
}

func (p issuesSQL) Neighbour(ctx context.Context, projectID string, at issues.Place, below bool, except string) (issues.Place, bool, error) {
	query := `SELECT issue_id, rank, number FROM issue
		  WHERE org_id = ?1 AND project_id = ?2 AND issue_id <> ?5 AND rank <= ?3 AND (rank < ?3 OR number > ?4)
		  ORDER BY rank DESC, number LIMIT 1`
	if below {
		query = `SELECT issue_id, rank, number FROM issue
		  WHERE org_id = ?1 AND project_id = ?2 AND issue_id <> ?5 AND rank >= ?3 AND (rank > ?3 OR number < ?4)
		  ORDER BY rank, number DESC LIMIT 1`
	}
	return scanPlace(p.q.QueryRowContext(ctx, query, p.orgID, projectID, at.Rank, at.Number, except))
}

func scanPlace(row *sql.Row) (issues.Place, bool, error) {
	var at issues.Place
	err := row.Scan(&at.ID, &at.Rank, &at.Number)
	if errors.Is(err, sql.ErrNoRows) {
		return issues.Place{}, false, nil
	}
	return at, err == nil, err
}

func (p issuesSQL) SetRank(ctx context.Context, id, rank string) error {
	return p.exec(ctx, `UPDATE issue SET rank = ? WHERE org_id = ? AND issue_id = ?`, rank, p.orgID, id)
}

func (p issuesSQL) SpreadRanks(ctx context.Context, projectID string, from int64) error {
	_, err := p.q.ExecContext(ctx,
		`UPDATE issue SET rank = s.rank FROM (
		   SELECT issue_id, printf('%012d', ?1 + row_number() OVER (ORDER BY rank, number DESC)) AS rank
		     FROM issue WHERE org_id = ?2 AND project_id = ?3) AS s
		  WHERE issue.issue_id = s.issue_id`, from, p.orgID, projectID)
	return err
}
