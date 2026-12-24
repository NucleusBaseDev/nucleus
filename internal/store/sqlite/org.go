package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	kbmod "github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// Ports of internal/org (instance.db side and org-file side) and its
// read-side Store, for organizations and their workspaces.

func init() {
	RegisterPort(org.PortInstance, func(q Querier, _ pipeline.FileRef, m *Manager) any {
		return orgInstanceSQL{q: q, m: m}
	})
	RegisterPort(org.PortOrgFile, func(q Querier, f pipeline.FileRef, m *Manager) any {
		return orgFileSQL{q: q, orgID: f.OrgID, m: m}
	})
}

// timeLayout is fixed-width UTC with nanoseconds, so stored text sorts and
// compares in time order (RFC3339Nano drops trailing zeros and does not).
const timeLayout = "2006-01-02T15:04:05.000000000Z"

func fmtTime(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) }

// ---- instance.db port -------------------------------------------------------

type orgInstanceSQL struct {
	q Querier
	m *Manager
}

var _ org.InstancePort = orgInstanceSQL{}

func (p orgInstanceSQL) ReadOrgFile(ctx context.Context, orgID string) (org.Org, []org.Workspace, bool, error) {
	return OrgStore{p.m}.OrgFile(ctx, orgID)
}

func (p orgInstanceSQL) UserGrants(ctx context.Context, userID string) ([]org.Grant, error) {
	return userGrants(ctx, p.q, userID)
}

func (p orgInstanceSQL) RecordRootAccessDay(ctx context.Context, credential, orgID, day string) (bool, error) {
	if _, err := p.q.ExecContext(ctx, `DELETE FROM root_access_days WHERE day < ?`, day); err != nil {
		return false, err
	}
	res, err := p.q.ExecContext(ctx,
		`INSERT INTO root_access_days (credential, org_id, day) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		credential, orgID, day)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func scanRegistry(sc scanner) (org.RegistryOrg, error) {
	var r org.RegistryOrg
	var fold, by sql.NullString
	var created string
	if err := sc.Scan(&r.ID, &r.Name, &fold, &r.Status, &by, &created); err != nil {
		return r, err
	}
	r.NameFold, r.CreatedBy = fold.String, by.String
	var err error
	r.CreatedAt, err = parseTime(created)
	return r, err
}

const registryCols = `org_id, name, name_fold, status, created_by, created_at`

func (p orgInstanceSQL) RegistryOrg(ctx context.Context, id string) (org.RegistryOrg, bool, error) {
	r, err := scanRegistry(p.q.QueryRowContext(ctx, `SELECT `+registryCols+` FROM org_registry WHERE org_id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return org.RegistryOrg{}, false, nil
	}
	return r, err == nil, err
}

func (p orgInstanceSQL) OrgNameTaken(ctx context.Context, fold, exceptID string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT count(*) FROM org_registry WHERE name_fold = ? AND org_id <> ?`, fold, exceptID).Scan(&n)
	return n > 0, err
}

func (p orgInstanceSQL) InsertRegistry(ctx context.Context, r org.RegistryOrg) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO org_registry (org_id, name, name_fold, status, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		r.ID, r.Name, r.NameFold, r.Status, r.CreatedBy, fmtTime(r.CreatedAt))
	return err
}

func (p orgInstanceSQL) SetOrgStatus(ctx context.Context, id, status, by, label string, at time.Time) error {
	var byV, labelV, atV any
	if status == org.StatusTrashed {
		byV, labelV, atV = by, label, fmtTime(at)
	}
	_, err := p.q.ExecContext(ctx,
		`UPDATE org_registry SET status = ?, trashed_by = ?, trashed_label = ?, trashed_at = ? WHERE org_id = ?`,
		status, byV, labelV, atV, id)
	return err
}

func (p orgInstanceSQL) DeleteRegistry(ctx context.Context, id string) error {
	for _, q := range []string{
		`DELETE FROM grants WHERE org_id = ?`,
		`DELETE FROM root_access_days WHERE org_id = ?`,
		`DELETE FROM theme_asset WHERE org_id = ?`,
		`DELETE FROM org_registry WHERE org_id = ?`,
	} {
		if _, err := p.q.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// SeedOrgFile creates and migrates the org file, then runs seed in one
// committed transaction on it (AD-2 step one of create org).
func (p orgInstanceSQL) SeedOrgFile(ctx context.Context, orgID string, seed func(org.OrgFilePort) error) error {
	if err := p.m.CreateOrgFile(ctx, orgID); err != nil {
		return err
	}
	ptx, err := p.m.Begin(ctx, pipeline.OrgFile(orgID))
	if err != nil {
		return err
	}
	defer ptx.Rollback()
	if err := seed(orgFileSQL{q: ptx.(*tx).sql, orgID: orgID, m: p.m}); err != nil {
		return err
	}
	return ptx.Commit()
}

// ---- org file port ----------------------------------------------------------

type orgFileSQL struct {
	q     Querier
	orgID string
	m     *Manager
}

func (p orgFileSQL) Registered(ctx context.Context) (bool, error) {
	var n int
	err := p.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT count(*) FROM org_registry WHERE org_id = ? AND status = 'active'`, p.orgID).Scan(&n)
	})
	return n > 0, err
}

var _ org.OrgFilePort = orgFileSQL{}

func (p orgFileSQL) Org(ctx context.Context) (org.Org, bool, error) {
	return readOrgRow(ctx, p.q, p.orgID)
}

func readOrgRow(ctx context.Context, q Querier, id string) (org.Org, bool, error) {
	var o org.Org
	var mode sql.NullString
	var created string
	err := q.QueryRowContext(ctx,
		`SELECT org_id, name, mode, created_by, created_at FROM org WHERE org_id = ?`, id).
		Scan(&o.ID, &o.Name, &mode, &o.CreatedBy, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return org.Org{}, false, nil
	}
	if err != nil {
		return org.Org{}, false, err
	}
	o.Mode = mode.String
	o.CreatedAt, err = parseTime(created)
	return o, err == nil, err
}

func (p orgFileSQL) InsertOrg(ctx context.Context, o org.Org) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO org (org_id, name, created_by, created_at) VALUES (?, ?, ?, ?)`,
		o.ID, o.Name, o.CreatedBy, fmtTime(o.CreatedAt))
	return err
}

func (p orgFileSQL) Workspaces(ctx context.Context) ([]org.Workspace, error) {
	return readWorkspaces(ctx, p.q, p.orgID)
}

func scanWorkspace(row scanner) (org.Workspace, error) {
	var w org.Workspace
	var created string
	if err := row.Scan(&w.ID, &w.Name, &w.KBEnabled, &w.KBID, &w.HomeFolderID, &w.CreatedBy, &created); err != nil {
		return w, err
	}
	var err error
	w.CreatedAt, err = parseTime(created)
	return w, err
}

func readWorkspaces(ctx context.Context, q Querier, orgID string) ([]org.Workspace, error) {
	return queryRows(ctx, q, scanWorkspace, `
		SELECT w.workspace_id, w.name, w.kb_enabled, COALESCE(k.kb_id, ''), COALESCE(f.folder_id, ''), w.created_by, w.created_at
		  FROM workspace w
		  LEFT JOIN kb k ON k.workspace_id = w.workspace_id
		  LEFT JOIN folder f ON f.kb_id = k.kb_id AND f.is_home = 1
		 WHERE w.org_id = ? AND w.trash_unit_id IS NULL
		 ORDER BY w.created_at, w.workspace_id`, orgID)
}

func (p orgFileSQL) InsertWorkspace(ctx context.Context, w org.Workspace) error {
	at := fmtTime(w.CreatedAt)
	kb := 0
	if w.KBEnabled {
		kb = 1
	}
	if _, err := p.q.ExecContext(ctx,
		`INSERT INTO workspace (org_id, workspace_id, name, kb_enabled, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		p.orgID, w.ID, w.Name, kb, w.CreatedBy, at); err != nil {
		return err
	}
	// An enabled KB is the workspace's own kb_enabled setting (AD-6); a
	// new workspace otherwise inherits the cascade (off by default).
	if w.KBEnabled {
		if err := putOrgSetting(ctx, p.q, p.orgID, settings.Row{
			Level: settings.LevelWorkspace, ScopeID: w.ID, Key: settings.KeyKBEnabled,
			Value: json.RawMessage("true"), UpdatedBy: w.CreatedBy, UpdatedAt: w.CreatedAt,
		}); err != nil {
			return err
		}
	} else if err := applyKB(ctx, p.q, p.m, p.orgID); err != nil {
		return err
	}
	if _, err := p.q.ExecContext(ctx,
		`INSERT INTO kb (org_id, kb_id, workspace_id, created_at) VALUES (?, ?, ?, ?)`,
		p.orgID, w.KBID, w.ID, at); err != nil {
		return err
	}
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, parent_id, name, name_fold, is_home, revision, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, NULL, 'Home', ?, 1, 1, ?, ?, ?)`,
		p.orgID, w.HomeFolderID, w.KBID, w.ID, kbmod.FoldName("Home"), w.CreatedBy, at, at)
	return err
}

func (p orgFileSQL) SetMode(ctx context.Context, mode string) (bool, error) {
	res, err := p.q.ExecContext(ctx, `UPDATE org SET mode = ?, revision = revision + 1 WHERE org_id = ?`, mode, p.orgID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ---- read side --------------------------------------------------------------

// OrgStore is org.Store over the file manager.
type OrgStore struct{ m *Manager }

// NewOrgStore returns the org module's read-side store.
func NewOrgStore(m *Manager) OrgStore { return OrgStore{m} }

var _ org.Store = OrgStore{}

func scanTrashedOrg(row scanner) (org.TrashedOrg, error) {
	var t org.TrashedOrg
	var at string
	if err := row.Scan(&t.ID, &t.Name, &t.TrashedBy, &t.TrashedLabel, &at); err != nil {
		return t, err
	}
	if at == "" {
		return t, nil
	}
	var err error
	t.TrashedAt, err = parseTime(at)
	return t, err
}

func (s OrgStore) TrashedOrgs(ctx context.Context) ([]org.TrashedOrg, error) {
	var out []org.TrashedOrg
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanTrashedOrg,
			`SELECT org_id, name, COALESCE(trashed_by, ''), COALESCE(trashed_label, ''), COALESCE(trashed_at, '')
			   FROM org_registry WHERE status = 'trashed' ORDER BY trashed_at DESC, org_id DESC`)
		return err
	})
	return out, err
}

func (s OrgStore) Orgs(ctx context.Context) ([]org.RegistryOrg, error) {
	var out []org.RegistryOrg
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanRegistry,
			`SELECT `+registryCols+` FROM org_registry WHERE status = 'active' ORDER BY created_at, org_id`)
		return err
	})
	return out, err
}

func (s OrgStore) OrgFile(ctx context.Context, id string) (org.Org, []org.Workspace, bool, error) {
	var o org.Org
	var ws []org.Workspace
	var found bool
	err := s.m.Read(ctx, pipeline.OrgFile(id), func(q Querier) error {
		var err error
		if o, found, err = readOrgRow(ctx, q, id); err != nil || !found {
			return err
		}
		ws, err = readWorkspaces(ctx, q, id)
		return err
	})
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return org.Org{}, nil, false, nil
	}
	return o, ws, found, err
}

func (p orgInstanceSQL) RenameRegistryOrg(ctx context.Context, id, name, fold string) error {
	_, err := p.q.ExecContext(ctx, `UPDATE org_registry SET name = ?, name_fold = ? WHERE org_id = ? AND status = 'active'`, name, fold, id)
	return err
}

func (p orgFileSQL) RenameWorkspace(ctx context.Context, id, name string) error {
	_, err := p.q.ExecContext(ctx, `UPDATE workspace SET name = ?, revision = revision + 1 WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL`, name, p.orgID, id)
	return err
}
