package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Ports of internal/history: the write port on one org file, the read-side
// Store, and the pruning jobs' direct writes (AD-25).

func init() {
	RegisterPort(history.PortHistory, func(q Querier, f pipeline.FileRef, _ *Manager) any {
		return historySQL{q: q, orgID: f.OrgID}
	})
}

type historySQL struct {
	q     Querier
	orgID string
}

var _ history.Port = historySQL{}

const versionCols = `version_id, item_kind, item_id, number, kind, author_id, author_label, client, revision, content_revision, created_at`

func scanVersion(sc interface{ Scan(...any) error }, extra ...any) (history.Version, error) {
	var v history.Version
	var created string
	dest := append([]any{&v.ID, &v.ItemKind, &v.ItemID, &v.Number, &v.Kind, &v.AuthorID, &v.AuthorLabel, &v.Client,
		&v.Revision, &v.ContentRevision, &created}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return v, err
	}
	var err error
	v.CreatedAt, err = parseTime(created)
	return v, err
}

func (p historySQL) LatestState(ctx context.Context, kind, id string) (history.Version, bool, error) {
	v, err := scanVersion(p.q.QueryRowContext(ctx,
		`SELECT `+versionCols+` FROM version
		  WHERE org_id = ? AND item_kind = ? AND item_id = ? AND kind <> 'kept_unsaved'
		  ORDER BY number DESC LIMIT 1`, p.orgID, kind, id))
	if errors.Is(err, sql.ErrNoRows) {
		return history.Version{}, false, nil
	}
	return v, err == nil, err
}

func (p historySQL) Insert(ctx context.Context, v history.Version, snapshot []byte) (history.Version, error) {
	err := p.q.QueryRowContext(ctx, `
		INSERT INTO version_item (org_id, item_kind, item_id, next_number) VALUES (?, ?, ?, 2)
		ON CONFLICT (item_kind, item_id) DO UPDATE SET next_number = next_number + 1
		RETURNING next_number - 1`, p.orgID, v.ItemKind, v.ItemID).Scan(&v.Number)
	if err != nil {
		return v, err
	}
	_, err = p.q.ExecContext(ctx, `
		INSERT INTO version (org_id, version_id, item_kind, item_id, number, kind, author_id, author_label, client,
		                     revision, content_revision, snapshot, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, v.ID, v.ItemKind, v.ItemID, v.Number, v.Kind, v.AuthorID, v.AuthorLabel, v.Client,
		v.Revision, v.ContentRevision, snapshot, fmtTime(v.CreatedAt))
	return v, err
}

func (p historySQL) Get(ctx context.Context, kind, id, versionID string) (history.Version, []byte, bool, error) {
	return getVersion(ctx, p.q, p.orgID, kind, id, versionID)
}

func getVersion(ctx context.Context, q Querier, orgID, kind, id, versionID string) (history.Version, []byte, bool, error) {
	var blob []byte
	v, err := scanVersion(q.QueryRowContext(ctx,
		`SELECT `+versionCols+`, snapshot FROM version
		  WHERE org_id = ? AND item_kind = ? AND item_id = ? AND version_id = ?`, orgID, kind, id, versionID), &blob)
	if errors.Is(err, sql.ErrNoRows) {
		return history.Version{}, nil, false, nil
	}
	return v, blob, err == nil, err
}

func (p historySQL) Writer(ctx context.Context, kind, id string) (string, string, bool, error) {
	var uid, label sql.NullString
	err := p.q.QueryRowContext(ctx,
		`SELECT writer_id, writer_label FROM version_item WHERE org_id = ? AND item_kind = ? AND item_id = ?`,
		p.orgID, kind, id).Scan(&uid, &label)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !uid.Valid) {
		return "", "", false, nil
	}
	return uid.String, label.String, err == nil, err
}

func (p historySQL) SetWriter(ctx context.Context, kind, id, userID, label string) error {
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO version_item (org_id, item_kind, item_id, writer_id, writer_label) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (item_kind, item_id) DO UPDATE SET writer_id = excluded.writer_id, writer_label = excluded.writer_label`,
		p.orgID, kind, id, userID, label)
	return err
}

// ---- read side ----------------------------------------------------------------

// HistoryStore is history.Store over the file manager.
type HistoryStore struct{ m *Manager }

// NewHistoryStore returns the history module's read-side store.
func NewHistoryStore(m *Manager) HistoryStore { return HistoryStore{m} }

var _ history.Store = HistoryStore{}

func (s HistoryStore) readOrg(ctx context.Context, orgID string, fn func(Querier) error) error {
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), fn)
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil
	}
	return err
}

func (s HistoryStore) ItemLive(ctx context.Context, orgID, kind, id string) (bool, error) {
	var q string
	switch kind {
	case history.ItemPage:
		q = `SELECT 1 FROM page p JOIN workspace w ON w.workspace_id = p.workspace_id
		      WHERE p.org_id = ? AND p.page_id = ? AND p.trash_unit_id IS NULL
		        AND w.trash_unit_id IS NULL AND w.kb_enabled = 1`
	case history.ItemIssue:
		q = `SELECT 1 FROM issue i JOIN project r ON r.project_id = i.project_id
		      JOIN workspace w ON w.workspace_id = r.workspace_id
		      WHERE i.org_id = ? AND i.issue_id = ? AND i.trash_unit_id IS NULL
		        AND r.trash_unit_id IS NULL AND w.trash_unit_id IS NULL`
	default:
		return false, nil
	}
	found := false
	err := s.readOrg(ctx, orgID, func(qr Querier) error {
		var one int
		err := qr.QueryRowContext(ctx, q, orgID, id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return found, err
}

func (s HistoryStore) Versions(ctx context.Context, orgID, kind, id string, before int64, limit int) ([]history.Version, error) {
	var out []history.Version
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		cond, args := ``, []any{orgID, kind, id}
		if before > 0 {
			cond, args = ` AND number < ?`, append(args, before)
		}
		rows, err := q.QueryContext(ctx,
			`SELECT `+versionCols+` FROM version WHERE org_id = ? AND item_kind = ? AND item_id = ?`+cond+
				` ORDER BY number DESC LIMIT ?`, append(args, limit)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanVersion(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

func (s HistoryStore) Version(ctx context.Context, orgID, kind, id, versionID string) (history.Version, []byte, bool, error) {
	var (
		v     history.Version
		blob  []byte
		found bool
	)
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		var err error
		v, blob, found, err = getVersion(ctx, q, orgID, kind, id, versionID)
		return err
	})
	return v, blob, found, err
}

// ---- pruning jobs (AD-25) ----------------------------------------------------

// orgIDs lists every registered organization (trashed ones included: their
// files still hold versions and results).
func (m *Manager) orgIDs(ctx context.Context) ([]string, error) {
	var ids []string
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `SELECT org_id FROM org_registry ORDER BY org_id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}

// eachOrgWrite runs fn in one write transaction per org file. A file that
// is missing is skipped; a failing file does not stop the others: its
// error is joined into the result.
func (m *Manager) eachOrgWrite(ctx context.Context, fn func(q Querier, orgID string) (int64, error)) (int64, error) {
	ids, err := m.orgIDs(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	var errs []error
	for _, id := range ids {
		n, err := m.orgWrite(ctx, id, fn)
		if err != nil {
			errs = append(errs, fmt.Errorf("org %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

func (m *Manager) orgWrite(ctx context.Context, id string, fn func(q Querier, orgID string) (int64, error)) (int64, error) {
	t, err := m.Begin(ctx, pipeline.OrgFile(id))
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := fn(t.(*tx).sql, id)
	if err != nil {
		_ = t.Rollback()
		return 0, err
	}
	return n, t.Commit()
}

// PruneVersions deletes, in every org file, versions older than cutoff using
// the later of their creation time and the instance's last restore time,
// except each item's newest version and its newest real state (newest
// non-kept_unsaved): the current state is never pruned. Versions of items
// whose row no longer exists go whatever their age. It is idempotent.
func (m *Manager) PruneVersions(ctx context.Context, cutoff time.Time) (int64, error) {
	_, restoredAt, err := m.DataEpoch(ctx)
	if err != nil {
		return 0, err
	}
	mayExpire := restoredAt.IsZero() || restoredAt.Before(cutoff)
	return m.eachOrgWrite(ctx, func(q Querier, orgID string) (int64, error) {
		res, err := q.ExecContext(ctx, `
			DELETE FROM version
			 WHERE org_id = ? AND (
			       (? AND created_at < ?
			        AND number < (SELECT MAX(n.number) FROM version n
			                       WHERE n.item_kind = version.item_kind AND n.item_id = version.item_id)
			        AND number <> COALESCE((SELECT MAX(n.number) FROM version n
			                                 WHERE n.item_kind = version.item_kind AND n.item_id = version.item_id
			                                   AND n.kind <> 'kept_unsaved'), 0))
			    OR (item_kind = 'page' AND NOT EXISTS (SELECT 1 FROM page p WHERE p.page_id = version.item_id))
			    OR (item_kind = 'issue' AND NOT EXISTS (SELECT 1 FROM issue i WHERE i.issue_id = version.item_id)))`,
			orgID, mayExpire, fmtTime(cutoff))
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

// PruneCommandResults deletes idempotency results stored before cutoff
// (AD-13: kept 7 days) in instance.db and every org file.
func (m *Manager) PruneCommandResults(ctx context.Context, cutoff time.Time) (int64, error) {
	f, err := m.acquire(ctx, pipeline.InstanceFile(), false)
	if err != nil {
		return 0, err
	}
	res, err := f.writer.ExecContext(ctx, `DELETE FROM command_results WHERE created_at < ?`, fmtTime(cutoff))
	m.release(f)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	o, err := m.eachOrgWrite(ctx, func(q Querier, orgID string) (int64, error) {
		res, err := q.ExecContext(ctx, `DELETE FROM command_results WHERE org_id = ? AND created_at < ?`, orgID, fmtTime(cutoff))
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
	return n + o, err
}
