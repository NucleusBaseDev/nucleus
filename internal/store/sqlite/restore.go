package sqlite

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Restore copies the backup set at setDir into dataDir, which must hold
// nothing but .lock; the caller holds that lock, so serve is not running.
// Before writing anything it checks every file against the manifest (no
// file missing, extra or changed) and refuses a schema this binary
// cannot open: a newer one, or one inside a merged script's range. Once copying starts, a failure leaves .restoring in place so
// neither serve nor backup can use an incomplete folder.
func Restore(ctx context.Context, setDir, dataDir string) error {
	set, err := filepath.Abs(setDir)
	if err != nil {
		return err
	}
	dst, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	if err := checkEmpty(dst); err != nil {
		return err
	}
	man, err := checkSet(ctx, set)
	if err != nil {
		return err
	}
	marker, err := markRestoring(dst)
	if err != nil {
		return err
	}
	for _, f := range man.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.HasPrefix(f.Path, pagesPrefix) {
			continue // for reading only: the databases hold the pages
		}
		if err := restoreFile(set, dst, f); err != nil {
			return err
		}
	}
	if err := stampRestore(ctx, dst); err != nil {
		return fmt.Errorf("restore: recording data epoch: %w", err)
	}
	// The marker goes last, once everything else is on the disk.
	if err := private.SyncDir(dst); err != nil {
		return err
	}
	if err := os.Remove(marker); err != nil {
		return err
	}
	return private.SyncDir(dst)
}

// checkEmpty refuses a data folder that holds anything but .lock.
func checkEmpty(dst string) error {
	entries, err := os.ReadDir(dst)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	for _, e := range entries {
		if e.Name() != ".lock" {
			return fmt.Errorf("restore: the data folder %s is not empty (it holds %s); restore into an empty folder", dst, e.Name())
		}
	}
	return nil
}

// restoreFile copies one file of the set into dst, checked against its
// SHA-256 and synced with its folder.
func restoreFile(set, dst string, f ManifestFile) error {
	out := filepath.Join(dst, filepath.FromSlash(f.Path))
	if err := mkdirs(dst, path.Dir(f.Path)); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	in, err := os.Open(filepath.Join(set, filepath.FromSlash(f.Path)))
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	_, err = copyFile(in, out, f.SHA256)
	_ = in.Close() // only read from
	if err != nil {
		return fmt.Errorf("restore: %s: %w", f.Path, err)
	}
	if err := private.SyncDir(filepath.Dir(out)); err != nil {
		return err
	}
	// Every org keeps its files/ folder, even when the set held none.
	if f.Kind == pipeline.FileOrg {
		if err := mkdirs(dst, strings.TrimSuffix(f.Path, ".db")+"/files"); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	return nil
}

const restoring = ".restoring"

// markRestoring makes the empty folder dst ready for the copy and puts the
// .restoring marker in it.
func markRestoring(dst string) (string, error) {
	if err := private.RestrictExisting(dst); err != nil {
		return "", fmt.Errorf("restore: %w", err)
	}
	marker := filepath.Join(dst, restoring)
	if err := writeFileSync(marker, []byte("Restore incomplete. Retry in an empty data folder.\n")); err != nil {
		return "", err
	}
	return marker, private.SyncDir(dst)
}

func checkRestore(dir string) error {
	if _, err := os.Lstat(filepath.Join(dir, restoring)); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("%s contains .restoring: restore incomplete, retry in an empty data folder", dir)
	}
	return nil
}

func stampRestore(ctx context.Context, dst string) error {
	inst, err := openFile(ctx, pipeline.InstanceFile(), filepath.Join(dst, "instance.db"), Options{}.withDefaults())
	if err != nil {
		return err
	}
	_, err = inst.writer.ExecContext(ctx, `INSERT OR REPLACE INTO data_epoch (singleton, epoch, restored_at) VALUES (1, ?, ?)`, uuid.NewV7().String(), time.Now().UTC().Format(time.RFC3339Nano))
	return errors.Join(err, inst.close())
}
