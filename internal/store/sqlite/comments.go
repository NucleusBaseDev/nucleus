package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// Comments and custom attributes of internal/issues (FR-48, FR-49; BEN-46).

// scanCustom fills an issue's custom values from issueCols' JSON array.
func scanCustom(i *issues.Issue, raw string) error {
	i.Custom = map[string]any{}
	i.CustomByID = map[string]json.RawMessage{}
	if raw == "" {
		return nil
	}
	var rows []struct {
		I string          `json:"i"`
		N string          `json:"n"`
		V json.RawMessage `json:"v"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return err
	}
	for _, r := range rows {
		var v any
		if err := json.Unmarshal(r.V, &v); err != nil {
			return err
		}
		i.Custom[r.N] = v
		i.CustomByID[r.I] = r.V
	}
	return nil
}

// ---- comments ---------------------------------------------------------------

const commentCols = `comment_id, issue_id, body, created_by, actor_label, actor_kind, client, created_at, COALESCE(trash_unit_id, '')`

func scanComment(sc interface{ Scan(...any) error }) (issues.Comment, error) {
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

// ---- attribute definitions --------------------------------------------------

func readAttributeDefs(ctx context.Context, q Querier, orgID string) ([]issues.AttributeDef, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT d.attr_id, d.level, d.scope_id, d.name, d.type, d.options, d.created_by, d.created_at,
		       d.level = 'workspace' AND EXISTS (SELECT 1 FROM workspace w WHERE w.workspace_id = d.scope_id AND w.trash_unit_id IS NOT NULL)
		  FROM attribute_def d WHERE d.org_id = ? ORDER BY d.created_at, d.attr_id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issues.AttributeDef{}
	for rows.Next() {
		var d issues.AttributeDef
		var opts, created string
		if err := rows.Scan(&d.ID, &d.Level, &d.ScopeID, &d.Name, &d.Type, &opts, &d.CreatedBy, &created, &d.ScopeTrashed); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(opts), &d.Options); err != nil {
			return nil, err
		}
		if d.Options == nil {
			d.Options = []string{}
		}
		if d.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p issuesSQL) AttributeDefs(ctx context.Context) ([]issues.AttributeDef, error) {
	return readAttributeDefs(ctx, p.q, p.orgID)
}

func (p issuesSQL) AttributeIDUsed(ctx context.Context, id string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM attribute_def WHERE attr_id = ?`, id).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) InsertAttributeDef(ctx context.Context, d issues.AttributeDef) error {
	opts, err := json.Marshal(d.Options)
	if err != nil {
		return err
	}
	_, err = p.q.ExecContext(ctx,
		`INSERT INTO attribute_def (org_id, attr_id, level, scope_id, name, type, options, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, d.ID, d.Level, d.ScopeID, d.Name, d.Type, string(opts), d.CreatedBy, fmtTime(d.CreatedAt))
	return issuesConstraintErr(err)
}

func (p issuesSQL) RenameAttributeDef(ctx context.Context, id, name string) error {
	return p.exec(ctx, `UPDATE attribute_def SET name = ? WHERE org_id = ? AND attr_id = ?`, name, p.orgID, id)
}

func (p issuesSQL) SetAttributeDefOptions(ctx context.Context, id string, options []string) error {
	opts, err := json.Marshal(options)
	if err != nil {
		return err
	}
	if err := p.exec(ctx, `UPDATE attribute_def SET options = ? WHERE org_id = ? AND attr_id = ?`, string(opts), p.orgID, id); err != nil {
		return err
	}
	// Options match case-ignored (as values are set): a value still offered
	// takes the option's new spelling, the others are cleared.
	rows, err := p.q.QueryContext(ctx, `SELECT issue_id, value FROM issue_attr WHERE org_id = ? AND attr_id = ?`, p.orgID, id)
	if err != nil {
		return err
	}
	type val struct{ issue, value string }
	var vals []val
	for rows.Next() {
		var v val
		if err := rows.Scan(&v.issue, &v.value); err != nil {
			rows.Close()
			return err
		}
		vals = append(vals, v)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, v := range vals {
		var cur string
		_ = json.Unmarshal([]byte(v.value), &cur)
		keep := ""
		for _, o := range options {
			if strings.EqualFold(o, cur) {
				keep = o
				break
			}
		}
		if keep == "" {
			if _, err := p.q.ExecContext(ctx, `DELETE FROM issue_attr WHERE org_id = ? AND issue_id = ? AND attr_id = ?`,
				p.orgID, v.issue, id); err != nil {
				return err
			}
			continue
		}
		if keep != cur {
			b, _ := json.Marshal(keep)
			if _, err := p.q.ExecContext(ctx, `UPDATE issue_attr SET value = ? WHERE org_id = ? AND issue_id = ? AND attr_id = ?`,
				string(b), p.orgID, v.issue, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p issuesSQL) DeleteAttributeDef(ctx context.Context, id string) error {
	if _, err := p.q.ExecContext(ctx, `DELETE FROM issue_attr WHERE org_id = ? AND attr_id = ?`, p.orgID, id); err != nil {
		return err
	}
	return p.exec(ctx, `DELETE FROM attribute_def WHERE org_id = ? AND attr_id = ?`, p.orgID, id)
}

func (p issuesSQL) SetIssueAttribute(ctx context.Context, issueID, attrID string, value json.RawMessage) error {
	if value == nil {
		_, err := p.q.ExecContext(ctx, `DELETE FROM issue_attr WHERE org_id = ? AND issue_id = ? AND attr_id = ?`,
			p.orgID, issueID, attrID)
		return err
	}
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO issue_attr (org_id, issue_id, attr_id, value) VALUES (?, ?, ?, ?)
		ON CONFLICT (issue_id, attr_id) DO UPDATE SET value = excluded.value`, p.orgID, issueID, attrID, string(value))
	return issuesConstraintErr(err)
}

// ---- read side --------------------------------------------------------------

func (s IssuesStore) AttributeDefs(ctx context.Context, orgID string) (out []issues.AttributeDef, err error) {
	out = []issues.AttributeDef{}
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readAttributeDefs(ctx, q, orgID)
		return err
	})
	return out, err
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
	err := s.read(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx, `
			SELECT `+commentCols+` FROM comment
			 WHERE org_id = ?1 AND issue_id = ?2 AND trash_unit_id IS NULL
			   AND (?3 = '' OR created_at `+cmp+` ?3 OR (created_at = ?3 AND comment_id `+cmp+` ?4))
			 ORDER BY created_at `+dir+`, comment_id `+dir+` LIMIT ?5`, orgID, issueID, at, id, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanComment(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}
