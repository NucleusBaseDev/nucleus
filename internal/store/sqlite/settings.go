package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

type settingsWriter struct{ q Querier }

func init() {
	RegisterPort(settings.Port, func(q Querier, _ pipeline.FileRef, _ *Manager) any { return settingsWriter{q} })
}
func (p settingsWriter) SetUserBool(ctx context.Context, user, key string, value bool) error {
	_, err := p.q.ExecContext(ctx, `INSERT INTO user_settings (user_id, key, value) VALUES (?, ?, ?) ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value`, user, key, value)
	return err
}

type SettingsStore struct{ m *Manager }

func NewSettingsStore(m *Manager) SettingsStore { return SettingsStore{m} }
func (s SettingsStore) UserBool(ctx context.Context, user, key string) (bool, error) {
	var value bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		err := q.QueryRowContext(ctx, `SELECT value FROM user_settings WHERE user_id = ? AND key = ?`, user, key).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return value, err
}
