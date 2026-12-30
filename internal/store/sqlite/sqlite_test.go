package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const orgA = "0198c9a0-0000-7000-8000-00000000000a"

func open(t *testing.T, o Options) *Manager {
	t.Helper()
	m, err := Open(context.Background(), t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func codeOf(err error) pipeline.Code {
	var e *pipeline.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestFirstStartLayout(t *testing.T) {
	m := open(t, Options{})
	for _, p := range []string{"instance.db", "orgs"} {
		if _, err := os.Stat(filepath.Join(m.Dir(), p)); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

func pragmas(t *testing.T, q Querier) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, p := range []string{"journal_mode", "synchronous", "foreign_keys", "busy_timeout", "cache_size"} {
		var v string
		if err := q.QueryRowContext(context.Background(), "PRAGMA "+p).Scan(&v); err != nil {
			t.Fatal(err)
		}
		out[p] = v
	}
	return out
}

func TestPragmasOnEveryConnection(t *testing.T) {
	m := open(t, Options{CacheSizeKiB: 1024, BusyTimeout: 3 * time.Second})
	ctx := context.Background()
	if err := m.CreateOrgFile(ctx, orgA); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"journal_mode": "wal", "synchronous": "2", "foreign_keys": "1",
		"busy_timeout": "3000", "cache_size": "-1024",
	}
	for _, ref := range []pipeline.FileRef{pipeline.InstanceFile(), pipeline.OrgFile(orgA)} {
		// Read pool.
		if err := m.Read(ctx, ref, func(q Querier) error {
			if got := pragmas(t, q); !equal(got, want) {
				t.Errorf("%s reader pragmas = %v, want %v", ref, got, want)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		// Write connection.
		ptx, err := m.Begin(ctx, ref)
		if err != nil {
			t.Fatal(err)
		}
		if got := pragmas(t, ptx.(*tx).sql); !equal(got, want) {
			t.Errorf("%s writer pragmas = %v, want %v", ref, got, want)
		}
		_ = ptx.Rollback()
	}
}

func equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestReadPoolIsQueryOnly(t *testing.T) {
	m := open(t, Options{})
	err := m.Read(context.Background(), pipeline.InstanceFile(), func(q Querier) error {
		_, err := q.ExecContext(context.Background(), "DELETE FROM org_registry")
		return err
	})
	if err == nil {
		t.Fatal("write on a read connection succeeded")
	}
}

func TestWriteTxIsImmediate(t *testing.T) {
	m := open(t, Options{})
	ctx := context.Background()
	ptx, err := m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		t.Fatal(err)
	}
	defer ptx.Rollback()
	// The write lock is held from BEGIN, before any statement: a second
	// connection cannot start a write transaction.
	other, err := sql.Open("sqlite", filepath.Join(m.Dir(), "instance.db")+"?_pragma=busy_timeout(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	_, err = other.ExecContext(ctx, "BEGIN IMMEDIATE")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "locked") && !strings.Contains(strings.ToLower(err.Error()), "busy") {
		t.Fatalf("second BEGIN IMMEDIATE: err = %v, want busy", err)
	}
}

func TestOrgFileLazyOpenAndIdleClose(t *testing.T) {
	m := open(t, Options{IdleTimeout: 40 * time.Millisecond})
	ctx := context.Background()

	if _, err := m.Begin(ctx, pipeline.OrgFile(orgA)); codeOf(err) != pipeline.CodeNotFound {
		t.Fatalf("Begin on missing org: err = %v, want not_found", err)
	}
	if _, err := m.Begin(ctx, pipeline.OrgFile("../instance")); codeOf(err) != pipeline.CodeNotFound {
		t.Fatalf("Begin on path-like org id: err = %v, want not_found", err)
	}
	if err := m.CreateOrgFile(ctx, orgA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir(), "orgs", orgA, "files")); err != nil {
		t.Fatalf("files dir: %v", err)
	}
	waitFor(t, func() bool { return !m.isOpen(orgA) }, "org file to close after idle")

	ptx, err := m.Begin(ctx, pipeline.OrgFile(orgA))
	if err != nil {
		t.Fatal(err)
	}
	if !m.isOpen(orgA) {
		t.Fatal("org file not open after Begin")
	}
	// An in-use file is never closed, however long it is held.
	time.Sleep(120 * time.Millisecond)
	if !m.isOpen(orgA) {
		t.Fatal("org file closed while a transaction was open")
	}
	_ = ptx.Rollback()
	waitFor(t, func() bool { return !m.isOpen(orgA) }, "org file to close after release")
}

func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	// Only a test that hangs waits this long; writes are many times slower
	// under the race detector on a CI runner.
	deadline := time.Now().Add(30 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	m := open(t, Options{})
	ctx := context.Background()
	for _, kind := range []pipeline.FileKind{pipeline.FileInstance, pipeline.FileOrg} {
		db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "x.db"))
		if err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if err := migrate(ctx, db, kind); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
		}
		newest := newestVersion(t, kind)
		var v int
		_ = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
		if v != newest || v == 0 {
			t.Fatalf("%s user_version = %d, want %d", kind, v, newest)
		}
		var n int
		_ = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name = 'command_results'").Scan(&n)
		if n != 1 {
			t.Fatalf("%s: command_results missing", kind)
		}
		// A file from a newer binary is refused.
		_, _ = db.ExecContext(ctx, "PRAGMA user_version = 999")
		if err := migrate(ctx, db, kind); codeOf(err) != pipeline.CodeUnavailable {
			t.Fatalf("%s newer schema: err = %v, want unavailable", kind, err)
		}
		_ = db.Close()
	}
	// Reopening an existing data dir migrates nothing and still works.
	dir := m.Dir()
	_ = m.Close()
	m2, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	_ = m2.Close()
}

func TestInstanceHasOrgRegistry(t *testing.T) {
	m := open(t, Options{})
	err := m.Read(context.Background(), pipeline.InstanceFile(), func(q Querier) error {
		var n int
		return q.QueryRowContext(context.Background(), "SELECT count(*) FROM org_registry").Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ---- Dispatch against the real store -------------------------------------

type noteCmd struct {
	Org  string `json:"org"`
	Text string `json:"text"`
	Fail bool   `json:"fail,omitempty"`
}

func (c *noteCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.Org) }
func (c *noteCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (c *noteCmd) Action() string                                  { return "storetest.AddNote" }
func (c *noteCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (c *noteCmd) MutatesItem() bool                               { return false }
func (c *noteCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (c *noteCmd) Inverse() *pipeline.Inverse                      { return nil }
func (c *noteCmd) Audit() string                                   { return "" }

// notes is a module port defined by its (test) module and implemented here.
type notes interface {
	Add(ctx context.Context, text string) error
}

type notesSQL struct {
	q    Querier
	file pipeline.FileRef
}

func (n notesSQL) Add(ctx context.Context, text string) error {
	if _, err := n.q.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS note (org_id TEXT NOT NULL, text TEXT NOT NULL)`); err != nil {
		return err
	}
	_, err := n.q.ExecContext(ctx, `INSERT INTO note (org_id, text) VALUES (?, ?)`, n.file.OrgID, text)
	return err
}

var handlerRuns int

type instNoteCmd struct {
	Text string `json:"text"`
}

func (c *instNoteCmd) File() pipeline.FileRef                          { return pipeline.InstanceFile() }
func (c *instNoteCmd) Target() access.Target                           { return access.Target{Kind: "instance"} }
func (c *instNoteCmd) Action() string                                  { return "storetest.AddInstanceNote" }
func (c *instNoteCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (c *instNoteCmd) MutatesItem() bool                               { return false }
func (c *instNoteCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (c *instNoteCmd) Inverse() *pipeline.Inverse                      { return nil }
func (c *instNoteCmd) Audit() string                                   { return "" }

func init() {
	RegisterPort("storetest.notes", func(q Querier, f pipeline.FileRef, _ *Manager) any { return notesSQL{q, f} })
	pipeline.Register("storetest.AddNote", access.RoleEditor,
		func(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *noteCmd) (any, error) {
			handlerRuns++
			if err := tx.Port("storetest.notes").(notes).Add(ctx, c.Text); err != nil {
				return nil, err
			}
			if c.Fail {
				return nil, pipeline.Errorf(pipeline.CodeConflict, "fail after write")
			}
			return map[string]string{"text": c.Text}, nil
		})
	pipeline.Register("storetest.AddInstanceNote", access.RoleRoot,
		func(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *instNoteCmd) (any, error) {
			handlerRuns++
			if err := tx.Port("storetest.notes").(notes).Add(ctx, c.Text); err != nil {
				return nil, err
			}
			return map[string]string{"text": c.Text}, nil
		})
}

func TestDispatchOnInstanceFile(t *testing.T) {
	m := open(t, Options{})
	ctx := context.Background()
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	root := access.Actor{UserID: "root", Kind: access.KindUser, Root: true}
	payload, _ := json.Marshal(instNoteCmd{Text: "hi"})
	env := pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: "storetest.AddInstanceNote", Payload: payload, Actor: root}

	handlerRuns = 0
	res, err := d.Dispatch(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	again, err := d.Dispatch(ctx, env)
	if err != nil || string(again) != string(res) || handlerRuns != 1 {
		t.Fatalf("replay = %s, %v, handler runs %d", again, err, handlerRuns)
	}
	inst := pipeline.InstanceFile()
	if n := count(t, m, inst, "SELECT count(*) FROM note"); n != 1 {
		t.Fatalf("notes = %d, want 1", n)
	}
	if n := count(t, m, inst, "SELECT count(*) FROM command_results"); n != 1 {
		t.Fatalf("instance command_results = %d, want 1", n)
	}
	env.Payload, _ = json.Marshal(instNoteCmd{Text: "other"})
	if _, err := d.Dispatch(ctx, env); codeOf(err) != pipeline.CodeValidation {
		t.Fatalf("mismatch: err = %v, want validation", err)
	}
	if handlerRuns != 1 {
		t.Fatalf("handler runs = %d, want 1", handlerRuns)
	}
}

func TestDataDirWithURIChars(t *testing.T) {
	name := "a?b#c %d"
	if runtime.GOOS == "windows" {
		name = "a#c %d" // Windows file names cannot contain '?'
	}
	dir := filepath.Join(t.TempDir(), name)
	m, err := Open(context.Background(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := os.Stat(filepath.Join(dir, "instance.db")); err != nil {
		t.Fatalf("instance.db not at the escaped path: %v", err)
	}
	if err := m.Read(context.Background(), pipeline.InstanceFile(), func(q Querier) error {
		if got := pragmas(t, q)["journal_mode"]; got != "wal" {
			t.Errorf("journal_mode = %s", got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFileURI(t *testing.T) {
	cases := map[string]string{
		"/var/lib/nucleus/org.db": "file:///var/lib/nucleus/org.db",
		"/d/a?b#c %d/org.db":      "file:///d/a%3Fb%23c%20%25d/org.db",
	}
	if runtime.GOOS == "windows" {
		cases = map[string]string{
			`C:\Users\dev\data\org.db`: "file:///C:/Users/dev/data/org.db",
			`C:\d\a#c %d\org.db`:       "file:///C:/d/a%23c%20%25d/org.db",
		}
	}
	for in, want := range cases {
		if got := fileURI(in); got != want {
			t.Errorf("fileURI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadSeesOneSnapshot(t *testing.T) {
	m := open(t, Options{})
	ctx := context.Background()
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var before, after int
		if err := q.QueryRowContext(ctx, "SELECT count(*) FROM org_registry").Scan(&before); err != nil {
			return err
		}
		ptx, err := m.Begin(ctx, pipeline.InstanceFile())
		if err != nil {
			return err
		}
		if _, err := ptx.(*tx).sql.ExecContext(ctx,
			`INSERT INTO org_registry (org_id, name, created_at) VALUES ('o', 'O', 'now')`); err != nil {
			return err
		}
		if err := ptx.Commit(); err != nil {
			return err
		}
		if err := q.QueryRowContext(ctx, "SELECT count(*) FROM org_registry").Scan(&after); err != nil {
			return err
		}
		if before != after {
			t.Errorf("read saw a concurrent commit: %d then %d", before, after)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, m *Manager, ref pipeline.FileRef, query string) int {
	t.Helper()
	var n int
	err := m.Read(context.Background(), ref, func(q Querier) error {
		return q.QueryRowContext(context.Background(), query).Scan(&n)
	})
	if err != nil && !strings.Contains(err.Error(), "no such table") {
		t.Fatal(err)
	}
	return n
}

func TestDispatchOnRealStore(t *testing.T) {
	m := open(t, Options{})
	ctx := context.Background()
	if err := m.CreateOrgFile(ctx, orgA); err != nil {
		t.Fatal(err)
	}
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	root := access.Actor{UserID: "root", Kind: access.KindUser, Root: true}
	payload, _ := json.Marshal(noteCmd{Org: orgA, Text: "hi"})
	env := pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: "storetest.AddNote", Payload: payload, Actor: root}

	handlerRuns = 0
	res, err := d.Dispatch(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	again, err := d.Dispatch(ctx, env)
	if err != nil || string(again) != string(res) || handlerRuns != 1 {
		t.Fatalf("replay = %s, %v, handler runs %d", again, err, handlerRuns)
	}
	org := pipeline.OrgFile(orgA)
	if n := count(t, m, org, "SELECT count(*) FROM note"); n != 1 {
		t.Fatalf("notes = %d, want 1", n)
	}
	if n := count(t, m, org, "SELECT count(*) FROM command_results WHERE org_id = '"+orgA+"'"); n != 1 {
		t.Fatalf("org command_results = %d, want 1", n)
	}
	// One file: nothing was written to instance.db.
	if n := count(t, m, pipeline.InstanceFile(), "SELECT count(*) FROM command_results"); n != 0 {
		t.Fatalf("instance command_results = %d, want 0", n)
	}

	// A handler error after a write rolls everything back.
	payload, _ = json.Marshal(noteCmd{Org: orgA, Text: "nope", Fail: true})
	env = pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: "storetest.AddNote", Payload: payload, Actor: root}
	if _, err := d.Dispatch(ctx, env); codeOf(err) != pipeline.CodeConflict {
		t.Fatalf("err = %v, want conflict", err)
	}
	if n := count(t, m, org, "SELECT count(*) FROM note"); n != 1 {
		t.Fatalf("notes after rollback = %d, want 1", n)
	}
	if n := count(t, m, org, "SELECT count(*) FROM command_results"); n != 1 {
		t.Fatalf("command_results after rollback = %d, want 1", n)
	}
	// Different payload under the stored command_id is validation.
	env.CommandID = uuid.NewV7().String()
	payload, _ = json.Marshal(noteCmd{Org: orgA, Text: "a"})
	env.Payload, env.CommandID = payload, uuid.NewV7().String()
	if _, err := d.Dispatch(ctx, env); err != nil {
		t.Fatal(err)
	}
	env.Payload, _ = json.Marshal(noteCmd{Org: orgA, Text: "b"})
	if _, err := d.Dispatch(ctx, env); codeOf(err) != pipeline.CodeValidation {
		t.Fatalf("mismatch: err = %v, want validation", err)
	}
}

// Stored times are fixed-width, so text order is time order even within one
// second (RFC3339Nano would put "…:00.5Z" before "…:00Z").
func TestTimeTextOrderIsTimeOrder(t *testing.T) {
	base := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	times := []time.Time{base, base.Add(time.Nanosecond), base.Add(500 * time.Millisecond), base.Add(999999999), base.Add(time.Second)}
	for i := 1; i < len(times); i++ {
		a, b := fmtTime(times[i-1]), fmtTime(times[i])
		if len(a) != len(b) || a >= b {
			t.Errorf("%q !< %q", a, b)
		}
		if got, err := parseTime(b); err != nil || !got.Equal(times[i]) {
			t.Errorf("parse %q = %v, %v", b, got, err)
		}
	}
	// TouchSessions moves last_seen forward within the same second.
	m := open(t, Options{})
	ctx := context.Background()
	ptx, _ := m.Begin(ctx, pipeline.InstanceFile())
	if _, err := ptx.(*tx).sql.ExecContext(ctx,
		`INSERT INTO sessions (session_hash, user_id, created_at, last_seen_at) VALUES ('h', '00000000-0000-7000-8000-000000000001', ?, ?)`,
		fmtTime(base), fmtTime(base)); err != nil {
		t.Fatal(err)
	}
	_ = ptx.Commit()
	later := base.Add(500 * time.Millisecond)
	if err := m.TouchSessions(ctx, map[string]time.Time{"h": later}); err != nil {
		t.Fatal(err)
	}
	var got string
	_ = m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT last_seen_at FROM sessions WHERE session_hash = 'h'`).Scan(&got)
	})
	if got != fmtTime(later) {
		t.Fatalf("last_seen = %s, want %s", got, fmtTime(later))
	}
	// The migration's root row uses the same format.
	var created string
	_ = m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT created_at FROM users WHERE is_root = 1`).Scan(&created)
	})
	if len(created) != len(fmtTime(base)) {
		t.Fatalf("root created_at = %q", created)
	}
}
