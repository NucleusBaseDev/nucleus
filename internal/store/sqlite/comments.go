package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// Comments of internal/issues (FR-48).

const commentCols = `comment_id, issue_id, body, created_by, actor_label, actor_kind, client, created_at, COALESCE(trash_unit_id, '')`

func scanComment(sc scanner) (issues.Comment, error) {
	var c issues.Comment
	var body, created string
	if err := sc.Scan(&c.ID, &c.IssueID, &body, &c.CreatedBy, &c.ActorLabel, &c.ActorKind, &c.Client, &created, &c.TrashUnitID); err != nil {
		return c, err
	}
	c.Body = json.RawMessage(body)
	var err error
	c.CreatedAt, err = parseTime(created)
	return c, err
}

func (p issuesSQL) Comment(ctx context.Context, id string) (issues.Comment, bool, error) {
	c, err := scanComment(p.q.QueryRowContext(ctx,
		`SELECT `+commentCols+` FROM comment WHERE org_id = ? AND comment_id = ? AND trash_unit_id IS NULL`, p.orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return issues.Comment{}, false, nil
	}
	return c, err == nil, err
}

func (p issuesSQL) CommentIDUsed(ctx context.Context, id string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM comment WHERE comment_id = ?`, id).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) InsertComment(ctx context.Context, c issues.Comment) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO comment (org_id, comment_id, issue_id, body, created_by, actor_label, actor_kind, client, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, c.ID, c.IssueID, string(c.Body), c.CreatedBy, c.ActorLabel, c.ActorKind, c.Client, fmtTime(c.CreatedAt))
	return issuesConstraintErr(err)
}

func (p issuesSQL) TrashComment(ctx context.Context, id, issueID string, u issues.CommentTrash) error {
	if _, err := p.q.ExecContext(ctx, `
		INSERT INTO trash_unit (org_id, trash_unit_id, root_kind, root_id, original_parent_id, trashed_by, actor_label,
		                        client, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, u.UnitID, issues.KindComment, id, issueID, u.TrashedBy, u.ActorLabel, u.Client, fmtTime(u.At)); err != nil {
		return err
	}
	return p.exec(ctx, `UPDATE comment SET trash_unit_id = ? WHERE org_id = ? AND comment_id = ? AND trash_unit_id IS NULL`,
		u.UnitID, p.orgID, id)
}

func (p issuesSQL) AnyComment(ctx context.Context, id string) (issues.Comment, bool, error) {
	c, err := scanComment(p.q.QueryRowContext(ctx, `SELECT `+commentCols+` FROM comment WHERE org_id = ? AND comment_id = ?`, p.orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func (p issuesSQL) CommentTrashedBy(ctx context.Context, unitID string) (string, error) {
	var by string
	err := p.q.QueryRowContext(ctx, `SELECT trashed_by FROM trash_unit WHERE org_id = ? AND trash_unit_id = ? AND root_kind = ?`,
		p.orgID, unitID, issues.KindComment).Scan(&by)
	return by, err
}

func (p issuesSQL) RestoreComment(ctx context.Context, id, unitID string) error {
	if err := p.exec(ctx, `UPDATE comment SET trash_unit_id = NULL WHERE org_id = ? AND comment_id = ? AND trash_unit_id = ?`,
		p.orgID, id, unitID); err != nil {
		return err
	}
	_, err := p.q.ExecContext(ctx, `DELETE FROM trash_unit WHERE org_id = ? AND trash_unit_id = ?`, p.orgID, unitID)
	return err
}

func (p issuesSQL) PurgeComment(ctx context.Context, id, unitID string) error {
	if err := p.exec(ctx, `DELETE FROM comment WHERE org_id = ? AND comment_id = ? AND trash_unit_id = ?`, p.orgID, id, unitID); err != nil {
		return err
	}
	_, err := p.q.ExecContext(ctx, `DELETE FROM trash_unit WHERE org_id = ? AND trash_unit_id = ?`, p.orgID, unitID)
	return err
}

func (s IssuesStore) Comments(ctx context.Context, orgID, issueID string, after *issues.TimelineCursor, newest bool, limit int) ([]issues.Comment, error) {
	cmp, dir := ">", "ASC"
	if newest {
		cmp, dir = "<", "DESC"
	}
	at, id := "", ""
	if after != nil {
		at, id = fmtTime(after.At), after.ID
	}
	out := []issues.Comment{}
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryList(ctx, q, scanComment, `
			SELECT `+commentCols+` FROM comment
			 WHERE org_id = ?1 AND issue_id = ?2 AND trash_unit_id IS NULL
			   AND (?3 = '' OR created_at `+cmp+` ?3 OR (created_at = ?3 AND comment_id `+cmp+` ?4))
			 ORDER BY created_at `+dir+`, comment_id `+dir+` LIMIT ?5`, orgID, issueID, at, id, limit)
		return err
	})
	return out, err
}
