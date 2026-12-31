package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// goStep is work of a migration that SQL cannot do the way the domain does
// it. It runs after the migration's SQL, in its transaction.
type goStep func(ctx context.Context, tx *sql.Tx) error

// goSteps are keyed by the last version of their script. Merging scripts
// moves their steps to the merged script's last version, and drops those that
// only worked on rows a new file doesn't have.
var goSteps = map[pipeline.FileKind]map[int]goStep{
	pipeline.FileInstance: {14: seedDataEpoch},
	pipeline.FileOrg:      {23: convertClaims},
}

// seedDataEpoch gives a new instance its first data epoch (AD-21).
func seedDataEpoch(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO data_epoch (singleton, epoch) VALUES (1, ?)", uuid.NewV7().String())
	return err
}

// lastBefore says, for each merged script by its name, which build still has
// the scripts it replaced: the one that can upgrade a file inside its range.
var lastBefore = map[string]string{
	"v1": "commit 8a97b1f, the last one before v1",
}

//go:embed migrations/instance/*.sql migrations/org/*.sql
var migrationFS embed.FS

// migration is one script. It takes a file from version first-1 to version
// last; the two are equal unless it was merged from several scripts.
type migration struct {
	first, last int
	file        string
	sql         string
	upgradeWith string // for a merged script, its lastBefore
}

// migrationName is NNNN_name.sql, or NNNN_NNNN_name.sql for a merged script.
var migrationName = regexp.MustCompile(`^(\d{4})(?:_(\d{4}))?_([a-z][a-z0-9_]*)\.sql$`)

// migrations returns the embedded migrations for a file kind, in order.
func migrations(kind pipeline.FileKind) ([]migration, error) {
	return readMigrations(migrationFS, "migrations/"+string(kind), lastBefore)
}

// readMigrations reads the scripts in dir. Together they must cover every
// version from 1 exactly once.
func readMigrations(fsys fs.FS, dir string, lastBefore map[string]string) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		m, err := parseMigrationName(e.Name(), lastBefore)
		if err != nil {
			return nil, fmt.Errorf("migration %s/%s: %w", dir, e.Name(), err)
		}
		b, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		m.sql = string(b)
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("migrations %s: no scripts", dir)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].first < out[j].first })
	next := 1
	for _, m := range out {
		if m.first != next {
			return nil, fmt.Errorf("migrations %s: expected version %d, found %s", dir, next, m.file)
		}
		next = m.last + 1
	}
	return out, nil
}

func parseMigrationName(name string, lastBefore map[string]string) (migration, error) {
	parts := migrationName.FindStringSubmatch(name)
	if parts == nil {
		return migration{}, fmt.Errorf("name must be NNNN_name.sql, or NNNN_NNNN_name.sql for a merged script")
	}
	m := migration{file: name}
	var err error
	if m.first, err = strconv.Atoi(parts[1]); err != nil {
		return m, err
	}
	if parts[2] == "" {
		m.last = m.first
		return m, nil
	}
	if m.last, err = strconv.Atoi(parts[2]); err != nil {
		return m, err
	}
	if m.last <= m.first {
		return m, fmt.Errorf("its last version must be above its first")
	}
	if m.upgradeWith = lastBefore[parts[3]]; m.upgradeWith == "" {
		return m, fmt.Errorf("lastBefore does not say which build can upgrade a file inside its range")
	}
	return m, nil
}

// errTooOld marks the refusal of a file from inside a merged script's range.
var errTooOld = errors.New("schema too old")

type tooOld struct{ msg string }

func (e tooOld) Error() string { return e.msg }
func (e tooOld) Unwrap() error { return errTooOld }

// reasonTooOld is that refusal's reason on the pipeline error.
const reasonTooOld = "schema_too_old"

// pending returns the migrations a file at version current still needs. It
// refuses a file newer than this binary (AD-21), and one inside a merged
// script's range: the scripts that would finish it are gone.
func pending(ms []migration, kind pipeline.FileKind, current int) ([]migration, error) {
	newest := ms[len(ms)-1].last
	if current < 0 {
		return nil, fmt.Errorf("%s has invalid schema version %d", kind, current)
	}
	if current > newest {
		return nil, fmt.Errorf("%s schema version %d is newer than this binary (%d)", kind, current, newest)
	}
	for i, m := range ms {
		if current >= m.last {
			continue
		}
		if current >= m.first {
			return nil, tooOld{fmt.Sprintf("%s schema version %d is too old for this binary, whose %s runs versions %d to %d as one: open the data with Nucleus built from %s, then upgrade",
				kind, current, m.file, m.first, m.last, m.upgradeWith)}
		}
		return ms[i:], nil
	}
	return nil, nil
}

// migrate brings db to the newest schema for kind. The schema version is
// PRAGMA user_version; each migration runs in its own transaction, so a
// rerun applies nothing already applied.
func migrate(ctx context.Context, db *sql.DB, kind pipeline.FileKind) error {
	ms, err := migrations(kind)
	if err != nil {
		return err
	}
	return applyMigrations(ctx, db, kind, ms, goSteps[kind])
}

// applyMigrations runs those of ms that db still needs.
func applyMigrations(ctx context.Context, db *sql.DB, kind pipeline.FileKind, ms []migration, steps map[int]goStep) error {
	var current int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	todo, err := pending(ms, kind, current)
	if err != nil {
		refused := pipeline.Errorf(pipeline.CodeUnavailable, "%v", err)
		if errors.Is(err, errTooOld) {
			refused = refused.WithDetails(map[string]any{"reason": reasonTooOld})
		}
		return refused
	}
	for _, m := range todo {
		if err := applyMigration(ctx, db, m, steps[m.last]); err != nil {
			return fmt.Errorf("migration %s/%s: %w", kind, m.file, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, m migration, step goStep) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if step != nil {
		if err := step(ctx, tx); err != nil {
			return fmt.Errorf("go step: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.last)); err != nil {
		return err
	}
	return tx.Commit()
}
