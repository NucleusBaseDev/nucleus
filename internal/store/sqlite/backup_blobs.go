package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// copyBlobs copies the blobs the org snapshot's `file` rows name (none
// when the snapshot predates the table) from src into dst, each checked
// against its sha256 name (AD-21). The hourly cleanup job may delete an
// expired row and its blob after the snapshot was taken (AD-20): a missing
// blob that no row of the live org file liveDB names any more is left out,
// and so are its rows, deleted from the snapshot, so the set holds the org
// as if the cleanup had run first. A blob still named that is missing (or
// changed) fails the backup, naming the file.
func copyBlobs(ctx context.Context, snapshotPath, liveDB, src, dst string) error {
	blobs, err := snapshotBlobs(ctx, snapshotPath)
	if err != nil || len(blobs) == 0 {
		return err
	}
	if err := private.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	var gone []string
	for _, b := range blobs {
		if !shaPattern.MatchString(b.sha) {
			return fmt.Errorf("file %s (%q) has a malformed sha256 %q", b.id, b.name, b.sha)
		}
		in, err := private.Open(filepath.Join(src, b.sha))
		if errors.Is(err, fs.ErrNotExist) {
			named, nerr := liveNamesBlob(ctx, liveDB, b.sha)
			if nerr != nil {
				return fmt.Errorf("file %s (%q): its blob %s is missing, and the live org file cannot be read: %w", b.id, b.name, b.sha, nerr)
			}
			if !named {
				gone = append(gone, b.sha)
				continue
			}
			// Still named: a new upload of the same bytes may have written
			// the blob again since.
			in, err = private.Open(filepath.Join(src, b.sha))
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("file %s (%q): its blob %s is missing", b.id, b.name, b.sha)
			}
		}
		if err != nil {
			return err
		}
		_, err = copyFile(in, filepath.Join(dst, b.sha), b.sha)
		_ = in.Close()
		if err != nil {
			return fmt.Errorf("file %s (%q): blob %s: %w", b.id, b.name, b.sha, err)
		}
	}
	if len(gone) > 0 {
		if err := dropSnapshotFiles(ctx, snapshotPath, gone); err != nil {
			return fmt.Errorf("leaving out the files the cleanup deleted: %w", err)
		}
	}
	return nil
}

// snapshotBlob is one blob a snapshot's file rows name, with one of them.
type snapshotBlob struct{ sha, id, name string }

// snapshotBlobs lists the blobs the snapshot's file rows name.
func snapshotBlobs(ctx context.Context, snapshotPath string) ([]snapshotBlob, error) {
	db, err := openReadOnly(snapshotPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'file'`).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	return queryRows(ctx, db, func(row scanner) (b snapshotBlob, err error) {
		err = row.Scan(&b.sha, &b.id, &b.name)
		return b, err
	}, `SELECT sha256, min(file_id), min(name) FROM file GROUP BY sha256 ORDER BY sha256`)
}

// liveNamesBlob reports whether a file row of the live org file names the
// blob, read on a read-only connection (Backup never writes a live file).
func liveNamesBlob(ctx context.Context, liveDB, sha string) (bool, error) {
	db, err := openReadOnly(liveDB)
	if err != nil {
		return false, err
	}
	defer db.Close()
	var named bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file WHERE sha256 = ?)`, sha).Scan(&named)
	return named, err
}

// dropSnapshotFiles deletes the file rows naming shas from the set's own
// snapshot (never a live file), in rollback-journal mode so no side file
// is left beside it.
func dropSnapshotFiles(ctx context.Context, snapshotPath string, shas []string) error {
	q := url.Values{}
	q.Set("mode", "rw")
	q.Add("_pragma", "journal_mode(DELETE)")
	db, err := sql.Open("sqlite", fileURI(snapshotPath)+"?"+q.Encode())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	err = func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, sha := range shas {
			if _, err := tx.ExecContext(ctx, `DELETE FROM file WHERE sha256 = ?`, sha); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	for _, side := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(snapshotPath + side); err == nil {
			return fmt.Errorf("the snapshot left %s behind", filepath.Base(snapshotPath+side))
		}
	}
	return private.Restrict(snapshotPath, 0o600)
}
