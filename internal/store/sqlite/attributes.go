package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// Custom attributes of internal/issues (FR-49): their definitions and the
// issues' values.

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

func scanAttributeDef(row scanner) (issues.AttributeDef, error) {
	var d issues.AttributeDef
	var opts, created string
	if err := row.Scan(&d.ID, &d.Level, &d.ScopeID, &d.Name, &d.Type, &opts, &d.CreatedBy, &created, &d.ScopeTrashed); err != nil {
		return d, err
	}
	if err := json.Unmarshal([]byte(opts), &d.Options); err != nil {
		return d, err
	}
	if d.Options == nil {
		d.Options = []string{}
	}
	var err error
	d.CreatedAt, err = parseTime(created)
	return d, err
}

func readAttributeDefs(ctx context.Context, q Querier, orgID string) ([]issues.AttributeDef, error) {
	return queryList(ctx, q, scanAttributeDef, `
		SELECT d.attr_id, d.level, d.scope_id, d.name, d.type, d.options, d.created_by, d.created_at,
		       d.level = 'workspace' AND EXISTS (SELECT 1 FROM workspace w WHERE w.workspace_id = d.scope_id AND w.trash_unit_id IS NOT NULL)
		  FROM attribute_def d WHERE d.org_id = ? ORDER BY d.created_at, d.attr_id`, orgID)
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
	type val struct{ issue, value string }
	vals, err := queryRows(ctx, p.q, func(row scanner) (val, error) {
		var v val
		err := row.Scan(&v.issue, &v.value)
		return v, err
	}, `SELECT issue_id, value FROM issue_attr WHERE org_id = ? AND attr_id = ?`, p.orgID, id)
	if err != nil {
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

func (s IssuesStore) AttributeDefs(ctx context.Context, orgID string) (out []issues.AttributeDef, err error) {
	out = []issues.AttributeDef{}
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readAttributeDefs(ctx, q, orgID)
		return err
	})
	return out, err
}
