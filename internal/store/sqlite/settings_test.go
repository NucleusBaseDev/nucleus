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

func TestUserSettingsDispatchAndIsolation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	m, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	root := access.RootActor(org.RootUserID)
	reader := settings.NewReader(NewSettingsStore(m))
	if got, err := reader.User(ctx, root); err != nil || got {
		t.Fatalf("default = %v, %v", got, err)
	}
	send := func(actor access.Actor, payload string) error {
		_, err := d.Dispatch(ctx, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: settings.CmdSetPointerFocus, Actor: actor, Payload: json.RawMessage(payload)})
		return err
	}
	if err := send(root, `{"enabled":true}`); err != nil {
		t.Fatal(err)
	}
	if err := send(access.AgentActor(org.RootUserID, "root", "agent"), `{"enabled":false}`); err == nil {
		t.Fatal("agent write allowed")
	} else {
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeForbidden {
			t.Fatal(err)
		}
	}
	if err := send(root, `{}`); err == nil {
		t.Fatal("missing boolean accepted")
	}
	if got, err := reader.User(ctx, access.UserActor("another-user")); err != nil || got {
		t.Fatalf("other user = %v, %v", got, err)
	}
	if _, err := reader.User(ctx, access.Anonymous()); err == nil {
		t.Fatal("anonymous read allowed")
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	m, err = Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if got, err := settings.NewReader(NewSettingsStore(m)).User(ctx, root); err != nil || !got {
		t.Fatalf("reopened = %v, %v", got, err)
	}
}
