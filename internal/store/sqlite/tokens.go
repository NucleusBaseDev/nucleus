package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// Access tokens in instance.db (story 10): the org module's token port and
// reads, and the side-effect writer for their last use.

const tokenCols = `t.id, t.user_id, t.name, t.name_fold, t.token_hash, t.prefix_hint, t.created_at, t.last_used_at, t.revoked_at`

// scanToken reads tokenCols, followed by any extra columns.
func scanToken(sc scanner, extra ...any) (org.AccessToken, error) {
	var t org.AccessToken
	var created string
	var used, revoked sql.NullString
	dest := []any{&t.ID, &t.UserID, &t.Name, &t.NameFold, &t.Hash, &t.PrefixHint, &created, &used, &revoked}
	if err := sc.Scan(append(dest, extra...)...); err != nil {
		return t, err
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return t, err
	}
	if t.LastUsedAt, err = parseNullTime(used); err != nil {
		return t, err
	}
	t.RevokedAt, err = parseNullTime(revoked)
	return t, err
}

func (p orgInstanceSQL) TokenByID(ctx context.Context, id string) (org.AccessToken, bool, error) {
	t, err := scanToken(p.q.QueryRowContext(ctx, `SELECT `+tokenCols+` FROM access_token t WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return org.AccessToken{}, false, nil
	}
	return t, err == nil, err
}

func (p orgInstanceSQL) TokenNameTaken(ctx context.Context, userID, fold string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT count(*) FROM access_token WHERE user_id = ? AND name_fold = ? AND revoked_at IS NULL`, userID, fold).Scan(&n)
	return n > 0, err
}

func (p orgInstanceSQL) InsertToken(ctx context.Context, t org.AccessToken) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO access_token (id, user_id, name, name_fold, token_hash, prefix_hint, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, t.NameFold, t.Hash, t.PrefixHint, fmtTime(t.CreatedAt))
	// The unique index is the backstop of TokenNameTaken. The driver names
	// the index's columns in its message.
	if err != nil && strings.Contains(err.Error(), "access_token.name_fold") {
		return pipeline.Errorf(pipeline.CodeConflict, "an active token already has that name").
			WithDetails(map[string]any{"reason": "name_taken"})
	}
	return err
}

func (p orgInstanceSQL) RevokeToken(ctx context.Context, id string, at time.Time) error {
	_, err := p.q.ExecContext(ctx,
		`UPDATE access_token SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, fmtTime(at), id)
	return err
}

func (p orgInstanceSQL) RevokeUserTokens(ctx context.Context, userID string, at time.Time) (int64, error) {
	res, err := p.q.ExecContext(ctx,
		`UPDATE access_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, fmtTime(at), userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Token reads the token with this hash joined with its user, revoked and
// deactivated ones included: org.Reader decides.
func (s OrgStore) Token(ctx context.Context, hash string) (org.TokenInfo, bool, error) {
	var ti org.TokenInfo
	found := false
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		t, err := scanToken(q.QueryRowContext(ctx, `
			SELECT `+tokenCols+`, u.username, u.is_root, u.deactivated_at IS NOT NULL, u.can_create_org
			  FROM access_token t JOIN users u ON u.user_id = t.user_id
			 WHERE t.token_hash = ?`, hash), &ti.Username, &ti.Root, &ti.Deactivated, &ti.CreatesOrgs)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ti.AccessToken, found = t, true
		if ti.Root {
			on, err := instanceBool(ctx, q, settings.KeyRootAccess)
			if err != nil {
				return err
			}
			ti.RootLimited = !on
		}
		if !ti.Root || ti.RootLimited {
			if ti.Grants, err = userGrants(ctx, q, t.UserID); err != nil {
				return err
			}
			ti.Ancestry = ancestry(s)
		}
		return nil
	})
	if err != nil || !found {
		return org.TokenInfo{}, false, err
	}
	return ti, true, nil
}

// Tokens lists the user's tokens newest first (created_at, then id), after
// the token `after` ("" for the start), at most limit, and counts the active
// ones, in one snapshot.
func (s OrgStore) Tokens(ctx context.Context, userID, after string, limit int) (out []org.AccessToken, active int, err error) {
	err = s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		if err := q.QueryRowContext(ctx,
			`SELECT count(*) FROM access_token WHERE user_id = ? AND revoked_at IS NULL`, userID).Scan(&active); err != nil {
			return err
		}
		out, err = queryRows(ctx, q, func(row scanner) (org.AccessToken, error) { return scanToken(row) }, `
			SELECT `+tokenCols+` FROM access_token t
			 WHERE t.user_id = ?
			   AND (? = '' OR (t.created_at, t.id) < (SELECT created_at, id FROM access_token WHERE id = ? AND user_id = ?))
			 ORDER BY t.created_at DESC, t.id DESC LIMIT ?`, userID, after, after, userID, limit)
		return err
	})
	return out, active, err
}

// TouchTokens records tokens' last use, keyed by token id (the AD-30
// side-effect writer). It never moves last_used_at backwards.
func (m *Manager) TouchTokens(ctx context.Context, used map[string]time.Time) error {
	if len(used) == 0 {
		return nil
	}
	f, err := m.acquire(ctx, pipeline.InstanceFile(), false)
	if err != nil {
		return err
	}
	defer m.release(f)
	sqlTx, err := f.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer sqlTx.Rollback()
	for id, at := range used {
		if _, err := sqlTx.ExecContext(ctx,
			`UPDATE access_token SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`,
			fmtTime(at), id, fmtTime(at)); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}
