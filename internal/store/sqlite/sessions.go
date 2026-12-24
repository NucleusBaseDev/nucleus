package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// Sessions in instance.db: the org module's port and read, and the
// side-effect writer for their last use.

func (p orgInstanceSQL) InsertSession(ctx context.Context, s org.Session) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO sessions (session_hash, user_id, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		s.Hash, s.UserID, fmtTime(s.CreatedAt), fmtTime(s.LastSeenAt))
	return err
}

func (p orgInstanceSQL) DeleteExpiredSessions(ctx context.Context, userID string, now time.Time) error {
	created, seen := org.SessionExpiredBefore(now)
	_, err := p.q.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND (created_at <= ? OR last_seen_at <= ?)`,
		userID, fmtTime(created), fmtTime(seen))
	return err
}

func (p orgInstanceSQL) DeleteUserSessions(ctx context.Context, userID, keepHash string) (int64, error) {
	res, err := p.q.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND session_hash <> ?`, userID, keepHash)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (p orgInstanceSQL) DeleteSession(ctx context.Context, hash, userID string) error {
	_, err := p.q.ExecContext(ctx, `DELETE FROM sessions WHERE session_hash = ? AND user_id = ?`, hash, userID)
	return err
}

// DeleteExpiredSessions deletes every session expired at now (run at
// startup; sign-in also deletes the signing-in user's expired sessions).
func (m *Manager) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	created, seen := org.SessionExpiredBefore(now)
	f, err := m.acquire(ctx, pipeline.InstanceFile(), false)
	if err != nil {
		return 0, err
	}
	defer m.release(f)
	res, err := f.writer.ExecContext(ctx,
		`DELETE FROM sessions WHERE created_at <= ? OR last_seen_at <= ?`, fmtTime(created), fmtTime(seen))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s OrgStore) Session(ctx context.Context, hash string) (org.SessionInfo, bool, error) {
	var si org.SessionInfo
	found := false
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var created, seen string
		err := q.QueryRowContext(ctx, `
			SELECT s.session_hash, s.user_id, s.created_at, s.last_seen_at, u.username, u.is_root, u.deactivated_at IS NOT NULL, u.can_create_org
			  FROM sessions s JOIN users u ON u.user_id = s.user_id
			 WHERE s.session_hash = ?`, hash).
			Scan(&si.Hash, &si.UserID, &created, &seen, &si.Username, &si.Root, &si.Deactivated, &si.CreatesOrgs)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if si.CreatedAt, err = parseTime(created); err != nil {
			return err
		}
		if si.LastSeenAt, err = parseTime(seen); err != nil {
			return err
		}
		if si.Root {
			on, err := instanceBool(ctx, q, settings.KeyRootAccess)
			if err != nil {
				return err
			}
			si.RootLimited = !on
		}
		// The user's grants in the same snapshot (AD-4: per request).
		if !si.Root || si.RootLimited {
			if si.Grants, err = userGrants(ctx, q, si.UserID); err != nil {
				return err
			}
			si.Ancestry = ancestry(s)
		}
		found = true
		return nil
	})
	return si, found, err
}

// TouchSessions records sessions' last use (the AD-30 side-effect writer).
// It never moves last_seen_at backwards.
func (m *Manager) TouchSessions(ctx context.Context, seen map[string]time.Time) error {
	if len(seen) == 0 {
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
	for hash, at := range seen {
		if _, err := sqlTx.ExecContext(ctx,
			`UPDATE sessions SET last_seen_at = ? WHERE session_hash = ? AND last_seen_at < ?`,
			fmtTime(at), hash, fmtTime(at)); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}
