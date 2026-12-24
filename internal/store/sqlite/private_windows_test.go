//go:build windows

package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private/privatetest"
)

// The Windows counterpart of checkModes: a server's data, a backup set and a
// restored folder are the owner's only, wherever they are.
func TestDataBackupAndRestoreArePrivate(t *testing.T) {
	// The folder does not exist yet: opening the store creates it.
	dir := filepath.Join(privatetest.OpenDir(t), "data")
	e := newBackupEnvIn(t, dir)
	e.populate()
	// Still open, so SQLite's own side files are there too.
	if _, err := os.Stat(filepath.Join(dir, "instance.db-wal")); err != nil {
		t.Fatal(err)
	}
	if n := privatetest.CheckTree(t, dir); n < 8 {
		t.Fatalf("the data folder holds %d files", n)
	}

	set := mustBackup(t, dir, privatetest.OpenDir(t))
	if n := privatetest.CheckTree(t, set); n < 6 {
		t.Fatalf("the set holds %d files", n)
	}

	// An empty folder made by hand, open to all, is closed by the restore.
	dst := privatetest.OpenDir(t)
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(context.Background(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if n := privatetest.CheckTree(t, dst); n < 6 {
		t.Fatalf("the restored folder holds %d files", n)
	}
}

func TestUploadReplacesABlobBeingRead(t *testing.T) {
	e := newBackupEnv(t)
	active, _ := e.populate()
	store := NewFilesStore(e.m)
	reader, err := store.OpenBlob(context.Background(), active.id, e.blob)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	sum, _, err := store.PutBlob(context.Background(), active.id, strings.NewReader("attachment bytes"), 1<<20)
	if err != nil || sum != e.blob {
		t.Fatalf("the same file uploaded during a download: %q %v", sum, err)
	}
	b := make([]byte, 10)
	if n, err := reader.Read(b); err != nil || string(b[:n]) != "attachment" {
		t.Fatalf("the download reads %q %v", b, err)
	}
}

// Windows won't move an organization's folder while a file in it is being
// downloaded. Nothing moves then, a backup still finds everything, and the
// next start finishes the move.
func TestOrgMovesOnceADownloadEnds(t *testing.T) {
	e := newBackupEnv(t)
	active, _ := e.populate()
	ctx := context.Background()
	for _, c := range []struct {
		name, status, from, to string
		move                   func(context.Context, string) error
	}{
		{"trash", "trashed", "orgs", filepath.Join("trash", "orgs"), e.m.TrashOrgFile},
		{"restore", "active", filepath.Join("trash", "orgs"), "orgs", e.m.RestoreOrgFile},
	} {
		blob := func(dir string) string { return filepath.Join(e.dir, dir, active.id, "files", e.blob) }
		reader, err := private.Open(blob(c.from))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.move(ctx, active.id); err == nil {
			_ = reader.Close()
			t.Fatalf("%s: moved a folder with an open file", c.name)
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(e.dir, c.from, active.id+".db")); err != nil {
			t.Fatalf("%s: the refused move took the database: %v", c.name, err)
		}
		e.setOrgStatus(active.id, c.status)
		mustBackup(t, e.dir, t.TempDir())
		if fixed, err := e.m.ReconcileTrash(ctx); err != nil || !slices.Contains(fixed, active.id) {
			t.Fatalf("%s: reconcile: %v %v", c.name, fixed, err)
		}
		if _, err := os.Stat(blob(c.to)); err != nil {
			t.Fatalf("%s: the files did not follow: %v", c.name, err)
		}
		mustBackup(t, e.dir, t.TempDir())
	}
}

// setOrgStatus writes the registry as the trash commands do.
func (e *backupEnv) setOrgStatus(id, status string) {
	e.t.Helper()
	f, err := e.m.acquire(context.Background(), pipeline.InstanceFile(), false)
	if err != nil {
		e.t.Fatal(err)
	}
	defer e.m.release(f)
	if _, err := f.writer.ExecContext(context.Background(), `UPDATE org_registry SET status = ? WHERE org_id = ?`, status, id); err != nil {
		e.t.Fatal(err)
	}
}

// A junction can lead back into the data folder; symlinks need special rights
// on Windows, junctions don't.
func TestBackupRefusesAJunctionIntoTheData(t *testing.T) {
	e := newBackupEnv(t)
	e.createOrg("Acme")
	link := filepath.Join(t.TempDir(), "link")
	privatetest.Junction(t, link, e.dir)
	_, err := Backup(context.Background(), e.dir, filepath.Join(link, "new"), "v", time.Now())
	if err == nil || !strings.Contains(err.Error(), "inside the data folder") {
		t.Fatalf("backup through a junction: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(e.dir, "new")); !os.IsNotExist(err) {
		t.Fatalf("the refused backup left a folder in the data: %v", err)
	}
}

func TestBackupAndRestoreWithLongPaths(t *testing.T) {
	e := newBackupEnv(t)
	active, _ := e.populate()
	long := filepath.Join(t.TempDir(), strings.Repeat("a", 120), strings.Repeat("b", 120))
	set := mustBackup(t, e.dir, filepath.Join(long, "sets"))
	dst := filepath.Join(long, "data")
	if err := private.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	blob := filepath.Join(dst, "orgs", active.id, "files", e.blob)
	if b, err := os.ReadFile(blob); err != nil || string(b) != "attachment bytes" || len(blob) < windows.MAX_PATH {
		t.Fatalf("restored blob (path of %d): %q %v", len(blob), b, err)
	}
}

// A backup that fails part-way removes its set, though Windows refuses to
// delete a file that is still open.
func TestFailedBackupLeavesNoSet(t *testing.T) {
	e := newBackupEnv(t)
	active, _ := e.populate()
	if err := os.Remove(filepath.Join(e.dir, "orgs", active.id, "files", e.blob)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := Backup(context.Background(), e.dir, out, "v", time.Now()); err == nil {
		t.Fatal("a backup with a missing file succeeded")
	}
	if got := entriesOf(t, out); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}
