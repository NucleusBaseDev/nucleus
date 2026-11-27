package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// goSteps run after a migration's SQL, in its transaction, for work SQL
// cannot do the way the domain does it.
var goSteps = map[pipeline.FileKind]map[int]func(ctx context.Context, tx *sql.Tx) error{
	pipeline.FileOrg: {3: refoldFolderNames, 5: backfillLinks},
}

// backfillLinks derives the content links of every page and issue
// description stored before the link table existed (story 8), with the
// links module's own rules. A file without its org row (a create in
// progress) holds nothing to derive.
func backfillLinks(ctx context.Context, tx *sql.Tx) error {
	var orgID string
	err := tx.QueryRowContext(ctx, `SELECT org_id FROM org LIMIT 1`).Scan(&orgID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var items []links.BackfillItem
	for _, q := range []struct{ kind, sql string }{
		{links.KindPage, `SELECT page_id, created_by, content FROM page WHERE org_id = ?`},
		{links.KindIssue, `SELECT issue_id, created_by, description FROM issue WHERE org_id = ?`},
	} {
		rows, err := tx.QueryContext(ctx, q.sql, orgID)
		if err != nil {
			return err
		}
		for rows.Next() {
			it := links.BackfillItem{Kind: q.kind}
			var content string
			if err := rows.Scan(&it.ID, &it.CreatedBy, &content); err != nil {
				rows.Close()
				return err
			}
			it.Content = json.RawMessage(content)
			items = append(items, it)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return links.Backfill(ctx, linksSQL{q: tx, orgID: orgID}, items, time.Now().UTC())
}

// refoldFolderNames sets every folder's name_fold with kb.FoldName.
func refoldFolderNames(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT folder_id, name FROM folder`)
	if err != nil {
		return err
	}
	folds := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		folds[id] = kb.FoldName(name)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for id, fold := range folds {
		if _, err := tx.ExecContext(ctx, `UPDATE folder SET name_fold = ? WHERE folder_id = ?`, fold, id); err != nil {
			return err
		}
	}
	return nil
}

//go:embed migrations/instance/*.sql migrations/org/*.sql
var migrationFS embed.FS

type migration struct {
	version int
	name    string
	sql     string
}

// migrations returns the embedded migrations for a file kind, in order.
func migrations(kind pipeline.FileKind) ([]migration, error) {
	dir := "migrations/" + string(kind)
	entries, err := fs.ReadDir(migrationFS, dir)
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %s/%s: name must be NNNN_name.sql", dir, e.Name())
		}
		b, err := migrationFS.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migrations %s: expected version %d, found %s", dir, i+1, m.name)
		}
	}
	return out, nil
}

// migrate brings db to the newest schema for kind. The schema version is
// PRAGMA user_version; each migration runs in its own transaction, so a
// rerun applies nothing already applied. A file newer than this binary is
// refused (AD-21).
func migrate(ctx context.Context, db *sql.DB, kind pipeline.FileKind) error {
	return migrateTo(ctx, db, kind, 0)
}

// migrateTo is migrate stopping at version upTo (0: the newest).
func migrateTo(ctx context.Context, db *sql.DB, kind pipeline.FileKind, upTo int) error {
	ms, err := migrations(kind)
	if err != nil {
		return err
	}
	var current int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if current > len(ms) {
		return pipeline.Errorf(pipeline.CodeUnavailable,
			"%s schema version %d is newer than this binary (%d)", kind, current, len(ms))
	}
	for _, m := range ms[current:] {
		if upTo > 0 && m.version > upTo {
			break
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s/%s: %w", kind, m.name, err)
		}
		if step := goSteps[kind][m.version]; step != nil {
			if err := step(ctx, tx); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s/%s (go step): %w", kind, m.name, err)
			}
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
