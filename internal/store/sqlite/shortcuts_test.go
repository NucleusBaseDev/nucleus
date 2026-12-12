package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// BEN-52: on by default, saved per user, refused to agents and anonymous
// readers, and kept across restarts.
func TestSingleKeyShortcutsDefaultIsolationAndPersistence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	m, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	root := access.RootActor(org.RootUserID)
	reader := settings.NewReader(NewSettingsStore(m))
	if got, err := reader.SingleKeyShortcuts(ctx, root); err != nil || !got {
		t.Fatalf("default = %v, %v", got, err)
	}
	send := func(actor access.Actor, payload string) (any, error) {
		res, err := d.Dispatch(ctx, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: settings.CmdSetSingleKeyShortcuts, Actor: actor, Payload: json.RawMessage(payload)})
		return res, err
	}
	if _, err := send(root, `{"enabled":false}`); err != nil {
		t.Fatal(err)
	}
	if got, err := reader.SingleKeyShortcuts(ctx, root); err != nil || got {
		t.Fatalf("after off = %v, %v", got, err)
	}
	if _, err := send(access.AgentActor(org.RootUserID, "root", "agent"), `{"enabled":true}`); err == nil {
		t.Fatal("agent write allowed")
	} else if pe := (*pipeline.Error)(nil); !errors.As(err, &pe) || pe.Code != pipeline.CodeForbidden {
		t.Fatal(err)
	}
	if _, err := send(root, `{}`); err == nil {
		t.Fatal("missing boolean accepted")
	}
	// Another user keeps the default; agents and anonymous readers are refused.
	if got, err := reader.SingleKeyShortcuts(ctx, access.UserActor("another-user")); err != nil || !got {
		t.Fatalf("other user = %v, %v", got, err)
	}
	if _, err := reader.SingleKeyShortcuts(ctx, access.AgentActor(org.RootUserID, "root", "agent")); err == nil {
		t.Fatal("agent read allowed")
	}
	if _, err := reader.SingleKeyShortcuts(ctx, access.Anonymous()); err == nil {
		t.Fatal("anonymous read allowed")
	}
	// Pointer focus is a separate key.
	if got, err := reader.User(ctx, root); err != nil || got {
		t.Fatalf("pointer focus = %v, %v", got, err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	m, err = Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if got, err := settings.NewReader(NewSettingsStore(m)).SingleKeyShortcuts(ctx, root); err != nil || got {
		t.Fatalf("reopened = %v, %v", got, err)
	}
}
