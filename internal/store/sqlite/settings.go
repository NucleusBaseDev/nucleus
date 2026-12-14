package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// The settings store: personal preferences, and the cascade's rows
// (instance rows in instance.db, the rest in each org file). Only the
// settings module reads these rows; the store derives workspace.kb_enabled,
// the effective KB switch the KB queries filter on, from them.

type settingsWriter struct{ q Querier }

func init() {
	RegisterPort(settings.Port, func(q Querier, _ pipeline.FileRef, _ *Manager) any { return settingsWriter{q} })
	RegisterPort(settings.CascadePort, func(q Querier, f pipeline.FileRef, m *Manager) any {
		return cascadeSQL{q: q, file: f, m: m}
	})
}
func (p settingsWriter) SetUserBool(ctx context.Context, user, key string, value bool) error {
	_, err := p.q.ExecContext(ctx, `INSERT INTO user_settings (user_id, key, value) VALUES (?, ?, ?) ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value`, user, key, value)
	return err
}

func (p settingsWriter) SeedUserTimeZone(ctx context.Context, user, zone string) (string, error) {
	if _, err := p.q.ExecContext(ctx, `INSERT INTO user_time_zone (user_id, time_zone) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING`, user, zone); err != nil {
		return "", err
	}
	var stored string
	err := p.q.QueryRowContext(ctx, `SELECT time_zone FROM user_time_zone WHERE user_id = ?`, user).Scan(&stored)
	return stored, err
}

type SettingsStore struct{ m *Manager }

func NewSettingsStore(m *Manager) SettingsStore { return SettingsStore{m} }
func (s SettingsStore) UserTimeZone(ctx context.Context, user string) (string, error) {
	var zone string
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		err := q.QueryRowContext(ctx, `SELECT time_zone FROM user_time_zone WHERE user_id = ?`, user).Scan(&zone)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return zone, err
}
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

func (p settingsWriter) UserFlags(ctx context.Context, user string, keys [3]string) (map[string]bool, error) {
	rows, err := p.q.QueryContext(ctx, `SELECT key,value FROM user_settings WHERE user_id=? AND key IN (?,?,?)`, user, keys[0], keys[1], keys[2])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	flags := make(map[string]bool)
	for rows.Next() {
		var key string
		var value bool
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		flags[key] = value
	}
	return flags, rows.Err()
}

func (s SettingsStore) UserFlags(ctx context.Context, user string, keys [3]string) (map[string]bool, error) {
	var flags map[string]bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		flags, err = settingsWriter{q}.UserFlags(ctx, user, keys)
		return err
	})
	return flags, err
}

// ---- cascade rows -----------------------------------------------------------

func scanSettingRows(rows *sql.Rows, level settings.Level) ([]settings.Row, error) {
	defer rows.Close()
	var out []settings.Row
	for rows.Next() {
		var (
			r       settings.Row
			value   string
			lvl     string
			updated string
		)
		if err := rows.Scan(&lvl, &r.ScopeID, &r.Key, &value, &r.Locked, &r.UpdatedBy, &updated); err != nil {
			return nil, err
		}
		r.Level, r.Value = settings.Level(lvl), json.RawMessage(value)
		if level != "" {
			r.Level = level
		}
		r.UpdatedAt, _ = parseTime(updated)
		out = append(out, r)
	}
	return out, rows.Err()
}

func instanceSettingRows(ctx context.Context, q Querier) ([]settings.Row, error) {
	rows, err := q.QueryContext(ctx, `SELECT 'instance', '', key, value, locked, updated_by, updated_at FROM setting`)
	if err != nil {
		return nil, err
	}
	return scanSettingRows(rows, settings.LevelInstance)
}

// readInstanceSettings reads the instance rows through their own read
// transaction (from an org-file transaction or a read).
func readInstanceSettings(ctx context.Context, m *Manager) ([]settings.Row, error) {
	var out []settings.Row
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		out, err = instanceSettingRows(ctx, q)
		return err
	})
	return out, err
}

// orgChain fills at's workspace from its project and reads the org-file rows
// of its chain. found is false when a container is missing or trashed.
func orgChain(ctx context.Context, q Querier, at settings.Scope) ([]settings.Row, settings.Scope, bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM org WHERE org_id = ?`, at.OrgID).Scan(&n); err != nil || n == 0 {
		return nil, at, false, err
	}
	if at.ProjectID != "" {
		var ws string
		err := q.QueryRowContext(ctx, `SELECT workspace_id FROM project WHERE org_id = ? AND project_id = ? AND trash_unit_id IS NULL`,
			at.OrgID, at.ProjectID).Scan(&ws)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && at.WorkspaceID != "" && ws != at.WorkspaceID) {
			return nil, at, false, nil
		}
		if err != nil {
			return nil, at, false, err
		}
		at.WorkspaceID = ws
	}
	if at.WorkspaceID != "" {
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM workspace WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL`,
			at.OrgID, at.WorkspaceID).Scan(&n); err != nil || n == 0 {
			return nil, at, false, err
		}
	}
	rows, err := q.QueryContext(ctx, `
		SELECT level, scope_id, key, value, locked, updated_by, updated_at FROM setting
		 WHERE org_id = ? AND ((level = 'org' AND scope_id = ?) OR (level = 'workspace' AND scope_id = ?) OR (level = 'project' AND scope_id = ?))`,
		at.OrgID, at.OrgID, at.WorkspaceID, at.ProjectID)
	if err != nil {
		return nil, at, false, err
	}
	out, err := scanSettingRows(rows, "")
	return out, at, err == nil, err
}

func putOrgSetting(ctx context.Context, q Querier, orgID string, r settings.Row) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO setting (org_id, level, scope_id, key, value, locked, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (level, scope_id, key) DO UPDATE SET value = excluded.value, locked = excluded.locked,
		       updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		orgID, string(r.Level), r.ScopeID, r.Key, string(r.Value), r.Locked, r.UpdatedBy, fmtTime(r.UpdatedAt))
	return err
}

// applyKB writes each workspace's effective KB switch into
// workspace.kb_enabled, which the KB queries filter on.
func applyKB(ctx context.Context, q Querier, m *Manager, orgID string) error {
	inst, err := readInstanceSettings(ctx, m)
	if err != nil {
		return err
	}
	return applyKBWith(ctx, q, orgID, inst)
}

func applyKBWith(ctx context.Context, q Querier, orgID string, inst []settings.Row) error {
	def, _ := settings.Lookup(settings.KeyKBEnabled)
	rows, err := q.QueryContext(ctx, `SELECT workspace_id FROM workspace WHERE org_id = ?`, orgID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		r, err := q.QueryContext(ctx, `
			SELECT level, scope_id, key, value, locked, updated_by, updated_at FROM setting
			 WHERE org_id = ? AND key = ? AND ((level = 'org' AND scope_id = ?) OR (level = 'workspace' AND scope_id = ?))`,
			orgID, settings.KeyKBEnabled, orgID, id)
		if err != nil {
			return err
		}
		own, err := scanSettingRows(r, "")
		if err != nil {
			return err
		}
		on := settings.Resolve(def, append(append([]settings.Row{}, inst...), own...), settings.LevelWorkspace).Bool()
		if _, err := q.ExecContext(ctx, `UPDATE workspace SET kb_enabled = ? WHERE org_id = ? AND workspace_id = ? AND kb_enabled <> ?`,
			on, orgID, id, on); err != nil {
			return err
		}
	}
	return nil
}

// cascadeSQL is settings.CascadeTx bound to one write transaction.
type cascadeSQL struct {
	q    Querier
	file pipeline.FileRef
	m    *Manager
}

func (p cascadeSQL) Chain(ctx context.Context, at settings.Scope) ([]settings.Row, settings.Scope, bool, error) {
	if p.file.Kind == pipeline.FileInstance {
		if at.Level() != settings.LevelInstance {
			return nil, at, false, nil
		}
		rows, err := instanceSettingRows(ctx, p.q)
		return rows, at, err == nil, err
	}
	if at.OrgID != p.file.OrgID {
		return nil, at, false, nil
	}
	inst, err := readInstanceSettings(ctx, p.m)
	if err != nil {
		return nil, at, false, err
	}
	rows, full, found, err := orgChain(ctx, p.q, at)
	return append(inst, rows...), full, found, err
}

func (p cascadeSQL) Put(ctx context.Context, r settings.Row) error {
	if r.Key == settings.KeyLogo {
		var id string
		if err := json.Unmarshal(r.Value, &id); err != nil {
			return err
		}
		if err := p.validateThemeImages(ctx, r, []string{id}); err != nil {
			return err
		}
	}
	if r.Key == settings.KeyTheme {
		if ids := settings.ThemeImages(r.Value); len(ids) != 0 {
			if err := p.validateThemeImages(ctx, r, ids); err != nil {
				return err
			}
		}
	}
	if p.file.Kind == pipeline.FileInstance {
		_, err := p.q.ExecContext(ctx, `
			INSERT INTO setting (key, value, locked, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, locked = excluded.locked,
			       updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
			r.Key, string(r.Value), r.Locked, r.UpdatedBy, fmtTime(r.UpdatedAt))
		return err
	}
	return putOrgSetting(ctx, p.q, p.file.OrgID, r)
}

func (p cascadeSQL) Delete(ctx context.Context, level settings.Level, scopeID, key string) error {
	if p.file.Kind == pipeline.FileInstance {
		_, err := p.q.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, key)
		return err
	}
	_, err := p.q.ExecContext(ctx, `DELETE FROM setting WHERE org_id = ? AND level = ? AND scope_id = ? AND key = ?`,
		p.file.OrgID, string(level), scopeID, key)
	return err
}

func (p cascadeSQL) Applied(ctx context.Context, key string) error {
	if key != settings.KeyKBEnabled || p.file.Kind == pipeline.FileInstance {
		return nil
	}
	return applyKB(ctx, p.q, p.m, p.file.OrgID)
}

// Chain is settings.CascadeStore for reads.
func (s SettingsStore) Chain(ctx context.Context, at settings.Scope) ([]settings.Row, settings.Scope, bool, error) {
	inst, err := readInstanceSettings(ctx, s.m)
	if err != nil || at.Level() == settings.LevelInstance {
		return inst, at, err == nil, err
	}
	if !orgIDPattern.MatchString(at.OrgID) {
		return nil, at, false, nil
	}
	var (
		rows  []settings.Row
		full  settings.Scope
		found bool
	)
	err = s.m.Read(ctx, pipeline.OrgFile(at.OrgID), func(q Querier) error {
		var err error
		rows, full, found, err = orgChain(ctx, q, at)
		return err
	})
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil, at, false, nil
	}
	return append(inst, rows...), full, found, err
}

// instanceBool resolves an instance-only boolean key from instance.db.
func instanceBool(ctx context.Context, q Querier, key string) (bool, error) {
	def, ok := settings.Lookup(key)
	if !ok {
		return false, errors.New("settings: unknown key " + key)
	}
	rows, err := instanceSettingRows(ctx, q)
	if err != nil {
		return false, err
	}
	return settings.Resolve(def, rows, settings.LevelInstance).Bool(), nil
}

// ApplyInstanceSettings refreshes what the org files derive from instance
// settings: every organization's effective KB switches. It runs at startup
// and after an instance kb_enabled change commits (instance and org files
// are separate transactions, AD-2).
func (s SettingsStore) ApplyInstanceSettings(ctx context.Context, log *slog.Logger) error {
	inst, err := readInstanceSettings(ctx, s.m)
	if err != nil {
		return err
	}
	ids, err := NewOrgStore(s.m).Orgs(ctx)
	if err != nil {
		return err
	}
	for _, o := range ids {
		ptx, err := s.m.Begin(ctx, pipeline.OrgFile(o.ID))
		if err != nil {
			return err
		}
		if err := applyKBWith(ctx, ptx.(*tx).sql, o.ID, inst); err != nil {
			_ = ptx.Rollback()
			return err
		}
		if err := ptx.Commit(); err != nil {
			return err
		}
	}
	if log != nil && len(ids) > 0 {
		log.Debug("applied instance settings", slog.Int("orgs", len(ids)))
	}
	return nil
}

// Committed is the pipeline's after-commit hook: an instance kb_enabled
// change is applied to every org file.
func (s SettingsStore) Committed(ctx context.Context, c *pipeline.Call) {
	ch, ok := c.Command.(settings.Changed)
	if !ok {
		return
	}
	if lvl, key := ch.ChangedKey(); lvl == settings.LevelInstance && key == settings.KeyKBEnabled {
		_ = s.ApplyInstanceSettings(ctx, nil)
	}
}

// RootAccess is org.Store's read of the root_access setting.
func (s OrgStore) RootAccess(ctx context.Context) (bool, error) {
	var on bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		on, err = instanceBool(ctx, q, settings.KeyRootAccess)
		return err
	})
	return on, err
}
