package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/NucleusBaseDev/nucleus/internal/backup"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// firstPagesSchema is the oldest organization schema whose pages are copied
// as Markdown: v1, the oldest this build can open. A backup takes an older
// database as it is, without a migration.
const firstPagesSchema = 22

// writePages writes the Markdown copy of the pages in set, from the snapshots
// it already holds, and returns how many pages have none. An organization in
// the trash is left out, as everything in the trash is.
func writePages(ctx context.Context, set string, registry []snapshotOrg, versions map[string]int) (int, error) {
	var orgs, old []backup.Named
	for _, row := range registry {
		switch {
		case row.status == "trashed":
		case versions["orgs/"+row.id+".db"] < firstPagesSchema:
			old = append(old, backup.Named{ID: row.id})
		default:
			// A rename changes only the registry's name.
			orgs = append(orgs, backup.Named{ID: row.id, Name: row.name})
		}
	}
	pages := backup.NewPages(orgs, func(rel string, content []byte) error { return writeSetFile(set, rel, content) })
	for _, o := range orgs {
		if _, err := inSnapshot(ctx, set, o.ID, func(s pageSource) (struct{}, error) {
			return struct{}{}, pages.WriteOrg(ctx, o, s)
		}); err != nil {
			return 0, err
		}
	}
	for _, o := range old {
		n, err := inSnapshot(ctx, set, o.ID, func(s pageSource) (int, error) { return countPages(ctx, s.db) })
		if err != nil {
			return 0, err
		}
		pages.SkipOrg(o, n)
	}
	if err := pages.Finish(); err != nil {
		return 0, err
	}
	return pages.Missing(), syncFiles(filepath.Join(set, "pages"))
}

// inSnapshot calls read with an organization's snapshot, open read-only.
func inSnapshot[T any](ctx context.Context, set, orgID string, read func(pageSource) (T, error)) (T, error) {
	var out T
	db, err := openReadOnly(filepath.Join(set, "orgs", orgID+".db"))
	if err != nil {
		return out, err
	}
	defer db.Close()
	if out, err = read(pageSource{db: db, set: set, orgID: orgID}); err != nil {
		return out, fmt.Errorf("orgs/%s.db: %w", orgID, err)
	}
	return out, nil
}

// countPages counts the pages of a database of any version.
func countPages(ctx context.Context, db *sql.DB) (int, error) {
	var tables, n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'page'`).Scan(&tables); err != nil || tables == 0 {
		return 0, err
	}
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM page`).Scan(&n)
	return n, err
}

// pageSource reads an organization's pages from its snapshot in a set.
type pageSource struct {
	db         *sql.DB
	set, orgID string
}

var _ backup.Source = pageSource{}

func (s pageSource) Workspaces(ctx context.Context) ([]backup.Named, error) {
	return queryRows(ctx, s.db, func(row scanner) (w backup.Named, err error) {
		err = row.Scan(&w.ID, &w.Name)
		return w, err
	}, `SELECT workspace_id, name FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY workspace_id`, s.orgID)
}

// Tree holds a workspace's names in memory, never its pages' content.
func (s pageSource) Tree(ctx context.Context, workspaceID string) ([]backup.Folder, []backup.Page, error) {
	folders, err := queryRows(ctx, s.db, func(row scanner) (f backup.Folder, err error) {
		err = row.Scan(&f.ID, &f.ParentID, &f.Name)
		return f, err
	}, `SELECT folder_id, COALESCE(parent_id, ''), name FROM folder
	     WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL
	     ORDER BY `+byNameFold+`, folder_id`, s.orgID, workspaceID)
	if err != nil {
		return nil, nil, err
	}
	pages, err := queryRows(ctx, s.db, func(row scanner) (p backup.Page, err error) {
		err = row.Scan(&p.ID, &p.FolderID, &p.Name)
		return p, err
	}, `SELECT page_id, folder_id, name FROM page
	     WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL
	     ORDER BY `+byNameFold+`, page_id`, s.orgID, workspaceID)
	return folders, pages, err
}

func (s pageSource) Content(ctx context.Context, pageID string) (json.RawMessage, error) {
	content, err := scanText(s.db.QueryRowContext(ctx, `SELECT content FROM page WHERE page_id = ?`, pageID))
	return json.RawMessage(content), err
}

func (s pageSource) File(ctx context.Context, fileID string) (backup.File, bool, error) {
	var sha, name string
	err := s.db.QueryRowContext(ctx, `SELECT sha256, name FROM file WHERE org_id = ? AND file_id = ?`, s.orgID, fileID).Scan(&sha, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return backup.File{}, false, nil
	}
	if err != nil {
		return backup.File{}, false, err
	}
	rel := path.Join("orgs", s.orgID, "files", sha)
	if _, err := os.Lstat(filepath.Join(s.set, filepath.FromSlash(rel))); err != nil {
		return backup.File{}, false, nil //nolint:nilerr // a link to a missing blob keeps its address
	}
	return backup.File{Path: rel, Name: name}, true, nil
}

// writeSetFile writes a new file of the set, without a sync: syncFiles does
// that for all of them together. It refuses a path a set may not hold, so no
// page name can lead out of it.
func writeSetFile(set, rel string, content []byte) error {
	if !validSetPath(rel) {
		return errors.New("a page's path leads out of the set")
	}
	p := filepath.Join(set, filepath.FromSlash(rel))
	if err := private.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := private.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(p) // The write's error is the one that counts.
		return err
	}
	return private.Restrict(p, 0o600)
}

// syncers is how many files syncFiles flushes at a time. Many small files
// flushed one by one take minutes on a slow disk, which flushes several at
// once as fast as one.
const syncers = 16

// syncFiles flushes the files below dir to the disk. A missing dir has none.
func syncFiles(dir string) error {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var g errgroup.Group
	g.SetLimit(syncers)
	for _, p := range files {
		g.Go(func() error { return syncFile(p) })
	}
	return g.Wait()
}

// hidePageNames is err without the path of a file in the set's pages/: the
// path holds the names of pages and folders, and the error goes to a log.
func hidePageNames(set string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) && strings.HasPrefix(pe.Path, filepath.Join(set, "pages")+string(filepath.Separator)) {
		return fmt.Errorf("backup: a file in pages/: %s: %w", pe.Op, pe.Err)
	}
	return err
}

func syncFile(p string) error {
	f, err := private.OpenFile(p, os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
