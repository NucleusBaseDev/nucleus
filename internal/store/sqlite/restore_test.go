package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// rewriteManifest recomputes a set file's size and SHA-256 after a test
// changed it, so only the check under test fails.
func rewriteManifest(t *testing.T, set string, edit func(*Manifest)) {
	t.Helper()
	man, err := ReadManifest(set)
	if err != nil {
		t.Fatal(err)
	}
	for i := range man.Files {
		man.Files[i].Size, man.Files[i].SHA256, _ = hashFile(filepath.Join(set, filepath.FromSlash(man.Files[i].Path)))
	}
	if edit != nil {
		edit(&man)
	}
	b, _ := json.Marshal(man)
	if err := os.WriteFile(filepath.Join(set, ManifestName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// restoreFresh restores the set into a new folder, and checks that a refused
// restore leaves nothing there.
func restoreFresh(t *testing.T, set string) error {
	t.Helper()
	dst := t.TempDir()
	err := Restore(context.Background(), set, dst)
	if err != nil {
		if got := entriesOf(t, dst); len(got) != 0 {
			t.Errorf("refused restore left %q", got)
		}
	}
	return err
}

func TestRestoreChecksTheManifest(t *testing.T) {
	e := newBackupEnv(t)
	o := e.attachedOrg("Acme")
	blob := o.sha
	fresh := func() string { return mustBackup(t, e.dir, t.TempDir()) }
	t.Run("legacy manifest", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) { m.ManifestVersion = 0 })
		if err := restoreFresh(t, set); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("future manifest", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) { m.ManifestVersion = 3 })
		if err := restoreFresh(t, set); err == nil {
			t.Fatal("accepted future manifest")
		}
	})
	for name, edit := range map[string]func(*Manifest){
		"missing binary version": func(m *Manifest) { m.Version = "" },
		"invalid creation time":  func(m *Manifest) { m.CreatedAt = "yesterday" },
	} {
		t.Run(name, func(t *testing.T) {
			set := fresh()
			rewriteManifest(t, set, edit)
			if err := restoreFresh(t, set); err == nil {
				t.Fatal("accepted invalid manifest metadata")
			}
		})
	}
	for _, rel := range []string{"orgs/" + o.id + ".db", "orgs/" + o.id + "/files/" + blob} {
		t.Run("omitted "+rel, func(t *testing.T) {
			set := fresh()
			rewriteManifest(t, set, func(m *Manifest) {
				for i, f := range m.Files {
					if f.Path == rel {
						m.Files = append(m.Files[:i], m.Files[i+1:]...)
						break
					}
				}
			})
			if err := os.Remove(filepath.Join(set, rel)); err != nil {
				t.Fatal(err)
			}
			if err := restoreFresh(t, set); err == nil {
				t.Fatal("accepted incomplete set")
			}
		})
	}
	t.Run("path outside the set", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) {
			m.Files = append(m.Files, ManifestFile{Path: "../evil", Size: 1, SHA256: "x"})
		})
		if err := restoreFresh(t, set); err == nil || !strings.Contains(err.Error(), `unexpected file "../evil"`) {
			t.Fatalf("escaping path: %v", err)
		}
	})
}

func TestRestoreRefusals(t *testing.T) {
	e := newBackupEnv(t)
	o := e.attachedOrg("Acme")
	blob := o.sha
	fresh := func() string { return mustBackup(t, e.dir, t.TempDir()) }
	t.Run("used folder", func(t *testing.T) {
		set := fresh()
		err := Restore(context.Background(), set, e.dir)
		if err == nil || !strings.Contains(err.Error(), "restore into an empty folder") {
			t.Fatalf("restore into a used folder: %v", err)
		}
	})
	t.Run("tampered file", func(t *testing.T) {
		set := fresh()
		p := filepath.Join(set, "orgs", o.id, "files", blob)
		if err := os.WriteFile(p, []byte("HELLO"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := restoreFresh(t, set)
		if err == nil || !strings.Contains(err.Error(), "orgs/"+o.id+"/files/"+blob+" does not match the manifest") {
			t.Fatalf("tampered set: %v", err)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		set := fresh()
		if err := os.Remove(filepath.Join(set, "orgs", o.id+".db")); err != nil {
			t.Fatal(err)
		}
		if err := restoreFresh(t, set); err == nil || !strings.Contains(err.Error(), "orgs/"+o.id+".db") {
			t.Fatalf("missing file: %v", err)
		}
	})
	t.Run("extra file", func(t *testing.T) {
		set := fresh()
		if err := os.WriteFile(filepath.Join(set, "certs-extra"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := restoreFresh(t, set); err == nil || !strings.Contains(err.Error(), "certs-extra is not in the manifest") {
			t.Fatalf("extra file: %v", err)
		}
	})
	t.Run("newer schema", func(t *testing.T) {
		set := fresh()
		p := filepath.Join(set, "orgs", o.id+".db")
		w, err := openWritable(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Exec("PRAGMA user_version = 999"); err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		rewriteManifest(t, set, func(m *Manifest) {
			for i := range m.Files {
				if m.Files[i].Path == "orgs/"+o.id+".db" {
					v := 999
					m.Files[i].UserVersion = &v
				}
			}
		})
		err = restoreFresh(t, set)
		want := "orgs/" + o.id + ".db schema version 999 is newer than this binary (" + itoa(newestVersion(t, pipeline.FileOrg)) + ")"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("newer schema: %v", err)
		}
	})

}

// A set from before v1 is refused before anything is written, naming the
// build that can restore it, whichever file is old.
func TestRestoreRefusesSchemasOlderThanV1(t *testing.T) {
	e := newBackupEnv(t)
	o := e.attachedOrg("Acme")
	for _, rel := range []string{"instance.db", "orgs/" + o.id + ".db"} {
		t.Run(rel, func(t *testing.T) {
			set := mustBackup(t, e.dir, t.TempDir())
			w, err := openWritable(filepath.Join(set, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Exec("PRAGMA user_version = 13"); err != nil {
				t.Fatal(err)
			}
			_ = w.Close()
			rewriteManifest(t, set, func(m *Manifest) {
				for i := range m.Files {
					if m.Files[i].Path == rel {
						v := 13
						m.Files[i].UserVersion = &v
					}
				}
			})
			err = restoreFresh(t, set)
			if err == nil || !strings.Contains(err.Error(), rel) || !strings.Contains(err.Error(), "schema version 13 is too old") ||
				!strings.Contains(err.Error(), "commit 8a97b1f") {
				t.Fatalf("older schema: %v", err)
			}
		})
	}
}

func openWritable(p string) (*sql.DB, error) {
	return sql.Open("sqlite", fileURI(p))
}

func itoa(n int) string { return strconv.Itoa(n) }

// Interrupt once the first file has been copied, before the next one starts.
type interruptCopy struct {
	context.Context
	first string
}

func (c interruptCopy) Err() error {
	if _, err := os.Stat(c.first); err == nil {
		return context.Canceled
	}
	return c.Context.Err()
}

func TestRestoreInterrupted(t *testing.T) {
	e := newBackupEnv(t)
	e.createOrg("Acme")
	set := mustBackup(t, e.dir, t.TempDir())
	dst := t.TempDir()
	ctx := interruptCopy{t.Context(), filepath.Join(dst, "instance.db")}
	if err := Restore(ctx, set, dst); !errors.Is(err, context.Canceled) {
		t.Fatalf("restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, restoring)); err != nil {
		t.Fatal(err)
	}
	if m, err := Open(t.Context(), dst, Options{}); err == nil {
		_ = m.Close()
		t.Fatal("opened partial data")
	}
	if _, err := Backup(t.Context(), dst, t.TempDir(), "test", time.Now()); err == nil {
		t.Fatal("backed up partial data")
	}
}

// afterCopy runs fn once, as soon as Restore has copied the file at first
// and before it copies the next one.
type afterCopy struct {
	context.Context
	first string
	fn    func()
	done  *bool
}

func (c afterCopy) Err() error {
	if _, err := os.Stat(c.first); err == nil && !*c.done {
		*c.done = true
		c.fn()
	}
	return c.Context.Err()
}

// Whichever step of the copy fails, the marker stays: the folder can't be
// served, backed up or restored into again, and the set still restores into
// an empty one.
func TestRestoreFailureKeepsTheMarker(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	set := mustBackup(t, e.dir, t.TempDir())
	orgFile := filepath.Join("orgs", o.id+".db")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		must(err)
		return string(b)
	}
	good := read(filepath.Join(set, orgFile))
	for _, c := range []struct {
		name string
		// fail runs between the copy of instance.db and that of the org.
		fail  func(dst string)
		want  string
		check func(t *testing.T, dst string)
	}{
		{"the set loses a file", func(string) { must(os.Remove(filepath.Join(set, orgFile))) }, "restore: open", nil},
		{"a file of the set changes", func(string) {
			must(os.WriteFile(filepath.Join(set, orgFile), []byte("changed"), 0o600))
		}, o.id + ".db: content does not match its SHA-256", func(t *testing.T, dst string) {
			if _, err := os.Lstat(filepath.Join(dst, orgFile)); !os.IsNotExist(err) {
				t.Errorf("the wrong copy is still there: %v", err)
			}
		}},
		{"another file is in the way", func(dst string) {
			must(os.Mkdir(filepath.Join(dst, "orgs"), 0o700))
			must(os.WriteFile(filepath.Join(dst, orgFile), []byte("mine"), 0o600))
		}, "restore: orgs/" + o.id + ".db: ", func(t *testing.T, dst string) {
			if got := read(filepath.Join(dst, orgFile)); got != "mine" {
				t.Errorf("the other file was overwritten: %.20q", got)
			}
		}},
		{"a file stands where a folder goes", func(dst string) {
			must(os.WriteFile(filepath.Join(dst, "orgs"), []byte("mine"), 0o600))
		}, "restore: ", nil},
		{"the data epoch can't be recorded", func(dst string) {
			must(os.WriteFile(filepath.Join(dst, "instance.db"), []byte(strings.Repeat("not a database ", 100)), 0o600))
		}, "restore: recording data epoch: ", nil},
		{"the marker can't be removed", func(dst string) {
			must(os.Remove(filepath.Join(dst, restoring)))
			must(os.MkdirAll(filepath.Join(dst, restoring, "x"), 0o700))
		}, restoring, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dst := t.TempDir()
			ctx := afterCopy{t.Context(), filepath.Join(dst, "instance.db"), func() { c.fail(dst) }, new(bool)}
			err := Restore(ctx, set, dst)
			must(os.WriteFile(filepath.Join(set, orgFile), []byte(good), 0o600))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("restore = %v, want %q", err, c.want)
			}
			checkUnusable(t, set, dst)
			if c.check != nil {
				c.check(t, dst)
			}
			if err := Restore(t.Context(), set, t.TempDir()); err != nil {
				t.Errorf("retry in an empty folder: %v", err)
			}
		})
	}
}

// checkUnusable checks that dst, left by a failed restore, is refused by the
// server, a backup and another restore.
func checkUnusable(t *testing.T, set, dst string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(dst, restoring)); err != nil {
		t.Errorf("marker: %v", err)
	}
	if m, err := Open(t.Context(), dst, Options{}); err == nil {
		_ = m.Close()
		t.Error("opened partial data")
	}
	if _, err := Backup(t.Context(), dst, t.TempDir(), "v", time.Now()); err == nil || !strings.Contains(err.Error(), restoring) {
		t.Errorf("backup of partial data: %v", err)
	}
	if err := Restore(t.Context(), set, dst); err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Errorf("restore over partial data: %v", err)
	}
}

func TestRestoreIntoAReadOnlyFolderWritesNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs folder permission bits that hold for this user")
	}
	e := newBackupEnv(t)
	set := mustBackup(t, e.dir, t.TempDir())
	dst := t.TempDir()
	if err := os.Chmod(dst, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dst, 0o700) })
	if err := Restore(t.Context(), set, dst); err == nil {
		t.Fatal("restored into a read-only folder")
	}
	if got := entriesOf(t, dst); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

// A set whose manifest matches its files can still be unusable: every such
// set is refused before anything is written.
func TestRestoreRefusesUnusableSets(t *testing.T) {
	e := newBackupEnv(t)
	o := e.attachedOrg("Acme")
	blob := o.sha
	orgFile := "orgs/" + o.id + ".db"
	write := func(rel, body string) func(*testing.T, string) {
		return func(t *testing.T, set string) {
			if err := os.WriteFile(filepath.Join(set, filepath.FromSlash(rel)), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	exec := func(rel, query string) func(*testing.T, string) {
		return func(t *testing.T, set string) {
			db, err := openWritable(filepath.Join(set, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.ExecContext(t.Context(), query); err != nil {
				t.Fatal(err)
			}
		}
	}
	// outside moves a file out of the set and leaves a symlink to it.
	outside := func(rel string) func(*testing.T, string) {
		return func(t *testing.T, set string) {
			p, moved := filepath.Join(set, filepath.FromSlash(rel)), filepath.Join(t.TempDir(), "moved")
			if err := os.Rename(p, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, p); err != nil {
				t.Skip("this system makes no symlinks:", err)
			}
		}
	}
	// version says in the manifest which schema version the org has.
	version := func(v int) func(*Manifest) {
		return func(m *Manifest) {
			for i := range m.Files {
				if m.Files[i].Path == orgFile {
					m.Files[i].UserVersion = &v
				}
			}
		}
	}
	for _, c := range []struct {
		name     string
		damage   func(*testing.T, string)
		manifest func(*Manifest)
		want     string
	}{
		{"not a database", write(orgFile, strings.Repeat("not a database ", 100)), nil, orgFile + ": not a SQLite file"},
		{"truncated header", write(orgFile, "SQLite format 3\x00"), nil, orgFile + ": not a SQLite file: unexpected EOF"},
		{"truncated body", write(orgFile, "SQLite format 3\x00"+strings.Repeat("\x00", 100)), version(0), "has invalid schema version 0"},
		{"version differs from the manifest", exec(orgFile, `PRAGMA user_version = 3`), nil, "has schema version 3 but the manifest says"},
		{"negative version", exec(orgFile, `PRAGMA user_version = -1`), version(-1), "has invalid schema version -1"},
		{"another organization's data", exec(orgFile, `UPDATE org SET org_id = 'x'`), nil, orgFile + ": organization identity does not match file name"},
		{"an organization nobody registered", exec("instance.db", `DELETE FROM org_registry`), nil, "unexpected file orgs/" + o.id},
		{"an organization id that is a path", exec("instance.db", `UPDATE org_registry SET org_id = '../x'`), nil, `instance.db: org_registry holds an invalid org id "../x"`},
		{"a file whose hash is a path", exec(orgFile, `UPDATE file SET sha256 = '../x'`), nil, "orgs/" + o.id + "/files/../x missing or wrong blob hash"},
		{"a symlink to a file outside the set", outside(orgFile), nil, orgFile + " is listed in the manifest but missing from the set"},
		{"a blob under another hash", write("orgs/"+o.id+"/files/"+blob, "HELLO"), nil, blob + " missing or wrong blob hash"},
	} {
		t.Run(c.name, func(t *testing.T) {
			set := mustBackup(t, e.dir, t.TempDir())
			c.damage(t, set)
			rewriteManifest(t, set, c.manifest)
			if err := restoreFresh(t, set); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("restore = %v, want %q", err, c.want)
			}
		})
	}
}
