package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// A browser belongs to a known user, keeps its first sign-in and counts as
// remembered for that user alone, until the cut-off.
func TestUserBrowsers(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	m := open(t, Options{})
	store := NewOrgStore(m)

	write := func(b org.Browser) error {
		ptx, err := m.Begin(ctx, pipeline.InstanceFile())
		if err != nil {
			return err
		}
		defer ptx.Rollback()
		if err := ptx.Port(org.PortInstance).(org.InstancePort).RememberBrowser(ctx, b); err != nil {
			return err
		}
		return ptx.Commit()
	}
	if err := write(org.Browser{Hash: "h", UserID: "no such user", CreatedAt: at, LastSignInAt: at}); err == nil {
		t.Fatal("a browser of an unknown user was stored")
	}
	for _, last := range []time.Time{at, at.Add(time.Hour)} {
		if err := write(org.Browser{Hash: "h", UserID: org.RootUserID, CreatedAt: last, LastSignInAt: last}); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		hash, user string
		after      time.Time
		want       bool
	}{
		"this user":          {"h", "root", at, true},
		"another username":   {"h", "nobody", at, false},
		"unknown browser":    {"x", "root", at, false},
		"at the cut-off":     {"h", "root", at.Add(time.Hour), false},
		"before the cut-off": {"h", "root", at.Add(2 * time.Hour), false},
	} {
		if got, err := store.BrowserRemembered(ctx, c.hash, c.user, c.after); err != nil || got != c.want {
			t.Errorf("%s = %v %v, want %v", name, got, err, c.want)
		}
	}
	var created string
	if err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT created_at FROM user_browsers`).Scan(&created)
	}); err != nil || created != fmtTime(at) {
		t.Fatalf("created = %q %v, want the first sign-in", created, err)
	}
}
