package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// backupBusyTimeout bounds how long a snapshot waits on a lock held by serve.
const backupBusyTimeout = 5 * time.Second

// snapshot writes a consistent copy of the SQLite file src to dst with
// VACUUM INTO on a read-only connection: it reads one snapshot, never
// migrates and never writes src.
func snapshot(ctx context.Context, src, dst string) error {
	db, err := openReadOnly(src)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return err
	}
	return private.Restrict(dst, 0o600)
}

// openReadOnly opens an existing SQLite file read-only, with no migration.
func openReadOnly(p string) (*sql.DB, error) {
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", backupBusyTimeout.Milliseconds()))
	db, err := sql.Open("sqlite", fileURI(p)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

type snapshotOrg struct{ id, name, status string }

// readSnapshot checks a snapshot and returns its user_version and, for
// instance.db, the org ids in its org_registry (active and trashed).
func readSnapshot(ctx context.Context, p string, instance bool) (registry []snapshotOrg, userVersion int, err error) {
	db, err := openReadOnly(p)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	var ok string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&ok); err != nil {
		return nil, 0, err
	}
	if ok != "ok" {
		return nil, 0, fmt.Errorf("snapshot fails quick_check: %s", ok)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&userVersion); err != nil {
		return nil, 0, err
	}
	if !instance {
		// Version 1 predates the organization row. Later snapshots must
		// represent the exact organization named by the registry.
		if userVersion >= 2 {
			var id string
			if err := db.QueryRowContext(ctx, "SELECT org_id FROM org").Scan(&id); err != nil {
				return nil, 0, err
			}
			if id+".db" != filepath.Base(p) {
				return nil, 0, fmt.Errorf("organization identity does not match file name")
			}
		}
		return nil, userVersion, nil
	}
	registry, err = readRegistry(ctx, db)
	return registry, userVersion, err
}

// readRegistry returns the active and trashed orgs of an instance.db.
func readRegistry(ctx context.Context, db *sql.DB) ([]snapshotOrg, error) {
	return queryRows(ctx, db, func(row scanner) (o snapshotOrg, err error) {
		if err := row.Scan(&o.id, &o.name, &o.status); err != nil {
			return o, err
		}
		if !orgIDPattern.MatchString(o.id) {
			return o, fmt.Errorf("org_registry holds an invalid org id %q", o.id)
		}
		return o, nil
	}, `SELECT org_id, name, status FROM org_registry WHERE status IN ('active', 'trashed') ORDER BY org_id`)
}
