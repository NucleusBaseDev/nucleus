package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// tx is a pipeline.Tx: one BEGIN IMMEDIATE transaction on one file's write
// connection (AD-2, AD-27).
type tx struct {
	sql     *sql.Tx
	file    pipeline.FileRef
	release func()
	m       *Manager
	once    sync.Once
	ports   map[string]any
}

var _ pipeline.Tx = (*tx)(nil)

func (t *tx) File() pipeline.FileRef { return t.file }

func (t *tx) LookupResult(ctx context.Context, commandID string) (pipeline.StoredResult, bool, error) {
	var (
		r       pipeline.StoredResult
		result  string
		inverse sql.NullString
		created string
		row     *sql.Row
	)
	if t.file.Kind == pipeline.FileOrg {
		row = t.sql.QueryRowContext(ctx,
			`SELECT command_id, name, payload_hash, result, inverse, created_at
			   FROM command_results WHERE org_id = ? AND command_id = ?`, t.file.OrgID, commandID)
	} else {
		row = t.sql.QueryRowContext(ctx,
			`SELECT command_id, name, payload_hash, result, inverse, created_at
			   FROM command_results WHERE command_id = ?`, commandID)
	}
	err := row.Scan(&r.CommandID, &r.Name, &r.PayloadHash, &result, &inverse, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return pipeline.StoredResult{}, false, nil
	}
	if err != nil {
		return pipeline.StoredResult{}, false, err
	}
	r.Result = []byte(result)
	if inverse.Valid {
		r.Inverse = []byte(inverse.String)
	}
	if r.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return pipeline.StoredResult{}, false, err
	}
	return r, true, nil
}

func (t *tx) SaveResult(ctx context.Context, r pipeline.StoredResult) error {
	var inverse any
	if len(r.Inverse) > 0 {
		inverse = string(r.Inverse)
	}
	created := fmtTime(r.CreatedAt)
	var err error
	if t.file.Kind == pipeline.FileOrg {
		_, err = t.sql.ExecContext(ctx,
			`INSERT INTO command_results (org_id, command_id, name, payload_hash, result, inverse, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			t.file.OrgID, r.CommandID, r.Name, r.PayloadHash, string(r.Result), inverse, created)
	} else {
		_, err = t.sql.ExecContext(ctx,
			`INSERT INTO command_results (command_id, name, payload_hash, result, inverse, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			r.CommandID, r.Name, r.PayloadHash, string(r.Result), inverse, created)
	}
	return err
}

func (t *tx) Port(key string) any {
	if p, ok := t.ports[key]; ok {
		return p
	}
	f, ok := portFactory(key)
	if !ok {
		return nil
	}
	if t.ports == nil {
		t.ports = map[string]any{}
	}
	p := f(t.sql, t.file, t.m)
	t.ports[key] = p
	return p
}

func (t *tx) Commit() error {
	err := t.sql.Commit()
	t.once.Do(t.release)
	return err
}

func (t *tx) Rollback() error {
	err := t.sql.Rollback()
	t.once.Do(t.release)
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	return err
}

var _ pipeline.Savepointer = (*tx)(nil)

// Savepoint, ReleaseSavepoint and RollbackToSavepoint nest a part of the
// write (a restore's sub-command) so it can be undone alone. Names are
// pipeline constants, never input.
func (t *tx) Savepoint(ctx context.Context, name string) error {
	_, err := t.sql.ExecContext(ctx, `SAVEPOINT `+name)
	return err
}

func (t *tx) ReleaseSavepoint(ctx context.Context, name string) error {
	_, err := t.sql.ExecContext(ctx, `RELEASE `+name)
	return err
}

func (t *tx) RollbackToSavepoint(ctx context.Context, name string) error {
	_, err := t.sql.ExecContext(ctx, `ROLLBACK TO `+name)
	return err
}
