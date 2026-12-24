package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	kbmod "github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Ports of internal/org (instance.db side and org-file side), its read-side
// Store, the audit hook, the side-effect writer and the AD-2 startup
// reconciliation.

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

func (p orgInstanceSQL) ReadOrgFile(ctx context.Context, orgID string) (org.Org, []org.Workspace, bool, error) {
	return OrgStore{p.m}.OrgFile(ctx, orgID)
}

func (p orgInstanceSQL) DeleteUserSessions(ctx context.Context, userID, keepHash string) (int64, error) {
	res, err := p.q.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND session_hash <> ?`, userID, keepHash)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (p orgInstanceSQL) SetCreatesOrgs(ctx context.Context, userID string, allowed bool) error {
	_, err := p.q.ExecContext(ctx, `UPDATE users SET can_create_org = ? WHERE user_id = ?`, allowed, userID)
	return err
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

func (p orgInstanceSQL) DeleteSession(ctx context.Context, hash, userID string) error {
	_, err := p.q.ExecContext(ctx, `DELETE FROM sessions WHERE session_hash = ? AND user_id = ?`, hash, userID)
	return err
}

func scanRegistry(sc interface{ Scan(...any) error }) (org.RegistryOrg, error) {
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

func readWorkspaces(ctx context.Context, q Querier, orgID string) ([]org.Workspace, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT w.workspace_id, w.name, w.kb_enabled, COALESCE(k.kb_id, ''), COALESCE(f.folder_id, ''), w.created_by, w.created_at
		  FROM workspace w
		  LEFT JOIN kb k ON k.workspace_id = w.workspace_id
		  LEFT JOIN folder f ON f.kb_id = k.kb_id AND f.is_home = 1
		 WHERE w.org_id = ? AND w.trash_unit_id IS NULL
		 ORDER BY w.created_at, w.workspace_id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []org.Workspace
	for rows.Next() {
		var w org.Workspace
		var created string
		if err := rows.Scan(&w.ID, &w.Name, &w.KBEnabled, &w.KBID, &w.HomeFolderID, &w.CreatedBy, &created); err != nil {
			return nil, err
		}
		if w.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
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
			si.Ancestry = ancestry{s.m}
		}
		found = true
		return nil
	})
	return si, found, err
}

func (s OrgStore) TrashedOrgs(ctx context.Context) ([]org.TrashedOrg, error) {
	var out []org.TrashedOrg
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT org_id, name, COALESCE(trashed_by, ''), COALESCE(trashed_label, ''), COALESCE(trashed_at, '')
			   FROM org_registry WHERE status = 'trashed' ORDER BY trashed_at DESC, org_id DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t org.TrashedOrg
			var at string
			if err := rows.Scan(&t.ID, &t.Name, &t.TrashedBy, &t.TrashedLabel, &at); err != nil {
				return err
			}
			if at != "" {
				if t.TrashedAt, err = parseTime(at); err != nil {
					return err
				}
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (s OrgStore) Orgs(ctx context.Context) ([]org.RegistryOrg, error) {
	var out []org.RegistryOrg
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+registryCols+` FROM org_registry WHERE status = 'active' ORDER BY created_at, org_id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRegistry(rows)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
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

// ---- audit hook -------------------------------------------------------------

// AuditHook writes the audit row of instance commands that declare one
// (pipeline.Auditor; FR-71). Details come from pipeline.AuditDetailer.
type AuditHook struct{ Now func() time.Time }

var _ pipeline.Auditor = AuditHook{}

func (h AuditHook) Record(ctx context.Context, ptx pipeline.Tx, c *pipeline.Call, kind string) error {
	t, ok := ptx.(*tx)
	if !ok || t.file.Kind != pipeline.FileInstance {
		return fmt.Errorf("sqlite: audit row outside an instance.db transaction")
	}
	var details any
	if d, ok := c.Command.(pipeline.AuditDetailer); ok && len(d.AuditDetails()) > 0 {
		b, err := json.Marshal(d.AuditDetails())
		if err != nil {
			return err
		}
		details = string(b)
	}
	at := time.Now()
	if h.Now != nil {
		at = h.Now()
	}
	target := c.Command.Target()
	kindOf := string(c.Actor.Kind)
	if c.Actor.IsAnonymous() {
		kindOf = "anonymous"
	}
	_, err := t.sql.ExecContext(ctx,
		`INSERT INTO audit_log (at, kind, command_id, actor_id, actor_kind, target_kind, target_id, details)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		fmtTime(at), kind, c.CommandID, c.Actor.UserID, kindOf, target.Kind, target.ID, details)
	return err
}

// ---- side-effect writer -----------------------------------------------------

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

// ---- AD-2 startup reconciliation --------------------------------------------

// QuarantineOrphans moves every org file without a registry row (a create
// org that crashed between its two steps) to data/quarantine/, with its WAL
// files and files/ directory. It runs at startup, before any command.
func (m *Manager) QuarantineOrphans(ctx context.Context) ([]string, error) {
	known := map[string]bool{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `SELECT org_id FROM org_registry`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			known[id] = true
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(m.dir, "orgs"))
	if err != nil {
		return nil, err
	}
	var moved []string
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".db")
		if !ok || e.IsDir() || !orgIDPattern.MatchString(id) || known[id] {
			continue
		}
		if err := m.quarantine(id); err != nil {
			return moved, err
		}
		moved = append(moved, id)
	}
	return moved, nil
}

func (m *Manager) quarantine(id string) error {
	dest := filepath.Join(m.dir, "quarantine", id+"-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	return m.moveOrg(context.Background(), id, filepath.Join(m.dir, "orgs"), dest, true, false)
}

// orgParts are the paths of an org: its files/ directory (the empty suffix),
// its WAL files and its .db. The .db comes last: startup looks for it to
// finish a move or a delete that stopped part-way. The directory comes first:
// Windows won't move it while a file in it is open, and then nothing moves.
var orgParts = []string{"", ".db-wal", ".db-shm", ".db"}

// moveOrg closes the org's open file and renames its parts from src to dest.
// quarantine keeps the old layout there (files/ as files-dir). With wait,
// requests still using the file get up to 10 seconds to finish. The
// rename itself holds m.mu, so a request arriving then finds no file
// (`not_found`); a file never idle in time stays put for ReconcileTrash.
func (m *Manager) moveOrg(ctx context.Context, id, src, dest string, quarantine, wait bool) error {
	if !orgIDPattern.MatchString(id) {
		return fmt.Errorf("sqlite: invalid org id %q", id)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		m.mu.Lock()
		f, open := m.orgs[id]
		if !open || f.refs == 0 {
			break
		}
		m.mu.Unlock()
		if !wait || time.Now().After(deadline) {
			return fmt.Errorf("sqlite: org file %s is in use", id)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	// m.mu is held: no request opens the file while it moves.
	defer m.mu.Unlock()
	if f, open := m.orgs[id]; open {
		delete(m.orgs, id)
		_ = f.close()
	}
	if err := private.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	for _, suffix := range orgParts {
		from := filepath.Join(src, id+suffix)
		if _, err := os.Lstat(from); errors.Is(err, os.ErrNotExist) {
			continue
		}
		name := id + suffix
		if quarantine {
			name = filepath.Base(from)
			if suffix == "" {
				name = "files-dir"
			}
		}
		if err := os.Rename(from, filepath.Join(dest, name)); err != nil {
			return err
		}
	}
	return nil
}

// trashDir holds trashed organizations' files (AD-28).
func (m *Manager) trashDir() string { return filepath.Join(m.dir, "trash", "orgs") }

// TrashOrgFile moves a trashed organization's file to data/trash/orgs/.
func (m *Manager) TrashOrgFile(ctx context.Context, id string) error {
	return m.moveOrg(ctx, id, filepath.Join(m.dir, "orgs"), m.trashDir(), false, true)
}

// RestoreOrgFile moves a restored organization's file back to data/orgs/.
func (m *Manager) RestoreOrgFile(ctx context.Context, id string) error {
	return m.moveOrg(ctx, id, m.trashDir(), filepath.Join(m.dir, "orgs"), false, true)
}

// PurgeOrgFile deletes a permanently deleted organization's trashed file.
func (m *Manager) PurgeOrgFile(id string) error {
	if !orgIDPattern.MatchString(id) {
		return fmt.Errorf("sqlite: invalid org id %q", id)
	}
	for _, suffix := range orgParts {
		if err := os.RemoveAll(filepath.Join(m.trashDir(), id+suffix)); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileTrash puts each organization's file where its registry status
// says (AD-2, AD-28): a trash, restore or permanent delete whose file step
// did not run (a crash, or a file still in use) is finished at startup.
// It returns the ids it moved or deleted.
func (m *Manager) ReconcileTrash(ctx context.Context) ([]string, error) {
	status := map[string]string{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `SELECT org_id, status FROM org_registry`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, st string
			if err := rows.Scan(&id, &st); err != nil {
				return err
			}
			status[id] = st
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	exists := func(dir, id string) bool {
		_, err := os.Stat(filepath.Join(dir, id+".db"))
		return err == nil
	}
	orgs := filepath.Join(m.dir, "orgs")
	var done []string
	for id, st := range status {
		switch {
		case st == org.StatusTrashed && exists(orgs, id):
			err = m.moveOrg(ctx, id, orgs, m.trashDir(), false, false)
		case st == org.StatusActive && !exists(orgs, id) && exists(m.trashDir(), id):
			err = m.moveOrg(ctx, id, m.trashDir(), orgs, false, false)
		default:
			continue
		}
		if err != nil {
			return done, err
		}
		done = append(done, id)
	}
	entries, err := os.ReadDir(m.trashDir())
	if errors.Is(err, os.ErrNotExist) {
		return done, nil
	} else if err != nil {
		return done, err
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".db")
		if !ok || !orgIDPattern.MatchString(id) || status[id] != "" {
			continue
		}
		if err := m.PurgeOrgFile(id); err != nil {
			return done, err
		}
		done = append(done, id)
	}
	return done, nil
}

func (p orgInstanceSQL) RenameRegistryOrg(ctx context.Context, id, name, fold string) error {
	_, err := p.q.ExecContext(ctx, `UPDATE org_registry SET name = ?, name_fold = ? WHERE org_id = ? AND status = 'active'`, name, fold, id)
	return err
}

func (p orgFileSQL) RenameWorkspace(ctx context.Context, id, name string) error {
	_, err := p.q.ExecContext(ctx, `UPDATE workspace SET name = ?, revision = revision + 1 WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL`, name, p.orgID, id)
	return err
}
