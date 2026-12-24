package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// An instance.db from before story 10 gains access_token and keeps its data.
// The unique indexes back the module's checks, and a token's last use never
// moves backwards.
func TestAccessTokensFromVersion2(t *testing.T) {
	ctx := context.Background()
	m := openFromVersion2(t)
	store := NewOrgStore(m)
	if root, err := store.RootUser(ctx); err != nil || root.PasswordHash != "kept" {
		t.Fatalf("root = %+v %v", root, err)
	}

	at := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	tk := org.AccessToken{ID: uuid.NewV7().String(), UserID: org.RootUserID, Name: "A", NameFold: "a", Hash: "h1", PrefixHint: "ABCDEFGH", CreatedAt: at}
	if err := insertToken(m, tk); err != nil {
		t.Fatal(err)
	}
	clash := tk
	clash.ID, clash.Hash = uuid.NewV7().String(), "h2"
	var pe *pipeline.Error
	if err := insertToken(m, clash); !errors.As(err, &pe) || pe.Code != pipeline.CodeConflict || pe.Details["reason"] != "name_taken" {
		t.Fatalf("active name clash = %v", err)
	}
	sameHash := tk
	sameHash.ID, sameHash.NameFold = uuid.NewV7().String(), "b"
	if err := insertToken(m, sameHash); err == nil {
		t.Fatal("two tokens share a hash")
	}

	use := func(at time.Time) time.Time {
		t.Helper()
		if err := m.TouchTokens(ctx, map[string]time.Time{tk.ID: at, "unknown": at}); err != nil {
			t.Fatal(err)
		}
		got, ok, err := store.Token(ctx, "h1")
		if err != nil || !ok || got.LastUsedAt == nil || got.Username != "root" || !got.Root || got.Deactivated {
			t.Fatalf("token = %+v %v %v", got, ok, err)
		}
		return *got.LastUsedAt
	}
	if got := use(at.Add(time.Hour)); !got.Equal(at.Add(time.Hour)) {
		t.Fatalf("last used = %v", got)
	}
	if got := use(at); !got.Equal(at.Add(time.Hour)) {
		t.Fatalf("last used moved back to %v", got)
	}
	if _, ok, err := store.Token(ctx, "nope"); ok || err != nil {
		t.Fatalf("unknown hash = %v %v", ok, err)
	}
}

// openFromVersion2 opens an instance.db made at schema version 2, whose root
// user has the password hash "kept".
func openFromVersion2(t *testing.T) *Manager {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", dsn(filepath.Join(dir, "instance.db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateTo(ctx, db, pipeline.FileInstance, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET password_hash = 'kept' WHERE user_id = ?`, org.RootUserID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	m, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func insertToken(m *Manager, t org.AccessToken) error {
	ctx := context.Background()
	ptx, err := m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		return err
	}
	defer ptx.Rollback()
	if err := ptx.Port(org.PortInstance).(org.InstancePort).InsertToken(ctx, t); err != nil {
		return err
	}
	return ptx.Commit()
}
