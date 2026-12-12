package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// UserBoolOr reads a personal flag from user_settings, or def when the user
// never set it (settings.DefaultedStore).
func (s SettingsStore) UserBoolOr(ctx context.Context, user, key string, def bool) (bool, error) {
	value := def
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var v bool
		err := q.QueryRowContext(ctx, `SELECT value FROM user_settings WHERE user_id = ? AND key = ?`, user, key).Scan(&v)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err == nil {
			value = v
		}
		return err
	})
	return value, err
}
