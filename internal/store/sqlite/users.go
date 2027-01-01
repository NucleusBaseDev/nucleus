package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The accounts in instance.db (AD-3).

const userCols = `user_id, username, COALESCE(password_hash, ''), is_root, deactivated_at IS NOT NULL, can_create_org, COALESCE(created_by, '')`

func scanUser(row *sql.Row) (org.User, bool, error) {
	var u org.User
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Root, &u.Deactivated, &u.CreatesOrgs, &u.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return org.User{}, false, nil
	}
	return u, err == nil, err
}

func (p orgInstanceSQL) UserByUsername(ctx context.Context, fold string) (org.User, bool, error) {
	return scanUser(p.q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE username_fold = ?`, fold))
}

func (p orgInstanceSQL) UserByID(ctx context.Context, id string) (org.User, bool, error) {
	return scanUser(p.q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE user_id = ?`, id))
}

func (p orgInstanceSQL) SetPasswordHash(ctx context.Context, userID, hash string) error {
	_, err := p.q.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE user_id = ?`, hash, userID)
	return err
}

func (p orgInstanceSQL) SetUserDeactivated(ctx context.Context, userID string, at *time.Time) error {
	_, err := p.q.ExecContext(ctx, `UPDATE users SET deactivated_at = ? WHERE user_id = ?`, nullTime(at), userID)
	return err
}

func (p orgInstanceSQL) SetCreatesOrgs(ctx context.Context, userID string, allowed bool) error {
	_, err := p.q.ExecContext(ctx, `UPDATE users SET can_create_org = ? WHERE user_id = ?`, allowed, userID)
	return err
}

func (p orgInstanceSQL) InsertUser(ctx context.Context, u org.User, fold, createdBy string, at time.Time) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO users (user_id, username, username_fold, password_hash, is_root, created_at, created_by) VALUES (?, ?, ?, ?, 0, ?, ?)`,
		u.ID, u.Username, fold, u.PasswordHash, fmtTime(at), createdBy)
	if err != nil && strings.Contains(err.Error(), "users.username_fold") {
		return org.UsernameTaken()
	}
	return err
}

func (s OrgStore) RootUser(ctx context.Context) (org.User, error) {
	var u org.User
	var found bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		u, found, err = scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE user_id = ?`, org.RootUserID))
		return err
	})
	if err == nil && !found {
		err = errors.New("sqlite: root user missing from instance.db")
	}
	return u, err
}

func (s OrgStore) UserByUsername(ctx context.Context, fold string) (org.User, bool, error) {
	var u org.User
	var found bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		u, found, err = scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE username_fold = ?`, fold))
		return err
	})
	return u, found, err
}

func (s OrgStore) UserByID(ctx context.Context, id string) (org.User, bool, error) {
	var u org.User
	var found bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		u, found, err = scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE user_id = ?`, id))
		return err
	})
	return u, found, err
}

func scanUserRow(row scanner) (org.UserRow, error) {
	var u org.UserRow
	var at string
	if err := row.Scan(&u.ID, &u.Username, &u.Root, &u.Deactivated, &u.CreatesOrgs, &at, &u.CreatedBy, &u.HasRole); err != nil {
		return u, err
	}
	var err error
	u.CreatedAt, err = parseTime(at)
	return u, err
}

func (s OrgStore) Users(ctx context.Context) ([]org.UserRow, error) {
	var out []org.UserRow
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanUserRow, `
			SELECT u.user_id, u.username, u.is_root, u.deactivated_at IS NOT NULL, u.can_create_org, u.created_at, COALESCE(u.created_by, ''),
			       EXISTS (SELECT 1 FROM grants g JOIN org_registry r ON r.org_id = g.org_id AND r.status = 'active'
			                WHERE g.user_id = u.user_id)
			  FROM users u ORDER BY u.is_root DESC, u.created_at, u.user_id`)
		return err
	})
	return out, err
}
